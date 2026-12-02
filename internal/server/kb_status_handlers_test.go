package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/gofiber/fiber/v2"

	"sentia/internal/kb"
	"sentia/internal/model"
	"sentia/internal/store"
)

type fakeKBStatusService struct {
	statuses     []engine.KBStatus
	result       kb.SyncResult
	deep         bool
	syncCalls    int
	rebuildCalls int
	rebuildKBID  int64
}

func (f *fakeKBStatusService) Statuses(_ context.Context, _ int64, deep bool) ([]engine.KBStatus, error) {
	f.deep = deep
	return f.statuses, nil
}

func (f *fakeKBStatusService) SyncNow(context.Context, int64) (kb.SyncResult, error) {
	f.syncCalls++
	return f.result, nil
}

func (f *fakeKBStatusService) Rebuild(_ context.Context, _, kbID, _ int64) error {
	f.rebuildCalls++
	f.rebuildKBID = kbID
	return nil
}

func kbStatusFixture(t *testing.T) (*Server, *store.Store, *fiber.App, string, int64, int64, string) {
	t.Helper()
	s, st, app, token := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	project := &model.Project{Key: "P0100", Name: "kb-status"}
	if err := st.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	index := model.KBIndex{RootPath: root, Kind: "user", RootProjectID: project.ID, IndexedHash: "old-hash"}
	if err := st.DB().Create(&index).Error; err != nil {
		t.Fatal(err)
	}
	base := model.KBBase{ProjectID: project.ID, IndexID: index.ID, Name: "scv", Origin: "manual"}
	if err := st.DB().Create(&base).Error; err != nil {
		t.Fatal(err)
	}
	svc := &fakeKBStatusService{statuses: []engine.KBStatus{{
		KB:    fmt.Sprintf("base-%d", base.ID),
		State: engine.KBReady,
		Index: engine.IndexInfo{Chunks: 12},
	}}}
	s.KB = svc
	return s, st, app, token, project.ID, base.ID, root
}

