// policy_test.go: the permission-policy layer (spec §12) — risk-tier defaults,
// override resolution, the deny filter on the model surface, and request_write's
// three states (ask card / allow inline execution / deny refusal).
package agenttools

import (
	"context"
	"strings"
	"testing"

	"sentia/internal/model"
)

func TestPolicyDefaultsAndOverrides(t *testing.T) {
	st, u := fixture(t)
	d := &Deps{St: st, User: u}

	write := entry(t, "sentia_create_feature")
	read := entry(t, "sentia_search_entities")
	if DefaultPolicy(write) != PolicyAsk || PolicyFor(d, write) != PolicyAsk {
		t.Fatal("writes default to ask")
	}
	if DefaultPolicy(read) != PolicyAllow || PolicyFor(d, read) != PolicyAllow {
		t.Fatal("readonly defaults to allow")
	}

	if err := st.SetGlobalToolPolicy("sentia_create_feature", PolicyAllow); err != nil {
		t.Fatal(err)
	}
	if got := PolicyFor(d, write); got != PolicyAllow {
		t.Fatalf("override allow must win, got %s", got)
	}
	if err := st.SetGlobalToolPolicy("sentia_create_feature", PolicyDeny); err != nil {
		t.Fatal(err)
	}
	if got := PolicyFor(d, write); got != PolicyDeny {
		t.Fatalf("override deny must win, got %s", got)
	}
	// Org baseline: the admin policy applies to every chat user.
	other, _ := st.CreateUser("p2@example.com", "P2", "pw", false, []string{"product"}, "")
	if got := PolicyFor(&Deps{St: st, User: other}, write); got != PolicyDeny {
		t.Fatalf("baseline must apply to every user, got %s", got)
	}
	// Reset: the override row disappears, default applies again.
	if err := st.SetGlobalToolPolicy("sentia_create_feature", ""); err != nil {
		t.Fatal(err)
	}
	if got := PolicyFor(d, write); got != PolicyAsk {
		t.Fatalf("empty override resets to default, got %s", got)
	}
	// Garbage overrides fall back to the default.
	_ = st.SetGlobalToolPolicy("sentia_create_feature", "yolo")
	if got := PolicyFor(d, write); got != PolicyAsk {
		t.Fatalf("garbage override must fall back, got %s", got)
	}
}

func TestBuildToolsDenyFilter(t *testing.T) {
	st, u := fixture(t)
	has := func(list []string, name string) bool {
		for _, x := range list {
			if x == name {
				return true
			}
		}
		return false
	}
	names := func() []string {
		var out []string
		for _, tl := range BuildTools(Registry(), &Deps{St: st, User: u}, nil) {
			out = append(out, tl.Name())
		}
		return out
	}
	if has(names(), "sentia_create_feature") {
		t.Fatal("writes are never graph tools")
	}
	if !has(names(), "sentia_search_entities") {
		t.Fatal("readonly present by default")
	}
	if err := st.SetGlobalToolPolicy("sentia_search_entities", PolicyDeny); err != nil {
		t.Fatal(err)
	}
	if has(names(), "sentia_search_entities") {
		t.Fatal("denied tool must vanish from the model surface")
	}
	// The request tool itself always stays (its handler enforces per-write policy).
	if !has(names(), "sentia_request_write") {
		t.Fatal("sentia_request_write must stay available")
	}
}

func TestRequestWriteThreeStates(t *testing.T) {
	st, u := fixture(t)
	d := &Deps{St: st, User: u, WritesLeft: intPtr(WriteBudget)}
	req := func() Result {
		res, err := entry(t, "sentia_request_write").Run(context.Background(), d, map[string]any{
			"operation": "sentia_create_feature",
			"args":      map[string]any{"project_key": "P0001", "title": "Policy flow"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// ask (default): confirmation card, nothing executed.
	if err := st.SetGlobalToolPolicy("sentia_create_feature", PolicyAsk); err != nil {
		t.Fatal(err)
	}
	res := req()
	if _, ok := res.Card.(ConfirmCardPayload); !ok {
		t.Fatalf("ask must yield a confirm card: %+v", res)
	}
	var n int64
	st.DB().Model(&model.Feature{}).Where("title = ?", "Policy flow").Count(&n)
	if n != 0 {
		t.Fatal("ask must not execute")
	}

	// allow: inline execution, result content, audited — no card.
	if err := st.SetGlobalToolPolicy("sentia_create_feature", PolicyAllow); err != nil {
		t.Fatal(err)
	}
	res = req()
	if _, isCard := res.Card.(ConfirmCardPayload); isCard {
		t.Fatal("allow must not yield a confirm card")
	}
	if !strings.HasPrefix(res.Content, "EXECUTED (auto-allowed by policy):") || !strings.Contains(res.Content, "feature created") {
		t.Fatalf("allow must execute inline: %q", res.Content)
	}
	st.DB().Model(&model.Feature{}).Where("title = ?", "Policy flow").Count(&n)
	if n != 1 {
		t.Fatalf("allow must create exactly one feature, got %d", n)
	}
	var audits int64
	st.DB().Model(&model.AuditLog{}).Where("action = ? AND via = ?", "agent.feature.create", "agent").Count(&audits)
	if audits != 1 {
		t.Fatalf("inline allow execution must audit, got %d", audits)
	}

	// deny: refusal text, no card, nothing executed.
	if err := st.SetGlobalToolPolicy("sentia_create_feature", PolicyDeny); err != nil {
		t.Fatal(err)
	}
	res = req()
	if !strings.HasPrefix(res.Content, "DISABLED_BY_POLICY:") {
		t.Fatalf("deny must refuse: %q", res.Content)
	}
	st.DB().Model(&model.Feature{}).Where("title = ?", "Policy flow").Count(&n)
	if n != 1 {
		t.Fatalf("deny must not execute (count %d)", n)
	}
}

func intPtr(i int) *int { return &i }
