// demo_fixture_test.go: the perception + design-material fixture surfaces of Seed —
// every demo repo carries the SCV-format four-piece KB (real sense.KBDocs output over
// the layered stub tree) plus a repo_files index, and the enum/database design materials
// land with the confirmed/ai majority + draft/ai pending rows that demo the confirm flow.
package demo

import (
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

// demoRepoID resolves a demo repo id by name (repos are listed project-wide).
func demoRepoID(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	repos, err := st.ListRepos(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range repos {
		if r.Name == name {
			return r.ID
		}
	}
	t.Fatalf("demo repo %s not found", name)
	return 0
}

// Every demo repo has all four KB kinds with perception-shaped content, and a non-trivial
// file index feeding SUMMARY/ARCHITECTURE.
func TestSeedPerceptionFixture(t *testing.T) {
	st := seedDemo(t)

	for _, name := range []string{"core-banking", "customer", "payment", "risk", "loan", "reward", "wealth"} {
		repo, err := st.GetRepo(demoRepoID(t, st, name))
		if err != nil {
			t.Fatalf("repo %s: %v", name, err)
		}
		docs, err := st.ListKBDocs(repo.ID)
		if err != nil {
			t.Fatalf("repo %s kb docs: %v", name, err)
		}
		kinds := map[string]string{}
		for _, d := range docs {
			kinds[d.Kind] = d.Content
		}
		for _, kind := range []string{"README", "SUMMARY", "ARCHITECTURE", "FILE_INDEX"} {
			if kinds[kind] == "" {
				t.Fatalf("repo %s: KB kind %s missing", name, kind)
			}
		}
		// SUMMARY is the B2 kbExcerpt source: it must reflect the layered stub tree.
		if !strings.Contains(kinds["SUMMARY"], "internal") {
			t.Fatalf("repo %s: SUMMARY lacks the internal/ directory overview:\n%s", name, kinds["SUMMARY"])
		}
		files, err := st.ListRepoFiles(repo.ID)
		if err != nil {
			t.Fatalf("repo %s files: %v", name, err)
		}
		if len(files) < 5 {
			t.Fatalf("repo %s: want >=5 indexed files, got %d", name, len(files))
		}
	}
}

// Enum/database designs: the confirmed/ai majority plus the seeded draft rows left
// pending for the confirm-flow demo. Volume pass (2026-11-19): enums add 2 confirmed
// (wealth nav_frequency / payment transfer_channel) + 1 draft (loan overdue_level);
// db designs MERGE the sprint-B tables into the existing wealth_db/loan_db rows, so
// their row counts stay unchanged.
func TestSeedDesignMaterialsFixture(t *testing.T) {
	st := seedDemo(t)

	anyEnums, err := st.ListDesigns(store.DesignKindEnum, 0)
	if err != nil {
		t.Fatal(err)
	}
	enums := anyEnums.([]model.EnumDesign)
	drafts, confirmedAI := 0, 0
	for _, e := range enums {
		switch {
		case e.Status == "draft":
			drafts++
			if e.Source != "ai" {
				t.Fatalf("enum %s: draft rows must be ai-sourced, got %q", e.Code, e.Source)
			}
		case e.Status == "confirmed" && e.Source == "ai":
			confirmedAI++
		}
	}
	if drafts != 2 || confirmedAI != 7 {
		t.Fatalf("enums: want 2 draft + 7 confirmed/ai, got %d draft + %d confirmed/ai", drafts, confirmedAI)
	}

	anyDBs, err := st.ListDesigns(store.DesignKindDatabase, 0)
	if err != nil {
		t.Fatal(err)
	}
	dbDesigns := anyDBs.([]model.DatabaseDesign)
	drafts, confirmedAI = 0, 0
	for _, d := range dbDesigns {
		switch {
		case d.Status == "draft":
			drafts++
			if d.DatabaseID == 0 {
				t.Fatalf("db design %s: draft rows must keep the database_id link", d.Name)
			}
		case d.Status == "confirmed" && d.Source == "ai":
			confirmedAI++
		}
	}
	if drafts != 2 || confirmedAI != 5 {
		t.Fatalf("db designs: want 2 draft + 5 confirmed/ai, got %d draft + %d confirmed/ai", drafts, confirmedAI)
	}

	// The core-banking confirmed row carries the ledger tables aligned with the DDL snapshot.
	for _, d := range dbDesigns {
		if d.Name == "core_db" && d.Status == "confirmed" &&
			strings.Contains(d.TablesJSON, "ledger_entries") && strings.Contains(d.TablesJSON, "holds") {
			return
		}
	}
	t.Fatalf("core_db confirmed design with ledger tables not found")
}

// TestSeedVolumeFixture: the 2026-11-19 thickening pass floors — every sidebar page
// carries 5+ rows, the two sprints exist, and the kanban board inputs are complete
// (defect status set + run shape set). Counts verified against the seeded temp DB.
func TestSeedVolumeFixture(t *testing.T) {
	st := seedDemo(t)
	type tc struct {
		name, sql string
		want      int64
	}
	cases := []tc{
		{"sprints", `SELECT COUNT(*) FROM app_flow_sprints`, 2},
		{"features", `SELECT COUNT(*) FROM app_flow_features`, 16},
		{"requirements", `SELECT COUNT(*) FROM app_flow_requirements`, 20},
		{"system_requirements", `SELECT COUNT(*) FROM app_flow_system_requirements`, 15},
		{"specs", `SELECT COUNT(*) FROM app_flow_specs`, 20},
		{"plans", `SELECT COUNT(*) FROM app_flow_plans`, 10},
		{"test_cases", `SELECT COUNT(*) FROM app_quality_test_cases`, 16},
		{"defects", `SELECT COUNT(*) FROM app_quality_defects`, 8},
		{"defect statuses", `SELECT COUNT(DISTINCT status) FROM app_quality_defects`, 6},
		{"releases", `SELECT COUNT(*) FROM app_flow_releases`, 6},
		{"workflow_runs", `SELECT COUNT(*) FROM app_flow_runs`, 14},
		{"pipelines", `SELECT COUNT(*) FROM app_agent_pipelines`, 6},
		{"apis", `SELECT COUNT(*) FROM knot_apis`, 29},
		{"redis keys", `SELECT COUNT(*) FROM app_design_redis_keys`, 10},
		{"knowledge records", `SELECT COUNT(*) FROM app_kb_archives`, 11},
		{"pending archive rows", `SELECT COUNT(*) FROM app_kb_archives WHERE indexed_at IS NULL`, 1},
	}
	for _, c := range cases {
		var got int64
		if err := st.DB().Raw(c.sql).Scan(&got).Error; err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got < c.want {
			t.Fatalf("%s: want >= %d, got %d", c.name, c.want, got)
		}
	}
	// Kanban run shapes: waiting at architect/testing/operations gates + paused + rejected
	// + done coexist; the PM/DEV todo contract pins the original B1 run as the ONLY
	// product/development waiting gate.
	var productDevWaiting int64
	if err := st.DB().Raw(`SELECT COUNT(*) FROM app_flow_runs r JOIN app_flow_nodes n ON n.run_id = r.id AND n.node_id = r.current_node
	  WHERE r.status = 'waiting_gate' AND n.status = 'waiting_gate' AND n.gate_role IN ('product','development')`).Scan(&productDevWaiting).Error; err != nil {
		t.Fatal(err)
	}
	if productDevWaiting != 1 {
		t.Fatalf("product/development waiting gates = %d, want exactly 1 (dashboard e2e contract)", productDevWaiting)
	}
}
