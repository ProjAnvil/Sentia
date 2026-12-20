// repos_handlers.go: repository registration/listing and the repo-group association endpoints.
package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sentia/internal/codeprofile"
	"sentia/internal/errcode"
	"sentia/internal/gitutil"
	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/gofiber/fiber/v2"
)

// ---------- A2 Repositories ----------

// handleRepos lists repos; ?project_id= filters by project (spec §4.1: 0/absent = all).
// Each row carries the D-2 structure_status field (scan-frontend spec 1.4):
// "unavailable" when the engine is absent (install-state normal, not an
// error — the badge depends on it, so every state is filled, never
// omitted), otherwise the pure-disk derivation via codeprofile.Status.
// Cost per row is one stat plus a small JSON read (<1ms), so no batching.
//
// Scale-readiness spec D1/§3 progressive envelope: with none of
// page/size/q/structure_status the response keeps the legacy bare-array
// shape (existing callers — Repos.vue, useDesignPerceive, MCP
// context_overview — send at most project_id today); any one of them
// switches to the {items,total,page,size} envelope handled below.
// project_id stays a pure filter either way and alone never flips the shape.
func (s *Server) handleRepos(c *fiber.Ctx) error {
	q, _ := strconv.ParseInt(c.Query("project_id"), 10, 64)
	ids, all := s.scopeProjectList(c, q)
	paged := c.Query("page") != "" || c.Query("size") != "" ||
		c.Query("q") != "" || c.Query("structure_status") != ""
	if !paged {
		out := []model.Repo{}
		if all {
			l, err := s.St.ListRepos(q)
			if err != nil {
				return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
			}
			out = l
		} else {
			for _, id := range ids { // DR4: non-sysadmins narrow to the union of their member projects
				l, _ := s.St.ListRepos(id)
				out = append(out, l...)
			}
		}
		s.fillStructureStatus(out)
		return c.JSON(out)
	}
	return s.handleReposPage(c, all, ids, q)
}

// reposPageResp is the /repos progressive envelope (scale-readiness spec §3):
// {items: [...RepoView], total, page, size} — total counts the filtered set
// (for the structure_status window variant: within the window, see below).
type reposPageResp struct {
	Items []model.Repo `json:"items"`
	Total int64        `json:"total"`
	Page  int          `json:"page"`
	Size  int          `json:"size"`
}

// handleReposPage serves the envelope shape. q and project_id narrow in SQL
// (store.ListReposPage); structure_status is disk-derived (not a SQL column),
// so per spec §6.2 it filters a candidate window of at most 5x size rows
// walked from the top of the same q/project_id query, with the total counted
// inside the window — the documented P0 cap.
func (s *Server) handleReposPage(c *fiber.Ctx, all bool, ids []int64, projectID int64) error {
	page, _ := strconv.Atoi(c.Query("page")) // parse errors fall through to the defaults
	size, _ := strconv.Atoi(c.Query("size"))
	pq := store.PageQuery{Page: page, Size: size}.Normalize()

	structStatus := c.Query("structure_status")
	switch structStatus {
	case "", codeprofile.StatusFresh, codeprofile.StatusStale, codeprofile.StatusNone, codeprofile.StatusUnavailable:
	default:
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
			fmt.Sprintf("structure_status must be one of fresh|stale|none|unavailable, got %q", structStatus))
	}

	search := c.Query("q")
	fetch := func(p store.PageQuery) ([]model.Repo, int64, error) {
		if all {
			return s.St.ListReposPage(projectID, search, p.Page, p.Size)
		}
		return s.St.ListReposPageScoped(ids, search, p.Page, p.Size)
	}
	// Count-free traversal for the window walk below (platform hardening §4, window
	// COUNT fix): the window response total is derived from the walked candidates,
	// so the per-page COUNT of the counting fetch is pure waste there.
	fetchRows := func(p store.PageQuery) ([]model.Repo, error) {
		if all {
			return s.St.ListReposPageNoCount(projectID, search, p.Page, p.Size)
		}
		return s.St.ListReposPageScopedNoCount(ids, search, p.Page, p.Size)
	}

	if structStatus == "" {
		rows, total, err := fetch(pq)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		s.fillStructureStatus(rows)
		return c.JSON(reposPageResp{Items: rows, Total: total, Page: pq.Page, Size: pq.Size})
	}

	// §6.2 candidate window: walk up to 5x size candidate rows of the SAME
	// q/project_id query, derive each row's status with the one list
	// derivation, keep the matches, then slice them by the requested page.
	const windowFactor = 5
	limit := windowFactor * pq.Size
	var candidates []model.Repo
	for p := 1; len(candidates) < limit; p++ {
		rows, err := fetchRows(store.PageQuery{Page: p, Size: pq.Size})
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		if len(rows) == 0 {
			break
		}
		candidates = append(candidates, rows...)
		if len(rows) < pq.Size { // short page = the filtered list ended
			break
		}
	}
	s.fillStructureStatus(candidates)
	matches := make([]model.Repo, 0, len(candidates))
	for _, r := range candidates {
		if r.StructureStatus == structStatus {
			matches = append(matches, r)
		}
	}

	items := []model.Repo{}
	start := (int64(pq.Page) - 1) * int64(pq.Size)
	if start < int64(len(matches)) {
		end := start + int64(pq.Size)
		if end > int64(len(matches)) {
			end = int64(len(matches))
		}
		items = matches[start:end]
	}
	return c.JSON(reposPageResp{Items: items, Total: int64(len(matches)), Page: pq.Page, Size: pq.Size})
}

