// rediskeys_endpoints_test.go: full-stack tests for the legacy /api/design/cache edit/confirm/reject
// endpoints (spec D5 §4.4, Task 10). The handlers mirror the generic design routes
// (handleUpdateDesign / handleConfirmDesign / handleRejectDesign) plus the legacy create/delete
// vector-index side effects: PUT re-syncs IndexEntity, reject hard-deletes and calls RemoveIndex.
// The index half runs on OpenPlain via the knowledge_test.go trick: a stub embedder plus a plain
// vec_chunks_vec stand-in table make IndexEntity's success path observable in test binaries.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/graph"
	"sentia/internal/model"
	"sentia/internal/store"
)

// fakeRedisVecTable pre-creates vec_chunks_vec as a plain stand-in table (store knowledge_test.go
// precedent): IndexEntity only issues rowid-keyed INSERT/DELETE against it, both satisfiable by a
// regular table, so the redis-keys endpoints' index side effects are testable without vec0.
func fakeRedisVecTable(t *testing.T, st *store.Store) {
	t.Helper()
	if err := st.DB().Exec(`CREATE TABLE app_chat_vec_chunks_vec (rowid INTEGER PRIMARY KEY, embedding BLOB)`).Error; err != nil {
		t.Fatal(err)
	}
}

// redisKeyIndexedApp is designTestApp plus an injected stub embedder and the fake vector table, so
// create/PUT/reject index writes and removals land in vec_chunks and are assertable.
func redisKeyIndexedApp(t *testing.T) (*Server, *store.Store, *fiber.App, string) {
	t.Helper()
	s, st, app, token := designTestApp(t)
	fakeRedisVecTable(t, st)
	st.SetEmbedder(&stubRembedEmbedder{version: "rembed:rk-test"})
	return s, st, app, token
}

// redisKeyChunks reads the vector-index rows of one redis_key entity.
func redisKeyChunks(t *testing.T, st *store.Store, entityID int64) []model.VecChunk {
	t.Helper()
	out := []model.VecChunk{}
	if err := st.DB().Where("entity_type = ? AND entity_id = ?", "redis_key", entityID).Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// chunkText joins a chunk list into one string for content assertions.
func chunkText(chunks []model.VecChunk) string {
	parts := make([]string, len(chunks))
	for i, c := range chunks {
		parts[i] = c.Title + " " + c.ChunkText
	}
	return strings.Join(parts, "\n")
}

// TestRedisKeyConfirmDraftToConfirmed: confirm flips draft -> confirmed, the DEFINES(repo->redis_key)
// edge lands in the graph (legacy USES preserved); re-confirming an already-confirmed row is an
// idempotent success (no error, status unchanged); audit design.confirm on entity redis_key.
func TestRedisKeyConfirmDraftToConfirmed(t *testing.T) {
	s, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	draft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "order:{id}:cart", Source: "ai"}
	_, action, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draft)
	if err != nil || action != store.UpsertActionCreated {
		t.Fatalf("UpsertDesignDraft = %q, %v (want created)", action, err)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("draft redis_key must not be in the graph before confirm")
	}

	code, raw := designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", draft.ID), nil)
	if code != 200 {
		t.Fatalf("confirm code=%d raw=%s", code, raw)
	}
	got, err := st.GetDesign(store.DesignKindRedisKey, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if k, ok := got.(*model.RedisKeyDesign); !ok || k.Status != "confirmed" {
		t.Fatalf("after confirm status=%+v (want confirmed)", got)
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, draft.ID, "redis_key") {
		t.Fatal("confirmed redis_key must appear in the repo graph adjacency")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LDefines) {
		t.Fatal("confirm must land the DEFINES(repo->redis_key) edge")
	}
	if !s.G.HasEdge(graph.Key("repo", repoID), graph.Key("redis_key", draft.ID), graph.LUses) {
		t.Fatal("legacy USES(repo->redis_key) edge must be preserved")
	}

	// Idempotent on already-confirmed: second confirm still 200 and the row stays confirmed.
	if code, raw = designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", draft.ID), nil); code != 200 {
		t.Fatalf("re-confirm code=%d raw=%s (want idempotent 200)", code, raw)
	}
	if got, err = st.GetDesign(store.DesignKindRedisKey, draft.ID); err != nil {
		t.Fatal(err)
	}
	if k, _ := got.(*model.RedisKeyDesign); k == nil || k.Status != "confirmed" {
		t.Fatalf("re-confirm must keep status confirmed, got %+v", got)
	}
	if actions := designAuditActions(t, st, "redis_key"); !actions["design.confirm"] {
		t.Errorf("audit missing design.confirm (got %v)", actions)
	}
}

