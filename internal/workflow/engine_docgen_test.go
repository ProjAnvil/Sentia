// engine_docgen_test.go: the superpowers/template engine routing of B4/B5
// (template-mgmt spec 2026-11-20 §D6). A run frozen on "superpowers" with a wired
// generator saves the generator's documents and reports engine=superpowers; any
// generator failure degrades the WHOLE node to template rendering
// (engine=template-degraded); a run frozen on "template" never calls the generator.
package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"sentia/internal/store"
)

// fakeDocGen records calls and returns canned output (or an error).
type fakeDocGen struct {
	calls    *[]string
	fail     error
	prefix   string
	emptyFor string // kind whose generation returns empty text (degrades)
}

func (f *fakeDocGen) GenerateDoc(_ context.Context, in DocGenInput) (string, error) {
	if f.calls != nil {
		*f.calls = append(*f.calls, in.Kind+"/"+in.ShardTitle)
	}
	if f.fail != nil {
		return "", f.fail
	}
	if in.Kind == f.emptyFor {
		return "   \n", nil
	}
	return f.prefix + " doc for " + in.ShardTitle, nil
}

// docGenFixture: feature with the default two-shard split + a run (engine pins frozen
// by CreateRun against the CURRENT settings, so the test sets the live engine first).
func docGenFixture(t *testing.T, st *store.Store, engine string) (int64, int64) {
	t.Helper()
	if err := st.SetGenEngineSetting("spec", engine); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGenEngineSetting("plan", engine); err != nil {
		t.Fatal(err)
	}
	f, _, _ := wfFixture(t, st, "docgen-feature", true)
	run := mustRun(t, st, f.ID)
	return f.ID, run.ID
}