// fillStructureStatus derives the D-2 list field for every row with the one
// list derivation: "unavailable" when the engine is absent, otherwise the
// pure-disk codeprofile.Status. The §6.2 window filter reuses exactly this
// so the filter and the emitted field can never disagree.
func (s *Server) fillStructureStatus(rows []model.Repo) {
	scvHome, scvUp := s.scvStructureHome()
	for i := range rows {
		if !scvUp {
			rows[i].StructureStatus = codeprofile.StatusUnavailable
			continue
		}
		rows[i].StructureStatus = codeprofile.Status(scvHome, rows[i].ID, rows[i].LastHead)
	}
}

// scvStructureHome resolves the codeprofile root for the structure read
// side. The home is usable in every engine state — a snapshot built while
// the engine was installed stays readable after the binary disappears
// (reading is pure disk); only up (engine Available) differs, and it gates
// the list field's "unavailable" override, never the read endpoint.
func (s *Server) scvStructureHome() (home string, up bool) {
	if s.scv != nil && s.scv.Home != "" {
		return s.scv.Home, s.scv.Available()
	}
	return s.scvHome(), false
}

// senseSem caps the concurrency of post-registration async perception (avoids clone/index IO storms when batch-registering via scan onboarding).
var senseSem = make(chan struct{}, 3)