// TestRedisKeyRejectDeletesRowAndIndex: reject hard-deletes the row (store-layer ErrNotFound on
// re-read, repeat reject 404), drops the graph edge via the rebuild, and removes the vector-index
// entry (RemoveIndex side effect, same as the legacy DELETE); audit design.reject.
func TestRedisKeyRejectDeletesRowAndIndex(t *testing.T) {
	s, st, app, token := redisKeyIndexedApp(t)
	repoID := designRepo(t, st)

	// Manual creation via the legacy POST indexes the entity right away.
	code, raw := designReq(t, app, token, "POST", "/api/design/cache", map[string]any{
		"repo_id": repoID, "key_pattern": "session:{token}", "ttl": "1800",
		"value_struct": "string", "serialization": "json", "scenario": "session store",
	})
	if code != 200 {
		t.Fatalf("create code=%d raw=%s", code, raw)
	}
	var created model.RedisKeyDesign
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	if chunks := redisKeyChunks(t, st, created.ID); len(chunks) == 0 {
		t.Fatal("precondition: created key must have an index entry")
	}
	s.G.Refresh()
	if !graphHasDesign(s, repoID, created.ID, "redis_key") {
		t.Fatal("precondition: manual creation is born confirmed and in the graph")
	}

	if code, raw = designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/reject", created.ID), nil); code != 200 {
		t.Fatalf("reject code=%d raw=%s", code, raw)
	}
	if _, err := st.GetDesign(store.DesignKindRedisKey, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("reject must delete the row, GetDesign err=%v", err)
	}
	if chunks := redisKeyChunks(t, st, created.ID); len(chunks) != 0 {
		t.Fatalf("reject must remove the index entry, got %d chunks", len(chunks))
	}
	if code, _ = designReq(t, app, token, "POST", fmt.Sprintf("/api/design/cache/%d/reject", created.ID), nil); code != 404 {
		t.Fatalf("repeat reject code=%d (want 404)", code)
	}
	s.G.Refresh()
	if graphHasDesign(s, repoID, created.ID, "redis_key") {
		t.Fatal("reject must remove the graph edge via the rebuild")
	}
	if actions := designAuditActions(t, st, "redis_key"); !actions["design.reject"] {
		t.Errorf("audit missing design.reject (got %v)", actions)
	}
}

// TestRedisKeyPutEditsFieldsAndSyncsIndex: PUT full-replaces the content fields (ttl/value_struct/
// serialization/scenario/feature_id), keeps status/source and the natural key (repo_id, key_pattern)
// untouched (same immutability as the generic designs), and re-syncs the vector index entry to the
// new content; audit design.update.
func TestRedisKeyPutEditsFieldsAndSyncsIndex(t *testing.T) {
	_, st, app, token := redisKeyIndexedApp(t)
	repoID := designRepo(t, st)

	code, raw := designReq(t, app, token, "POST", "/api/design/cache", map[string]any{
		"repo_id": repoID, "key_pattern": "order:{id}:status", "ttl": "3600",
		"value_struct": "hash", "serialization": "json", "scenario": "status cache",
	})
	if code != 200 {
		t.Fatalf("create code=%d raw=%s", code, raw)
	}
	var created model.RedisKeyDesign
	if err := json.Unmarshal([]byte(raw), &created); err != nil {
		t.Fatal(err)
	}
	if txt := chunkText(redisKeyChunks(t, st, created.ID)); !strings.Contains(txt, "ttl=3600") {
		t.Fatalf("precondition: index must carry the created content, got %q", txt)
	}

	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/design/cache/%d", created.ID), map[string]any{
		"repo_id": repoID, "key_pattern": "order:{id}:status", "ttl": "60",
		"value_struct": "string", "serialization": "msgpack", "scenario": "edited scenario", "feature_id": 7,
	})
	if code != 200 {
		t.Fatalf("PUT code=%d raw=%s", code, raw)
	}
	got, err := st.GetDesign(store.DesignKindRedisKey, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	k, ok := got.(*model.RedisKeyDesign)
	if !ok {
		t.Fatalf("GetDesign returned %T", got)
	}
	if k.TTL != "60" || k.ValueStruct != "string" || k.Serialization != "msgpack" || k.Scenario != "edited scenario" || k.FeatureID != 7 {
		t.Fatalf("PUT must replace content fields, got %+v", k)
	}
	// status/source and the natural key stay untouched (same contract as the generic designs)
	if k.Status != "confirmed" || k.Source != "manual" || k.KeyPattern != "order:{id}:status" || k.RepoID != repoID {
		t.Fatalf("PUT must keep status/source/natural key, got %+v", k)
	}

	txt := chunkText(redisKeyChunks(t, st, created.ID))
	if !strings.Contains(txt, "ttl=60") || !strings.Contains(txt, "edited scenario") {
		t.Fatalf("index must be re-synced to the edited content, got %q", txt)
	}
	if strings.Contains(txt, "ttl=3600") || strings.Contains(txt, "status cache") {
		t.Fatalf("stale index content must be replaced, got %q", txt)
	}

	// Natural-key edits are ignored (immutable like the database design name): a differing
	// key_pattern in the body neither renames the row nor corrupts the index.
	code, raw = designReq(t, app, token, "PUT", fmt.Sprintf("/api/design/cache/%d", created.ID), map[string]any{
		"repo_id": repoID, "key_pattern": "renamed:*", "ttl": "60",
		"value_struct": "string", "serialization": "msgpack", "scenario": "edited scenario",
	})
	if code != 200 {
		t.Fatalf("PUT with differing key_pattern code=%d raw=%s", code, raw)
	}
	if got, err = st.GetDesign(store.DesignKindRedisKey, created.ID); err != nil {
		t.Fatal(err)
	}
	if k, _ = got.(*model.RedisKeyDesign); k == nil || k.KeyPattern != "order:{id}:status" {
		t.Fatalf("key_pattern must stay immutable, got %+v", got)
	}
	if txt = chunkText(redisKeyChunks(t, st, created.ID)); !strings.Contains(txt, "order:{id}:status") {
		t.Fatalf("index title must keep the persisted key pattern, got %q", txt)
	}
	if actions := designAuditActions(t, st, "redis_key"); !actions["design.update"] {
		t.Errorf("audit missing design.update (got %v)", actions)
	}
}

