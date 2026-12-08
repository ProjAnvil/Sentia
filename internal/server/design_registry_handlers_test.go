// design_registry_handlers_test.go: full-stack coverage of the DS-key read/status endpoints and
// the symmetric GET /design/cache/:id added for the detail page.
package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

func TestDesignRegistryEndpoints(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, &model.EnumDesign{
		RepoID: repoID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateDesign(store.DesignKindRedisKey, &model.RedisKeyDesign{
		RepoID: repoID, KeyPattern: "order:{id}:cache", Scenario: "hot",
	}); err != nil {
		t.Fatal(err)
	}

	// List: one enum draft + one confirmed cache design, each with a DS key.
	code, raw := designReq(t, app, token, "GET", "/api/design/registry", nil)
	if code != 200 {
		t.Fatalf("GET /design/registry code=%d raw=%s", code, raw)
	}
	var rows []struct {
		DesignID string `json:"design_id"`
		Kind     string `json:"kind"`
		RefID    int64  `json:"ref_id"`
		Status   string `json:"status"`
		Source   string `json:"source"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatalf("bad list payload: %v raw=%s", err, raw)
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 registry rows, got %d: %s", len(rows), raw)
	}
	var enumID, cacheID string
	var cacheRef int64
	for _, r := range rows {
		if !strings.HasPrefix(r.DesignID, "DS") {
			t.Fatalf("design id must be DS-prefixed: %+v", r)
		}
		switch r.Kind {
		case "enum":
			enumID = r.DesignID
			if r.Status != store.DesignStatusDraft || r.Source != "ai" {
				t.Fatalf("enum draft registry row wrong: %+v", r)
			}
		case "cache":
			cacheID, cacheRef = r.DesignID, r.RefID
			if r.Status != store.DesignStatusHumanConfirmed {
				t.Fatalf("manual cache design should be human_confirmed: %+v", r)
			}
		}
	}

	// Unknown kind is a 400, not an empty list.
	if code, _ = designReq(t, app, token, "GET", "/api/design/registry?kind=nope", nil); code != 400 {
		t.Fatalf("unknown kind must be 400, got %d", code)
	}
	// Get by DS key.
	code, raw = designReq(t, app, token, "GET", "/api/design/registry/"+enumID, nil)
	if code != 200 || !strings.Contains(raw, enumID) {
		t.Fatalf("GET by design id code=%d raw=%s", code, raw)
	}
	if code, _ = designReq(t, app, token, "GET", "/api/design/registry/DS9999", nil); code != 404 {
		t.Fatalf("unknown design id must be 404, got %d", code)
	}

	// Status transition: draft -> human_confirmed, then an illegal one.
	code, raw = designReq(t, app, token, "PUT", "/api/design/registry/"+enumID+"/status",
		map[string]any{"status": store.DesignStatusHumanConfirmed})
	if code != 200 || !strings.Contains(raw, store.DesignStatusHumanConfirmed) {
		t.Fatalf("status transition code=%d raw=%s", code, raw)
	}
	if code, _ = designReq(t, app, token, "PUT", "/api/design/registry/"+enumID+"/status",
		map[string]any{"status": "not_a_status"}); code != 400 {
		t.Fatalf("unknown status must be 400, got %d", code)
	}
	if code, _ = designReq(t, app, token, "PUT", "/api/design/registry/"+enumID+"/status",
		map[string]any{"status": store.DesignStatusRejected}); code != 400 {
		t.Fatalf("human_confirmed -> rejected must be 400, got %d", code)
	}
	// The source row's projected literal is confirmed.
	row, err := st.GetDesign(store.DesignKindEnum, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := row.(*model.EnumDesign).Status; got != store.DesignStatusConfirmed {
		t.Fatalf("source row status = %q, want confirmed", got)
	}

	// Cache detail endpoint (added for the unified detail page).
	code, raw = designReq(t, app, token, "GET", "/api/design/cache/"+fmt.Sprintf("%d", cacheRef), nil)
	if code != 200 || !strings.Contains(raw, "order:{id}:cache") {
		t.Fatalf("GET /design/cache/:id code=%d raw=%s", code, raw)
	}
	_ = cacheID
}
