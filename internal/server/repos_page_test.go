// repos_page_test.go: GET /repos progressive pagination envelope (scale-readiness
// spec D1/§3, Task 1). Any of page/size/q/structure_status present switches the
// response to {items,total,page,size}; with none of them the legacy bare array
// must survive byte-shape compatible for the existing callers (Repos.vue,
// useDesignPerceive, MCP context_overview). The structure_status filter follows
// the spec §6.2 candidate-window ruling: derive per row with the exact list
// derivation (codeprofile.Status + the unavailable overlay) inside a window of
// at most 5x size candidate rows, total counted within the window.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	gormlogger "gorm.io/gorm/logger"

	"sentia/internal/model"
	"sentia/internal/scvrun"
	"sentia/internal/store"
)

// reposPageRow decodes one envelope item; only the fields the envelope
// contract cares about (identity, project projection, updated_at echo,
// structure status).
type reposPageRow struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	ProjectID       int64  `json:"project_id"`
	ProjectName     string `json:"project_name"`
	StructureStatus string `json:"structure_status"`
	UpdatedAt       string `json:"updated_at"`
}

// reposPageEnvelope decodes the {items,total,page,size} shape.
type reposPageEnvelope struct {
	Items []reposPageRow `json:"items"`
	Total int64          `json:"total"`
	Page  int            `json:"page"`
	Size  int            `json:"size"`
}

// pageProject creates a project and returns its id.
func pageProject(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	p := &model.Project{Name: name}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	return p.ID
}

// pageRepo creates a repo (optionally attached to a project) and returns its id.
func pageRepo(t *testing.T, st *store.Store, projectID int64, name, url string) int64 {
	t.Helper()
	r := &model.Repo{ProjectID: projectID, Name: name, URL: url}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// reposPageGet fetches /api/repos?query and decodes the envelope.
func reposPageGet(t *testing.T, app *fiber.App, token, query string) (int, string, reposPageEnvelope) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodGet, "/api/repos"+query, nil)
	var env reposPageEnvelope
	if code == fiber.StatusOK {
		if err := json.Unmarshal([]byte(body), &env); err != nil {
			t.Fatalf("decode envelope body: %v; body=%s", err, body)
		}
	}
	return code, body, env
}

// seedReposPageFixture seeds the standard mixed fixture: two repos in project
// alpha, one unattached, one in project beta — 4 rows total.
func seedReposPageFixture(t *testing.T, st *store.Store) (alpha, beta int64) {
	t.Helper()
	alpha = pageProject(t, st, "alpha")
	beta = pageProject(t, st, "beta")
	pageRepo(t, st, alpha, "pay-svc", "/tmp/pay-svc")
	pageRepo(t, st, alpha, "pay-worker", "/tmp/pay-worker")
	pageRepo(t, st, 0, "billing-api", "/tmp/billing-api") // unattached stays visible at project_id=0
	pageRepo(t, st, beta, "site-ui", "/tmp/site-ui")
	return alpha, beta
}

