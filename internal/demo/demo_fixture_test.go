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

// Enum/database designs: the confirmed/ai majority plus exactly three seeded draft
// rows (loan enum, loan db, reward db) left pending for the confirm-flow demo.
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
	if drafts != 1 || confirmedAI != 5 {
		t.Fatalf("enums: want 1 draft + 5 confirmed/ai, got %d draft + %d confirmed/ai", drafts, confirmedAI)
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