func TestKBStatusEndpointAndSchedule(t *testing.T) {
	_, st, app, token, projectID, _, _ := kbStatusFixture(t)

	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/kb/status?project_id=%d", projectID), nil)
	if code != 200 {
		t.Fatalf("GET /api/kb/status = %d %s", code, raw)
	}
	var status struct {
		Statuses        []kb.KBStatusView `json:"statuses"`
		IntervalMinutes int               `json:"interval_minutes"`
	}
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatalf("decode status: %v (%s)", err, raw)
	}
	if len(status.Statuses) != 1 || status.Statuses[0].Status != "ready" || status.Statuses[0].Chunks != 12 {
		t.Fatalf("statuses = %+v, want one ready KB with 12 chunks", status.Statuses)
	}
	if status.IntervalMinutes != 5 {
		t.Fatalf("interval = %d, want default 5", status.IntervalMinutes)
	}

	code, raw = designReq(t, app, token, "PUT", "/api/kb/schedule",
		map[string]any{"project_id": projectID, "minutes": 12})
	if code != 200 {
		t.Fatalf("PUT schedule = %d %s", code, raw)
	}
	minutes, err := st.KBSchedule(projectID)
	if err != nil || minutes != 12 {
		t.Fatalf("schedule = %d, %v, want 12", minutes, err)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/kb/status?project_id=%d", projectID), nil)
	if code != 200 {
		t.Fatalf("GET status after schedule = %d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &status); err != nil || status.IntervalMinutes != 12 {
		t.Fatalf("status after schedule = %s, %v", raw, err)
	}
}

// TestKBStatusShowsHostBuildingMarker covers A3: the manual writer owns the
// building marker even when the engine's cheap status still reports the
// published (ready) version.
func TestKBStatusShowsHostBuildingMarker(t *testing.T) {
	_, st, app, token, projectID, baseID, _ := kbStatusFixture(t)
	var base model.KBBase
	if err := st.DB().Where("id = ?", baseID).First(&base).Error; err != nil {
		t.Fatal(err)
	}
	var row model.KBIndex
	if err := st.DB().Where("id = ?", base.IndexID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	row.Status = kb.StatusBuilding
	row.BuiltAt = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	if err := st.DB().Save(&row).Error; err != nil {
		t.Fatal(err)
	}

	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/kb/status?project_id=%d", projectID), nil)
	if code != 200 {
		t.Fatalf("GET /api/kb/status = %d %s", code, raw)
	}
	var status struct {
		Statuses []kb.KBStatusView `json:"statuses"`
	}
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatalf("decode status: %v (%s)", err, raw)
	}
	if len(status.Statuses) != 1 || status.Statuses[0].Status != kb.StatusBuilding {
		t.Fatalf("statuses = %+v, want the host's building marker", status.Statuses)
	}
	if !status.Statuses[0].BuiltAt.Equal(row.BuiltAt) {
		t.Fatalf("built_at = %v, want the published build time %v", status.Statuses[0].BuiltAt, row.BuiltAt)
	}
}

func TestKBSyncAuditsManualOperator(t *testing.T) {
	_, st, app, token, projectID, _, _ := kbStatusFixture(t)
	operator, err := st.GetUserByEmail("designs@test.local")
	if err != nil {
		t.Fatal(err)
	}
	code, raw := designReq(t, app, token, "POST", "/api/kb/sync", map[string]any{"project_id": projectID})
	if code != fiber.StatusOK {
		t.Fatalf("POST sync = %d %s", code, raw)
	}
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatal(err)
	}
	var found *model.AuditLog
	for i := range logs {
		if logs[i].Action == "kb.sync.manual" {
			found = &logs[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("audit actions = %v, want kb.sync.manual", logs)
	}
	if found.UserID != operator.ID || found.UserName != operator.Name {
		t.Fatalf("sync audit actor = %d/%q, want %d/%q", found.UserID, found.UserName, operator.ID, operator.Name)
	}
	if !strings.Contains(found.Detail, "project="+itoa64(projectID)) {
		t.Fatalf("sync audit detail = %q, want the project id", found.Detail)
	}
}

func TestKBStatusSyncRebuildAndCodes(t *testing.T) {
	s, st, app, token, projectID, kbID, _ := kbStatusFixture(t)
	svc := s.KB.(*fakeKBStatusService)
	svc.result = kb.SyncResult{Changes: 2, Updates: 1, Files: 3}

	code, raw := designReq(t, app, token, "POST", "/api/kb/sync", map[string]any{"project_id": projectID})
	if code != 200 {
		t.Fatalf("POST sync = %d %s", code, raw)
	}
	if svc.syncCalls != 1 {
		t.Fatalf("sync calls = %d, want 1", svc.syncCalls)
	}

	code, raw = designReq(t, app, token, "POST", "/api/kb/rebuild",
		map[string]any{"project_id": projectID, "kb_id": kbID})
	if code != 200 {
		t.Fatalf("POST rebuild = %d %s", code, raw)
	}
	if svc.rebuildCalls != 1 || svc.rebuildKBID != kbID {
		t.Fatalf("rebuild calls/id = %d/%d, want 1/%d", svc.rebuildCalls, svc.rebuildKBID, kbID)
	}
	for _, body := range []map[string]any{{"project_id": projectID}, {"project_id": projectID, "kb_id": 0}} {
		code, raw = designReq(t, app, token, "POST", "/api/kb/rebuild", body)
		var parsed errcodeBody
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			t.Fatalf("decode rebuild error: %v (%s)", err, raw)
		}
		if code != 400 || parsed.Code != "VALIDATION_INVALID_PARAM" {
			t.Errorf("rebuild %v = %d %+v, want 400 VALIDATION_INVALID_PARAM", body, code, parsed)
		}
	}
	if code, raw = designReq(t, app, token, "PUT", "/api/kb/schedule",
		map[string]any{"project_id": projectID, "minutes": 0}); code != 400 {
		t.Errorf("schedule minutes=0 = %d %s, want 400", code, raw)
	}
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "kb"})
	if err != nil {
		t.Fatal(err)
	}
	rebuildAudited := false
	for _, entry := range logs {
		if entry.Action == "kb.rebuild" {
			rebuildAudited = true
		}
	}
	if !rebuildAudited {
		t.Error("kb.rebuild audit missing")
	}
}