func (s *Server) handleCreateRepo(c *fiber.Ctx) error {
	// Registration is allowed by the global material:write decision or, under the kbcli
	// integration, by kb:add in the project the repo is attached to. Update and delete keep
	// their material:write-only guards; the other materials CRUD surfaces are unchanged.
	u := userOf(c)
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if !s.St.Allowed(u, "material:write") && !s.St.AllowedWithProject(u, "kb:add", body.ProjectID) {
		s.St.Audit(u.ID, u.Name, "rbac.denied", "action", 0,
			fmt.Sprintf("material:write or kb:add %s %s", c.Method(), c.Path()))
		return errcode.New(errcode.PERM_DENIED, "material:write or kb:add")
	}
	tokenEnc, err := s.Vault.Encrypt(body.Token)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// D6 registration is synchronous: the repo row must not survive a failed materialization.
	// The target dir is <storageRoot>/repos/<id> (repoDir) and GORM assigns the ID on insert, so the guarded
	// flow is insert -> materialize -> delete-on-failure — from the API's viewpoint the row never
	// existed (a DeleteRepo failure is logged, not fatal: the orphaned row keeps the repoLocalPath
	// backfill channel as its safety net).
	if err := s.St.CreateRepo(&body.Repo, tokenEnc); err != nil {
		return bodyErr(c, err)
	}
	if err := s.materializeRepoCopy(&body.Repo, body.Token); err != nil {
		if delErr := s.St.DeleteRepo(body.Repo.ID); delErr != nil {
			logx.Component(logx.ComponentSense).Error(fmt.Sprintf("repo %d registration rollback failed (orphaned row remains, repoLocalPath backfill can still materialize it): %v", body.Repo.ID, delErr))
		}
		// Never leave this registration's dir behind; RemoveAll on a link unlinks only the link
		// (the linked original tree is untouched).
		if rmErr := os.RemoveAll(s.repoDir(body.Repo.ID)); rmErr != nil {
			logx.Component(logx.ComponentSense).Error(fmt.Sprintf("repo %d registration dir cleanup failed: %v", body.Repo.ID, rmErr))
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return errcode.Fail(c, errcode.REPO_CLONE_TIMEOUT, body.Repo.URL)
		}
		if !gitutil.IsRemoteURL(body.Repo.URL) {
			// Link-side failure: the given local path cannot be linked (same family as the
			// directory guards of scan/FS browse).
			return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "repo path cannot be linked: "+err.Error())
		}
		// The remote answered with a definitive git-level refusal (not-found/auth), not a timeout.
		return errcode.FailWrap(c, err, errcode.UPSTREAM_UNAVAILABLE, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.create", "repo", body.Repo.ID, body.Repo.Name)
	// A2-2 auto-perception after registration: one async trigger (reuses the manual-scan SenseRepo logic;
	// cloning a large repo can take minutes, so it must not stretch the register response). The D6
	// synchronous materialization above already produced the local copy, so this finds it in place and
	// the CloneOrPull inside repoLocalPath degenerates to a fast pull. Failures are only logged; a manual scan can retry.
	s.goBackground(func() {
		repoID := body.Repo.ID
		senseSem <- struct{}{}
		defer func() { <-senseSem }()
		stats, err := s.SenseRepo(repoID, false, "")
		if err != nil {
			logx.Component(logx.ComponentSense).Error(fmt.Sprintf("repo %d auto-perception after registration failed (manual scan can retry): %v", repoID, err))
			return
		}
		// SCV failures are partial success — logged here, never fatal (D-2 surfaces them later).
		LogScvStepFailure("register", repoID, stats)
		s.touchGraph()
	})
	return c.JSON(body.Repo)
}

// settingRepoCloneTimeout is the settings key bounding the synchronous registration clone
// (design-auto-perception D6); the stored value is seconds, default "300".
const settingRepoCloneTimeout = "repo.cloneTimeoutSeconds"

// defaultRepoCloneTimeout bounds a registration clone when the setting is unset/invalid.
const defaultRepoCloneTimeout = 300 * time.Second

// repoCloneTimeoutSeconds parses repo.cloneTimeoutSeconds; empty/invalid/non-positive values
// fall back to the 300s default (agent.max_budget_usd precedent: settings rows are free text,
// the parser owns the guard).
func repoCloneTimeoutSeconds(v string) time.Duration {
	if v == "" {
		return defaultRepoCloneTimeout
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return defaultRepoCloneTimeout
	}
	return time.Duration(n) * time.Second
}

// settingRepoSenseInterval is the settings key driving the periodic sense loop
// (design-auto-perception D9): minutes between unattended re-scans of every repo;
// default "0" = disabled. The setting is the only runtime source; the pre-branch
// repo.sense_interval setting and SENTIA_REPO_SENSE_INTERVAL env are migrated onto it
// once at boot (cmd/sentia migrateSenseIntervalSetting, final review C1 — that same
// ruling also retired main.go's duplicate scheduler, leaving this loop the only
// periodic scanner).
const settingRepoSenseInterval = "repo.senseIntervalMinutes"

// senseLoopDisabledPoll is the re-check cadence while repo.senseIntervalMinutes is
// disabled: the loop must not exit (a later settings change applies on the next
// check), so it parks for this fixed span and re-reads the setting.
const senseLoopDisabledPoll = time.Minute

// senseInterval hot-reads repo.senseIntervalMinutes (through the store on every call,
// never cached — a settings-page change is visible on the next loop round without a
// restart). "0"/unset/invalid/non-positive values disable the loop (0); a positive
// integer is minutes (repoCloneTimeoutSeconds precedent: settings rows are free text,
// the parser owns the guard — only the fallback differs, 0 vs the clone budget).
func senseInterval(st *store.Store) time.Duration {
	return parseSenseInterval(st.GetSetting(settingRepoSenseInterval))
}

// parseSenseInterval is senseInterval's pure value half.
func parseSenseInterval(v string) time.Duration {
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Minute
}

// senseLoopDeps carries the sense loop's injectable seams. Production wires the
// store-backed implementations (Server.senseLoopDeps); unit tests substitute all
// four so no real timer or store round trip is needed.
type senseLoopDeps struct {
	interval func() time.Duration                              // hot settings read, once per round
	repos    func() ([]model.Repo, error)                      // repo list source
	sense    func(repoID int64, force bool, lang string) error // one repo scan (SenseRepo shape)
	sleep    func(ctx context.Context, d time.Duration) bool   // ctx-aware park; false = ctx done
}

// senseLoopDeps wires the production seams over the server.
func (s *Server) senseLoopDeps() senseLoopDeps {
	return senseLoopDeps{
		interval: func() time.Duration { return senseInterval(s.St) },
		repos:    func() ([]model.Repo, error) { return s.St.ListRepos(0) },
		sense:    senseSeam(s.SenseRepo, LogScvStepFailure, s.touchGraph),
		sleep:    senseLoopSleep,
	}
}

// senseSeam adapts one SenseRepo call into the loop's sense seam (final review C1): on
// success the embedded SCV step failures are logged — SenseRepo reports them as partial
// success inside stats and the unattended loop must not swallow them (the register
// call-site precedent, LogScvStepFailure("register", ...)) — and the debounced graph
// rebuild is scheduled (material may have changed, handleScanRepo precedent). On error
// neither side effect fires; the error propagates and the loop logs and continues.
// scan/logger/touch are parameters so the success/failure branches are unit-testable
// without a repo fixture.
func senseSeam(
	scan func(repoID int64, force bool, lang string) (map[string]any, error),
	scvLog func(scope string, repoID int64, stats map[string]any),
	touch func(),
) func(repoID int64, force bool, lang string) error {
	return func(repoID int64, force bool, lang string) error {
		stats, err := scan(repoID, force, lang)
		if err == nil {
			scvLog("sense-loop", repoID, stats)
			touch()
		}
		return err
	}
}

// senseLoopSleep parks for d unless ctx is done first; false tells the loop to exit.
func senseLoopSleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// runSenseLoop is the periodic repo sense loop body (D9). Each round hot-reads the
// interval — 0 parks the loop at the fixed check cadence instead of exiting, so an
// interval configured later applies on the next check; when enabled, the loop first
// parks for the interval and then re-scans every repo sequentially via SenseRepo(id,
// false, "") — wait-then-scan is the retired main.go scheduler's time.After semantics
// (first scan one interval after boot, no boot-time scan storm), preserved because the
// migration default keeps legacy deployments always-on. The HEAD-unchanged skip inside
// SenseRepo keeps unchanged repos cheap, and force=false is what makes that path
// active. Scan failures are only logged and the round continues (the next round
// retries); repo scanning is deliberately sequential, no per-repo parallelism. ctx
// cancellation stops the loop promptly, including between two repos.
func runSenseLoop(ctx context.Context, d senseLoopDeps) {
	for ctx.Err() == nil {
		interval := d.interval()
		if interval <= 0 {
			if !d.sleep(ctx, senseLoopDisabledPoll) {
				return
			}
			continue
		}
		if !d.sleep(ctx, interval) {
			return
		}
		repos, err := d.repos()
		if err != nil {
			logx.Component(logx.ComponentSense).Error(fmt.Sprintf("sense loop: repo list failed (next round retries): %v", err))
		}
		for _, r := range repos {
			if ctx.Err() != nil {
				return
			}
			if err := d.sense(r.ID, false, ""); err != nil {
				logx.Component(logx.ComponentSense).Error(fmt.Sprintf("sense loop: repo %d scan failed (next round retries): %v", r.ID, err))
			}
		}
	}
}

// cloneRetryBackoff paces budget-bounded clone retries; it doubles per round up to
// cloneRetryBackoffMax so a long budget cannot spin the loop hot.
const (
	cloneRetryBackoff    = 100 * time.Millisecond
	cloneRetryBackoffMax = 5 * time.Second
)

// cloneRemoteWithBudget clones url into dir under a wall-clock budget (D6: registration is
// synchronous, so "did not complete within the budget" IS the timeout contract). A transfer
// still running at the deadline is aborted by the context and classified as such; an
// unreachable remote (connection refused answers in ~ms) is retried with backoff — the
// equivalent of git's own reconnect behavior — until the budget lapses, so the outcome is the
// same REPO_CLONE_TIMEOUT either way. A definitive git-level refusal (repository not found /
// auth rejected: the remote ANSWERED) fails fast instead of burning the budget. Every retry
// starts from a clean directory: a partial .git left by an aborted attempt breaks PlainOpen.
func cloneRemoteWithBudget(dir, url, token string, budget time.Duration) error {
	// A stale link at dir (ID reuse after a row delete) must never be cloned THROUGH into the
	// tree it points at; RemoveAll unlinks the link itself, its target stays untouched.
	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove stale link %s: %w", dir, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	backoff := cloneRetryBackoff
	for {
		err := gitutil.CloneOrPullCtx(ctx, dir, url, token)
		if err == nil {
			return nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return err // budget lapsed mid-transfer
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			// Budget lapsed in the instant between the failure and the check: chain the
			// deadline so the classification stays "timeout" (never a stray upstream 502).
			return fmt.Errorf("clone %s: %w (%v)", url, ctxErr, err)
		}
		if isDefinitiveCloneRefusal(err) {
			return err // the remote answered; retrying cannot change the answer
		}
		// Transient failure: drop the partial copy and retry within the budget.
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			return fmt.Errorf("remove partial clone %s: %w", dir, rmErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > cloneRetryBackoffMax {
			backoff = cloneRetryBackoffMax
		}
	}
}

// isDefinitiveCloneRefusal reports whether err is the remote git service itself refusing the
// operation (404 repository, 401/403 auth, empty repo) as opposed to the remote being
// unreachable — a definitive answer cannot change by retrying, so registration fails fast
// with the generic upstream code instead of timing out.
func isDefinitiveCloneRefusal(err error) bool {
	return errors.Is(err, transport.ErrRepositoryNotFound) ||
		errors.Is(err, transport.ErrEmptyRemoteRepository) ||
		errors.Is(err, transport.ErrAuthenticationRequired) ||
		errors.Is(err, transport.ErrAuthorizationFailed) ||
		errors.Is(err, transport.ErrInvalidAuthMethod)
}

// materializeRepoCopy materializes the repo's local copy at registration time (D6): a remote
// URL clones synchronously into <storageRoot>/repos/<id> (repoDir) under the clone budget; a local path is
// linked there through repoLocalPath (single source of the linking discipline: absolutized
// target, idempotent, empty path keeps the legacy no-link contract). The repo ID names the
// target dir and GORM assigns it on insert, so this runs after CreateRepo inside the guarded
// delete-on-failure flow of handleCreateRepo.
func (s *Server) materializeRepoCopy(repo *model.Repo, token string) error {
	dir := s.repoDir(repo.ID)
	if !gitutil.IsRemoteURL(repo.URL) {
		_, err := s.repoLocalPath(repo)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("create repos dir: %w", err)
	}
	budget := repoCloneTimeoutSeconds(s.St.GetSetting(settingRepoCloneTimeout))
	if err := cloneRemoteWithBudget(dir, repo.URL, token, budget); err != nil {
		return err
	}
	// Record the clone location like repoLocalPath's remote branch does, so the row is
	// self-describing even before the first perception touches it.
	return s.St.UpdateRepoLocalPath(repo.ID, dir)
}

// ---------- Scan onboarding (RepoScan P0) ----------

// scanDiskItem is a preview row: probe result + registration duplicate/name-conflict flags.
type scanDiskItem struct {
	gitutil.DiscoveredRepo
	Registered   bool  `json:"registered"`    // same URL or path as an already-registered repo
	RegisteredID int64 `json:"registered_id"` // the matched registered repo (for jump/hint UI)
	NameConflict bool  `json:"name_conflict"` // same name as a registered repo (no unique constraint; warning only, renaming is allowed)
	Duplicate    bool  `json:"duplicate"`     // duplicate within this result set (same URL/path)
}

// handleScanDisk probes directories: body {path, recursive}; read-only preview of the directory itself or of project
// directories among its children (.git or build markers such as go.mod/package.json/pom.xml/build.gradle/uv.lock;
// paths are server-side, ~ supported). recursive=true descends at most 3 levels (stops once a project is
// detected, skips node_modules etc.). Nothing is persisted; import reuses POST /repos.
func (s *Server) handleScanDisk(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	var body struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	root, err := gitutil.ExpandPath(body.Path)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found, check the path")
		}
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not accessible: "+err.Error())
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	maxDepth := 1
	if body.Recursive {
		maxDepth = 3
	}
	found, err := gitutil.DiscoverRepos(root, maxDepth)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.VALIDATION_INVALID_PARAM, "directory not readable: "+err.Error())
	}
	items, err := s.markScanItems(found)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	return c.JSON(fiber.Map{"root": root, "items": items})
}

