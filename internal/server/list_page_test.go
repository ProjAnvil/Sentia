// list_page_test.go: GET /defects and GET /features progressive pagination
// envelopes (scale-readiness spec D1/§3, Task 2). Any of the NEW list params
// (page/size/q — plus status on /features, whose lifecycle filter is new)
// switches the response to {items,total,page,size}; with none of them the
// legacy bare array must survive for the existing callers (Defects.vue sends
// status/severity/feature_id today, Features.vue/Sprints.vue send at most
// project_id/sprint_id — those stay pure filters and never flip the shape,
// mirroring the Task 1 project_id ruling; an EMPTY-string value counts as
// absent for every trigger param).
package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
	"sentia/internal/store"
)

// defectsPageRow decodes one /defects envelope item; only the fields the
// envelope contract cares about (identity, filter fields, feature projection,
// updated_at echo).
type defectsPageRow struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Severity     string `json:"severity"`
	FeatureID    int64  `json:"feature_id"`
	FeatureTitle string `json:"feature_title"`
	UpdatedAt    string `json:"updated_at"`
}

// defectsPageEnvelope decodes the {items,total,page,size} shape.
type defectsPageEnvelope struct {
	Items []defectsPageRow `json:"items"`
	Total int64            `json:"total"`
	Page  int              `json:"page"`
	Size  int              `json:"size"`
}

// featuresPageRow decodes one /features envelope item (the lifecycle column is
// `state` in the model; the query filter keeps the cross-list `status` name).
type featuresPageRow struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	State       string `json:"state"`
	ProjectID   int64  `json:"project_id"`
	ProjectName string `json:"project_name"`
	UpdatedAt   string `json:"updated_at"`
}

// featuresPageEnvelope decodes the {items,total,page,size} shape.
type featuresPageEnvelope struct {
	Items []featuresPageRow `json:"items"`
	Total int64             `json:"total"`
	Page  int               `json:"page"`
	Size  int               `json:"size"`
}

// pageFeature creates a feature (optionally in a project) and returns its id.
func pageFeature(t *testing.T, st *store.Store, projectID int64, title string) int64 {
	t.Helper()
	f := &model.Feature{ProjectID: projectID, Title: title}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	return f.ID
}

// defectsPageGet fetches /api/defects?query and decodes the envelope.
func defectsPageGet(t *testing.T, app *fiber.App, token, query string) (int, string, defectsPageEnvelope) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodGet, "/api/defects"+query, nil)
	var env defectsPageEnvelope
	if code == fiber.StatusOK {
		if err := json.Unmarshal([]byte(body), &env); err != nil {
			t.Fatalf("decode defects envelope body: %v; body=%s", err, body)
		}
	}
	return code, body, env
}

// featuresPageGet fetches /api/features?query and decodes the envelope.
func featuresPageGet(t *testing.T, app *fiber.App, token, query string) (int, string, featuresPageEnvelope) {
	t.Helper()
	code, body := designReq(t, app, token, fiber.MethodGet, "/api/features"+query, nil)
	var env featuresPageEnvelope
	if code == fiber.StatusOK {
		if err := json.Unmarshal([]byte(body), &env); err != nil {
			t.Fatalf("decode features envelope body: %v; body=%s", err, body)
		}
	}
	return code, body, env
}

