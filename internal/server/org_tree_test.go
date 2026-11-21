// org_tree_test.go: the org-tree endpoints (org-chart spec 2026-11-20) — node
// lifecycle guards (cycle/depth/RDN name/children), membership edges (multi-identity
// cap, lead flags, idempotent attach), RBAC split (reads feature:read, writes
// org:write), the users-list filters, and the one-time seed backfill. OpenPlain
// store under t.TempDir, no network, no vec0 (see designTestApp).
package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"

	"github.com/gofiber/fiber/v2"
)

// orgErrCode parses an error envelope body into its code.
func orgErrCode(t *testing.T, raw string) string {
	t.Helper()
	var eb struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(raw), &eb); err != nil || eb.Code == "" || eb.Code == "OK" {
		t.Fatalf("expected an error envelope with a code, got %s", raw)
	}
	return eb.Code
}

// orgNode is the API node shape (id + name for wiring, members/counts for asserts).
type orgNode struct {
	ID               int64             `json:"id"`
	Name             string            `json:"name"`
	ParentID         int64             `json:"parent_id"`
	Type             string            `json:"type"`
	MemberCount      int               `json:"member_count"`
	LeadCount        int               `json:"lead_count"`
	Members          []store.OrgMember `json:"members"`
	MembersTruncated bool              `json:"members_truncated"`
	Children         []orgNode         `json:"children"`
}

func orgCreate(t *testing.T, app *fiber.App, token, name string, parent int64, typ string) orgNode {
	t.Helper()
	if typ == "" {
		typ = model.OrgNodeTypeDepartment
	}
	code, raw := designReq(t, app, token, "POST", "/api/org/nodes",
		map[string]any{"name": name, "parent_id": parent, "type": typ})
	if code != 200 {
		t.Fatalf("create node %s: status %d: %s", name, code, raw)
	}
	var n orgNode
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(raw)), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

func orgTree(t *testing.T, app *fiber.App, token string, withMembers bool) []orgNode {
	t.Helper()
	p := "/api/org/tree"
	if withMembers {
		p += "?with_members=1"
	}
	code, raw := designReq(t, app, token, "GET", p, nil)
	if code != 200 {
		t.Fatalf("GET tree: status %d: %s", code, raw)
	}
	var roots []orgNode
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(raw)), &roots); err != nil {
		t.Fatal(err)
	}
	return roots
}

// orgFind walks the tree depth-first for a node by id.
func orgFind(nodes []orgNode, id int64) *orgNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
		if n := orgFind(nodes[i].Children, id); n != nil {
			return n
		}
	}
	return nil
}

