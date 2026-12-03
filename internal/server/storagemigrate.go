// storagemigrate.go: the D7 storage-subtree migration — the background move of
// the data subtree (repos/, scv/, logs/, materials.vg) to a new absolute root,
// with an in-memory progress slot following the scanProgress precedent (Server
// field + mutex; handlers serve copies, never pointers into the slot).
//
// Endpoints:
//   - POST /api/settings/storage/migrate {path} (admin only, handlePutSetting
//     gate): prechecks the target (parent exists/writable, target
//     empty-or-nonexistent, free space, no overlap with the current root) — a
//     failure is a synchronous 400 STORAGE_DATADIR_INVALID; a running slot
//     rejects a second POST with 409 (the generic CONFLICT code carries the
//     LOCKED-style semantics); otherwise 202 and the move runs in a goroutine.
//   - GET /api/settings/storage/migration: ALWAYS 200 with the slot state
//     {state: idle|running|done|failed, moved, total, bytes, error} — "no
//     migration" is a normal answer, not an error (handleScanProgress
//     precedent).
//
// The move itself is os.Rename per item (fast path); ANY other rename failure
// except "target exists" falls back to copy+verify+delete: unix reports
// cross-volume renames as EXDEV while Windows reports a different error (D8),
// so the fallback is keyed on the failure shape, not on errno EXDEV alone.
// sentia.db NEVER moves — the store/vault live at the startup root by design
// (D7: "the settings live in the DB, the DB lives in the startup DataDir" —
// the bootstrap loop cannot exist).
package server

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/logx"
)

// Migration slot states (GET /settings/storage/migration): idle is synthesized
// by the handler for "no migration since process start", never stored.
const (
	migrateStateIdle    = "idle"
	migrateStateRunning = "running"
	migrateStateDone    = "done"
	migrateStateFailed  = "failed"
)

// logsDirName is the logx file-sink subtree under the storage root; its move
// is best-effort (see runStorageMigration) because the process itself holds
// the active log file open.
const logsDirName = "logs"

// moveMigrateItem is runStorageMigration's per-item move seam; a var so tests
// can inject a failure for exactly one item (the Windows locked-log case has
// no hermetic unix analogue).
var moveMigrateItem = moveTreeItem

// warnLogsItemSkipped is the skip notice for a failed logs move; a var seam
// for the same tests.
var warnLogsItemSkipped = func(src string, err error) {
	logx.Component(logx.ComponentMigration).Warn("logs directory left at old root; will be recreated at new root", "src", src, "err", err)
}

// storageMigrationSlot is the in-memory migration state served by GET
// /settings/storage/migration: one slot per process (a single-admin operation),
// replaced by every accepted POST and kept after settling so the poller can
// read the terminal state (scanProgress terminal-state precedent). Guarded by
// Server.migrateMu; Err is write-once and shared by copies safely.
type storageMigrationSlot struct {
	State   string    `json:"state"`
	Target  string    `json:"target,omitempty"`
	Moved   int       `json:"moved"`
	Total   int       `json:"total"`
	Bytes   int64     `json:"bytes"`
	Err     *scanErr  `json:"error,omitempty"`
	Started time.Time `json:"-"`
}

// migrateItem is one movable storage-subtree entry: the repos/ dir, the scv/
// dir, or the materials.vg snapshot. Missing entries are skipped at
// enumeration (a fresh root migrates a subset); size is the walked byte total
// (links count as their link size — local repos stay at their original path).
type migrateItem struct {
	name string
	src  string
	dst  string
	dir  bool
	size int64
}