// seedDefectsPageFixture seeds the standard defects fixture: one project +
// feature, three defects (blocker/major/minor) with the middle one advanced to
// in_progress — 3 rows total, two carrying "payment" in the title.
func seedDefectsPageFixture(t *testing.T, st *store.Store, app *fiber.App, token string) (featureID, projectID int64) {
	t.Helper()
	p := &model.Project{Name: "defects-page-proj"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "checkout rewrite"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	defectCreate(t, app, token, f, "payment timeout under load", "blocker")
	defectCreate(t, app, token, f, "payment retry storm", "major")
	d := defectCreate(t, app, token, f, "login 500 on sso", "minor")
	if code, raw := defectTransition(t, app, token, d, "in_progress"); code != fiber.StatusOK {
		t.Fatalf("transition fixture defect: %d %s", code, raw)
	}
	return f.ID, p.ID
}

// TestDefectsPageEnvelopeQAndTotal covers the /defects envelope shape, q
// hit/miss (title LIKE, metacharacter escaping, ASCII case-insensitivity),
// the feature projection and the separate COUNT semantics (total never
// depends on size).
func TestDefectsPageEnvelopeQAndTotal(t *testing.T) {
	_, st, app, token := designTestApp(t)
	featureID, _ := seedDefectsPageFixture(t, st, app, token)

	// Full window: envelope shape, total, page/size echo, projections filled.
	code, _, env := defectsPageGet(t, app, token, "?page=1&size=10")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if env.Total != 3 || env.Page != 1 || env.Size != 10 || len(env.Items) != 3 {
		t.Fatalf("envelope = total %d page %d size %d items %d, want 3/1/10/3", env.Total, env.Page, env.Size, len(env.Items))
	}
	for _, it := range env.Items {
		if it.UpdatedAt == "" {
			t.Fatalf("item %d has empty updated_at", it.ID)
		}
		if it.FeatureID != featureID || it.FeatureTitle != "checkout rewrite" {
			t.Fatalf("item %d projection = feature %d/%q, want %d/\"checkout rewrite\"", it.ID, it.FeatureID, it.FeatureTitle, featureID)
		}
	}

	// Smaller size: items shrink, total stays the full count.
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=2")
	if len(env.Items) != 2 || env.Total != 3 || env.Size != 2 {
		t.Fatalf("size=2 slice: items=%d total=%d size=%d, want 2/3/2", len(env.Items), env.Total, env.Size)
	}

	// q hit: both payment-* titles.
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&q=payment")
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("q=payment: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}
	for _, it := range env.Items {
		if !strings.Contains(it.Title, "payment") {
			t.Fatalf("q=payment matched unexpected defect %q", it.Title)
		}
	}

	// q is ASCII case-insensitive (SQLite LIKE default).
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&q=PAYMENT")
	if env.Total != 2 {
		t.Fatalf("q=PAYMENT: total=%d, want 2 (LIKE case-insensitive)", env.Total)
	}

	// q miss: empty items array (never null) and total 0.
	_, body, env := defectsPageGet(t, app, token, "?page=1&size=50&q=zzz-nomatch")
	if env.Total != 0 || len(env.Items) != 0 {
		t.Fatalf("q miss: total=%d items=%d, want 0/0", env.Total, len(env.Items))
	}
	if !strings.Contains(body, `"items":[]`) {
		t.Fatalf("q miss body must encode an empty array, got %s", body)
	}

	// LIKE metacharacters are escaped: pay_ matches the literal underscore only.
	defectCreate(t, app, token, &model.Feature{ID: featureID}, "pay_underscore", "minor")
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&q=pay_")
	if env.Total != 1 || len(env.Items) != 1 || env.Items[0].Title != "pay_underscore" {
		t.Fatalf("q=pay_ (escaped underscore): total=%d, want 1 (pay_underscore only, not the payment rows)", env.Total)
	}

	// A bare % is a literal, not a wildcard.
	defectCreate(t, app, token, &model.Feature{ID: featureID}, "100%off banner", "minor")
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&q=%")
	if env.Total != 1 || env.Items[0].Title != "100%off banner" {
		t.Fatalf("q=%% (escaped percent): total=%d, want 1 (100%%off only)", env.Total)
	}
}

// TestDefectsPageFiltersCompose: the existing status/severity/feature_id
// filters keep their semantics inside the envelope and compose with q and
// each other; total counts the filtered set.
func TestDefectsPageFiltersCompose(t *testing.T) {
	_, st, app, token := designTestApp(t)
	featureID, _ := seedDefectsPageFixture(t, st, app, token)

	_, _, env := defectsPageGet(t, app, token, "?page=1&size=50&status=open")
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("status=open: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}
	for _, it := range env.Items {
		if it.Status != "open" {
			t.Fatalf("status=open matched row with status %q", it.Status)
		}
	}

	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&status=in_progress")
	if env.Total != 1 || env.Items[0].Title != "login 500 on sso" {
		t.Fatalf("status=in_progress: total=%d items=%+v, want the login defect only", env.Total, env.Items)
	}

	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&severity=blocker")
	if env.Total != 1 || env.Items[0].Title != "payment timeout under load" {
		t.Fatalf("severity=blocker: total=%d items=%+v, want the timeout defect only", env.Total, env.Items)
	}

	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&feature_id="+strconv.FormatInt(featureID, 10))
	if env.Total != 3 {
		t.Fatalf("feature_id filter: total=%d, want 3", env.Total)
	}

	// An unknown feature_id matches nothing (total 0), not everything.
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&feature_id=999999")
	if env.Total != 0 || len(env.Items) != 0 {
		t.Fatalf("feature_id=999999: total=%d items=%d, want 0/0", env.Total, len(env.Items))
	}

	// Filters compose: status+severity+q narrow conjunctively.
	_, _, env = defectsPageGet(t, app, token, "?page=1&size=50&status=open&severity=blocker&q=timeout")
	if env.Total != 1 || env.Items[0].Title != "payment timeout under load" {
		t.Fatalf("compose: total=%d items=%+v, want the timeout defect only", env.Total, env.Items)
	}
}

// TestDefectsPageParamClamp covers page/size normalization: size<1 -> 50,
// size>200 -> 200, page<1 -> 1; the echo reports the effective values.
func TestDefectsPageParamClamp(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedDefectsPageFixture(t, st, app, token)

	_, _, env := defectsPageGet(t, app, token, "?page=1&size=0")
	if env.Size != 50 || env.Page != 1 {
		t.Fatalf("size=0: page/size = %d/%d, want 1/50", env.Page, env.Size)
	}

	_, _, env = defectsPageGet(t, app, token, "?page=1&size=500")
	if env.Size != 200 {
		t.Fatalf("size=500: size = %d, want 200", env.Size)
	}

	_, _, env = defectsPageGet(t, app, token, "?page=0&size=5")
	if env.Page != 1 {
		t.Fatalf("page=0: page = %d, want 1", env.Page)
	}

	// size absent (page alone) defaults to 50.
	_, _, env = defectsPageGet(t, app, token, "?page=1")
	if env.Size != 50 || env.Total != 3 {
		t.Fatalf("page only: size=%d total=%d, want 50/3", env.Size, env.Total)
	}

	// An unparseable page value falls through to the default, still enveloped.
	_, _, env = defectsPageGet(t, app, token, "?page=abc&size=5")
	if env.Page != 1 || env.Size != 5 {
		t.Fatalf("page=abc: page/size = %d/%d, want 1/5", env.Page, env.Size)
	}
}

// TestDefectsPageBeyondRange: a page past the end is an empty items array
// with the true total and the requested page echoed.
func TestDefectsPageBeyondRange(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedDefectsPageFixture(t, st, app, token)

	_, _, env := defectsPageGet(t, app, token, "?page=99&size=2")
	if env.Total != 3 || len(env.Items) != 0 || env.Page != 99 {
		t.Fatalf("page=99: total=%d items=%d page=%d, want 3/0/99", env.Total, len(env.Items), env.Page)
	}
}

// TestDefectsPageLegacyBareArray pins the zero-breakage half: with none of
// page/size/q the response stays a bare JSON array — including when only the
// filters the current callers already send are present (Defects.vue sends
// status/severity/feature_id; project_id rides the http interceptor).
// An EMPTY-string q counts as absent (Task 1 ruling) and keeps the old shape.
func TestDefectsPageLegacyBareArray(t *testing.T) {
	_, st, app, token := designTestApp(t)
	featureID, projectID := seedDefectsPageFixture(t, st, app, token)

	queries := map[string]int{
		"":                  3,
		"?status=open":      2,
		"?severity=blocker": 1,
		"?feature_id=" + strconv.FormatInt(featureID, 10): 3,
		"?project_id=0": 3,
		"?project_id=" + strconv.FormatInt(projectID, 10): 3,
		"?q=": 3,
	}
	for query, want := range queries {
		code, body := designReq(t, app, token, fiber.MethodGet, "/api/defects"+query, nil)
		if code != fiber.StatusOK {
			t.Fatalf("query %q: status = %d, want 200", query, code)
		}
		var rows []defectsPageRow
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatalf("query %q: legacy shape must be a bare array: %v; body=%s", query, err, body)
		}
		if len(rows) != want {
			t.Fatalf("query %q: rows = %d, want %d", query, len(rows), want)
		}
	}
}

// TestDefectsPageOrderUpdatedAt pins the fixed ordering: updated_at DESC (id
// DESC tiebreak). Editing a defect (PUT) must float it to the top.
func TestDefectsPageOrderUpdatedAt(t *testing.T) {
	_, st, app, token := designTestApp(t)
	f := defectFixture(t, st)
	a := defectCreate(t, app, token, f, "alpha defect", "major")
	time.Sleep(5 * time.Millisecond)
	defectCreate(t, app, token, f, "beta defect", "major")
	time.Sleep(5 * time.Millisecond)
	defectCreate(t, app, token, f, "gamma defect", "major")
	time.Sleep(5 * time.Millisecond)
	code, raw := designReq(t, app, token, fiber.MethodPut, "/api/defects/"+strconv.FormatInt(a, 10), map[string]any{
		"title": "alpha defect edited", "severity": "major", "feature_id": f.ID,
		"description": "d", "preconditions": "p", "steps": "s", "expected": "e",
	})
	if code != fiber.StatusOK {
		t.Fatalf("PUT oldest defect: %d %s", code, raw)
	}

	_, _, env := defectsPageGet(t, app, token, "?page=1&size=10")
	if len(env.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(env.Items))
	}
	if env.Items[0].ID != a || env.Items[0].Title != "alpha defect edited" {
		t.Fatalf("first row = %d (%q), want the just-edited defect %d", env.Items[0].ID, env.Items[0].Title, a)
	}
	if env.Items[1].ID != env.Items[2].ID+1 {
		t.Fatalf("remaining rows must keep id DESC order: %+v", env.Items)
	}
}

// seedFeaturesPageFixture seeds the standard features fixture: two projects,
// three features — two "pay" titled in project alpha, one in beta.
func seedFeaturesPageFixture(t *testing.T, st *store.Store) (alpha, beta int64) {
	t.Helper()
	alpha = pageProject(t, st, "feat-alpha")
	beta = pageProject(t, st, "feat-beta")
	pageFeature(t, st, alpha, "pay checkout")
	pageFeature(t, st, alpha, "pay refunds")
	pageFeature(t, st, beta, "site redesign")
	return alpha, beta
}

// TestFeaturesPageEnvelopeQAndTotal covers the /features envelope shape, q
// hit/miss on the title (escaping, case), the project projection and the
// separate COUNT semantics.
func TestFeaturesPageEnvelopeQAndTotal(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, _ := seedFeaturesPageFixture(t, st)

	code, _, env := featuresPageGet(t, app, token, "?page=1&size=10")
	if code != fiber.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if env.Total != 3 || env.Page != 1 || env.Size != 10 || len(env.Items) != 3 {
		t.Fatalf("envelope = total %d page %d size %d items %d, want 3/1/10/3", env.Total, env.Page, env.Size, len(env.Items))
	}
	for _, it := range env.Items {
		if it.UpdatedAt == "" {
			t.Fatalf("item %d has empty updated_at", it.ID)
		}
		if it.ProjectID == alpha && it.ProjectName != "feat-alpha" {
			t.Fatalf("alpha row = %+v, want project_name=feat-alpha", it)
		}
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1&size=2")
	if len(env.Items) != 2 || env.Total != 3 || env.Size != 2 {
		t.Fatalf("size=2 slice: items=%d total=%d size=%d, want 2/3/2", len(env.Items), env.Total, env.Size)
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&q=pay")
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("q=pay: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&q=PAY")
	if env.Total != 2 {
		t.Fatalf("q=PAY: total=%d, want 2 (LIKE case-insensitive)", env.Total)
	}

	_, body, env := featuresPageGet(t, app, token, "?page=1&size=50&q=zzz-nomatch")
	if env.Total != 0 || len(env.Items) != 0 {
		t.Fatalf("q miss: total=%d items=%d, want 0/0", env.Total, len(env.Items))
	}
	if !strings.Contains(body, `"items":[]`) {
		t.Fatalf("q miss body must encode an empty array, got %s", body)
	}

	// LIKE metacharacters are escaped: pay_ matches the literal underscore only.
	pageFeature(t, st, alpha, "pay_webhook")
	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&q=pay_")
	if env.Total != 1 || env.Items[0].Title != "pay_webhook" {
		t.Fatalf("q=pay_ (escaped underscore): total=%d, want 1 (pay_webhook only)", env.Total)
	}

	// q composes with the project filter (a pure filter both shapes).
	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&project_id="+strconv.FormatInt(alpha, 10)+"&q=refunds")
	if env.Total != 1 || env.Items[0].Title != "pay refunds" {
		t.Fatalf("alpha+q=refunds: total=%d items=%+v, want pay refunds only", env.Total, env.Items)
	}
}

// TestFeaturesPageStatusFilter exercises the NEW status filter (mapped onto
// the model's lifecycle `state` column): advancing a feature moves it out of
// draft, the filter counts, composes with q — and an unknown value is a 400,
// never a silent match-nothing (Task 1 structure_status ruling).
func TestFeaturesPageStatusFilter(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, _ := seedFeaturesPageFixture(t, st)
	// Advance "pay refunds" (2nd newest of the pay pair) out of draft.
	var refunds int64
	{
		var feats []model.Feature
		if err := st.DB().Where("project_id = ? AND title = ?", alpha, "pay refunds").Find(&feats).Error; err != nil || len(feats) != 1 {
			t.Fatalf("find refunds fixture feature: %v (%d rows)", err, len(feats))
		}
		refunds = feats[0].ID
	}
	if code, raw := designReq(t, app, token, fiber.MethodPost, "/api/features/"+strconv.FormatInt(refunds, 10)+"/advance", map[string]any{"to": "specified"}); code != fiber.StatusOK {
		t.Fatalf("advance: %d %s", code, raw)
	}

	_, _, env := featuresPageGet(t, app, token, "?page=1&size=50&status=draft")
	if env.Total != 2 || len(env.Items) != 2 {
		t.Fatalf("status=draft: total=%d items=%d, want 2/2", env.Total, len(env.Items))
	}
	for _, it := range env.Items {
		if it.State != "draft" {
			t.Fatalf("status=draft matched row with state %q", it.State)
		}
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&status=specified")
	if env.Total != 1 || len(env.Items) != 1 || env.Items[0].ID != refunds {
		t.Fatalf("status=specified: total=%d items=%+v, want feature %d only", env.Total, env.Items, refunds)
	}

	// status composes with q.
	_, _, env = featuresPageGet(t, app, token, "?page=1&size=50&status=draft&q=site")
	if env.Total != 1 || env.Items[0].Title != "site redesign" {
		t.Fatalf("status=draft&q=site: total=%d items=%+v, want site redesign only", env.Total, env.Items)
	}

	// Unknown value: 400 with the coded body.
	code, body, _ := featuresPageGet(t, app, token, "?page=1&size=10&status=bogus")
	if code != fiber.StatusBadRequest {
		t.Fatalf("status=bogus: status = %d, want 400 (body=%s)", code, body)
	}
}

// TestFeaturesPageParamClamp mirrors the defects clamp contract.
func TestFeaturesPageParamClamp(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedFeaturesPageFixture(t, st)

	_, _, env := featuresPageGet(t, app, token, "?page=1&size=0")
	if env.Size != 50 || env.Page != 1 {
		t.Fatalf("size=0: page/size = %d/%d, want 1/50", env.Page, env.Size)
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1&size=500")
	if env.Size != 200 {
		t.Fatalf("size=500: size = %d, want 200", env.Size)
	}

	_, _, env = featuresPageGet(t, app, token, "?page=0&size=5")
	if env.Page != 1 {
		t.Fatalf("page=0: page = %d, want 1", env.Page)
	}

	_, _, env = featuresPageGet(t, app, token, "?page=1")
	if env.Size != 50 || env.Total != 3 {
		t.Fatalf("page only: size=%d total=%d, want 50/3", env.Size, env.Total)
	}
}

// TestFeaturesPageBeyondRange: a page past the end is an empty items array
// with the true total and the requested page echoed.
func TestFeaturesPageBeyondRange(t *testing.T) {
	_, st, app, token := designTestApp(t)
	seedFeaturesPageFixture(t, st)

	_, _, env := featuresPageGet(t, app, token, "?page=99&size=2")
	if env.Total != 3 || len(env.Items) != 0 || env.Page != 99 {
		t.Fatalf("page=99: total=%d items=%d page=%d, want 3/0/99", env.Total, len(env.Items), env.Page)
	}
}

// TestFeaturesPageLegacyBareArray pins the zero-breakage half: with none of
// page/size/q/status the response stays a bare JSON array — including with
// project_id (interceptor-injected) and sprint_id (Sprints.vue export list),
// and with EMPTY-string trigger values (Task 1 ruling).
func TestFeaturesPageLegacyBareArray(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, _ := seedFeaturesPageFixture(t, st)
	sp := &model.Sprint{ProjectID: alpha, Name: "feat-sprint"}
	if err := st.DB().Create(sp).Error; err != nil {
		t.Fatal(err)
	}

	queries := map[string]int{
		"":              3,
		"?project_id=0": 3,
		"?project_id=" + strconv.FormatInt(alpha, 10): 2,
		"?sprint_id=" + strconv.FormatInt(sp.ID, 10):  0,
		"?q=":      3,
		"?status=": 3,
	}
	for query, want := range queries {
		code, body := designReq(t, app, token, fiber.MethodGet, "/api/features"+query, nil)
		if code != fiber.StatusOK {
			t.Fatalf("query %q: status = %d, want 200", query, code)
		}
		var rows []featuresPageRow
		if err := json.Unmarshal([]byte(body), &rows); err != nil {
			t.Fatalf("query %q: legacy shape must be a bare array: %v; body=%s", query, err, body)
		}
		if len(rows) != want {
			t.Fatalf("query %q: rows = %d, want %d", query, len(rows), want)
		}
	}
}

// TestFeaturesPageOrderUpdatedAt pins the fixed ordering: updated_at DESC (id
// DESC tiebreak). Advancing a feature (the state machine) must float it to
// the top — the lifecycle move is the "recently updated" signal.
func TestFeaturesPageOrderUpdatedAt(t *testing.T) {
	_, st, app, token := designTestApp(t)
	alpha, _ := seedFeaturesPageFixture(t, st)
	var oldest int64
	{
		var feats []model.Feature
		if err := st.DB().Where("title = ?", "pay checkout").Find(&feats).Error; err != nil || len(feats) != 1 {
			t.Fatalf("find checkout fixture feature: %v (%d rows)", err, len(feats))
		}
		oldest = feats[0].ID
	}
	time.Sleep(5 * time.Millisecond)
	pageFeature(t, st, alpha, "delta feature")
	time.Sleep(5 * time.Millisecond)
	pageFeature(t, st, alpha, "epsilon feature")
	time.Sleep(5 * time.Millisecond)
	if code, raw := designReq(t, app, token, fiber.MethodPost, "/api/features/"+strconv.FormatInt(oldest, 10)+"/advance", map[string]any{"to": "specified"}); code != fiber.StatusOK {
		t.Fatalf("advance oldest: %d %s", code, raw)
	}

	_, _, env := featuresPageGet(t, app, token, "?page=1&size=10")
	if len(env.Items) != 5 {
		t.Fatalf("items = %d, want 5", len(env.Items))
	}
	if env.Items[0].ID != oldest || env.Items[0].State != "specified" {
		t.Fatalf("first row = %d (%s), want the just-advanced feature %d (specified)", env.Items[0].ID, env.Items[0].State, oldest)
	}
	if env.Items[1].ID != env.Items[2].ID+1 {
		t.Fatalf("remaining rows must keep id DESC order: %+v", env.Items)
	}
}