// TestReposPageEnvelopeQAndTotal covers the envelope shape, q hit/miss (name,
// URL, LIKE metacharacter escaping, ASCII case-insensitivity) and the separate
// COUNT semantics (total never depends on size).
func TestReposPageEnvelopeQAndTotal(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedReposPageFixture(t, st)

	// Full window: envelope shape, total across all projects, unattached included.
	code, _, env := reposPageGet(t, app, token, "?page=1&size=10")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if env.Total != 4 {
		t.Fatalf("total = %d, want 4", env.Total)
	}
	if env.Page != 1 || env.Size != 10 {
		t.Fatalf("page/size echo = %d/%d, want 1/10", env.Page, env.Size)
	}
	if len(env.Items) != 4 {
		t.Fatalf("items = %d, want 4", len(env.Items))
	}
	names := map[string]bool{}
	for _, it := range env.Items {
		if it.UpdatedAt == "" {
			t.Fatalf("item %d has empty updated_at", it.ID)
		}
		names[it.Name] = true
	}
	if !names["billing-api"] {
		t.Fatalf("project_id=0 (all) must include the unattached repo, got %v", names)
	}

	// Smaller size: items shrink, total stays the full count.
	_, _, env = reposPageGet(t, app, token, "?page=1&size=2")
	if len(env.Items) != 2 || env.Total != 4 || env.Size != 2 {
		t.Fatalf("size=2 slice: items=%d total=%d size=%d, want 2/4/2", len(env.Items), env.Total, env.Size)
	}

	// q hit on name (substring, both pay-* repos).
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=pay")
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("q=pay: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}
	for _, it := range env.Items {
		if it.Name != "pay-svc" && it.Name != "pay-worker" {
			t.Fatalf("q=pay matched unexpected repo %q", it.Name)
		}
	}

	// q is ASCII case-insensitive (SQLite LIKE default).
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=PAY")
	if env.Total != 2 {
		t.Fatalf("q=PAY: total=%d, want 2 (LIKE case-insensitive)", env.Total)
	}

	// q hit on URL: the repo's name does not contain the term.
	cdn := pageRepo(t, st, 0, "cdn-assets", "/srv/pay-cdn")
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=pay-cdn")
	if env.Total != 1 || len(env.Items) != 1 || env.Items[0].ID != cdn {
		t.Fatalf("q=pay-cdn (URL match): total=%d items=%+v, want the cdn-assets repo %d", env.Total, env.Items, cdn)
	}

	// q miss: empty items array (never null) and total 0.
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=zzz-nomatch")
	if env.Total != 0 || len(env.Items) != 0 {
		t.Fatalf("q miss: total=%d items=%d, want 0/0", env.Total, len(env.Items))
	}

	// LIKE metacharacters are escaped: pay_ matches the literal underscore only.
	pageRepo(t, st, 0, "pay_web", "/tmp/payweb")
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=pay_")
	if env.Total != 1 || len(env.Items) != 1 || env.Items[0].Name != "pay_web" {
		t.Fatalf("q=pay_ (escaped underscore): total=%d, want 1 (pay_web only, not pay-svc)", env.Total)
	}

	// A bare % is a literal, not a wildcard.
	pageRepo(t, st, 0, "100%off", "/tmp/sale")
	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&q=%")
	if env.Total != 1 || env.Items[0].Name != "100%off" {
		t.Fatalf("q=%% (escaped percent): total=%d, want 1 (100%%off only)", env.Total)
	}
}

// TestReposPageProjectScope pins the project semantics against ListRepos:
// 0/absent = all including unattached; a concrete project filters strictly and
// carries the project_name projection.
func TestReposPageProjectScope(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, beta := seedReposPageFixture(t, st)

	_, _, env := reposPageGet(t, app, token, "?page=1&size=50")
	if env.Total != 4 {
		t.Fatalf("absent project_id: total=%d, want 4", env.Total)
	}

	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&project_id=0")
	if env.Total != 4 {
		t.Fatalf("project_id=0: total=%d, want 4 (unattached included)", env.Total)
	}

	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&project_id="+strconv.FormatInt(alpha, 10))
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("project alpha: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}
	for _, it := range env.Items {
		if it.ProjectID != alpha || it.ProjectName != "alpha" {
			t.Fatalf("alpha row = %+v, want project_id=%d project_name=alpha", it, alpha)
		}
	}

	_, _, env = reposPageGet(t, app, token, "?page=1&size=50&project_id="+strconv.FormatInt(beta, 10)+"&q=site")
	if env.Total != 1 || len(env.Items) != 1 || env.Items[0].Name != "site-ui" {
		t.Fatalf("beta+q=site: total=%d items=%+v, want site-ui only", env.Total, env.Items)
	}
}

// TestReposPageParamClamp covers the page/size normalization: size<1 -> 50,
// size>200 -> 200, page<1 -> 1; the echo reports the effective values.
func TestReposPageParamClamp(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedReposPageFixture(t, st)

	_, _, env := reposPageGet(t, app, token, "?page=1&size=0")
	if env.Size != 50 || env.Page != 1 {
		t.Fatalf("size=0: page/size = %d/%d, want 1/50", env.Page, env.Size)
	}

	_, _, env = reposPageGet(t, app, token, "?page=1&size=500")
	if env.Size != 200 {
		t.Fatalf("size=500: size = %d, want 200", env.Size)
	}

	_, _, env = reposPageGet(t, app, token, "?page=0&size=5")
	if env.Page != 1 {
		t.Fatalf("page=0: page = %d, want 1", env.Page)
	}

	// size absent (page alone) defaults to 50.
	_, _, env = reposPageGet(t, app, token, "?page=1")
	if env.Size != 50 || env.Total != 4 {
		t.Fatalf("page only: size=%d total=%d, want 50/4", env.Size, env.Total)
	}
}

// TestReposPageBeyondRange: a page past the end is an empty items array with
// the true total and the requested page echoed.
func TestReposPageBeyondRange(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedReposPageFixture(t, st)

	_, _, env := reposPageGet(t, app, token, "?page=99&size=2")
	if env.Total != 4 || len(env.Items) != 0 || env.Page != 99 {
		t.Fatalf("page=99: total=%d items=%d page=%d, want 4/0/99", env.Total, len(env.Items), env.Page)
	}
}

// TestReposPageLegacyBareArray pins the zero-breakage half of the progressive
// envelope: with none of page/size/q/structure_status the response stays a
// bare JSON array — including when project_id (a filter the current callers
// already send) is the only parameter.
func TestReposPageLegacyBareArray(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, _ := seedReposPageFixture(t, st)

	for _, query := range []string{"", "?project_id=0", "?project_id=" + strconv.FormatInt(alpha, 10)} {
		code, body := designReq(t, app, token, fiber.MethodGet, "/api/repos"+query, nil)
		if code != fiber.StatusOK {
			t.Fatalf("query %q: status = %d, want 200", query, code)
		}
		var rows []reposPageRow
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatalf("query %q: legacy shape must be a bare array: %v; body=%s", query, err, body)
		}
		want := 4
		if query != "" && query != "?project_id=0" {
			want = 2
		}
		if len(rows) != want {
			t.Fatalf("query %q: rows = %d, want %d", query, len(rows), want)
		}
	}
}

// TestReposPageOrderUpdatedAt pins the fixed ordering: updated_at DESC (id DESC
// tiebreak). Touching a repo's editable fields must float it to the top.
func TestReposPageOrderUpdatedAt(t *testing.T) {
	_, st, app, token := designTestApp(t)
	a := pageRepo(t, st, 0, "alpha-old", "/tmp/a")
	time.Sleep(5 * time.Millisecond)
	pageRepo(t, st, 0, "beta", "/tmp/b")
	time.Sleep(5 * time.Millisecond)
	pageRepo(t, st, 0, "gamma", "/tmp/g")
	time.Sleep(5 * time.Millisecond)
	if err := st.UpdateRepo(&model.Repo{ID: a, Name: "alpha-old", URL: "/tmp/a"}, ""); err != nil {
		t.Fatal(err)
	}

	_, _, env := reposPageGet(t, app, token, "?page=1&size=10")
	if len(env.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(env.Items))
	}
	if env.Items[0].ID != a {
		t.Fatalf("first row = repo %d (%s), want the just-updated repo %d", env.Items[0].ID, env.Items[0].Name, a)
	}
	if env.Items[1].ID != env.Items[2].ID+1 {
		t.Fatalf("remaining rows must keep id DESC order: %+v", env.Items)
	}
}