// handleStorageMigrate serves POST /settings/storage/migrate (D7): admin-only
// (handlePutSetting gate), synchronous precheck with 400 STORAGE_DATADIR_INVALID,
// re-entrancy guard with 409, then the background move with 202.
func (s *Server) handleStorageMigrate(c *fiber.Ctx) error {
	u := userOf(c)
	if !u.IsAdmin {
		return errcode.Fail(c, errcode.PERM_DENIED, "admin only")
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Path) == "" {
		return bodyErr(c, errors.New("path must not be empty"))
	}
	// ExpandPath accepts ~ and resolves to an absolute path (handleScanDisk
	// precedent); the storage.dataDir consumer (resolveStorageRoot) only honors
	// absolute values, so a relative target could never take effect.
	target, err := gitutil.ExpandPath(body.Path)
	if err != nil {
		return errcode.Fail(c, errcode.STORAGE_DATADIR_INVALID, "path cannot be resolved to an absolute directory")
	}
	srcRoot := s.storageRoot()
	items := storageMigrateItems(srcRoot, s.vgSourcePath(), target)
	var needed int64
	for _, it := range items {
		needed += it.size
	}
	if reason := precheckMigrateTarget(srcRoot, target, needed); reason != "" {
		return errcode.Fail(c, errcode.STORAGE_DATADIR_INVALID, reason)
	}
	// One migration at a time: a running slot rejects the POST with the generic
	// 409 CONFLICT (LOCKED-style semantics; terminal states are replaceable —
	// retrying a failed migration or moving on after done is legitimate).
	s.migrateMu.Lock()
	if s.migrateSlot != nil && s.migrateSlot.State == migrateStateRunning {
		s.migrateMu.Unlock()
		return errcode.Fail(c, errcode.CONFLICT)
	}
	s.migrateSlot = &storageMigrationSlot{
		State: migrateStateRunning, Target: target, Total: len(items), Started: time.Now(),
	}
	s.migrateMu.Unlock()
	go s.runStorageMigration(srcRoot, target)
	s.St.Audit(u.ID, u.Name, "settings.storage.migrate", "setting", 0, target)
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"accepted": true, "state": migrateStateRunning, "target": target,
	})
}

// handleStorageMigration serves GET /settings/storage/migration: the pollable
// slot state, ALWAYS 200 (a 404/error would trip the frontend errcode
// interceptor and "no task" is a normal answer). Authorization rides the
// api-group feature:read GET gate like GET /settings.
func (s *Server) handleStorageMigration(c *fiber.Ctx) error {
	s.migrateMu.Lock()
	var slot *storageMigrationSlot
	if s.migrateSlot != nil {
		cp := *s.migrateSlot
		slot = &cp
	}
	s.migrateMu.Unlock()
	if slot == nil {
		return c.JSON(fiber.Map{"state": migrateStateIdle, "moved": 0, "total": 0, "bytes": 0})
	}
	return c.JSON(slot)
}

// precheckMigrateTarget validates the migration target synchronously and
// returns "" when the target is acceptable, otherwise the English failure
// reason for the STORAGE_DATADIR_INVALID template. Checks (spec D7): no overlap
// with the current root, parent exists and is writable (probe file), the target
// itself is empty-or-nonexistent, and the target volume has room for the
// subtree. The writability probe targets the PARENT on purpose: a read-only
// (but empty) target directory passes the precheck and fails during the move —
// that async failure path is part of the contract (GET settles on failed).
func precheckMigrateTarget(srcRoot, target string, needed int64) string {
	// Reject the current root itself and anything nested inside it (a target
	// under the source would be moved along with its parent). Ancestors of the
	// source are caught by the non-empty rule below (the source sits inside
	// them).
	if rel, err := filepath.Rel(srcRoot, target); err == nil &&
		(rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return "target overlaps the current storage root"
	}
	parent := filepath.Dir(target)
	if fi, err := os.Stat(parent); err != nil || !fi.IsDir() {
		return "parent directory does not exist"
	}
	probe := filepath.Join(parent, ".sentia-migrate-probe")
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		return "parent directory is not writable"
	}
	_ = os.Remove(probe)
	if fi, err := os.Stat(target); err == nil {
		if !fi.IsDir() {
			return "target exists and is not a directory"
		}
		// Distinguish the two ReadDir outcomes: unreadable is a permissions
		// problem, non-empty is an occupancy problem (T5 review minor).
		entries, rerr := os.ReadDir(target)
		if rerr != nil {
			return "target directory is not readable"
		}
		if len(entries) > 0 {
			return "target directory is not empty"
		}
	}
	// Free space is enforced only when statfs answers: the rename fast path
	// needs no space, and an unknown answer must not block a same-volume move.
	if needed > 0 {
		if free, err := diskFreeBytes(parent); err == nil && free < uint64(needed) {
			return fmt.Sprintf("insufficient free space at the target: need %d bytes, %d free", needed, free)
		}
	}
	return ""
}