func TestOrgNodeLifecycleAndGuards(t *testing.T) {
	_, _, app, token := designTestApp(t)

	// A -> B -> C chain, departments.
	a := orgCreate(t, app, token, "HQ", 0, "")
	b := orgCreate(t, app, token, "Platform", a.ID, "")
	c := orgCreate(t, app, token, "Backend", b.ID, "")
	if a.ParentID != 0 || b.ParentID != a.ID || c.ParentID != b.ID {
		t.Fatalf("chain wiring wrong: a=%d b.parent=%d c.parent=%d", a.ID, b.ParentID, c.ParentID)
	}
	if a.Type != model.OrgNodeTypeDepartment {
		t.Fatalf("default type = %s, want department", a.Type)
	}

	// RDN semantics: duplicate sibling name rejected, distinct parent accepted.
	if code, raw := designReq(t, app, token, "POST", "/api/org/nodes", map[string]any{"name": "Backend", "parent_id": b.ID}); code != 409 || orgErrCode(t, raw) != "ORG_NODE_DUPLICATE_NAME" {
		t.Fatalf("duplicate sibling: status %d body %s", code, raw)
	}
	orgCreate(t, app, token, "Backend", c.ID, "") // same name under another parent is fine

	// Delete with children is blocked; emptying the subtree unblocks it.
	if code, raw := designReq(t, app, token, "DELETE", fmt.Sprintf("/api/org/nodes/%d", b.ID), nil); code != 409 || orgErrCode(t, raw) != "ORG_NODE_HAS_CHILDREN" {
		t.Fatalf("delete with children: status %d body %s", code, raw)
	}

	// Move: re-parenting C under A succeeds; moving A under its own descendant fails.
	if code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d", c.ID), map[string]any{"parent_id": a.ID}); code != 200 {
		t.Fatalf("move C under A: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d", a.ID), map[string]any{"parent_id": c.ID}); code != 409 || orgErrCode(t, raw) != "ORG_NODE_CYCLE" {
		t.Fatalf("move under own descendant: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d", a.ID), map[string]any{"parent_id": a.ID}); code != 409 || orgErrCode(t, raw) != "ORG_NODE_CYCLE" {
		t.Fatalf("move under self: status %d body %s", code, raw)
	}

	// Depth cap: 10 levels build, the 11th is rejected.
	parent := a.ID
	for i := 0; i < 9; i++ { // a=level 1, L0..L8 reach level 10
		n := orgCreate(t, app, token, fmt.Sprintf("L%d", i), parent, "")
		parent = n.ID
	}
	if code, raw := designReq(t, app, token, "POST", "/api/org/nodes", map[string]any{"name": "L-deep", "parent_id": parent}); code != 400 || orgErrCode(t, raw) != "ORG_NODE_DEPTH_EXCEEDED" {
		t.Fatalf("depth cap: status %d body %s", code, raw)
	}

	// Unknown node / user ids.
	if code, raw := designReq(t, app, token, "PUT", "/api/org/nodes/9999/members/1", nil); code != 404 || orgErrCode(t, raw) != "ORG_NODE_NOT_FOUND" {
		t.Fatalf("unknown node attach: status %d body %s", code, raw)
	}

	// Delete an empty node succeeds.
	empty := orgCreate(t, app, token, "Temp", 0, "")
	if code, raw := designReq(t, app, token, "DELETE", fmt.Sprintf("/api/org/nodes/%d", empty.ID), nil); code != 200 {
		t.Fatalf("delete empty node: status %d body %s", code, raw)
	}
}

