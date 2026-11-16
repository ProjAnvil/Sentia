// repo_groups_batch_test.go: PUT /repos/groups-batch (platform hardening spec §4 /
// Task 5, review focus 5). The batch is ONE transaction looping the EXISTING
// per-repo PUT semantics: same validation (unknown group 400 / missing repo 404 /
// permission overlay), same audit granularity (one repo.groups.set row per repo,
// byte-equal detail) and the same end state. The equivalence test runs the batch
// on one app and the sequential per-repo PUTs on another, then compares the
// attachment links AND the audit rows.
package server

import (
	"fmt"
	"io"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/knotapi"
	"sentia/internal/model"
	"sentia/internal/store"
)

// groupsBatchFixture is the shared seed: three repos, three knot groups, and a
// starting attachment state that gives every change kind something to do
// (add / remove-all / attach-new).
type groupsBatchFixture struct {
	g1, g2, g3 uint
	r1, r2, r3 int64
}

func seedGroupsBatchFixture(t *testing.T, st *store.Store) groupsBatchFixture {
	t.Helper()
	// The per-repo PUT validates ids against knot_groups; designTestApp's plain
	// store does not create the knot tables, so the engine migration runs here.
	if _, err := knotapi.New(st.DB()); err != nil {
		t.Fatal(err)
	}
	g := func(name string) uint {
		gr, err := knotapi.GetOrCreateGroup(st.DB(), name)
		if err != nil {
			t.Fatal(err)
		}
		return gr.ID
	}
	r := func(name string) int64 {
		m := &model.Repo{Name: name, URL: "/tmp/" + name}
		if err := st.CreateRepo(m, ""); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	f := groupsBatchFixture{g1: g("payment"), g2: g("core"), g3: g("risk"),
		r1: r("batch-add"), r2: r("batch-clear"), r3: r("batch-new")}
	if err := st.SetRepoGroups(f.r1, []uint{f.g1}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRepoGroups(f.r2, []uint{f.g1, f.g2}); err != nil {
		t.Fatal(err)
	}
	return f
}

// groupsBatchChanges is the canonical 3-repo mixed change set: r1 adds g2 beside
// g1, r2 removes everything, r3 (unattached) gains g3.
func groupsBatchChanges(f groupsBatchFixture) []map[string]any {
	return []map[string]any{
		{"repo_id": f.r1, "group_ids": []uint{f.g1, f.g2}},
		{"repo_id": f.r2, "group_ids": []uint{}},
		{"repo_id": f.r3, "group_ids": []uint{f.g3}},
	}
}

// linkSummary renders the attachment state by NAMES (repo name + group name) so
// the two independently-seeded apps compare without id-sequence coupling.
func linkSummary(t *testing.T, st *store.Store) []string {
	t.Helper()
	groupNames := map[uint]string{}
	var gs []struct {
		ID   uint
		Name string
	}
	if err := st.DB().Table("knot_groups").Select("id, name").Scan(&gs).Error; err != nil {
		t.Fatal(err)
	}
	for _, g := range gs {
		groupNames[g.ID] = g.Name
	}
	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	repoNames := map[int64]string{}
	for _, r := range repos {
		repoNames[r.ID] = r.Name
	}
	out := []string{}
	for _, l := range st.ListRepoGroupLinks() {
		out = append(out, fmt.Sprintf("%s|%s", repoNames[l.RepoID], groupNames[l.GroupID]))
	}
	sort.Strings(out)
	return out
}

// auditSummary renders the repo-scoped audit rows (repo.groups.set family) by
// NAME-keyed entity so the two apps compare row-for-row; the order is kept
// (insertion order = the change order).
func auditSummary(t *testing.T, st *store.Store) []string {
	t.Helper()
	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	repoNames := map[int64]string{}
	for _, r := range repos {
		repoNames[r.ID] = r.Name
	}
	rows := []model.AuditLog{}
	if err := st.DB().Where("action = ?", "repo.groups.set").Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, a := range rows {
		out = append(out, fmt.Sprintf("%s|%s|%s|%s|%s", a.Action, a.EntityType, repoNames[a.EntityID], a.Detail, a.UserName))
	}
	return out
}

// TestReposGroupsBatchEquivalentToSequentialPUTs is the review-focus-5 guard:
// one batch call on app A vs the same full-replacement writes applied as
// sequential per-repo PUTs on app B must end with identical links AND identical
// audit rows (same action/entity/detail granularity — the audit row per repo
// does not collapse into one batch row).
func TestReposGroupsBatchEquivalentToSequentialPUTs(t *testing.T) {
	_, stA, appA, tokenA := designTestApp(t)
	fA := seedGroupsBatchFixture(t, stA)
	_, stB, appB, tokenB := designTestApp(t)
	fB := seedGroupsBatchFixture(t, stB)

	// App A: ONE batch request.
	code, body := designReq(t, appA, tokenA, fiber.MethodPut, "/api/repos/groups-batch",
		map[string]any{"changes": groupsBatchChanges(fA)})
	if code != fiber.StatusOK {
		t.Fatalf("batch PUT: status=%d body=%s, want 200", code, body)
	}

	// App B: the legacy path — the same full replacement per repo, sequentially.
	for _, ch := range groupsBatchChanges(fB) {
		ids := ch["group_ids"].([]uint)
		path := fmt.Sprintf("/api/repos/%d/groups", ch["repo_id"].(int64))
		code, body := designReq(t, appB, tokenB, fiber.MethodPut, path, map[string]any{"groupIds": ids})
		if code != fiber.StatusOK {
			t.Fatalf("sequential PUT %s: status=%d body=%s, want 200", path, code, body)
		}
	}

	if a, b := linkSummary(t, stA), linkSummary(t, stB); !equalStrings(a, b) {
		t.Fatalf("end state differs: batch=%v sequential=%v", a, b)
	}
	if a, b := auditSummary(t, stA), auditSummary(t, stB); !equalStrings(a, b) {
		t.Fatalf("audit rows differ (granularity must stay per repo): batch=%v sequential=%v", a, b)
	}
	// The audit granularity itself: exactly one repo.groups.set row per change.
	if n := len(auditSummary(t, stA)); n != 3 {
		t.Fatalf("batch wrote %d repo.groups.set rows, want 3 (one per repo, unchanged granularity)", n)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestReposGroupsBatchValidation covers the request-shape contract: empty
// changes, malformed body, duplicate repo_id, non-positive repo_id, unknown
// group id and missing repo all fail WITHOUT writing (single transaction, and
// the validation runs before it opens).
func TestReposGroupsBatchValidation(t *testing.T) {
	_, st, app, token := designTestApp(t)
	f := seedGroupsBatchFixture(t, st)
	before := linkSummary(t, st)

	cases := []struct {
		name       string
		body       any
		raw        string
		wantCode   int
		wantErrCod string
	}{
		{name: "empty changes array", body: map[string]any{"changes": []any{}}, wantCode: 400, wantErrCod: "VALIDATION_INVALID_BODY"},
		{name: "changes absent", body: map[string]any{}, wantCode: 400, wantErrCod: "VALIDATION_INVALID_BODY"},
		{name: "malformed JSON", raw: `{"changes":`, wantCode: 400, wantErrCod: "VALIDATION_INVALID_BODY"},
		{name: "unknown group id", body: map[string]any{"changes": []any{
			map[string]any{"repo_id": f.r1, "group_ids": []uint{999999}},
		}}, wantCode: 400, wantErrCod: "VALIDATION_INVALID_PARAM"},
		{name: "missing repo", body: map[string]any{"changes": []any{
			map[string]any{"repo_id": 999999, "group_ids": []uint{f.g1}},
		}}, wantCode: 404, wantErrCod: "REPO_NOT_FOUND"},
		{name: "duplicate repo_id", body: map[string]any{"changes": []any{
			map[string]any{"repo_id": f.r1, "group_ids": []uint{f.g1}},
			map[string]any{"repo_id": f.r1, "group_ids": []uint{f.g2}},
		}}, wantCode: 400, wantErrCod: "VALIDATION_INVALID_PARAM"},
		{name: "non-positive repo_id", body: map[string]any{"changes": []any{
			map[string]any{"repo_id": 0, "group_ids": []uint{f.g1}},
		}}, wantCode: 400, wantErrCod: "VALIDATION_INVALID_PARAM"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var code int
			var body string
			if tc.raw != "" {
				code, body = designRawReq(t, app, token, fiber.MethodPut, "/api/repos/groups-batch", tc.raw)
			} else {
				code, body = designReq(t, app, token, fiber.MethodPut, "/api/repos/groups-batch", tc.body)
			}
			if code != tc.wantCode || !jsonCodeEquals(body, tc.wantErrCod) {
				t.Fatalf("status=%d body=%s, want %d %s", code, body, tc.wantCode, tc.wantErrCod)
			}
		})
	}

	// Nothing was written by any rejected request (validation precedes the
	// transaction; a rejected batch leaves the links untouched).
	if after := linkSummary(t, st); !equalStrings(before, after) {
		t.Fatalf("rejected batches must not write: before=%v after=%v", before, after)
	}
}

// TestReposGroupsBatchMixedInvalid pins the mixed-batch failure dimension (PH-T5
// review round 1): a change list mixing a VALID change with an invalid one is
// rejected as a whole — the unknown group id in the later change fails the
// request BEFORE the transaction opens, so the earlier repo's links stay
// untouched and no repo.groups.set audit row is written (zero partial state,
// zero partial audit).
func TestReposGroupsBatchMixedInvalid(t *testing.T) {
	_, st, app, token := designTestApp(t)
	f := seedGroupsBatchFixture(t, st)
	before := linkSummary(t, st)
	auditsBefore := len(auditSummary(t, st))

	code, body := designReq(t, app, token, fiber.MethodPut, "/api/repos/groups-batch", map[string]any{
		"changes": []map[string]any{
			{"repo_id": f.r1, "group_ids": []uint{f.g1, f.g2}}, // valid on its own
			{"repo_id": f.r2, "group_ids": []uint{999999}},      // unknown group id
		},
	})
	if code != fiber.StatusBadRequest || !jsonCodeEquals(body, "VALIDATION_INVALID_PARAM") {
		t.Fatalf("status=%d body=%s, want 400 VALIDATION_INVALID_PARAM", code, body)
	}
	if after := linkSummary(t, st); !equalStrings(before, after) {
		t.Fatalf("mixed invalid batch must not write: before=%v after=%v", before, after)
	}
	if n := len(auditSummary(t, st)); n != auditsBefore {
		t.Fatalf("mixed invalid batch added %d audit rows, want 0", n-auditsBefore)
	}
}

// TestReposGroupsBatchPermissionParity: a user without entity:write gets the
// same PERM_DENIED as the per-repo PUT, and nothing is written.
func TestReposGroupsBatchPermissionParity(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	f := seedGroupsBatchFixture(t, st)
	before := linkSummary(t, st)

	// "testing" group has no entity:write in the seeded matrix.
	u, err := st.CreateUser("nobatch@test.local", "nobatch", "pass123", false, []string{"testing"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	plainToken, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}

	code, body := designReq(t, app, plainToken, fiber.MethodPut, "/api/repos/groups-batch",
		map[string]any{"changes": groupsBatchChanges(f)})
	if code != fiber.StatusForbidden || !jsonCodeEquals(body, "PERM_DENIED") {
		t.Fatalf("status=%d body=%s, want 403 PERM_DENIED", code, body)
	}
	if after := linkSummary(t, st); !equalStrings(before, after) {
		t.Fatalf("denied batch must not write: before=%v after=%v", before, after)
	}
}

// designRawReq sends a session-carrying request with a RAW body string (for
// malformed-JSON cases json.Marshal cannot produce; it builds the httptest
// request directly instead of marshaling through designReq).
func designRawReq(t *testing.T, app *fiber.App, token, method, path, raw string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, path, err)
	}
	b, _ := io.ReadAll(resp.Body)
	// Success envelopes unwrapped (uniform envelope, user ruling 2026-11-17);
	// malformed-body errors keep their envelope for code greps.
	return resp.StatusCode, unwrapAPIEnvelope(string(b))
}
