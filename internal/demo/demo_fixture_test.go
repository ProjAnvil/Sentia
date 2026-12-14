// demo_fixture_test.go: the perception + design-material fixture surfaces of Seed —
// every demo repo carries the SCV-format four-piece KB (real sense.KBDocs output over
// the layered stub tree) plus a repo_files index, and the enum/database design materials
// land with the confirmed/ai majority + draft/ai pending rows that demo the confirm flow.
package demo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"sentia/internal/model"
	"sentia/internal/store"
)

func TestSeedQualityDetails(t *testing.T) {
	for _, lang := range []Lang{LangEN, LangZhCN} {
		t.Run(string(lang), func(t *testing.T) {
			st := seedLangWorld(t, lang)
			releases, err := st.ListReleases(0, 0)
			if err != nil || len(releases) != 6 {
				t.Fatalf("release fixtures: %d, %v", len(releases), err)
			}
			for _, rel := range releases {
				if err := rel.Checklist.Validate(); err != nil {
					t.Errorf("release %s: %v", rel.Version, err)
				}
				if rel.StartedAt != nil && !rel.CreatedAt.Before(*rel.StartedAt) {
					t.Errorf("release %s was created after deployment started", rel.Version)
				}
				if rel.Status == "archived" && (rel.ProductionStatus != "released" || rel.ReleasedAt == nil || rel.ReleasedBy == "") {
					t.Errorf("missing production confirmation for %s", rel.Version)
				}
			}
			cases, err := st.ListTestCases(0, 0)
			if err != nil || len(cases) < 24 {
				t.Fatalf("cases: %d, %v", len(cases), err)
			}
			byID := map[int64]model.TestCase{}
			for _, c := range cases {
				if c.RequirementTitle == "" || c.SystemRequirementTitle == "" || c.EnvRuntime == "" ||
					c.Preconditions == "" || !strings.Contains(c.Steps, "\n3.") || c.Expected == "" ||
					hasHan(c.Preconditions+c.Steps+c.Expected) != (lang == LangZhCN) {
					t.Errorf("incomplete case %s", c.Title)
				}
				byID[c.ID] = c
			}
			var defects []model.Defect
			if err := st.DB().Find(&defects).Error; err != nil || len(defects) < 8 {
				t.Fatalf("defects: %d, %v", len(defects), err)
			}
			actual, env := "Actual:", "Environment:"
			if lang == LangZhCN {
				actual, env = "实际结果：", "环境："
			}
			linked := 0
			for _, d := range defects {
				if !strings.Contains(d.Description, actual) || !strings.Contains(d.Description, env) ||
					!strings.Contains(d.Steps, "\n3.") || len(d.Preconditions) <= 1 || len(d.Expected) <= 1 ||
					hasHan(d.Description+d.Steps+d.Preconditions+d.Expected) != (lang == LangZhCN) {
					t.Errorf("incomplete defect %s", d.Title)
				}
				var sr model.SystemRequirement
				q := st.DB().Where("feature_id = ? AND repo_id = ?", d.FeatureID, d.RepoID)
				if d.TestCaseID != 0 {
					linked++
					c := byID[d.TestCaseID]
					if c.FeatureID != d.FeatureID {
						t.Errorf("unrelated case on %s", d.Title)
					}
					q = q.Where("id = ?", c.SystemRequirementID)
				}
				if err := q.First(&sr).Error; err != nil {
					t.Errorf("missing shard for %s: %v", d.Title, err)
				}
			}
			if linked < 5 {
				t.Errorf("only %d defects trace to existing acceptance cases", linked)
			}
			var pipelines []model.AgentPipeline
			if err := st.DB().Find(&pipelines).Error; err != nil {
				t.Fatal(err)
			}
			for _, p := range pipelines {
				if !strings.HasPrefix(p.SpecSnapshot, "#") || p.SpecSnapshot == p.PlanSnapshot ||
					(p.Status == "success" && p.PlanSnapshot == "") || strings.Contains(p.DiffStat, "/x.go") {
					t.Errorf("pipeline %d lacks shard-specific documents or changes", p.ID)
				}
			}
		})
	}
}

