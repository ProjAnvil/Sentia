// coverage_edges_test.go: edge-case tests for the store's auth lifecycle, template
// versioning and the release-detail key chain (the 2026-11-20 cleanup coverage pass —
// the under-tested paths the hotspot report surfaced, exercising boundaries rather
// than happy-path CRUD).
package store

import (
	"sentia/internal/model"
	"testing"
)

func edgeStore(t *testing.T) *Store {
	t.Helper()
	st, err := OpenPlain(t.TempDir()+"/edges.db", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Seed(); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestUserAuthLifecycleEdges(t *testing.T) {
	st := edgeStore(t)

	// duplicate email is rejected (unique constraint surfaces as an error, not a second row)
	if _, err := st.CreateUser("dup@x.local", "a", "p1", false, []string{"product"}, model.CredentialStateNormal); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser("dup@x.local", "b", "p2", false, []string{"testing"}, model.CredentialStateNormal); err == nil {
		t.Fatal("duplicate email must be rejected")
	}

	// wrong password never authenticates; empty sessions resolve to no user
	u, err := st.GetUserByEmail("dup@x.local")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CheckPassword(u, "wrong"); err == nil {
		t.Fatal("wrong password must not authenticate")
	}
	if su, err := st.UserBySession("no-such-token"); err == nil || su != nil {
		t.Fatalf("unknown session must resolve to nothing, got %+v (%v)", su, err)
	}

	// session roundtrip + delete: a deleted session no longer resolves
	tok, err := st.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if su, err := st.UserBySession(tok); err != nil || su == nil || su.ID != u.ID {
		t.Fatalf("session must resolve its user, got %+v (%v)", su, err)
	}
	if err := st.DeleteSession(tok); err != nil {
		t.Fatal(err)
	}
	if su, _ := st.UserBySession(tok); su != nil {
		t.Fatalf("deleted session must not resolve, got %+v", su)
	}

	// Require denies an action the user's groups lack
	if err := st.Require(u, "llm:write"); err == nil {
		t.Fatal("product user must be denied llm:write")
	}
}

func TestTemplateVersioningEdges(t *testing.T) {
	st := edgeStore(t)
	if err := st.CreateTemplate("Edge Spec", "spec", "v1 body", false, 100); err != nil {
		t.Fatal(err)
	}
	name, _, ver, err := st.DefaultTemplate("spec")
	if err != nil || name != "Spec Default" {
		t.Fatalf("the seeded default must stay default until flipped, got %q v%d (%v)", name, ver, err)
	}

	// content change bumps the version; metadata-only keeps it
	row, err := st.TemplateByNameVersion("Edge Spec", 1)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := st.UpdateTemplate(row.ID, "Edge Spec", "v2 body", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 {
		t.Fatalf("content change must bump to v2, got v%d", updated.Version)
	}
	// metadata-only on the LATEST row (v2's id): name persists, version stays 2
	updated, err = st.UpdateTemplate(updated.ID, "Edge Spec Renamed", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 {
		t.Fatalf("metadata-only change must not bump, got v%d", updated.Version)
	}
	if updated.Name != "Edge Spec Renamed" {
		t.Fatalf("name update must persist, got %q", updated.Name)
	}
}

func TestGetReleaseDetailKeyChainEdges(t *testing.T) {
	st := edgeStore(t)

	// missing release surfaces the not-found error the API maps to 404
	if _, _, _, err := st.GetReleaseDetail(999999); err == nil {
		t.Fatal("missing release must error")
	}

	// keyless chain: creation auto-assigns keys (internal/keys), so blank them the way
	// pre-key-era rows look — the detail must degrade to empty chain keys, no error.
	proj := &model.Project{Name: "edge-proj"}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: proj.ID, Title: "edge-feature"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	_ = st.DB().Exec("UPDATE app_org_projects SET key = '' WHERE id = ?", proj.ID).Error
	_ = st.DB().Exec("UPDATE app_flow_features SET key = '' WHERE id = ?", f.ID).Error
	rel := &model.Release{FeatureID: f.ID, Version: "v0.1", Status: "draft"}
	if err := st.CreateRelease(rel); err != nil {
		t.Fatal(err)
	}
	got, featureKey, projectKey, err := st.GetReleaseDetail(rel.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FeatureTitle != "edge-feature" {
		t.Fatalf("feature title must ride the detail row, got %q", got.FeatureTitle)
	}
	if featureKey != "" || projectKey != "" {
		t.Fatalf("keyless feature must degrade to empty chain keys, got %q/%q", featureKey, projectKey)
	}
}

func TestRunEngineOfLegacyRunsFallBackToLiveSetting(t *testing.T) {
	st := edgeStore(t)
	if err := st.SetGenEngineSetting("spec", GenEngineTemplate); err != nil {
		t.Fatal(err)
	}
	f := &model.Feature{ProjectID: 1, Title: "engine-edge"}
	if err := st.CreateFeature(f); err != nil {
		t.Fatal(err)
	}
	// Legacy shape: a run row without an Engines snapshot (column hand-nulled, as
	// pre-rework rows look) reads the LIVE setting instead.
	run, err := st.CreateRun(f.ID, 0, "edge")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Exec("UPDATE app_flow_runs SET engines = '' WHERE id = ?", run.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := st.RunEngineOf(run.ID, "spec"); got != GenEngineTemplate {
		t.Fatalf("legacy run must fall back to the live setting, got %s", got)
	}
	// Corrupt JSON also falls back rather than erroring.
	if err := st.DB().Exec("UPDATE app_flow_runs SET engines = '{bad json' WHERE id = ?", run.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := st.RunEngineOf(run.ID, "plan"); got != GenEngineSuperpowers {
		t.Fatalf("corrupt pin must fall back to the default engine, got %s", got)
	}
}

func TestEffectiveActionsAdminWildcard(t *testing.T) {
	st := edgeStore(t)
	admin, err := st.CreateUser("root@x.local", "root", "p", true, []string{}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	acts := st.EffectiveActions(admin)
	if len(acts) == 0 || acts[0] != "*" {
		t.Fatalf("admin effective actions must lead with the wildcard, got %v", acts)
	}
	// A user with no memberships and no global rows gets an empty (non-nil ok) set.
	loner, err := st.CreateUser("loner@x.local", "loner", "p", false, []string{"product"}, model.CredentialStateNormal)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.EffectiveActions(loner) // empty is fine; the contract is "no panic"
}