// vgSourcePath returns the authoritative open-graph snapshot source path:
// s.graphPath (graphMu-guarded) when set — the Server owns the vg path and the
// migration must move the file the open graph actually uses — derived from the
// storage root otherwise (tests assembling the Server struct literally).
func (s *Server) vgSourcePath() string {
	s.graphMu.Lock()
	defer s.graphMu.Unlock()
	if s.graphPath != "" {
		return s.graphPath
	}
	return filepath.Join(s.storageRoot(), materialsVGFile)
}

// storageMigrateItems enumerates the movable entries under srcRoot (repos/,
// scv/, logs/, kb/, the materials.vg snapshot), skipping missing ones, and
// pre-computes each item's byte total (progress + the free-space precheck).
func storageMigrateItems(srcRoot, vgSrc, dstRoot string) []migrateItem {
	if vgSrc == "" {
		vgSrc = filepath.Join(srcRoot, materialsVGFile)
	}
	candidates := []struct {
		name string
		path string
		dir  bool
	}{
		{"repos", filepath.Join(srcRoot, "repos"), true},
		{"scv", filepath.Join(srcRoot, "scv"), true},
		// logs/ (platform hardening T2): the logx file sink writes under the
		// data dir, so a storage-root migration carries the history along.
		{logsDirName, filepath.Join(srcRoot, logsDirName), true},
		// kbcli engine integration (2026-12-01): knowledge-base material and its
		// per-directory .kbvec index live under <dataDir>/kb and move with the root.
		{"kb", filepath.Join(srcRoot, "kb"), true},
		{materialsVGFile, vgSrc, false},
	}
	items := make([]migrateItem, 0, len(candidates))
	for _, c := range candidates {
		if _, err := os.Lstat(c.path); err != nil {
			continue
		}
		items = append(items, migrateItem{
			name: c.name, src: c.path, dst: filepath.Join(dstRoot, c.name),
			dir: c.dir, size: subtreeSize(c.path),
		})
	}
	return items
}