func TestSeedDispatchReady(t *testing.T) {
	for _, lang := range []Lang{LangEN, LangZhCN} {
		t.Run(string(lang), func(t *testing.T) {
			st := seedLangWorld(t, lang)
			dev, err := st.GetUserByEmail("dev@jiade.demo")
			if err != nil {
				t.Fatal(err)
			}
			rows, err := st.ListSystemRequirementsGlobal(nil, true, "plan")
			if err != nil {
				t.Fatal(err)
			}
			ready := map[string]bool{}
			for _, row := range rows {
				if row.AssigneeID != dev.ID || row.LatestPipelineID != 0 {
					continue
				}
				f, err := st.GetFeature(row.FeatureID)
				if err != nil {
					t.Fatal(err)
				}
				if f.State != "planned" {
					continue
				}
				ids, err := st.FeatureRepoIDs(f.ID)
				if err != nil || !slices.Contains(ids, row.RepoID) || row.RequirementTitle == "" || row.LatestStatus != "final" {
					t.Fatalf("incomplete assignment %+v: %v", row, err)
				}
				spec, _, err := st.LatestFinalSpecShard(f.ID, row.ID)
				if err != nil || spec == "" {
					t.Fatalf("%s spec: %v", row.RepoName, err)
				}
				plan, err := st.LatestPlan(f.ID, row.ID)
				if err != nil || !strings.Contains(plan, "go test ./...") {
					t.Fatalf("%s plan: %q %v", row.RepoName, plan, err)
				}
				cases, err := st.ListTestCases(f.ID, 0)
				if err != nil || !slices.ContainsFunc(cases, func(c model.TestCase) bool {
					return c.SystemRequirementID == row.ID && c.RequirementID == row.RequirementID && c.Result == ""
				}) {
					t.Fatalf("%s missing pending acceptance case: %v", row.RepoName, err)
				}
				if active, err := st.HasActivePipelineForRepo(row.RepoID, 0); err != nil || active != nil {
					t.Fatalf("%s occupied: %v %v", row.RepoName, active, err)
				}
				repo, err := st.GetRepo(row.RepoID)
				if err != nil {
					t.Fatal(err)
				}
				if out, err := exec.CommandContext(t.Context(), "git", "-C", repo.URL, "rev-parse", "--verify", repo.DefaultBranch+"^{commit}").CombinedOutput(); err != nil {
					t.Errorf("%s baseline: %s %v", repo.Name, out, err)
				}
				ready[repo.Name] = true
			}
			for _, name := range []string{"payment", "core-banking", "risk", "reward", "wealth"} {
				if !ready[name] {
					t.Errorf("no dispatch-ready task for %s", name)
				}
			}
		})
	}
}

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
	bases, err := st.ListProjectKBBases(demoFeature(t, st).ProjectID)
	if err != nil || len(bases) != 1 || bases[0].Origin != "scv" {
		t.Fatalf("want one project SCV base, got %+v: %v", bases, err)
	}
	var index model.KBIndex
	if err := st.DB().First(&index, bases[0].IndexID).Error; err != nil {
		t.Fatal(err)
	}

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
		home := filepath.Dir(filepath.Dir(repo.URL))
		root, err := filepath.EvalSymlinks(filepath.Join(home, "scv", "analysis"))
		if err != nil || root != index.RootPath {
			t.Fatalf("expected demo analysis root %s, got %s: %v", root, index.RootPath, err)
		}
		for _, d := range docs {
			path := filepath.Join(root, fmt.Sprintf("r%d", repo.ID), d.Kind+".md")
			content, err := os.ReadFile(path)
			if err != nil || string(content) != d.Content {
				t.Fatalf("missing or mismatched project knowledge file %s: %v", path, err)
			}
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
// (defect status set + product stages). Counts verified against the seeded temp DB.
func TestSeedVolumeFixture(t *testing.T) {
	st := seedDemo(t)
	type tc struct {
		name, sql string
		want      int64
	}
	cases := []tc{
		{"sprints", `SELECT COUNT(*) FROM app_flow_sprints`, 2},
		{"features", `SELECT COUNT(*) FROM app_flow_features`, 17},
		{"acceptance in progress", `SELECT COUNT(*) FROM app_flow_features f JOIN app_flow_runs r ON r.feature_id=f.id
			JOIN app_flow_nodes n ON n.run_id=r.id AND n.node_id=r.current_node
			WHERE f.state='in_test' AND r.status='waiting_gate' AND r.current_node='B7' AND n.status='waiting_gate' AND n.acceptance_env=''`, 1},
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
	// PM has the original B1 review and the B7 environment handoff.
	var productDevWaiting int64
	if err := st.DB().Raw(`SELECT COUNT(*) FROM app_flow_runs r JOIN app_flow_nodes n ON n.run_id = r.id AND n.node_id = r.current_node
	  WHERE r.status = 'waiting_gate' AND n.status = 'waiting_gate' AND n.gate_role IN ('product','development')`).Scan(&productDevWaiting).Error; err != nil {
		t.Fatal(err)
	}
	if productDevWaiting != 2 {
		t.Fatalf("product/development waiting gates = %d, want exactly 2 (dashboard e2e contract)", productDevWaiting)
	}
}
