// storagemigrate_test.go: the D7 background storage-subtree migration — POST
// /api/settings/storage/migrate prechecks the target (parent exists/writable,
// free space, target empty-or-nonexistent -> 400 STORAGE_DATADIR_INVALID) and
// starts the in-memory migration slot (scanProgress precedent); the goroutine
// moves repos/, scv/ and materials.vg via os.Rename (cross-volume failures fall
// back to copy+verify+delete), then writes storage.dataDir and reloads the
// graph. GET /api/settings/storage/migration is always 200 with the slot state.
// The vg done-state is verified on disk (os.Stat at the new root), never by
// trusting the graph handle. Store uses OpenPlain (no vec0 in the test binary,
// see mcpserver_test.go).
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sentia/internal/graph"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"

	"github.com/gofiber/fiber/v2"
)

// migrateTestApp builds a full-stack app whose startup root dirA holds the DB,
// the seeded storage subtree (repos/<id>/..., scv/...) and a real materials.vg
// snapshot (the graph builds with a non-empty store, so the vg carries nodes
// and the post-migration reload is observable). graphPath is set the way New()
// sets it so the migration moves the authoritative open-graph path.
func migrateTestApp(t *testing.T) (*Server, *store.Store, *fiber.App, string, string) {
	t.Helper()
	dirA := t.TempDir()
	st, err := store.OpenPlain(filepath.Join(dirA, "migrate.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("migrate@test.local", "migrate", "pass123", true, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	token, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Seed materials before the graph opens so the snapshot has nodes.
	p := &model.Project{Name: "migrate-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	repo := &model.Repo{ProjectID: p.ID, Name: "migrate-svc", URL: t.TempDir()}
	if err := st.CreateRepo(repo, ""); err != nil {
		t.Fatal(err)
	}
	// The storage subtree: a repo working-copy dir and an scv snapshot file.
	if err := os.MkdirAll(filepath.Join(dirA, "repos", fmt.Sprintf("%d", repo.ID)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "repos", fmt.Sprintf("%d", repo.ID), "README.md"), []byte("repo file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dirA, "scv"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "scv", fmt.Sprintf("r%d.vg", repo.ID)), []byte("structure snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The logx file sink (platform hardening T2): logs live under <dataDir>/logs
	// and must move with the storage root like every other subtree.
	if err := os.MkdirAll(filepath.Join(dirA, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "logs", "sentia-20300101.log"), []byte("rotated log line"), 0o644); err != nil {
		t.Fatal(err)
	}
	vg := filepath.Join(dirA, "materials.vg")
	gr := graph.New(st, vg)
	t.Cleanup(func() { gr.Close() })
	// A migration that reaches the cutover re-homes the process log sink into
	// its target (final review I3); restore the console-only sink afterwards so
	// no later test in the package writes into this test's temp dirs.
	t.Cleanup(func() { logx.Setup("", logx.WithConsoleOnly()) })
	s := &Server{St: st, DataDir: dirA, G: gr}
	s.graphPath = vg
	return s, st, s.Handler(), token, dirA
}

// migrateStateOf polls GET /api/settings/storage/migration until the slot
// leaves running (or the deadline expires) and returns the decoded state map.
func migrateStateOf(t *testing.T, app *fiber.App, token string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		code, raw := designReq(t, app, token, http.MethodGet, "/api/settings/storage/migration", nil)
		if code != fiber.StatusOK {
			t.Fatalf("GET migration = %d %s (want 200: the endpoint is always 200)", code, raw)
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("migration state %q is not JSON: %v", raw, err)
		}
		if state, _ := m["state"].(string); state != "running" {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("migration slot never left the running state")
	return nil
}

// TestMigrateSameVolume: tmpdir -> tmpdir2 on one volume (the os.Rename fast
// path): POST is 202, polling reaches done with every item moved, the files
// land under the new root, the old root keeps only the DB (sentia.db never
// moves), storage.dataDir is written and the graph reopens at the new root.
func TestMigrateSameVolume(t *testing.T) {
	s, st, app, token, dirA := migrateTestApp(t)
	dirB := t.TempDir()
	nodesBefore, _ := s.G.Stats()
	if nodesBefore < 1 {
		t.Fatal("fixture graph has no nodes; the reload assertion below needs a non-empty graph")
	}

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": dirB})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202: prechecks pass and the move is background)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "done" {
		t.Fatalf("migration state = %v (want done; error %v)", m["state"], m["error"])
	}
	if moved, _ := m["moved"].(float64); moved != 4 {
		t.Fatalf("moved = %v (want 4: repos/, scv/, logs/, materials.vg)", m["moved"])
	}
	if total, _ := m["total"].(float64); total != 4 {
		t.Fatalf("total = %v (want 4)", m["total"])
	}
	if _, hasErr := m["error"]; hasErr {
		t.Fatalf("done state carries an error: %v", m["error"])
	}

	// The files landed under the new root with their content intact.
	if b, err := os.ReadFile(filepath.Join(dirB, "repos", "1", "README.md")); err != nil || string(b) != "repo file" {
		t.Fatalf("repos file at the new root: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(dirB, "scv", "r1.vg")); err != nil || string(b) != "structure snapshot" {
		t.Fatalf("scv file at the new root: %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(dirB, "logs", "sentia-20300101.log")); err != nil || string(b) != "rotated log line" {
		t.Fatalf("logs file at the new root: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dirB, "materials.vg")); err != nil {
		t.Fatalf("materials.vg did not land at the new root: %v", err)
	}
	// The old root is emptied of the subtree and keeps only the DB (by design
	// sentia.db never moves with the storage.dataDir setting).
	for _, name := range []string{"repos", "scv", "logs", "materials.vg"} {
		if _, err := os.Lstat(filepath.Join(dirA, name)); !os.IsNotExist(err) {
			t.Fatalf("old root still holds %s after a rename-path migration: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dirA, "migrate.db")); err != nil {
		t.Fatalf("the DB must stay at the startup root: %v", err)
	}
	// The setting is written and every consumer resolves under the new root.
	if got := st.GetSetting("storage.dataDir"); got != dirB {
		t.Fatalf("storage.dataDir = %q, want %q", got, dirB)
	}
	if got := s.storageRoot(); got != dirB {
		t.Fatalf("storageRoot() after migration = %q, want %q", got, dirB)
	}
	if got := s.graphPath; got != filepath.Join(dirB, "materials.vg") {
		t.Fatalf("graphPath after migration = %q, want %q", got, filepath.Join(dirB, "materials.vg"))
	}
	// The reloaded graph is not silently empty (T4 carry-forward: verify the
	// graph, not just the file).
	if nodes, _ := s.G.Stats(); nodes != nodesBefore {
		t.Fatalf("reloaded graph has %d nodes, want the pre-migration %d", nodes, nodesBefore)
	}
}

// TestMigrateRejectsNonEmptyTarget: a target holding any entry fails the
// precheck synchronously with 400 STORAGE_DATADIR_INVALID, no slot starts
// (GET stays idle) and the source subtree is untouched.
func TestMigrateRejectsNonEmptyTarget(t *testing.T) {
	_, st, app, token, dirA := migrateTestApp(t)
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "stray.txt"), []byte("occupied"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": target})
	if code != fiber.StatusBadRequest {
		t.Fatalf("POST migrate = %d %s (want 400: a non-empty target fails the precheck)", code, raw)
	}
	body := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatalf("response %q is not the {{error,code}} contract: %v", raw, err)
	}
	if body["code"] != "STORAGE_DATADIR_INVALID" {
		t.Fatalf("error code = %q, want STORAGE_DATADIR_INVALID", body["code"])
	}

	gcode, graw := designReq(t, app, token, http.MethodGet, "/api/settings/storage/migration", nil)
	if gcode != fiber.StatusOK {
		t.Fatalf("GET migration = %d %s (want 200 always)", gcode, graw)
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(graw), &m); err != nil {
		t.Fatal(err)
	}
	if state, _ := m["state"].(string); state != "idle" {
		t.Fatalf("state after a rejected POST = %q, want idle (no slot started)", state)
	}
	if got := st.GetSetting("storage.dataDir"); got != "" {
		t.Fatalf("storage.dataDir = %q after a rejected migration, want empty", got)
	}
	if _, err := os.Stat(filepath.Join(dirA, "repos")); err != nil {
		t.Fatalf("source subtree disturbed by a rejected migration: %v", err)
	}
}

// TestMigrateRejectsNonAdminAndBadPath: the POST rejection branches that fire
// before any precheck: a non-admin session gets 403 PERM_DENIED (the
// handlePutSetting admin gate), an empty/blank path gets the generic 400
// VALIDATION_INVALID_BODY, and a ~ path that ExpandPath cannot resolve (HOME
// unset) gets 400 STORAGE_DATADIR_INVALID. Every rejection leaves the slot
// idle — no background work may start from a rejected POST.
func TestMigrateRejectsNonAdminAndBadPath(t *testing.T) {
	_, st, app, token, _ := migrateTestApp(t)
	plain, err := st.CreateUser("migrate-plain@test.local", "migrate-plain", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	plainToken, err := st.CreateSession(plain.ID)
	if err != nil {
		t.Fatal(err)
	}
	errBody := func(t *testing.T, raw string) map[string]string {
		t.Helper()
		body := map[string]string{}
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("response %q is not the {{error,code}} contract: %v", raw, err)
		}
		return body
	}

	code, raw := designReq(t, app, plainToken, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": t.TempDir()})
	if code != fiber.StatusForbidden {
		t.Fatalf("non-admin POST migrate = %d %s (want 403: the endpoint is admin-only)", code, raw)
	}
	if body := errBody(t, raw); body["code"] != "PERM_DENIED" {
		t.Fatalf("non-admin error code = %q, want PERM_DENIED", body["code"])
	}

	code, raw = designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": "   "})
	if code != fiber.StatusBadRequest {
		t.Fatalf("blank-path POST migrate = %d %s (want 400: a path is required)", code, raw)
	}
	if body := errBody(t, raw); body["code"] != "VALIDATION_INVALID_BODY" {
		t.Fatalf("blank-path error code = %q, want VALIDATION_INVALID_BODY", body["code"])
	}

	// A ~/... path is unresolvable once HOME is unset: the ExpandPath failure is
	// the synchronous STORAGE_DATADIR_INVALID exit (t.Setenv restores HOME after
	// the test; nothing else on this path reads it).
	t.Setenv("HOME", "")
	code, raw = designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": "~/lost-home"})
	if code != fiber.StatusBadRequest {
		t.Fatalf("unresolvable-path POST migrate = %d %s (want 400: no absolute target, no migration)", code, raw)
	}
	if body := errBody(t, raw); body["code"] != "STORAGE_DATADIR_INVALID" {
		t.Fatalf("unresolvable-path error code = %q, want STORAGE_DATADIR_INVALID", body["code"])
	}

	gcode, graw := designReq(t, app, token, http.MethodGet, "/api/settings/storage/migration", nil)
	if gcode != fiber.StatusOK {
		t.Fatalf("GET migration = %d %s (want 200 always)", gcode, graw)
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(graw), &m); err != nil {
		t.Fatal(err)
	}
	if state, _ := m["state"].(string); state != "idle" {
		t.Fatalf("state after rejected POSTs = %q, want idle (no slot ever started)", state)
	}
}

// TestMigratePrecheckOverlapAndMissingParent: two precheck failure branches
// beyond the non-empty target: a target nested inside the current storage root
// would be moved along with its parent (overlap), and a target whose parent
// directory does not exist cannot receive the subtree. Both are synchronous
// 400 STORAGE_DATADIR_INVALID with the specific reason surfaced in the message.
func TestMigratePrecheckOverlapAndMissingParent(t *testing.T) {
	_, _, app, token, dirA := migrateTestApp(t)
	parent := t.TempDir()
	cases := []struct {
		name   string
		path   string
		reason string
	}{
		{"target nested inside the current root", filepath.Join(dirA, "repos", "nested-root"), "target overlaps the current storage root"},
		{"target parent does not exist", filepath.Join(parent, "no-such-dir", "newroot"), "parent directory does not exist"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": tc.path})
			if code != fiber.StatusBadRequest {
				t.Fatalf("POST migrate = %d %s (want 400: %s)", code, raw, tc.reason)
			}
			body := map[string]string{}
			if err := json.Unmarshal([]byte(raw), &body); err != nil {
				t.Fatalf("response %q is not the {{error,code}} contract: %v", raw, err)
			}
			if body["code"] != "STORAGE_DATADIR_INVALID" {
				t.Fatalf("error code = %q, want STORAGE_DATADIR_INVALID", body["code"])
			}
			if !strings.Contains(body["message"], tc.reason) {
				t.Fatalf("error message %q must name the failing precheck %q", body["message"], tc.reason)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dirA, "repos")); err != nil {
		t.Fatalf("source subtree disturbed by rejected migrations: %v", err)
	}
}

// TestMigrateFailsCleanly: a target the process cannot write into (chmod
// read+execute only) passes the precheck (the parent stays writable, the
// directory itself is empty) but the move fails: the slot settles on failed
// with a non-empty error (STORAGE_MIGRATION_FAILED carrying the raw OS error),
// the original files are untouched and the setting is NOT written.
func TestMigrateFailsCleanly(t *testing.T) {
	s, st, app, token, dirA := migrateTestApp(t)
	target := t.TempDir()
	if err := os.Chmod(target, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o700) })

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": target})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202: the read-only target passes the parent-based precheck)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "failed" {
		t.Fatalf("migration state = %q (want failed)", m["state"])
	}
	errObj, _ := m["error"].(map[string]any)
	if errObj == nil {
		t.Fatalf("failed state carries no error object: %v", m)
	}
	if errObj["code"] != "STORAGE_MIGRATION_FAILED" {
		t.Fatalf("error code = %v, want STORAGE_MIGRATION_FAILED", errObj["code"])
	}
	if msg, _ := errObj["message"].(string); msg == "" {
		t.Fatal("error message is empty; the raw OS error must surface")
	}

	// Originals untouched and no setting write: the instance keeps running
	// against the old root (no auto-rollback because nothing moved).
	for _, name := range []string{"repos", "scv", "materials.vg"} {
		if _, err := os.Lstat(filepath.Join(dirA, name)); err != nil {
			t.Fatalf("original %s disturbed by the failed migration: %v", name, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dirA, "repos", "1", "README.md")); err != nil || string(b) != "repo file" {
		t.Fatalf("original repo file corrupted: %q, %v", b, err)
	}
	if got := st.GetSetting("storage.dataDir"); got != "" {
		t.Fatalf("storage.dataDir = %q after a failed migration, want empty", got)
	}
	if got := s.storageRoot(); got != dirA {
		t.Fatalf("storageRoot() after a failed migration = %q, want the old root %q", got, dirA)
	}
}

// TestMigrateLogsItemFailureSkipped (PH-T2 review fix): a move failure on the
// logs item alone — the Windows case, where the process itself holds the
// active log file open — must not fail the storage migration nor wipe the log
// history. The item is skipped with one warn, every other item moves, the
// migrated count excludes it, and the cutover still applies. The failure is
// injected at the per-item move seam (the locked-file scenario has no
// hermetic unix analogue); the test also pins that the logs move suppresses
// the target wipe on copy failure (the wipe is what destroys history when the
// source is partially undeletable).
func TestMigrateLogsItemFailureSkipped(t *testing.T) {
	s, st, app, token, dirA := migrateTestApp(t)
	target := t.TempDir()

	var warns []string
	var logsWipeOnErr = true
	prevMove, prevWarn := moveMigrateItem, warnLogsItemSkipped
	moveMigrateItem = func(it migrateItem, onBytes func(int64), wipeDstOnCopyErr bool) error {
		if it.name == logsDirName {
			logsWipeOnErr = wipeDstOnCopyErr
			return errors.New("injected: file locked by the process (windows)")
		}
		return moveTreeItem(it, onBytes, wipeDstOnCopyErr)
	}
	warnLogsItemSkipped = func(src string, err error) {
		warns = append(warns, src+" | "+err.Error())
	}
	t.Cleanup(func() { moveMigrateItem, warnLogsItemSkipped = prevMove, prevWarn })

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": target})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202: a logs-only failure is not a precheck failure)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "done" {
		t.Fatalf("migration state = %v (want done; a logs move failure must not fail the migration; error %v)", m["state"], m["error"])
	}
	if moved, _ := m["moved"].(float64); moved != 3 {
		t.Fatalf("moved = %v (want 3: the failed logs item is excluded from the migrated count)", m["moved"])
	}
	if total, _ := m["total"].(float64); total != 4 {
		t.Fatalf("total = %v (want 4: the enumerated item set still counts the skipped logs item)", m["total"])
	}
	if _, hasErr := m["error"]; hasErr {
		t.Fatalf("done state carries an error: %v", m["error"])
	}

	// Exactly one skip warn, naming the old-root logs source.
	if len(warns) != 1 || !strings.Contains(warns[0], filepath.Join(dirA, "logs")) {
		t.Fatalf("skip warns = %v (want exactly one, carrying the old-root logs path)", warns)
	}
	// The logs move must suppress the wipe-the-target-on-copy-failure step.
	if logsWipeOnErr {
		t.Fatal("the logs item move was requested with the target wipe enabled; a partial-copy failure must never wipe it")
	}

	// Every other item moved and the cutover applied.
	for _, name := range []string{"repos", "scv", "materials.vg"} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("%s missing at the target despite the logs-only failure: %v", name, err)
		}
	}
	if got := st.GetSetting("storage.dataDir"); got != target {
		t.Fatalf("storage.dataDir = %q (want the applied %q)", got, target)
	}
	if got := s.storageRoot(); got != target {
		t.Fatalf("storageRoot() = %q (want %q)", got, target)
	}
	// No wipe: the log history is untouched at the old root. The target's
	// logs/ dir exists but is the FRESH sink the post-cutover re-homing
	// (final review I3) creates — the skipped history file must NOT be in it.
	if b, err := os.ReadFile(filepath.Join(dirA, "logs", "sentia-20300101.log")); err != nil || string(b) != "rotated log line" {
		t.Fatalf("log history disturbed at the old root: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(target, "logs", "sentia-20300101.log")); !os.IsNotExist(err) {
		t.Fatalf("the skipped logs history landed at the target despite the failed move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "logs")); err != nil {
		t.Fatalf("the re-homed sink must recreate a fresh logs dir at the target: %v", err)
	}
}

// TestMigrateReloadFailureReportsAppliedCutover: a graph-reload failure AFTER
// the moves must not misreport the migration as failed — the cutover is
// already applied (storage.dataDir points at the new root and the subtrees
// live there), so the failed state's error must say exactly that (T5 review:
// reverting the setting would strand the moved data; the truth is "moved and
// applied, only the reload failed, recovers on refresh/restart"). The reload
// failure is injected end-to-end: the vg snapshot is corrupted (the moved file
// cannot load) and the material rows are emptied (the from-SQLite rebuild
// yields an empty graph while the pre-reload graph served nodes), so even the
// automatic Refresh() retry cannot recover and the slot settles failed.
func TestMigrateReloadFailureReportsAppliedCutover(t *testing.T) {
	s, st, app, token, dirA := migrateTestApp(t)
	if preNodes, _ := s.G.Stats(); preNodes < 1 {
		t.Fatal("fixture graph has no nodes; the reload-failure injection needs a non-empty graph")
	}
	// Injection seam 1: empty the material rows AFTER the graph built (the
	// open graph keeps its nodes; a rebuild produces an empty graph).
	if err := st.DB().Exec("DELETE FROM app_material_repos").Error; err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Exec("DELETE FROM app_org_projects").Error; err != nil {
		t.Fatal(err)
	}
	// Injection seam 2: corrupt the snapshot so the moved vg cannot load and
	// Reopen falls back to the (now empty) rebuild.
	if err := os.WriteFile(filepath.Join(dirA, "materials.vg"), []byte("not a vectra snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": target})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202: the moves succeed, only the reload fails)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "failed" {
		t.Fatalf("migration state = %q (want failed; the reload could not recover)", m["state"])
	}
	errObj, _ := m["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "STORAGE_MIGRATION_FAILED" {
		t.Fatalf("failed state error = %v, want code STORAGE_MIGRATION_FAILED", m["error"])
	}
	msg, _ := errObj["message"].(string)
	if !strings.Contains(msg, "storage.dataDir is applied") {
		t.Fatalf("error message must state the applied cutover, got %q", msg)
	}
	if !strings.Contains(msg, "reload") {
		t.Fatalf("error message must name the graph reload as the failing step, got %q", msg)
	}
	// The cutover holds (NOT reverted): the setting, the hot consumers and the
	// moved files all live at the target — reverting would strand them.
	if got := st.GetSetting("storage.dataDir"); got != target {
		t.Fatalf("storage.dataDir = %q after the reload failure, want the applied %q (no revert)", got, target)
	}
	if got := s.storageRoot(); got != target {
		t.Fatalf("storageRoot() = %q after the reload failure, want %q", got, target)
	}
	if _, err := os.Stat(filepath.Join(target, "repos")); err != nil {
		t.Fatalf("moved subtree missing at the target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "materials.vg")); err != nil {
		t.Fatalf("moved vg missing at the target: %v", err)
	}
}

// TestMigrateRejectsWhileRunning: a second POST while the slot is running is
// rejected 409 (the CONFLICT generic carries the LOCKED-style semantics; the
// running slot itself is untouched).
func TestMigrateRejectsWhileRunning(t *testing.T) {
	s, _, app, token, _ := migrateTestApp(t)
	s.migrateMu.Lock()
	s.migrateSlot = &storageMigrationSlot{State: "running", Target: "/tmp/elsewhere", Started: time.Now()}
	s.migrateMu.Unlock()

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": t.TempDir()})
	if code != fiber.StatusConflict {
		t.Fatalf("POST migrate while running = %d %s (want 409)", code, raw)
	}
	body := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "CONFLICT" {
		t.Fatalf("error code = %q, want CONFLICT", body["code"])
	}
	// The running slot survives the rejected POST.
	s.migrateMu.Lock()
	state, target := s.migrateSlot.State, s.migrateSlot.Target
	s.migrateMu.Unlock()
	if state != "running" || target != "/tmp/elsewhere" {
		t.Fatalf("running slot disturbed by the rejected POST: %q %q", state, target)
	}
}

// TestMigrateCopyFallback: the cross-volume fallback (rename fails with EXDEV
// or, on Windows, a different error) copies the item, verifies every file
// byte-for-byte (hash compare) and only then removes the source — exercised
// directly at unit level because a second volume is not available in tests.
func TestMigrateCopyFallback(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A symlink inside the tree (repos/<id> entries for local repos are links).
	linked := t.TempDir()
	if err := os.Symlink(linked, filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}

	var bytes int64
	onBytes := func(n int64) { bytes += n }
	if err := copyTreeItem(migrateItem{name: "repos", src: src, dst: filepath.Join(dst, "repos"), dir: true}, onBytes); err != nil {
		t.Fatalf("copyTreeItem: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "repos", "nested", "b.txt")); err != nil || string(b) != "beta" {
		t.Fatalf("copied file content: %q, %v", b, err)
	}
	if target, err := os.Readlink(filepath.Join(dst, "repos", "link")); err != nil || target != linked {
		t.Fatalf("symlink not reproduced at the destination: %q, %v", target, err)
	}
	if bytes != int64(len("alpha")+len("beta")) {
		t.Fatalf("byte progress = %d, want %d", bytes, len("alpha")+len("beta"))
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Fatalf("source removed before verification passed, or not removed after: %v", err)
	}
}

// TestMigrateCopyDetectsCorruption: the verifier is the safety net of the
// copy fallback — the delete-source step runs only after a full verify, so a
// destination that does not match the source must fail verification.
func TestMigrateCopyDetectsCorruption(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("truth"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := os.WriteFile(filepath.Join(dst, "a.txt"), []byte("truth"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyTree(src, dst); err != nil {
		t.Fatalf("verifyTree rejected an identical destination: %v", err)
	}
	// Same-length corruption is caught (the hash, not the size, decides).
	if err := os.WriteFile(filepath.Join(dst, "a.txt"), []byte("TAMPER"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyTree(src, dst); err == nil {
		t.Fatal("verifyTree accepted a same-length tampered destination")
	}
	// A missing destination file is a verification failure too.
	if err := os.Remove(filepath.Join(dst, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := verifyTree(src, dst); err == nil {
		t.Fatal("verifyTree accepted a destination missing a file")
	}
}

// TestMigrateRehomesLogSink (final review I3): a successful cutover must
// re-home the process log sink. On unix the migration renames the old root's
// logs/ away with every other subtree, so the pre-migration rotating writer
// keeps writing through an fd into the MOVED file and its next rollover
// (day or size) would OpenFile into the now-nonexistent old-root logs/ dir
// and the file sink would die silently mid-run. After a done migration the
// active log file must live under the NEW root's logs/ (logx.ActiveFilePath
// is the seam), with the moved history intact and the re-homed sink usable.
func TestMigrateRehomesLogSink(t *testing.T) {
	_, _, app, token, dirA := migrateTestApp(t)
	dirB := t.TempDir()
	// Install the real file sink at the old root, exactly like a booted serve
	// (the fixture's fake rotated file shares the dir); restore the console-only
	// sink afterwards so later tests never write into this test's temp dirs.
	logx.Setup(dirA)
	t.Cleanup(func() { logx.Setup("", logx.WithConsoleOnly()) })
	before := logx.ActiveFilePath()
	if !strings.HasPrefix(before, filepath.Join(dirA, "logs")) {
		t.Fatalf("fixture precondition: active log file %q must start under the old root's logs/", before)
	}

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": dirB})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "done" {
		t.Fatalf("migration state = %v (want done; error %v)", m["state"], m["error"])
	}

	after := logx.ActiveFilePath()
	if !strings.HasPrefix(after, filepath.Join(dirB, "logs")) {
		t.Fatalf("active log file after migration = %q, want it re-homed under %s", after, filepath.Join(dirB, "logs"))
	}
	// The moved history survives at the new root and the re-homed sink is live:
	// a post-migration line lands in a file that exists under the new root.
	if b, err := os.ReadFile(filepath.Join(dirB, "logs", "sentia-20300101.log")); err != nil || string(b) != "rotated log line" {
		t.Fatalf("rotated log history missing at the new root: %q, %v", b, err)
	}
	logx.L().Info("post-migration sink probe")
	if _, err := os.Stat(logx.ActiveFilePath()); err != nil {
		t.Fatalf("re-homed active log file missing after a write: %v", err)
	}
}

// TestStorageMigrateItemsIncludesKB: the knowledge-base subtree is one of the
// movable storage entries, sourced from <dataDir>/kb and targeted at <target>/kb.
func TestStorageMigrateItemsIncludesKB(t *testing.T) {
	srcRoot, dstRoot := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(srcRoot, "kb"), 0o755); err != nil {
		t.Fatalf("create kb source: %v", err)
	}
	var found *migrateItem
	for _, it := range storageMigrateItems(srcRoot, "", dstRoot) {
		if it.name == "kb" {
			item := it
			found = &item
			break
		}
	}
	if found == nil {
		t.Fatal("storageMigrateItems has no kb entry, want one for <dataDir>/kb")
	}
	if found.src != filepath.Join(srcRoot, "kb") {
		t.Errorf("kb item source = %q, want %q", found.src, filepath.Join(srcRoot, "kb"))
	}
	if found.dst != filepath.Join(dstRoot, "kb") {
		t.Errorf("kb item target = %q, want %q", found.dst, filepath.Join(dstRoot, "kb"))
	}
	if !found.dir {
		t.Error("kb item dir = false, want true for a directory subtree")
	}
}

// TestStorageMigrateKBDirectory: a storage-root migration carries the kb/
// subtree with the same move-and-verify path as the other items.
func TestStorageMigrateKBDirectory(t *testing.T) {
	_, _, app, token, dirA := migrateTestApp(t)
	dirB := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirA, "kb", "project-1", "docs"), 0o755); err != nil {
		t.Fatalf("create kb subtree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "kb", "project-1", "docs", "retry.md"), []byte("retry policy"), 0o644); err != nil {
		t.Fatalf("write kb document: %v", err)
	}

	code, raw := designReq(t, app, token, http.MethodPost, "/api/settings/storage/migrate", map[string]any{"path": dirB})
	if code != fiber.StatusAccepted {
		t.Fatalf("POST migrate = %d %s (want 202)", code, raw)
	}
	m := migrateStateOf(t, app, token)
	if state, _ := m["state"].(string); state != "done" {
		t.Fatalf("migration state = %v (want done; error %v)", m["state"], m["error"])
	}
	if moved, _ := m["moved"].(float64); moved != 5 {
		t.Errorf("moved = %v, want 5 including the kb/ subtree", moved)
	}
	if b, err := os.ReadFile(filepath.Join(dirB, "kb", "project-1", "docs", "retry.md")); err != nil || string(b) != "retry policy" {
		t.Errorf("kb document at the new root: %q, %v", b, err)
	}
	if _, err := os.Lstat(filepath.Join(dirA, "kb")); !os.IsNotExist(err) {
		t.Errorf("old root still holds kb after migration: %v", err)
	}
}