// handleFSBrowse is the directory browser (Browse button): lists first-level subdirectories under path
// (directories only, no file contents exposed), letting the frontend FolderPicker pick a system-level directory. Empty path = user home,
// plus quick roots (home/Desktop/Documents/Downloads, only those that exist).
func (s *Server) handleFSBrowse(c *fiber.Ctx) error {
	if _, err := s.requireAnyProject(c, "entity:write"); err != nil {
		return err
	}
	raw := strings.TrimSpace(c.Query("path"))
	if raw == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
		type fsRoot struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		roots := []fsRoot{{Name: "主目录", Path: home}}
		for _, n := range []string{"Desktop", "Documents", "Downloads"} {
			p := filepath.Join(home, n)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				roots = append(roots, fsRoot{Name: n, Path: p})
			}
		}
		return c.JSON(fiber.Map{"path": home, "parent": "", "dirs": listSubDirs(home), "home": home, "roots": roots})
	}
	root, err := gitutil.ExpandPath(raw)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_MISSING_PARAM, "directory path")
	}
	info, err := os.Stat(root)
	if err != nil {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "directory not found or inaccessible")
	}
	if !info.IsDir() {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "path is not a directory")
	}
	parent := filepath.Dir(root)
	if parent == root { // no parent above the root
		parent = ""
	}
	return c.JSON(fiber.Map{"path": root, "parent": parent, "dirs": listSubDirs(root), "home": ""})
}