func TestKBStatusVerifyAndMaterialize(t *testing.T) {
	s, st, app, token, projectID, _, root := kbStatusFixture(t)
	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte("material"), 0o644); err != nil {
		t.Fatalf("write material: %v", err)
	}

	code, raw := designReq(t, app, token, "POST", "/api/kb/verify", map[string]any{"project_id": projectID})
	if code != 200 {
		t.Fatalf("POST verify = %d %s", code, raw)
	}
	var verify struct {
		Statuses []kb.KBStatusView `json:"statuses"`
	}
	if err := json.Unmarshal([]byte(raw), &verify); err != nil {
		t.Fatalf("decode verify: %v (%s)", err, raw)
	}
	if len(verify.Statuses) != 1 || verify.Statuses[0].Status != "needs_rebuild" ||
		!verify.Statuses[0].HashMismatch {
		t.Fatalf("verify statuses = %+v, want needs_rebuild on hash mismatch", verify.Statuses)
	}
	if !s.KB.(*fakeKBStatusService).deep {
		t.Fatal("verify must use a deep engine status")
	}
	var row model.KBIndex
	if err := st.DB().First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Status != "needs_rebuild" {
		t.Fatalf("index status = %q, want needs_rebuild", row.Status)
	}

	feature := &model.Feature{ProjectID: projectID, Key: "F0100", Title: "Materialize Feature",
		State: "draft", CreatedAt: store.Now(), UpdatedAt: store.Now()}
	if err := st.DB().Create(feature).Error; err != nil {
		t.Fatal(err)
	}
	code, raw = designReq(t, app, token, "POST", "/api/kb/materialize", map[string]any{"project_id": projectID})
	if code != 200 {
		t.Fatalf("POST materialize = %d %s", code, raw)
	}
	var result struct {
		Features int `json:"features"`
		Files    int `json:"files"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("decode materialize: %v (%s)", err, raw)
	}
	if result.Features < 1 || result.Files < 1 {
		t.Fatalf("materialize result = %+v, want at least one feature and file", result)
	}
	kbAssertNoIndexFile(t, s.kbRoot("P0100"))
}

// TestKBStatusAndVerifyScopeDocsIndexByProject covers the status/verify paths:
// "docs" is not a globally unique KB id, so the index row must be resolved by
// both kind and project. A verify of project A must not touch project B.
func TestKBStatusAndVerifyScopeDocsIndexByProject(t *testing.T) {
	s, st, app, token, projectA, _, _ := kbStatusFixture(t)
	projectB := &model.Project{Key: "P0101", Name: "kb-status-other"}
	if err := st.DB().Create(projectB).Error; err != nil {
		t.Fatalf("create project B: %v", err)
	}
	indexA := model.KBIndex{RootPath: t.TempDir(), Kind: "docs", RootProjectID: projectA,
		MaterialHash: "a-material", IndexedHash: "a-indexed", Status: "ready"}
	indexB := model.KBIndex{RootPath: t.TempDir(), Kind: "docs", RootProjectID: projectB.ID,
		MaterialHash: "b-material", IndexedHash: "b-indexed", Status: "ready"}
	for _, row := range []*model.KBIndex{&indexA, &indexB} {
		if err := st.DB().Create(row).Error; err != nil {
			t.Fatalf("create docs index: %v", err)
		}
	}
	svc := s.KB.(*fakeKBStatusService)
	svc.statuses = []engine.KBStatus{{KB: "docs", State: engine.KBReady, Index: engine.IndexInfo{Chunks: 4}}}

	for _, tc := range []struct {
		projectID int64
		wantHash  string
	}{
		{projectA, "a-material"},
		{projectB.ID, "b-material"},
	} {
		code, raw := designReq(t, app, token, "GET",
			fmt.Sprintf("/api/kb/status?project_id=%d", tc.projectID), nil)
		if code != 200 {
			t.Fatalf("GET status for project %d = %d %s", tc.projectID, code, raw)
		}
		var status struct {
			Statuses []kb.KBStatusView `json:"statuses"`
		}
		if err := json.Unmarshal([]byte(raw), &status); err != nil {
			t.Fatalf("decode status: %v (%s)", err, raw)
		}
		if len(status.Statuses) != 1 || status.Statuses[0].MaterialHash != tc.wantHash {
			t.Errorf("statuses for project %d = %+v, want material hash %q",
				tc.projectID, status.Statuses, tc.wantHash)
		}
	}

	code, raw := designReq(t, app, token, "POST", "/api/kb/verify", map[string]any{"project_id": projectA})
	if code != 200 {
		t.Fatalf("POST verify for project A = %d %s", code, raw)
	}
	var afterA, afterB model.KBIndex
	if err := st.DB().First(&afterA, indexA.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.DB().First(&afterB, indexB.ID).Error; err != nil {
		t.Fatal(err)
	}
	if afterA.Status != kb.StatusNeedsRebuild {
		t.Errorf("project A docs status = %q, want needs_rebuild", afterA.Status)
	}
	if afterB.Status != "ready" || afterB.MaterialHash != "b-material" {
		t.Errorf("project B docs row changed by project A verify: %+v", afterB)
	}
}