// pageSeedScvRepo creates an unattached repo with a fixed LastHead for the
// structure-status fixtures (same shape as scvStructureRepo, but without the
// per-repo project so the fixture stays in the "all" scope).
func pageSeedScvRepo(t *testing.T, st *store.Store, name, head string) int64 {
	t.Helper()
	r := &model.Repo{Name: name, URL: "/tmp/" + name, LastHead: head}
	if err := st.CreateRepo(r, ""); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// TestReposPageStructureStatusFilter exercises the §6.2 candidate-window
// filter through the real list derivation: none/fresh/stale come from the
// disk snapshot, unavailable from the engine-absent overlay, and an unknown
// value is a 400 (errcode contract), never a silent match-nothing.
func TestReposPageStructureStatusFilter(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	home := srv.scv.Home

	none := pageSeedScvRepo(t, st, "status-none", "headA")
	fresh := pageSeedScvRepo(t, st, "status-fresh", "headA")
	scvWriteVG(t, home, fresh)
	scvWriteMeta(t, home, fresh, "headA")
	stale := pageSeedScvRepo(t, st, "status-stale", "headB")
	scvWriteVG(t, home, stale)
	scvWriteMeta(t, home, stale, "headOld")

	cases := []struct {
		status string
		wantID int64
	}{
		{"fresh", fresh},
		{"stale", stale},
		{"none", none},
	}
	for _, tc := range cases {
		code, _, env := reposPageGet(t, app, token, "?page=1&size=10&structure_status="+tc.status)
		if code != fiber.StatusOK {
			t.Fatalf("structure_status=%s: status = %d, want 200", tc.status, code)
		}
		if env.Total != 1 || len(env.Items) != 1 || env.Items[0].ID != tc.wantID {
			t.Fatalf("structure_status=%s: total=%d items=%+v, want repo %d only", tc.status, env.Total, env.Items, tc.wantID)
		}
		if env.Items[0].StructureStatus != tc.status {
			t.Fatalf("row structure_status = %q, want %q", env.Items[0].StructureStatus, tc.status)
		}
	}

	// Engine absent: every row derives unavailable, so that filter matches all.
	srv.scv = &scvrun.Runner{Binary: "", Home: home}
	code, _, env := reposPageGet(t, app, token, "?page=1&size=10&structure_status=unavailable")
	if code != fiber.StatusOK || env.Total != 3 || len(env.Items) != 3 {
		t.Fatalf("engine down: code=%d total=%d items=%d, want 200/3/3", code, env.Total, len(env.Items))
	}

	// Unknown value: 400 with the coded body.
	code, body, _ := reposPageGet(t, app, token, "?page=1&size=10&structure_status=bogus")
	if code != fiber.StatusBadRequest {
		t.Fatalf("structure_status=bogus: status = %d, want 400 (body=%s)", code, body)
	}
}

// countStmtLogger counts TOP-LEVEL COUNT statements through gorm's Trace hook:
// SQL beginning with "SELECT count(*)". The repos row projection embeds COUNT(*)
// SUBQUERIES (file/api/db counts) inside a plain SELECT, so a substring match
// would over-count — the prefix separates the statement shapes. Schema
// introspection probes (sqlite_master) are excluded: they are not data counts.
type countStmtLogger struct{ n int64 }

func (c *countStmtLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return c }
func (c *countStmtLogger) Info(context.Context, string, ...any)             {}
func (c *countStmtLogger) Warn(context.Context, string, ...any)             {}
func (c *countStmtLogger) Error(context.Context, string, ...any)            {}
func (c *countStmtLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	upper := strings.ToUpper(sql)
	if strings.HasPrefix(upper, "SELECT COUNT(*)") && !strings.Contains(upper, "SQLITE_MASTER") {
		atomic.AddInt64(&c.n, 1)
	}
}

// TestReposPageStructureStatusWindowCountBudget (platform hardening T5): the §6.2
// candidate-window walk must traverse pages COUNT-free — the response total is
// window-derived, so ListReposPage's per-page COUNT is pure waste (5x for a full
// window). Budget style follows the perceive precheck precedent: the whole
// request may run at most ONE data count; with the admin session it runs zero,
// and pre-fix the walk alone executed one COUNT per window page (5 here).
func TestReposPageStructureStatusWindowCountBudget(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	home := srv.scv.Home
	// 7 stale repos: size=1 → the window walk fetches 5 pages (windowFactor 5).
	for i := 0; i < 7; i++ {
		id := pageSeedScvRepo(t, st, fmt.Sprintf("budget-stale-%d", i), "headB")
		scvWriteVG(t, home, id)
		scvWriteMeta(t, home, id, "headOld")
	}

	counter := &countStmtLogger{}
	db := st.DB()
	prev := db.Logger
	db.Logger = counter
	code, body, env := reposPageGet(t, app, token, "?page=1&size=1&structure_status=stale")
	got := atomic.LoadInt64(&counter.n)
	db.Logger = prev

	if code != fiber.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", code, body)
	}
	if env.Total != 5 || len(env.Items) != 1 {
		t.Fatalf("window envelope: total=%d items=%d, want the 5x1-window cap 5 and one stale row", env.Total, len(env.Items))
	}
	t.Logf("count statements during the structure_status request: %d", got)
	if got > 1 {
		t.Fatalf("structure_status request executed %d COUNT statements, want <= 1 (the window walk must be count-free; total is window-derived)", got)
	}
}