func TestOrgMembershipAndLeads(t *testing.T) {
	_, st, app, token := designTestApp(t)
	admin, err := st.GetUser(1)
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser("member@test.local", "member", "pass123", false, []string{"development"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetMatrix("development", "feature:read", true); err != nil {
		t.Fatal(err)
	}
	memberToken, err := st.CreateSession(member.ID)
	if err != nil {
		t.Fatal(err)
	}

	a := orgCreate(t, app, token, "HQ", 0, "")
	c := orgCreate(t, app, token, "QA", 0, "")

	// RBAC split: member reads (feature:read via development), writes denied.
	if code, raw := designReq(t, app, memberToken, "GET", "/api/org/tree", nil); code != 200 {
		t.Fatalf("member GET tree: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, memberToken, "POST", "/api/org/nodes", map[string]any{"name": "X", "parent_id": 0}); code != 403 || orgErrCode(t, raw) != "PERM_DENIED" {
		t.Fatalf("member create node: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, memberToken, "PUT", fmt.Sprintf("/api/org/nodes/%d/members/%d", a.ID, member.ID), nil); code != 403 {
		t.Fatalf("member attach: status %d body %s", code, raw)
	}

	// Multi-identity: member lands on HQ and QA; re-dropping on HQ is idempotent.
	attach := func(node, uid int64) (int, string) {
		return designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d/members/%d", node, uid), nil)
	}
	if code, raw := attach(a.ID, member.ID); code != 200 {
		t.Fatalf("attach HQ: status %d body %s", code, raw)
	}
	if code, raw := attach(c.ID, member.ID); code != 200 {
		t.Fatalf("attach QA: status %d body %s", code, raw)
	}
	if code, raw := attach(a.ID, member.ID); code != 200 {
		t.Fatalf("re-attach HQ: status %d body %s", code, raw)
	}

	// Lead flags: two leads on HQ (member + admin — attach first, lead needs the
	// membership row), member is lead on QA.
	if code, raw := attach(a.ID, admin.ID); code != 200 {
		t.Fatalf("attach admin to HQ: status %d body %s", code, raw)
	}
	lead := func(node, uid int64, on bool) (int, string) {
		return designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d/members/%d/lead", node, uid), map[string]any{"is_lead": on})
	}
	if code, raw := lead(a.ID, member.ID, true); code != 200 {
		t.Fatalf("lead member on HQ: status %d body %s", code, raw)
	}
	if code, raw := lead(a.ID, admin.ID, true); code != 200 {
		t.Fatalf("lead admin on HQ: status %d body %s", code, raw)
	}
	if code, raw := lead(c.ID, member.ID, true); code != 200 {
		t.Fatalf("lead member on QA: status %d body %s", code, raw)
	}
	// Lead without membership is a 409.
	orphan := orgCreate(t, app, token, "Ops", 0, "")
	if code, raw := lead(orphan.ID, member.ID, true); code != 409 || orgErrCode(t, raw) != "ORG_ATTACHMENT_REQUIRED" {
		t.Fatalf("lead without membership: status %d body %s", code, raw)
	}

	// Tree shape: counts + embedded members with lead flags.
	roots := orgTree(t, app, token, true)
	hq := orgFind(roots, a.ID)
	if hq == nil || hq.MemberCount != 2 || hq.LeadCount != 2 {
		t.Fatalf("HQ counts wrong: %+v", hq)
	}
	qa := orgFind(roots, c.ID)
	if qa == nil || qa.MemberCount != 1 || qa.LeadCount != 1 {
		t.Fatalf("QA counts wrong: %+v", qa)
	}

	// Detach from HQ keeps the QA identity and clears only HQ's lead.
	if code, raw := designReq(t, app, token, "DELETE", fmt.Sprintf("/api/org/nodes/%d/members/%d", a.ID, member.ID), nil); code != 200 {
		t.Fatalf("detach HQ: status %d body %s", code, raw)
	}
	roots = orgTree(t, app, token, true)
	if hq = orgFind(roots, a.ID); hq.MemberCount != 1 || hq.LeadCount != 1 {
		t.Fatalf("HQ after detach: %+v", hq)
	}
	if qa = orgFind(roots, c.ID); qa.MemberCount != 1 || qa.LeadCount != 1 {
		t.Fatalf("QA must be untouched by the HQ detach: %+v", qa)
	}

	// Node members pagination endpoint.
	code, raw := designReq(t, app, token, "GET", fmt.Sprintf("/api/org/nodes/%d/members?limit=10&offset=0", c.ID), nil)
	if code != 200 {
		t.Fatalf("node members: status %d body %s", code, raw)
	}
	var page struct {
		Items []store.OrgMember `json:"items"`
		Total int64             `json:"total"`
	}
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(raw)), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || !page.Items[0].IsLead {
		t.Fatalf("QA members page wrong: %+v", page)
	}

	// Deleting a memberless-only node cascades its edges.
	if code, raw := designReq(t, app, token, "DELETE", fmt.Sprintf("/api/org/nodes/%d", c.ID), nil); code != 200 {
		t.Fatalf("delete QA: status %d body %s", code, raw)
	}
	roots = orgTree(t, app, token, false)
	if orgFind(roots, c.ID) != nil {
		t.Fatal("QA must be gone")
	}

	// Users-list filters (left pane): search by name, node filter, lead filter.
	code, raw = designReq(t, app, token, "GET", "/api/users?search=member", nil)
	if code != 200 {
		t.Fatalf("users search: status %d body %s", code, raw)
	}
	var users []store.UserWithGroups
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(raw)), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].ID != member.ID {
		t.Fatalf("search=member should hit exactly the member: %+v", users)
	}
	code, raw = designReq(t, app, token, "GET", fmt.Sprintf("/api/users?node_id=%d", a.ID), nil)
	if code != 200 {
		t.Fatalf("users node filter: status %d body %s", code, raw)
	}
	users = nil
	if err := json.Unmarshal([]byte(unwrapAPIEnvelope(raw)), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].ID != admin.ID { // member detached above
		t.Fatalf("node filter should list only admin: %+v", users)
	}
}

func TestOrgIdentityCap(t *testing.T) {
	_, st, app, token := designTestApp(t)
	member, err := st.CreateUser("cap@test.local", "cap", "pass123", false, nil, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < store.OrgMaxIdentities; i++ {
		n := orgCreate(t, app, token, fmt.Sprintf("N%d", i), 0, model.OrgNodeTypeGroup)
		if code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d/members/%d", n.ID, member.ID), nil); code != 200 {
			t.Fatalf("attach %d: status %d body %s", i, code, raw)
		}
	}
	over := orgCreate(t, app, token, "Over", 0, model.OrgNodeTypeGroup)
	if code, raw := designReq(t, app, token, "PUT", fmt.Sprintf("/api/org/nodes/%d/members/%d", over.ID, member.ID), nil); code != 409 || orgErrCode(t, raw) != "ORG_MEMBERSHIP_LIMIT" {
		t.Fatalf("identity cap: status %d body %s", code, raw)
	}
}

// TestOrgSeedBackfill: the one-time Seed copy — six top-level group nodes + the
// user_groups snapshot as memberships; a second Seed run changes nothing.
func TestOrgSeedBackfill(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenPlain(dir+"/orgseed.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.SeedGroupsOnly(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser("seeded@test.local", "seeded", "pass123", false, []string{"product"}, model.CredentialStateNormal); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	roots, err := st.OrgTree(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != len(model.BuiltinGroups) {
		t.Fatalf("seed roots = %d, want %d", len(roots), len(model.BuiltinGroups))
	}
	var product *store.OrgTreeNode
	for i := range roots {
		if roots[i].Name == "Product" {
			product = roots[i]
		}
	}
	if product == nil || product.Type != model.OrgNodeTypeGroup || product.MemberCount != 1 || len(product.Members) != 1 || product.Members[0].Email != "seeded@test.local" {
		t.Fatalf("Product node after seed: %+v", product)
	}
	// Second run is inert: rename a node, re-Seed, the rename survives.
	if _, err := st.OrgNodeUpdate(product.ID, strPtr("Renamed"), nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	roots, _ = st.OrgTree(false)
	for i := range roots {
		if roots[i].ID == product.ID && roots[i].Name != "Renamed" {
			t.Fatalf("second Seed overwrote the admin rename: %+v", roots[i])
		}
	}
}

func strPtr(s string) *string { return &s }

// TestOrgTreeProjectAdminReadOnly pins the 2026-11-21 org-menu ruling: the standalone
// /org page is visible to admin + project_admin (menu RequiredAction material:write),
// so a padmin with material:write but NO feature:read must still read the tree through
// the read-gate OR whitelist — while every write stays org:write and the users catalog
// (the admin-only members pane data source) stays behind feature:read.
func TestOrgTreeProjectAdminReadOnly(t *testing.T) {
	_, st, app, token := designTestApp(t)
	if err := st.SeedMenuRegistryOnly(); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMatrix("project_admin", "material:write", true); err != nil {
		t.Fatal(err)
	}
	padmin, err := st.CreateUser("padmin@test.local", "padmin", "pass123", false, []string{"project_admin"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	pToken, err := st.CreateSession(padmin.ID)
	if err != nil {
		t.Fatal(err)
	}
	orgCreate(t, app, token, "HQ", 0, "")

	if code, raw := designReq(t, app, pToken, "GET", "/api/org/tree", nil); code != 200 {
		t.Fatalf("padmin GET tree: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, pToken, "POST", "/api/org/nodes", map[string]any{"name": "X", "parent_id": 0}); code != 403 || orgErrCode(t, raw) != "PERM_DENIED" {
		t.Fatalf("padmin create node: status %d body %s", code, raw)
	}
	if code, raw := designReq(t, app, pToken, "GET", "/api/users", nil); code != 403 {
		t.Fatalf("padmin GET users should stay feature:read-gated: status %d body %s", code, raw)
	}
	// Menu visibility mirrors the ruling: padmin sees the org row, not feature rows.
	menus, err := st.VisibleMenus(padmin)
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, m := range menus {
		has[m.Key] = true
	}
	if !has["org"] {
		t.Fatalf("padmin menus missing org: %v", menus)
	}
	if has["features"] {
		t.Fatalf("padmin menus must not include features: %v", menus)
	}
}
