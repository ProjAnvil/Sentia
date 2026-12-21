// design_versions_test.go: the three-state lifecycle and the design version chain.
package store

import (
	"errors"
	"testing"

	"sentia/internal/model"
)

// TestDesignStatusEnumIsThreeStates pins the closed enum and its transition graph.
func TestDesignStatusEnumIsThreeStates(t *testing.T) {
	want := []string{DesignStatusDraft, DesignStatusInReview, DesignStatusConfirmed}
	got := DesignStatuses()
	if len(got) != len(want) {
		t.Fatalf("want 3 statuses, got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("status[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	for _, s := range []string{"human_confirmed", "rejected", "deprecated", "ai_generated"} {
		if ValidDesignStatus(s) {
			t.Fatalf("legacy status %q must be outside the enum", s)
		}
	}
	if !CanTransitionDesignStatus(DesignStatusDraft, DesignStatusConfirmed) {
		t.Fatal("draft -> confirmed must be allowed")
	}
	if CanTransitionDesignStatus(DesignStatusConfirmed, DesignStatusDraft) {
		t.Fatal("back-to-draft must be removed")
	}
	if CanTransitionDesignStatus(DesignStatusConfirmed, "deprecated") {
		t.Fatal("manual deprecate must be removed")
	}
	if NormalizeDesignStatus("human_confirmed") != DesignStatusConfirmed {
		t.Fatal("human_confirmed must normalize to confirmed")
	}
	if NormalizeDesignStatus("deprecated") != legacyDesignStatusRetired ||
		NormalizeDesignStatus("rejected") != legacyDesignStatusRetired ||
		ValidDesignStatus(legacyDesignStatusRetired) {
		t.Fatal("retired literals must stay outside the three-state enum")
	}
}

// TestDesignVersionsBackfill proves existing content rows become v1 version chains lazily.
func TestDesignVersionsBackfill(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "versions-svc")

	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "OrderStatus", Name: "订单状态", ValuesJSON: `[0]`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertDesignDraft(DesignKindDatabase, &model.DatabaseDesign{
		RepoID: repo.ID, Name: "orders", TablesJSON: `{"orders":{}}`, Source: "ai",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListAllDesignVersions()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("want 2 version rows, got %d: %+v", len(all), all)
	}
	for _, v := range all {
		if v.Version != 1 || !v.IsCurrent || v.DesignID == "" {
			t.Fatalf("backfilled version must be v1/current: %+v", v)
		}
		if v.Status != DesignStatusConfirmed && v.Status != DesignStatusDraft {
			t.Fatalf("unexpected version status %q", v.Status)
		}
	}
	// Idempotent: no duplicate chain rows on a second pass.
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	again, _ := s.ListAllDesignVersions()
	if len(again) != len(all) {
		t.Fatal("EnsureDesignVersions must be idempotent")
	}
}

// TestCreateDesignVersion proves the natural deprecation-by-is_current rule.
func TestCreateDesignVersion(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "iterate-svc")
	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "PayStatus", Name: "支付状态", ValuesJSON: `[1]`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	chain, err := s.ListAllDesignVersions()
	if err != nil || len(chain) != 1 {
		t.Fatalf("want one v1, got %+v err=%v", chain, err)
	}
	v1 := chain[0]

	v2, refID, err := s.CreateDesignVersion(v1.DesignID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v2.Version != 2 || v2.Status != DesignStatusDraft || !v2.IsCurrent || refID <= 0 {
		t.Fatalf("new version must be v2 draft current: %+v ref=%d", v2, refID)
	}
	if v2.RefID != refID {
		t.Fatal("version row must point at the new content row")
	}
	versions, err := s.ListDesignVersions(v1.DesignID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("want 2 versions, got %+v err=%v", versions, err)
	}
	if versions[0].IsCurrent {
		t.Fatal("previous version must become non-current")
	}
	if versions[0].Status != DesignStatusConfirmed {
		t.Fatal("previous version status must stay confirmed")
	}
	// The clone is a draft content row; the original is untouched.
	lit := s.designStatusLiteral(t, model.DesignRegistry{Kind: "enum", RefID: v2.RefID})
	if lit != designStatusDraft {
		t.Fatalf("new content row literal = %q, want draft", lit)
	}
	if got := s.designStatusLiteral(t, model.DesignRegistry{Kind: "enum", RefID: v1.RefID}); got != designStatusConfirmed {
		t.Fatalf("previous content row literal = %q, want confirmed", got)
	}
}

// TestConfirmDesignVersion proves confirmation is the only path that shifts is_current.
func TestConfirmDesignVersion(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "confirm-ver-svc")
	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "ShipStatus", Name: "发货状态", ValuesJSON: `[2]`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	v1, _ := s.ListAllDesignVersions()
	v2, _, err := s.CreateDesignVersion(v1[0].DesignID, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ConfirmDesignVersion(v2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DesignStatusConfirmed || !got.IsCurrent {
		t.Fatalf("confirmed version must be current: %+v", got)
	}
	versions, _ := s.ListDesignVersions(v1[0].DesignID)
	if versions[0].IsCurrent || versions[0].Status != DesignStatusConfirmed {
		t.Fatalf("old version must be naturally outdated, not deprecated: %+v", versions[0])
	}
	if lit := s.designStatusLiteral(t, model.DesignRegistry{Kind: "enum", RefID: v2.RefID}); lit != designStatusConfirmed {
		t.Fatalf("confirmed content row literal = %q, want confirmed", lit)
	}
	// Idempotent confirm.
	if _, err := s.ConfirmDesignVersion(v2.ID); err != nil {
		t.Fatalf("confirm must be idempotent: %v", err)
	}
}

// TestDesignVersionStatusTransition pins the human-only forward-only state machine.
func TestDesignVersionStatusTransition(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "ver-status-svc")
	if err := s.CreateDesign(DesignKindDatabase, &model.DatabaseDesign{
		RepoID: repo.ID, Name: "ledger", TablesJSON: `{}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	v1, _ := s.ListAllDesignVersions()
	v2, _, err := s.CreateDesignVersion(v1[0].DesignID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDesignVersionStatus(v2.ID, DesignStatusConfirmed); !errors.Is(err, ErrDesignStatusTransition) {
		t.Fatalf("draft -> confirmed through SetDesignVersionStatus must be blocked, got %v", err)
	}
	if _, err := s.SetDesignVersionStatus(v2.ID, DesignStatusInReview); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDesignVersionStatus(v2.ID, DesignStatusDraft); !errors.Is(err, ErrDesignStatusTransition) {
		t.Fatalf("in_review -> draft must be blocked, got %v", err)
	}
}

// TestUpsertDesignDraftCreatesVersion proves AI perception iterates an existing design.
func TestUpsertDesignDraftCreatesVersion(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "ai-iterate-svc")
	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "OrderType", Name: "订单类型", ValuesJSON: `[1]`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	v1, _ := s.ListAllDesignVersions()

	id, action, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "OrderType", Name: "订单类型 v2", ValuesJSON: `[1,2]`, Source: "ai",
	})
	if err != nil {
		t.Fatal(err)
	}
	if action != UpsertActionVersionCreated || id <= 0 {
		t.Fatalf("AI upsert on a confirmed design must create a version, got action=%q id=%d", action, id)
	}
	versions, _ := s.ListDesignVersions(v1[0].DesignID)
	if len(versions) != 2 || versions[1].Status != DesignStatusDraft || versions[1].RefID != id {
		t.Fatalf("want a new draft version pointing at the upserted row: %+v", versions)
	}
	// A second upsert (before confirmation) replaces that draft in place, no third version.
	id2, action2, err := s.UpsertDesignDraft(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "OrderType", Name: "订单类型 v2'", ValuesJSON: `[1,2,3]`, Source: "ai",
	})
	if err != nil || action2 != UpsertActionReplaced || id2 != id {
		t.Fatalf("second upsert must replace in place, got action=%q id=%d err=%v", action2, id2, err)
	}
	versions, _ = s.ListDesignVersions(v1[0].DesignID)
	if len(versions) != 2 {
		t.Fatalf("replacing a version draft must not grow the chain: %+v", versions)
	}
}

// TestLegacyConfirmShiftsCurrentVersion proves the legacy confirm endpoint keeps the version
// chain's current marker in sync, so no manual deprecate action is needed.
func TestLegacyConfirmShiftsCurrentVersion(t *testing.T) {
	s := openDesignsStore(t)
	repo := designsRepo(t, s, "legacy-confirm-svc")
	if err := s.CreateDesign(DesignKindEnum, &model.EnumDesign{
		RepoID: repo.ID, Code: "BillStatus", Name: "账单状态", ValuesJSON: `[1]`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDesignVersions(); err != nil {
		t.Fatal(err)
	}
	v1, _ := s.ListAllDesignVersions()
	v2, _, err := s.CreateDesignVersion(v1[0].DesignID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmDesign(DesignKindEnum, v2.RefID); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncDesignRegistryStatuses("enum", []int64{v2.RefID}, DesignStatusConfirmed); err != nil {
		t.Fatal(err)
	}
	versions, _ := s.ListDesignVersions(v1[0].DesignID)
	if len(versions) != 2 || versions[1].Status != DesignStatusConfirmed || !versions[1].IsCurrent || versions[0].IsCurrent {
		t.Fatalf("legacy confirm must shift is_current onto v2: %+v", versions)
	}
	if versions[0].Status != DesignStatusConfirmed {
		t.Fatalf("outdated version keeps its confirmed status: %+v", versions[0])
	}
}