// TestRedisKeyEndpointNotFoundAndBadBody: all three endpoints 404 on a missing id (DESIGN_NOT_FOUND,
// same code as the generic design family) and PUT 400s on a malformed body.
func TestRedisKeyEndpointNotFoundAndBadBody(t *testing.T) {
	_, st, app, token := designTestApp(t)
	repoID := designRepo(t, st)

	for _, tc := range []struct{ method, path string }{
		{"PUT", "/api/design/cache/9999"},
		{"POST", "/api/design/cache/9999/confirm"},
		{"POST", "/api/design/cache/9999/reject"},
	} {
		if code, raw := designReq(t, app, token, tc.method, tc.path, map[string]any{"repo_id": repoID}); code != 404 || !strings.Contains(raw, "DESIGN_NOT_FOUND") {
			t.Fatalf("%s %s code=%d raw=%s (want 404 DESIGN_NOT_FOUND)", tc.method, tc.path, code, raw)
		}
	}
	// Malformed JSON body -> 400 VALIDATION_INVALID_BODY (bodyErr precedent). Needs an existing
	// row: the 404 pre-check runs before body parsing.
	draft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "badbody:{id}", Source: "ai"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draft); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("PUT", fmt.Sprintf("/api/design/cache/%d", draft.ID), strings.NewReader("{not-json"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := app.Test(req, 10000)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 400 || !strings.Contains(string(raw), "VALIDATION_INVALID_BODY") {
		t.Fatalf("malformed PUT code=%d raw=%s (want 400 VALIDATION_INVALID_BODY)", resp.StatusCode, raw)
	}
}

// TestRedisKeyWriteRequiresPermission: a user without entity:write (product group, matrix denies,
// not a project member) gets 403 on all three endpoints and the denial leaves an rbac.denied audit.
func TestRedisKeyWriteRequiresPermission(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	viewer, err := st.CreateUser("rkviewer@test.local", "rkviewer", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	vt, err := st.CreateSession(viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	repoID := designRepo(t, st)
	draft := &model.RedisKeyDesign{RepoID: repoID, KeyPattern: "noperm:{id}", Source: "ai"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draft); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		method, path string
		body         map[string]any
	}{
		{"PUT", fmt.Sprintf("/api/design/cache/%d", draft.ID), map[string]any{
			"repo_id": repoID, "key_pattern": "noperm:{id}", "ttl": "60",
		}},
		{"POST", fmt.Sprintf("/api/design/cache/%d/confirm", draft.ID), nil},
		{"POST", fmt.Sprintf("/api/design/cache/%d/reject", draft.ID), nil},
	} {
		if code, raw := designReq(t, app, vt, tc.method, tc.path, tc.body); code != 403 {
			t.Fatalf("%s %s code=%d raw=%s (want 403)", tc.method, tc.path, code, raw)
		}
	}
	denied := false
	logs, err := st.ListAudit(store.AuditFilter{EntityType: "action"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Action == "rbac.denied" && strings.Contains(l.Detail, "entity:write") {
			denied = true
		}
	}
	if !denied {
		t.Error("403 denials must leave an rbac.denied audit")
	}
	// The draft is untouched by the denied calls.
	if got, err := st.GetDesign(store.DesignKindRedisKey, draft.ID); err != nil {
		t.Fatal(err)
	} else if k, _ := got.(*model.RedisKeyDesign); k == nil || k.Status != "draft" {
		t.Fatalf("denied calls must not mutate the row, got %+v", got)
	}
}

// TestRedisKeyProjectOverlayEnforced (mirrors TestDesignPutRejectsRepoMove): an overlay-only writer
// (product group, global entity:write denied, maintainer of project A) may edit/confirm project A's
// redis keys, is denied on project B's rows (PUT/confirm/reject 403), and cannot move a row into a
// repo of project B via PUT (400; repo ownership is immutable).
func TestRedisKeyProjectOverlayEnforced(t *testing.T) {
	_, st, app, _ := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	pa := &model.Project{Name: "rk-proj-a"}
	if err := st.CreateProject(pa); err != nil {
		t.Fatal(err)
	}
	pb := &model.Project{Name: "rk-proj-b"}
	if err := st.CreateProject(pb); err != nil {
		t.Fatal(err)
	}
	repoA := &model.Repo{ProjectID: pa.ID, Name: "rk-svc-a", URL: t.TempDir()}
	if err := st.CreateRepo(repoA, ""); err != nil {
		t.Fatal(err)
	}
	repoB := &model.Repo{ProjectID: pb.ID, Name: "rk-svc-b", URL: t.TempDir()}
	if err := st.CreateRepo(repoB, ""); err != nil {
		t.Fatal(err)
	}
	writer, err := st.CreateUser("rkmaintainer-a@test.local", "rkmaintainer-a", "pass123", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProjectMember(pa.ID, writer.ID, "maintainer"); err != nil {
		t.Fatal(err)
	}
	wt, err := st.CreateSession(writer.ID)
	if err != nil {
		t.Fatal(err)
	}

	draftA := &model.RedisKeyDesign{RepoID: repoA.ID, KeyPattern: "cache:user:{id}", Source: "ai"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draftA); err != nil {
		t.Fatal(err)
	}
	draftB := &model.RedisKeyDesign{RepoID: repoB.ID, KeyPattern: "b:queue", Source: "ai"}
	if _, _, err := st.UpsertDesignDraft(store.DesignKindRedisKey, draftB); err != nil {
		t.Fatal(err)
	}

	// Overlay writer may edit and confirm its own project's rows.
	code, raw := designReq(t, app, wt, "PUT", fmt.Sprintf("/api/design/cache/%d", draftA.ID), map[string]any{
		"repo_id": repoA.ID, "key_pattern": "cache:user:{id}", "ttl": "900", "scenario": "overlay edit",
	})
	if code != 200 {
		t.Fatalf("overlay writer PUT own project code=%d raw=%s", code, raw)
	}
	if code, raw = designReq(t, app, wt, "POST", fmt.Sprintf("/api/design/cache/%d/confirm", draftA.ID), nil); code != 200 {
		t.Fatalf("overlay writer confirm own project code=%d raw=%s", code, raw)
	}

	// Project B rows are denied for the overlay writer.
	for _, tc := range []struct {
		method, path string
		body         map[string]any
	}{
		{"PUT", fmt.Sprintf("/api/design/cache/%d", draftB.ID), map[string]any{
			"repo_id": repoB.ID, "key_pattern": "b:queue", "ttl": "60",
		}},
		{"POST", fmt.Sprintf("/api/design/cache/%d/confirm", draftB.ID), nil},
		{"POST", fmt.Sprintf("/api/design/cache/%d/reject", draftB.ID), nil},
	} {
		if code, raw = designReq(t, app, wt, tc.method, tc.path, tc.body); code != 403 {
			t.Fatalf("overlay writer %s %s code=%d raw=%s (want 403)", tc.method, tc.path, code, raw)
		}
	}

	// Moving repo ownership to project B is rejected (400) even though the row is in project A.
	if code, raw = designReq(t, app, wt, "PUT", fmt.Sprintf("/api/design/cache/%d", draftA.ID), map[string]any{
		"repo_id": repoB.ID, "key_pattern": "cache:user:{id}", "ttl": "900",
	}); code != 400 {
		t.Fatalf("PUT moving repo to project B code=%d raw=%s (want 400)", code, raw)
	}
	if got, err := st.GetDesign(store.DesignKindRedisKey, draftA.ID); err != nil {
		t.Fatal(err)
	} else if k, _ := got.(*model.RedisKeyDesign); k == nil || k.RepoID != repoA.ID {
		t.Fatalf("row must stay in repo A, got %+v", got)
	}
}