// listSubDirs lists first-level subdirectories (including symlinks to directories), sorted by name.
func listSubDirs(root string) []fiber.Map {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []fiber.Map{}
	}
	dirs := []fiber.Map{}
	for _, e := range entries {
		if !e.IsDir() {
			// symlink to a directory: DirEntry.IsDir is false, so follow the link and re-check
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if st, err := os.Stat(filepath.Join(root, e.Name())); err != nil || !st.IsDir() {
				continue
			}
		}
		dirs = append(dirs, fiber.Map{"name": e.Name(), "path": filepath.Join(root, e.Name())})
	}
	return dirs
}

// markScanItems flags duplicates against registered repos (two tracks: with a remote -> normalized-URL match;
// without -> normalized local-path match, comparing both URL and LocalPath of registered repos),
// and additionally flags name conflicts and in-result duplicates. Pure logic, easy to unit-test directly.
func (s *Server) markScanItems(found []gitutil.DiscoveredRepo) ([]scanDiskItem, error) {
	repos, err := s.St.ListRepos(0)
	if err != nil {
		return nil, err
	}
	urlMap := map[string]int64{}  // normalized remote URL -> repo id
	pathMap := map[string]int64{} // normalized local path -> repo id
	names := map[string]bool{}
	for _, r := range repos {
		if gitutil.IsRemoteURL(r.URL) {
			urlMap[gitutil.NormalizeRemote(r.URL)] = r.ID
		} else {
			pathMap[gitutil.NormalizeLocalPath(r.URL)] = r.ID
		}
		if r.LocalPath != "" {
			pathMap[gitutil.NormalizeLocalPath(r.LocalPath)] = r.ID
		}
		names[r.Name] = true
	}
	items := make([]scanDiskItem, 0, len(found))
	seenURL := map[string]bool{}
	seenPath := map[string]bool{}
	for _, f := range found {
		it := scanDiskItem{DiscoveredRepo: f}
		if f.RemoteURL != "" {
			if id, ok := urlMap[gitutil.NormalizeRemote(f.RemoteURL)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			if id, ok := pathMap[gitutil.NormalizeLocalPath(f.Path)]; ok {
				it.Registered, it.RegisteredID = true, id
			}
		}
		if !it.Registered {
			it.Duplicate = seenPath[gitutil.NormalizeLocalPath(f.Path)]
			if f.RemoteURL != "" && seenURL[gitutil.NormalizeRemote(f.RemoteURL)] {
				it.Duplicate = true
			}
		}
		it.NameConflict = names[f.Name] && !it.Registered
		seenURL[gitutil.NormalizeRemote(f.RemoteURL)] = true
		seenPath[gitutil.NormalizeLocalPath(f.Path)] = true
		items = append(items, it)
	}
	return items, nil
}

func (s *Server) handleUpdateRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	var body struct {
		model.Repo
		Token string `json:"token"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	// Both the current and the target project need membership: a project_id
	// change is a cross-project move, not a plain materials edit.
	if _, err := s.requireProject(c, "material:write", s.projectOfRepo(id)); err != nil {
		return err
	}
	if body.ProjectID > 0 && body.ProjectID != s.projectOfRepo(id) {
		if _, err := s.requireProject(c, "material:write", body.ProjectID); err != nil {
			return err
		}
	}
	body.Repo.ID = id
	tokenEnc := ""
	if body.Token != "" {
		tokenEnc, err = s.Vault.Encrypt(body.Token)
		if err != nil {
			return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
		}
	}
	if err := s.St.UpdateRepo(&body.Repo, tokenEnc); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.update", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) handleDeleteRepo(c *fiber.Ctx) error {
	id, _ := idParam(c, "id")
	u, err := s.require(c, "material:write") // materials domain (spec §3/D4): was entity:write via project overlay
	if err != nil {
		return err
	}
	if _, err := s.requireProject(c, "material:write", s.projectOfRepo(id)); err != nil {
		return err
	}
	if err := s.St.DeleteRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.RemoveIndex("repo", id)
	s.St.Audit(u.ID, u.Name, "repo.delete", "repo", id, "")
	return c.JSON(fiber.Map{"ok": true})
}

// handleRepoGroups lists the Knot group IDs attached to a repo (ADR 0003).
func (s *Server) handleRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	return c.JSON(fiber.Map{"groupIds": s.St.ListRepoGroups(id)})
}

// handleSetRepoGroups fully replaces the group associations of a repo (body {groupIds:[...]}; empty array clears;
// groups are validated to exist). Deliberately still entity:write + project overlay — repo CRUD moved to
// material:write with the sidebar IA task S1 (spec §3/D4), but this Knot-association surface keeps its
// historical overlay-writable behavior (same note as the route comment in Handler()).
func (s *Server) handleSetRepoGroups(c *fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return bodyErr(c, err)
	}
	u, err := s.requireProject(c, "entity:write", s.projectOfRepo(id))
	if err != nil {
		return err
	}
	if err != nil {
		return bodyErr(c, err)
	}
	var body struct {
		GroupIDs []uint `json:"groupIds"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if _, err := s.St.GetRepo(id); err != nil {
		return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
	}
	// Validate after dedup: every group ID must exist in knot_groups (a non-empty list is rejected outright when the knot tables are absent).
	uniq := dedupeUintSlice(body.GroupIDs)
	if n := knotapi.CountGroupsByIDs(s.St.DB(), uniq); len(uniq) > 0 && n != int64(len(uniq)) {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown group ID")
	}
	if err := s.St.SetRepoGroups(id, uniq); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	s.St.Audit(u.ID, u.Name, "repo.groups.set", "repo", id, fmt.Sprintf("group_ids=%v", uniq))
	s.touchGraph() // association changes affect the graph PROVIDES/REFERENCES edges
	return c.JSON(fiber.Map{"ok": true})
}

// repoGroupsChangeBody is one element of the groups-batch payload: the same
// full-replacement write the per-repo PUT carries ({groupIds}), keyed by repo.
type repoGroupsChangeBody struct {
	RepoID   int64  `json:"repo_id"`
	GroupIDs []uint `json:"group_ids"`
}

// handleSetRepoGroupsBatch applies several repos' full group replacements in ONE
// transaction (platform hardening §4, review focus 5): per repo the EXISTING
// per-repo PUT semantics — same validation (repo exists, every group id exists,
// per-repo project overlay on entity:write), same store core (SetRepoGroupsTx
// via SetRepoGroupsBatch) and the same audit granularity (one repo.groups.set
// row per repo, byte-equal detail — the audit rows do NOT collapse into a
// single batch row). Validation runs for the whole request BEFORE the
// transaction opens; a rejected or failed batch writes nothing.
func (s *Server) handleSetRepoGroupsBatch(c *fiber.Ctx) error {
	var body struct {
		Changes []repoGroupsChangeBody `json:"changes"`
	}
	if err := c.BodyParser(&body); err != nil {
		return bodyErr(c, err)
	}
	if len(body.Changes) == 0 {
		return errcode.Fail(c, errcode.VALIDATION_INVALID_BODY, errors.New("changes must not be empty"))
	}

	u := userOf(c)
	type prepared struct {
		repoID int64
		uniq   []uint
	}
	preps := make([]prepared, 0, len(body.Changes))
	seenRepo := make(map[int64]bool, len(body.Changes))
	for _, ch := range body.Changes {
		if ch.RepoID <= 0 {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("repo_id must be a positive integer, got %d", ch.RepoID))
		}
		// One full-replacement write per repo: two changes for the same repo would
		// race inside the transaction with a winner decided by array order.
		if seenRepo[ch.RepoID] {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM,
				fmt.Sprintf("duplicate repo_id %d in changes", ch.RepoID))
		}
		seenRepo[ch.RepoID] = true
		if _, err := s.St.GetRepo(ch.RepoID); err != nil {
			return errcode.FailWrap(c, err, errcode.REPO_NOT_FOUND)
		}
		uniq := dedupeUintSlice(ch.GroupIDs)
		if n := knotapi.CountGroupsByIDs(s.St.DB(), uniq); len(uniq) > 0 && n != int64(len(uniq)) {
			return errcode.Fail(c, errcode.VALIDATION_INVALID_PARAM, "contains unknown group ID")
		}
		// Per-repo authorization, identical to the per-repo PUT (the overlay follows
		// each repo's project; a denial aborts the whole batch before any write).
		if _, err := s.requireProject(c, "entity:write", s.projectOfRepo(ch.RepoID)); err != nil {
			return err
		}
		preps = append(preps, prepared{repoID: ch.RepoID, uniq: uniq})
	}

	changes := make([]store.RepoGroupsChange, len(preps))
	for i, p := range preps {
		changes[i] = store.RepoGroupsChange{RepoID: p.repoID, GroupIDs: p.uniq}
	}
	if err := s.St.SetRepoGroupsBatch(changes); err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	// Audit after commit, one row per repo in change order — the exact action /
	// entity / detail the sequential per-repo PUTs produce (review focus 5).
	for _, p := range preps {
		s.St.Audit(u.ID, u.Name, "repo.groups.set", "repo", p.repoID, fmt.Sprintf("group_ids=%v", p.uniq))
	}
	s.touchGraph()
	return c.JSON(fiber.Map{"ok": true, "updated": len(preps)})
}

// dedupeUintSlice removes duplicates preserving first-appearance order (the
// per-repo PUT's group-id dedup, shared with the batch path).
func dedupeUintSlice(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	uniq := make([]uint, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	return uniq
}

// handleRepoGroupLinks returns the full attachment mapping (settings page resolves groupId->repos; read side,
// same api-group feature:read as handleRepoGroups — no require inside the handler).
func (s *Server) handleRepoGroupLinks(c *fiber.Ctx) error {
	links := s.St.ListRepoGroupLinks()
	// Pre-allocate a non-nil slice so an empty table serializes as [] instead of null
	out := make([]fiber.Map, 0, len(links))
	for _, l := range links {
		out = append(out, fiber.Map{"repo_id": l.RepoID, "group_id": l.GroupID})
	}
	return c.JSON(out)
}