// subtreeSize totals the regular-file bytes under path (the entry itself when
// it is a file). Symlinks contribute their link size only — local repos are
// links to their original path and their content does not move. Unreadable
// entries are skipped: the total feeds progress and the advisory free-space
// precheck, and the copy itself still fails loudly on real problems.
func subtreeSize(path string) int64 {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if !fi.IsDir() {
		return fi.Size()
	}
	var total int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// runStorageMigration is the background move (one goroutine per accepted
// POST): create the target, re-enumerate the items (the authoritative set —
// entries may have appeared since the precheck), move each one, then verify
// the vg landed (pure filesystem check, before the cutover), apply the cutover
// (storage.dataDir) and hot-swap the open graph. Failures BEFORE the cutover
// settle failed with the raw error and nothing applied; failures AFTER it
// (graph reload only) settle failed with an error that states the cutover is
// applied — the setting is never reverted post-move (that would strand the
// moved subtrees at a root nothing points at; T5 review ruling). No
// auto-rollback of moved items by design (spec D7). A panic is contained: it
// settles the slot instead of killing the process (review focus: never panic).
func (s *Server) runStorageMigration(srcRoot, target string) {
	defer func() {
		if r := recover(); r != nil {
			s.migrateFail(fmt.Errorf("migration panic: %v", r))
		}
	}()
	if err := os.MkdirAll(target, 0o755); err != nil {
		s.migrateFail(fmt.Errorf("create target directory: %w", err))
		return
	}
	items := storageMigrateItems(srcRoot, s.vgSourcePath(), target)
	s.migrateSet(func(slot *storageMigrationSlot) { slot.Total = len(items) })
	var moved int
	var bytes int64
	onBytes := func(n int64) {
		bytes += n
		s.migrateAddBytes(n)
	}
	for _, it := range items {
		// The logs item is best-effort (PH-T2 review): on Windows this very
		// process holds the active log file open, so the rename fails with a
		// sharing violation and the copy fallback dies deleting the locked
		// source — with the old wipe-the-target-on-copy-failure step that
		// destroyed the verified history copy while the source had already
		// lost every deletable rotated file. A logs move failure therefore
		// never fails the migration and never wipes (the wipe is suppressed
		// for this item only): skip it with a warn, keep what survives at
		// the old root, and fresh logs are recreated at the new root; every
		// other item stays fail-fast.
		if err := moveMigrateItem(it, onBytes, it.name != logsDirName); err != nil {
			if it.name == logsDirName {
				warnLogsItemSkipped(it.src, err)
				continue
			}
			s.migrateFail(err)
			return
		}
		moved++
		m := moved
		s.migrateSet(func(slot *storageMigrationSlot) { slot.Moved = m })
	}
	// Pure filesystem verification BEFORE the cutover (T4 carry-forward
	// landing check): a moved vg must exist at the target. It needs no reload,
	// so it runs pre-SetSetting — failing here is a genuine move failure and
	// the setting stays untouched (nothing is applied).
	vgMoved := false
	for _, it := range items {
		if it.name == materialsVGFile {
			vgMoved = true
		}
	}
	if vgMoved {
		if _, err := os.Stat(filepath.Join(target, materialsVGFile)); err != nil {
			s.migrateFail(fmt.Errorf("graph snapshot missing at the target after the move: %w", err))
			return
		}
	}
	// CUTOVER: from this SetSetting on, every per-use consumer resolves under
	// the new root and the move itself has already succeeded. A later failure
	// can NOT revert the setting — the subtrees live at the target now and
	// pointing storageRoot back at the emptied old root would strand them
	// (T5 review ruling) — so failures past this point must say in their
	// error that the cutover is applied.
	if err := s.St.SetSetting(settingStorageDataDir, target); err != nil {
		s.migrateFail(fmt.Errorf("write storage.dataDir setting: %w", err))
		return
	}
	// Re-home the process log sink (final review I3): the rotating writer still
	// points at the OLD root — on unix its logs/ dir was just renamed away, so
	// the next rollover (day or size) would OpenFile into a nonexistent
	// directory and the file sink would die silently mid-run. A second Setup
	// swaps the writer to the new root (creating <target>/logs on the spot; on
	// Windows, where the locked logs/ move is skipped, this releases the old
	// handle and starts fresh logs at the new root — the documented skip
	// semantics). Placed directly after the cutover so BOTH post-cutover
	// outcomes (done, and reload-failure-with-applied-cutover) log into the new
	// root; Setup never kills the process (a failed open degrades to the
	// stderr mirror only).
	logx.Setup(target)
	var preNodes int
	if s.G != nil {
		preNodes, _ = s.G.Stats()
	}
	s.reloadGraph()
	// Post-cutover verification (T4 carry-forward): Graph.Reopen reports no
	// error — a rebuild failure inside it leaves the graph silently empty. The
	// vg must exist at the new root (the moved file, or the snapshot a
	// from-SQLite rebuild saved) and a graph that served nodes before must
	// still serve nodes after. One automatic Refresh() retry clears a
	// transient rebuild failure (wholesale rebuild + snapshot save at the
	// already-applied root) before the slot settles.
	verifyReload := func() error {
		if vgMoved || s.G != nil {
			if _, err := os.Stat(filepath.Join(target, materialsVGFile)); err != nil {
				return fmt.Errorf("graph snapshot missing at the new storage root: %w", err)
			}
		}
		if s.G != nil {
			if nodes, _ := s.G.Stats(); preNodes > 0 && nodes == 0 {
				return errors.New("material graph is empty after the reload")
			}
		}
		return nil
	}
	if verr := verifyReload(); verr != nil {
		if s.G != nil {
			s.G.Refresh()
		}
		if verr2 := verifyReload(); verr2 != nil {
			// Truthful post-cutover failure: the data migration SUCCEEDED and
			// storage.dataDir IS applied — only the graph reload failed. The
			// applied-cutover fact is front-loaded so the message cap cannot
			// cut it, and the setting is deliberately NOT reverted.
			s.migrateFail(fmt.Errorf(
				"data migration succeeded and storage.dataDir is applied to the new root; "+
					"only the graph reload failed (%v; after one refresh retry: %v); "+
					"the material graph recovers on the next refresh or restart", verr, verr2))
			return
		}
	}
	total, movedF := len(items), moved
	s.migrateSet(func(slot *storageMigrationSlot) {
		slot.State = migrateStateDone
		slot.Moved = movedF
		slot.Total = total
		slot.Bytes = bytes
	})
}

// MoveTree moves one filesystem entry (a file, a directory tree, or a
// symlink) from src to dst with the D7 move semantics — extracted as the
// reusable primitive so the startup adoption of the legacy ./data
// (adoptlegacy.go) moves with the exact same machinery as the storage
// migration. The os.Rename fast path first; a "target exists" failure family
// is a hard error (callers guarantee an absent destination — copying would
// clobber), any other rename failure (unix EXDEV, Windows' different
// cross-volume error, D8) falls back to copy+verify+delete. A failed copy
// removes its partial destination so the entry never sits half-moved at the
// target (the source stays intact). onBytes, when non-nil, receives byte
// progress: the moved size on the rename fast path, the copied bytes during
// the fallback.
func MoveTree(src, dst string, onBytes func(int64)) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("move %s: %w", filepath.Base(src), err)
	}
	it := migrateItem{
		name: filepath.Base(src),
		src:  src,
		dst:  dst,
		// A symlink root walks as a single entry and is reproduced as a link
		// (repos/ roots may be links to their original path); a regular file
		// root copies as one file.
		dir: fi.IsDir() || fi.Mode()&os.ModeSymlink != 0,
	}
	if onBytes != nil {
		it.size = subtreeSize(src)
	}
	return moveTreeItem(it, onBytes, true)
}

