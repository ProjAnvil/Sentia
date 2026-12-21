// watch_handlers_test.go: workflow followers see changes and comment on node details,
// but cannot perform workflow actions or manage other followers.
package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/model"
)

func TestWorkflowWatchersReadOnlyWithComments(t *testing.T) {
	_, st, app, admin := designTestApp(t)
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Key: "P2201", Name: "watch-project"}
	if err := st.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: p.ID, Title: "watch-feature", Description: "d"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	mk := func(email string, groups []string, member bool) *model.User {
		u, err := st.CreateUser(email, email, "pass123", false, groups, model.CredentialStateNormal)
		if err != nil {
			t.Fatal(err)
		}
		if member {
			if err := st.SetProjectMember(p.ID, u.ID, "member"); err != nil {
				t.Fatal(err)
			}
		}
		return u
	}
	initiator := mk("watch-initiator@test.local", []string{"development"}, true)
	approver := mk("watch-approver@test.local", []string{"architect"}, true)
	follower := mk("watch-follower@test.local", nil, false)
	other := mk("watch-other@test.local", nil, false)
	stranger := mk("watch-stranger@test.local", nil, false)

	run, err := st.CreateRun(f.ID, 0, initiator.Name)
	if err != nil {
		t.Fatal(err)
	}
	// Audit records are the participant ledger (start + gate decision).
	st.Audit(initiator.ID, initiator.Name, "workflow.start", "workflow_run", run.ID, "feature")
	st.Audit(approver.ID, approver.Name, "gate.approve", "workflow_run", run.ID, "B1 pass")
	// CreateRun seeds all B1-B8 nodes as pending; set the two statuses used here.
	if err := st.DB().Model(&model.WorkflowNode{}).
		Where("run_id = ? AND node_id = ?", run.ID, "B1").
		Updates(map[string]any{"status": "done", "title": "parse", "gate_role": "product"}).Error; err != nil {
		t.Fatal(err)
	}

	initTok := workflowSession(t, st, initiator.ID)
	approvTok := workflowSession(t, st, approver.ID)
	followTok := workflowSession(t, st, follower.ID)
	otherTok := workflowSession(t, st, other.ID)
	strangerTok := workflowSession(t, st, stranger.ID)
	base := fmt.Sprintf("/api/watch/runs/%d", run.ID)

	// A participant adds a follower.
	code, raw := designReq(t, app, initTok, "POST", base+"/watchers", map[string]any{"user_id": follower.ID})
	if code != fiber.StatusOK {
		t.Fatalf("add follower = %d %s", code, raw)
	}
	// The gate approver is also a participant.
	code, raw = designReq(t, app, approvTok, "GET", base+"/candidates", nil)
	if code != fiber.StatusOK {
		t.Fatalf("approver candidates = %d %s", code, raw)
	}

	// The follower sees the run list and the change feed, even without feature:read.
	code, raw = designReq(t, app, followTok, "GET", "/api/watch/runs", nil)
	if code != fiber.StatusOK {
		t.Fatalf("follower run list = %d %s", code, raw)
	}
	var runs []map[string]any
	if err := json.Unmarshal([]byte(raw), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0]["run_id"] != float64(run.ID) {
		t.Fatalf("follower run list = %v, want only this run", runs)
	}
	code, raw = designReq(t, app, followTok, "GET", base, nil)
	if code != fiber.StatusOK {
		t.Fatalf("follower detail = %d %s", code, raw)
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(raw), &detail); err != nil {
		t.Fatal(err)
	}
	nodes, _ := detail["nodes"].([]any)
	if len(nodes) != 8 {
		t.Fatalf("detail nodes = %d, want 8 (B1-B8)", len(nodes))
	}
	commentable := map[string]bool{}
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		id, _ := n["node_id"].(string)
		commentable[id], _ = n["can_comment"].(bool)
	}
	if !commentable["B1"] || commentable["B2"] {
		t.Fatalf("can_comment flags = %v, want B1 true and B2 false", commentable)
	}
	if detail["permissions"].(map[string]any)["can_manage_watchers"] != false {
		t.Fatalf("follower can manage watchers: %v", detail["permissions"])
	}
	if len(detail["events"].([]any)) < 3 {
		t.Fatalf("change feed missing start/decision/add events: %v", detail["events"])
	}

	// Follower cannot manage followers or run workflow actions.
	for _, tc := range []struct{ method, path string; body any }{
		{"GET", base + "/candidates", nil},
		{"POST", base + "/watchers", map[string]any{"user_id": other.ID}},
		{"DELETE", base + fmt.Sprintf("/watchers/%d", follower.ID), nil},
		{"POST", fmt.Sprintf("/api/runs/%d/nodes/B1/rerun", run.ID), nil},
		{"GET", fmt.Sprintf("/api/runs/%d", run.ID), nil},
	} {
		code, raw := designReq(t, app, followTok, tc.method, tc.path, tc.body)
		if code != fiber.StatusForbidden {
			t.Fatalf("follower %s %s = %d %s, want 403", tc.method, tc.path, code, raw)
		}
	}
	// An unrelated user gets no watch access.
	if code, raw := designReq(t, app, strangerTok, "GET", base, nil); code != fiber.StatusForbidden {
		t.Fatalf("stranger detail = %d %s, want 403", code, raw)
	}

	// Follower comments on a node detail that allows comments.
	commentPath := base + "/nodes/B1/comments"
	code, raw = designReq(t, app, followTok, "POST", commentPath, map[string]any{"body": "watch note"})
	if code != fiber.StatusOK {
		t.Fatalf("follower comment = %d %s", code, raw)
	}
	code, raw = designReq(t, app, followTok, "GET", commentPath, nil)
	if code != fiber.StatusOK {
		t.Fatalf("comment list = %d %s", code, raw)
	}
	var comments []map[string]any
	if err := json.Unmarshal([]byte(raw), &comments); err != nil {
		t.Fatal(err)
	}
	if len(comments) != 1 || comments[0]["body"] != "watch note" {
		t.Fatalf("comments = %v", comments)
	}
	// Pending nodes hold no detail yet. A rejected write must not store a row or audit.
	if code, raw := designReq(t, app, followTok, "POST", base+"/nodes/B2/comments",
		map[string]any{"body": "early"}); code == fiber.StatusOK {
		t.Fatalf("follower commented on a pending node: %s", raw)
	}
	if code, raw := designReq(t, app, followTok, "POST", base+"/nodes/ZZ/comments",
		map[string]any{"body": "orphan"}); code != fiber.StatusNotFound {
		t.Fatalf("comment on missing node = %d %s, want 404", code, raw)
	}
	var stored int64
	if err := st.DB().Model(&model.WorkflowNodeComment{}).Count(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored != 1 {
		t.Fatalf("stored comments = %d, want 1 (valid comment only)", stored)
	}
	var commentAudits int64
	if err := st.DB().Model(&model.AuditLog{}).
		Where("action = ?", "workflow.node.comment").Count(&commentAudits).Error; err != nil {
		t.Fatal(err)
	}
	if commentAudits != 1 {
		t.Fatalf("comment audits = %d, want 1", commentAudits)
	}
	if code, raw := designReq(t, app, followTok, "GET", "/api/watch/runs/999999", nil); code != fiber.StatusNotFound {
		t.Fatalf("missing run detail = %d %s, want 404", code, raw)
	}

	// Menu reaches a follower without feature:read.
	code, raw = designReq(t, app, followTok, "GET", "/api/menus", nil)
	if code != fiber.StatusOK {
		t.Fatalf("menus = %d %s", code, raw)
	}
	if !strings.Contains(raw, "watched-workflows") {
		t.Fatalf("follower menu lacks watched-workflows: %s", raw)
	}

	// Participant removes the follower; its access ends immediately.
	code, raw = designReq(t, app, approvTok, "DELETE", base+fmt.Sprintf("/watchers/%d", follower.ID), nil)
	if code != fiber.StatusOK {
		t.Fatalf("remove follower = %d %s", code, raw)
	}
	if code, raw := designReq(t, app, followTok, "GET", base, nil); code != fiber.StatusForbidden {
		t.Fatalf("removed follower detail = %d %s, want 403", code, raw)
	}
	// Admin keeps the org-wide watch surface working.
	if code, raw := designReq(t, app, admin, "GET", base, nil); code != fiber.StatusOK {
		t.Fatalf("admin detail = %d %s", code, raw)
	}
	_ = otherTok
}
