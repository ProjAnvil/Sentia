// design_registry_test.go: DS-key issuance across all four kinds, idempotency, status transitions
// and the projection back into the legacy design tables.
package store

import (
	"errors"
	"testing"

	knotmodels "github.com/ProjAnvil/knot/models"

	"sentia/internal/knotapi"
	"sentia/internal/model"
)

func TestDesignRegistryEnsureAndStatus(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "registry-svc")

	// One AI draft + one manual (confirmed) row per local kind.
	if _, _, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "PayStatus", Name: "支付状态", ValuesJSON: `[1]`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
		RepoID: repo.ID, Name: "orders", TablesJSON: `{"orders":{"columns":["id"]}}`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDesign(DesignKindDatabase, &model.DatabaseDesign{
		RepoID: repo.ID, Name: "payments", TablesJSON: `{"payments":{"columns":["id"]}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertDesignDraft(DesignKindRedisKey, &model.RedisKeyDesign{
		RepoID: repo.ID, KeyPattern: "order:{id}:cache", Scenario: "hot", Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDesign(DesignKindRedisKey, &model.RedisKeyDesign{
		RepoID: repo.ID, KeyPattern: "pay:{id}:lock", Scenario: "lock",
	}); err != nil {
		t.Fatal(err)
	}

	// One API design in the Knot tables (third-party model: no status column of its own).
	if _, err := knotapi.New(s.DB()); err != nil {
		t.Fatal(err)
	}
	g, err := knotapi.GetOrCreateGroup(s.DB(), "registry-group")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DB().Create(&knotmodels.API{
		GroupID: g.ID, Name: "GetOrder", Endpoint: "/orders/{id}", Method: "GET", Type: "HTTP",
	}).Error; err != nil {
		t.Fatal(err)
	}

	rows, err := s.ListDesignRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 7 {
		t.Fatalf("want 7 registry rows (6 local + 1 api), got %d: %+v", len(rows), rows)
	}
	seenIDs := map[string]bool{}
	for _, r := range rows {
		if r.DesignID == "" || seenIDs[r.DesignID] {
			t.Fatalf("design id missing or duplicated: %+v", r)
		}
		seenIDs[r.DesignID] = true
	}
	for _, r := range rows {
		if r.Source == "" {
			t.Fatalf("source must be filled: %+v", r)
		}
		if r.Kind == "api" && r.Status != DesignStatusHumanConfirmed {
			t.Fatalf("manual API design should start human_confirmed, got %q", r.Status)
		}
		if !ValidDesignStatus(r.Status) {
			t.Fatalf("status outside enum: %+v", r)
		}
	}
	if n := len(s.byDesignStatus(t, DesignStatusDraft)); n != 3 {
		t.Fatalf("want 3 drafts, got %d", n)
	}

	// Ensure is idempotent: no new keys, no new rows.
	if err := s.EnsureDesignRegistry(); err != nil {
		t.Fatal(err)
	}
	again, err := s.ListDesignRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != len(rows) || again[0].DesignID != rows[0].DesignID {
		t.Fatal("EnsureDesignRegistry must be idempotent")
	}

	// Resolve a DS key, then walk the transition graph.
	draft := s.byDesignStatus(t, DesignStatusDraft)[0]
	got, err := s.GetDesignRegistry(draft.DesignID)
	if err != nil || got.Kind != draft.Kind || got.RefID != draft.RefID {
		t.Fatalf("GetDesignRegistry mismatch: %+v err=%v", got, err)
	}
	if _, err := s.SetDesignStatus(draft.DesignID, "not_a_status"); err == nil {
		t.Fatal("unknown status must be rejected")
	}
	if _, err := s.SetDesignStatus(draft.DesignID, DesignStatusDeprecated); !errors.Is(err, ErrDesignStatusTransition) {
		t.Fatalf("draft -> deprecated must be rejected, got %v", err)
	}
	confirmed, err := s.SetDesignStatus(draft.DesignID, DesignStatusHumanConfirmed)
	if err != nil || confirmed.Status != DesignStatusHumanConfirmed {
		t.Fatalf("draft -> human_confirmed failed: %+v err=%v", confirmed, err)
	}
	// Legacy projection: human_confirmed writes 'confirmed' into the source row.
	if lit := s.designStatusLiteral(t, draft); lit != designStatusConfirmed {
		t.Fatalf("source row status = %q, want confirmed", lit)
	}
	deprecated, err := s.SetDesignStatus(draft.DesignID, DesignStatusDeprecated)
	if err != nil || deprecated.Status != DesignStatusDeprecated {
		t.Fatalf("human_confirmed -> deprecated failed: %+v err=%v", deprecated, err)
	}
	if lit := s.designStatusLiteral(t, draft); lit != DesignStatusDeprecated {
		t.Fatalf("source row status = %q, want deprecated", lit)
	}
	// A deprecated same-key row must block a new AI draft (unique natural key protection).
	kind, _ := DesignKindOfRegistry(draft.Kind)
	switch kind {
	case DesignKindEnum:
		_, a, err := s.UpsertDesignDraft(kind, &model.EnumDesign{RepoID: repo.ID, Code: "OrderStatus", Source: "ai"})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("deprecated same-key row must skip upsert, got %q err=%v", a, err)
		}
	case DesignKindDatabase:
		_, a, err := s.UpsertDesignDraft(kind, &model.DatabaseDesign{RepoID: repo.ID, Name: "orders", Source: "ai"})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("deprecated same-key row must skip upsert, got %q err=%v", a, err)
		}
	case DesignKindRedisKey:
		_, a, err := s.UpsertDesignDraft(kind, &model.RedisKeyDesign{RepoID: repo.ID, KeyPattern: "order:{id}:cache", Source: "ai"})
		if err != nil || a != UpsertActionSkippedConfirmed {
			t.Fatalf("deprecated same-key row must skip upsert, got %q err=%v", a, err)
		}
	}
}

// byDesignStatus is a small test projection over the registry table.
func (s *Store) byDesignStatus(t *testing.T, status string) []model.DesignRegistry {
	t.Helper()
	out := []model.DesignRegistry{}
	if err := s.DB().Where("status = ?", status).Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// designStatusLiteral reads the projected status literal from the source row.
func (s *Store) designStatusLiteral(t *testing.T, r model.DesignRegistry) string {
	t.Helper()
	kind, _ := DesignKindOfRegistry(r.Kind)
	table, err := kind.table()
	if err != nil {
		t.Fatal(err)
	}
	var lit string
	if err := s.DB().Table(table).Select("status").Where("id = ?", r.RefID).Scan(&lit).Error; err != nil {
		t.Fatal(err)
	}
	return lit
}