// moveTreeItem moves one item: the os.Rename fast path first; a
// "target exists" failure is a hard error (the precheck guaranteed an empty
// target, so something raced — copying would clobber), any other rename
// failure (unix EXDEV, Windows' different cross-volume error, D8) falls back
// to copy+verify+delete. A failed copy removes its partial destination so the
// failed item never sits half-moved at the target (the source stays intact) —
// UNLESS wipeDstOnCopyErr is false, reserved for the best-effort logs item,
// where a Windows-locked source makes the copy fail AFTER the history is
// already verified at the target and wiping it would be pure data loss.
func moveTreeItem(it migrateItem, onBytes func(int64), wipeDstOnCopyErr bool) error {
	err := os.Rename(it.src, it.dst)
	if err == nil {
		if onBytes != nil {
			onBytes(it.size)
		}
		return nil
	}
	if isMigrateTargetExistsErr(err) {
		return fmt.Errorf("move %s: %w", it.name, err)
	}
	if cerr := copyTreeItem(it, onBytes); cerr != nil {
		if wipeDstOnCopyErr {
			_ = os.RemoveAll(it.dst)
		}
		return fmt.Errorf("copy %s after rename failed (%v): %w", it.name, err, cerr)
	}
	return nil
}

// isMigrateTargetExistsErr reports whether a rename failure means the
// destination is occupied (EEXIST / ENOTEMPTY / fs.ErrExist across platforms)
// — the one rename-failure family that must NOT fall back to copying.
func isMigrateTargetExistsErr(err error) bool {
	if os.IsExist(err) || errors.Is(err, fs.ErrExist) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == syscall.EEXIST || errno == syscall.ENOTEMPTY
	}
	return false
}

// copyTreeItem is the cross-volume fallback for one item: copy the file or
// the tree (symlinks reproduced as links — repos/<id> entries for local repos
// are links to their original path and must not be materialized), verify the
// copy byte-for-byte, then remove the source. onBytes receives the copied-byte
// progress (live slot updates in production, a plain accumulator in tests).
func copyTreeItem(it migrateItem, onBytes func(int64)) error {
	if !it.dir {
		n, err := copyFileChecked(it.src, it.dst)
		if err != nil {
			return err
		}
		if onBytes != nil {
			onBytes(n)
		}
	} else if err := filepath.WalkDir(it.src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(it.src, p)
		if rerr != nil {
			return rerr
		}
		dstP := filepath.Join(it.dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dstP, 0o755)
		case d.Type()&os.ModeSymlink != 0:
			target, lerr := os.Readlink(p)
			if lerr != nil {
				return lerr
			}
			return os.Symlink(target, dstP)
		case d.Type().IsRegular():
			n, cerr := copyFileChecked(p, dstP)
			if cerr != nil {
				return cerr
			}
			if onBytes != nil {
				onBytes(n)
			}
			return nil
		default:
			// Sockets/fifos/devices cannot be copied: fail the item loudly
			// instead of silently dropping data from the moved subtree.
			return fmt.Errorf("unsupported file type at %s", p)
		}
	}); err != nil {
		return err
	}
	if err := verifyTree(it.src, it.dst); err != nil {
		return fmt.Errorf("verify %s: %w", it.name, err)
	}
	if err := os.RemoveAll(it.src); err != nil {
		return fmt.Errorf("remove source %s after verified copy: %w", it.name, err)
	}
	return nil
}