// TestReposPageStructureStatusWindow pins the §6.2 window cap: the filter only
// walks the first 5x size candidate rows, so a stale repo beyond the window is
// not counted. Fixture: the newest repo is fresh (candidate #1), six stale
// repos follow; with size=1 the window is 5 candidates [fresh + 4 stale] and
// total must be 4, not 6.
func TestReposPageStructureStatusWindow(t *testing.T) {
	srv, st, app, token, _ := newScvScanApp(t)
	home := srv.scv.Home

	for i := 0; i < 6; i++ {
		id := pageSeedScvRepo(t, st, "win-stale", "headB")
		scvWriteVG(t, home, id)
		scvWriteMeta(t, home, id, "headOld")
	}
	fresh := pageSeedScvRepo(t, st, "win-fresh", "headA")
	scvWriteVG(t, home, fresh)
	scvWriteMeta(t, home, fresh, "headA")

	code, _, env := reposPageGet(t, app, token, "?page=1&size=1&structure_status=stale")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if env.Total != 4 {
		t.Fatalf("window total = %d, want 4 (5x1 window: 1 fresh + 4 stale candidates; 2 stale repos fall beyond)", env.Total)
	}
	if len(env.Items) != 1 || env.Items[0].ID == fresh {
		t.Fatalf("items = %+v, want exactly one stale repo", env.Items)
	}

	// The 4 window matches page normally; past them: empty items, capped total.
	_, _, env = reposPageGet(t, app, token, "?page=4&size=1&structure_status=stale")
	if len(env.Items) != 1 || env.Total != 4 {
		t.Fatalf("page=4: items=%d total=%d, want 1/4", len(env.Items), env.Total)
	}
	_, _, env = reposPageGet(t, app, token, "?page=5&size=1&structure_status=stale")
	if len(env.Items) != 0 || env.Total != 4 {
		t.Fatalf("page=5: items=%d total=%d, want 0/4 (window-capped)", len(env.Items), env.Total)
	}
}