func TestB4SuperpowersPath(t *testing.T) {
	e, st := newEngine(t)
	featureID, runID := docGenFixture(t, st, store.GenEngineSuperpowers)
	calls := []string{}
	e.DocGen = &fakeDocGen{calls: &calls, prefix: "# GENERATED"}

	out, err := e.b4Spec(context.Background(), featureID, runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out["engine"] != store.GenEngineSuperpowers {
		t.Fatalf("engine: want superpowers, got %v", out["engine"])
	}
	if len(calls) != 2 {
		t.Fatalf("generator must run once per shard, got %d calls (%v)", len(calls), calls)
	}
	specs, _ := st.ListSpecs(featureID, 0)
	if len(specs) != 2 {
		t.Fatalf("want 2 shard specs, got %d", len(specs))
	}
	for _, row := range specs {
		if !strings.Contains(row.Content, "# GENERATED doc for") {
			t.Fatalf("spec content must be the generator output, got: %q", row.Content[:min(60, len(row.Content))])
		}
	}
}

func TestB4SuperpowersDegradesOnFailure(t *testing.T) {
	e, st := newEngine(t)
	featureID, runID := docGenFixture(t, st, store.GenEngineSuperpowers)
	calls := []string{}
	e.DocGen = &fakeDocGen{calls: &calls, fail: errors.New("executor offline")}

	out, err := e.b4Spec(context.Background(), featureID, runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out["engine"] != "template-degraded" {
		t.Fatalf("engine: want template-degraded, got %v", out["engine"])
	}
	specs, _ := st.ListSpecs(featureID, 0)
	if len(specs) != 2 {
		t.Fatalf("degraded path must still render both shards, got %d", len(specs))
	}
	for _, row := range specs {
		if strings.Contains(row.Content, "GENERATED") {
			t.Fatalf("degraded path must not keep generator output: %q", row.Content)
		}
		if !strings.Contains(row.Content, row.Title) {
			t.Fatalf("degraded path renders via the template (shard title present): %q", row.Content)
		}
	}
}

func TestB4SuperpowersDegradesOnEmptyDoc(t *testing.T) {
	e, st := newEngine(t)
	featureID, runID := docGenFixture(t, st, store.GenEngineSuperpowers)
	e.DocGen = &fakeDocGen{emptyFor: "spec"}

	out, err := e.b4Spec(context.Background(), featureID, runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out["engine"] != "template-degraded" {
		t.Fatalf("empty generator output must degrade, got %v", out["engine"])
	}
}

func TestB4TemplateEngineSkipsGenerator(t *testing.T) {
	e, st := newEngine(t)
	featureID, runID := docGenFixture(t, st, store.GenEngineTemplate)
	calls := []string{}
	e.DocGen = &fakeDocGen{calls: &calls, prefix: "# GENERATED"}

	out, err := e.b4Spec(context.Background(), featureID, runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out["engine"] != store.GenEngineTemplate {
		t.Fatalf("engine: want template, got %v", out["engine"])
	}
	if len(calls) != 0 {
		t.Fatalf("template engine must never call the generator, got %v", calls)
	}
}

func TestB5SuperpowersPathAndDegrade(t *testing.T) {
	e, st := newEngine(t)
	// B5 needs specs first: freeze the run on the template engine for B4, then flip the
	// LIVE plan setting before creating the run (CreateRun snapshots both kinds).
	if err := st.SetGenEngineSetting("spec", store.GenEngineTemplate); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGenEngineSetting("plan", store.GenEngineSuperpowers); err != nil {
		t.Fatal(err)
	}
	f, _, _ := wfFixture(t, st, "docgen-plan", true)
	run := mustRun(t, st, f.ID)
	calls := []string{}
	e.DocGen = &fakeDocGen{calls: &calls, prefix: "# PLAN-GEN"}

	// The spec engine pin is template (frozen above), so B4 renders templates without
	// touching the generator; the plan engine pin is superpowers.
	if _, err := e.b4Spec(context.Background(), f.ID, run.ID, 0); err != nil {
		t.Fatal(err)
	}
	out, err := e.b5Plan(context.Background(), f.ID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out["engine"] != store.GenEngineSuperpowers {
		t.Fatalf("engine: want superpowers, got %v", out["engine"])
	}
	if len(calls) != 2 {
		t.Fatalf("generator must run once per shard, got %d", len(calls))
	}
	plans, _ := st.ListPlans(f.ID)
	for _, row := range plans {
		if !strings.Contains(row.Content, "# PLAN-GEN doc for") {
			t.Fatalf("plan content must be the generator output, got %q", row.Content[:min(60, len(row.Content))])
		}
	}

	// Degradation: a failing generator on a second feature falls back to renderPlan.
	e.DocGen = &fakeDocGen{fail: errors.New("boom")}
	f2, _, _ := wfFixture(t, st, "docgen-plan-2", true)
	run2 := mustRun(t, st, f2.ID)
	if _, err := e.b4Spec(context.Background(), f2.ID, run2.ID, 0); err != nil {
		t.Fatal(err) // plans hang on shards: B4's lazy split must run first
	}
	out2, err := e.b5Plan(context.Background(), f2.ID, run2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out2["engine"] != "template-degraded" {
		t.Fatalf("engine: want template-degraded, got %v", out2["engine"])
	}
}

func TestRunEnginePinsFrozenAtCreation(t *testing.T) {
	_, st := newEngine(t)
	if err := st.SetGenEngineSetting("spec", store.GenEngineTemplate); err != nil {
		t.Fatal(err)
	}
	f, _, _ := wfFixture(t, st, "pins", true)
	run := mustRun(t, st, f.ID)
	if got := st.RunEngineOf(run.ID, "spec"); got != store.GenEngineTemplate {
		t.Fatalf("pinned spec engine: want template, got %s", got)
	}
	if got := st.RunEngineOf(run.ID, "plan"); got != store.GenEngineSuperpowers {
		t.Fatalf("pinned plan engine: want superpowers default, got %s", got)
	}
	// A LIVE flip after creation must not change the frozen pin...
	if err := st.SetGenEngineSetting("spec", store.GenEngineSuperpowers); err != nil {
		t.Fatal(err)
	}
	if got := st.RunEngineOf(run.ID, "spec"); got != store.GenEngineTemplate {
		t.Fatalf("post-creation flip must not change the run pin, got %s", got)
	}
	// ...but a NEW run picks the new value up.
	run2 := mustRun(t, st, f.ID)
	if got := st.RunEngineOf(run2.ID, "spec"); got != store.GenEngineSuperpowers {
		t.Fatalf("new run should freeze the live value, got %s", got)
	}
	// Branch runs inherit the parent's pins (fork keeps the engine baseline).
	branch, err := st.CreateRun(f.ID, run2.ID, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.RunEngineOf(branch.ID, "spec"); got != store.GenEngineSuperpowers {
		t.Fatalf("branch should inherit the parent pin, got %s", got)
	}
}

func TestGenEngineSettingWhitelist(t *testing.T) {
	_, st := newEngine(t)
	if got := st.GenEngineSetting("spec"); got != store.GenEngineSuperpowers {
		t.Fatalf("unset engine must default to superpowers, got %s", got)
	}
	_ = st.SetSetting("gen.plan.engine", "nonsense")
	if got := st.GenEngineSetting("plan"); got != store.GenEngineSuperpowers {
		t.Fatalf("invalid value must fall back to superpowers, got %s", got)
	}
	if err := st.SetGenEngineSetting("testcase", "template"); err == nil {
		t.Fatalf("non-routable kind must reject engine writes")
	}
}