// copyFileChecked copies one regular file (mode preserved) and returns the
// bytes written. Whole-tree verification is verifyTree's job — per-file
// hashing here would double the IO for the same safety.
func copyFileChecked(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	mode := os.FileMode(0o644)
	if fi, err := in.Stat(); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// verifyTree walks src and asserts the mirrored entry exists at dst with
// identical content: directories present, symlinks targeting the same path,
// regular files size- and sha256-equal. Extra entries at dst are tolerated
// (the precheck guarantees an empty target). A single-file src verifies
// against a single-file dst (WalkDir visits the root with rel ".").
func verifyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, p)
		if rerr != nil {
			return rerr
		}
		q := filepath.Join(dst, rel)
		fi, serr := os.Lstat(q)
		switch {
		case d.IsDir():
			if serr != nil || !fi.IsDir() {
				return fmt.Errorf("destination directory missing: %s", q)
			}
			return nil
		case d.Type()&os.ModeSymlink != 0:
			want, lerr := os.Readlink(p)
			if lerr != nil {
				return lerr
			}
			got, lerr := os.Readlink(q)
			if lerr != nil || got != want {
				return fmt.Errorf("destination symlink mismatch at %s: want %s", q, want)
			}
			return nil
		case d.Type().IsRegular():
			if serr != nil {
				return fmt.Errorf("destination file missing: %s", q)
			}
			if !fi.Mode().IsRegular() {
				return fmt.Errorf("destination %s is not a regular file", q)
			}
			sfi, ierr := d.Info()
			if ierr != nil {
				return ierr
			}
			if sfi.Size() != fi.Size() {
				return fmt.Errorf("size mismatch at %s: source %d, destination %d", q, sfi.Size(), fi.Size())
			}
			hs, herr := fileSHA256(p)
			if herr != nil {
				return herr
			}
			hd, herr := fileSHA256(q)
			if herr != nil {
				return herr
			}
			if hs != hd {
				return fmt.Errorf("content mismatch at %s (sha256 %s != %s)", q, hd, hs)
			}
			return nil
		default:
			return fmt.Errorf("unsupported source file type at %s", p)
		}
	})
}

// fileSHA256 hashes a file's content (verifyTree's compare primitive).
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// migrateSet mutates the running slot under the lock (no-op once the slot is
// no longer the running one, e.g. process-wide state changed unexpectedly).
func (s *Server) migrateSet(fn func(slot *storageMigrationSlot)) {
	s.migrateMu.Lock()
	defer s.migrateMu.Unlock()
	if s.migrateSlot != nil && s.migrateSlot.State == migrateStateRunning {
		fn(s.migrateSlot)
	}
}

// migrateAddBytes accumulates copied/moved byte progress into the running slot.
func (s *Server) migrateAddBytes(n int64) {
	s.migrateSet(func(slot *storageMigrationSlot) { slot.Bytes += n })
}

// migrateFail settles the running slot on failed with the raw error string
// (flattened/capped like the scan progress messages), coded
// STORAGE_MIGRATION_FAILED — the async failure surface: POST only fails
// synchronously on precheck/409, everything else is read via GET.
func (s *Server) migrateFail(err error) {
	s.migrateMu.Lock()
	defer s.migrateMu.Unlock()
	if s.migrateSlot == nil || s.migrateSlot.State != migrateStateRunning {
		return
	}
	s.migrateSlot.State = migrateStateFailed
	s.migrateSlot.Err = &scanErr{
		Code:    string(errcode.STORAGE_MIGRATION_FAILED),
		Message: flattenErrMessage(err.Error()),
	}
}
