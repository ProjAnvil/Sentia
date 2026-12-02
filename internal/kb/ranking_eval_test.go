package kb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/language"

	"sentia/internal/model"
	"sentia/internal/store"
)

type rankingQuestion struct {
	ID             string `json:"id"`
	Category       string `json:"category"`
	Question       string `json:"question"`
	ExpectedKB     string `json:"expected_kb"`
	ExpectedSource string `json:"expected_source"`
}

func loadQA20(t *testing.T) []rankingQuestion {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "kb", "qa20.json"))
	if err != nil {
		t.Fatal(err)
	}
	var questions []rankingQuestion
	if err := json.Unmarshal(raw, &questions); err != nil {
		t.Fatal(err)
	}
	if len(questions) < 20 {
		t.Fatalf("labeled questions = %d, want at least 20", len(questions))
	}
	seen := map[string]bool{}
	for _, q := range questions {
		if q.Category != "docs" && q.Category != "code" && q.Category != "both" {
			t.Fatalf("question %s has category %q", q.ID, q.Category)
		}
		if seen[q.ID] {
			t.Fatalf("duplicate question id %s", q.ID)
		}
		seen[q.ID] = true
	}
	return questions
}

// groupByKB is the baseline the spec asks to compare against: hits are grouped
// by knowledge base and the groups are ordered by their best global rank.
func groupByKB(hits []engine.Hit) []engine.Hit {
	groups := map[string][]engine.Hit{}
	order := []string{}
	best := map[string]int{}
	for i, hit := range hits {
		if _, ok := groups[hit.KB]; !ok {
			order = append(order, hit.KB)
			best[hit.KB] = i
		}
		groups[hit.KB] = append(groups[hit.KB], hit)
	}
	sort.SliceStable(order, func(i, j int) bool { return best[order[i]] < best[order[j]] })
	out := make([]engine.Hit, 0, len(hits))
	for _, kb := range order {
		out = append(out, groups[kb]...)
	}
	return out
}

func hitInTop(hits []engine.Hit, q rankingQuestion, n int) bool {
	for i, hit := range hits {
		if i >= n {
			return false
		}
		if hit.Source == q.ExpectedSource && hit.KB == q.ExpectedKB {
			return true
		}
	}
	return false
}

// TestA10GlobalRerankDoesNotRegressGroupedByKB covers acceptance A10: with 20
// labeled questions (docs-only, code-only and both) and rerank enabled, the
// global ranked list's top-5 hit rate is at least the grouped-by-KB baseline
// in every category. The baseline comes from the same real indexes with rerank
// off, so the comparison measures the global rerank rather than a canned list.
func TestA10GlobalRerankDoesNotRegressGroupedByKB(t *testing.T) {
	questions := loadQA20(t)
	storage := t.TempDir()
	docsRoot := filepath.Join(storage, "docs")
	codeRoot := filepath.Join(storage, "code")
	for _, dir := range []string{docsRoot, codeRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range questions {
		root := docsRoot
		if q.ExpectedKB == "code" {
			root = codeRoot
		}
		body := "# " + q.Question + "\n" + q.Question + "\n"
		if err := os.WriteFile(filepath.Join(root, q.ExpectedSource), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if q.Category == "both" {
			other := codeRoot
			name := q.ID + "-other.md"
			if q.ExpectedKB == "code" {
				other, name = docsRoot, q.ID+"-other.md"
			}
			if err := os.WriteFile(filepath.Join(other, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	st, err := store.OpenPlain(filepath.Join(t.TempDir(), "a10.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	project := &model.Project{Key: "P0010", Name: "A10"}
	if err := st.DB().Create(project).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKBBase(project.ID, "code", codeRoot, "scv", 1); err != nil {
		t.Fatal(err)
	}
	rootFn := func(string) string { return storage }
	kbs, err := KBsForProject(st, rootFn, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(kbs) != 2 {
		t.Fatalf("KBs = %+v, want docs and code", kbs)
	}
	if err := st.DB().Model(&model.KBIndex{}).Where("id > 0").Update("status", StatusReady).Error; err != nil {
		t.Fatal(err)
	}

	real, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = real.Close() }()
	for _, kb := range kbs {
		if _, err := real.Index(context.Background(), kb, engine.IndexOptions{Profile: engine.ProfileCustom}, nil); err != nil {
			t.Fatalf("Index %s: %v", kb.ID, err)
		}
		if _, err := os.Stat(kb.IndexPath); err != nil {
			t.Fatalf("Index %s did not create %s: %v", kb.ID, kb.IndexPath, err)
		}
	}
	settings := map[string]string{
		"condense_enabled": "off", "query_translation": "off",
		"top_k": "10", "candidate_k": "50", "bm25_top_k": "20",
	}
	if err := st.SetKBProjectSettings(project.ID, settings, 1); err != nil {
		t.Fatal(err)
	}
	model := &scriptedRerankModel{rank: overlapRerank}
	svc := NewService(st, real, rootFn, func() (language.ChatModel, error) { return model, nil })

	// Baseline: the same global search with rerank off, then grouped by KB.
	settings["rerank_enabled"] = "off"
	if err := st.SetKBProjectSettings(project.ID, settings, 1); err != nil {
		t.Fatal(err)
	}
	baseHits := make([][]engine.Hit, len(questions))
	for i, q := range questions {
		res, err := svc.Search(context.Background(), project.ID, 0, q.Question, "en")
		if err != nil {
			t.Fatalf("baseline Search %s: %v", q.ID, err)
		}
		baseHits[i] = res.Outcome.Hits
	}

	// Candidate: one global rerank across both knowledge bases.
	settings["rerank_enabled"] = "on"
	settings["rerank_type"] = "llm"
	if err := st.SetKBProjectSettings(project.ID, settings, 1); err != nil {
		t.Fatal(err)
	}
	counts := map[string][2]int{} // category -> {global hits, grouped hits}
	for i, q := range questions {
		res, err := svc.Search(context.Background(), project.ID, 0, q.Question, "en")
		if err != nil {
			t.Fatalf("reranked Search %s: %v", q.ID, err)
		}
		var ran bool
		for _, stage := range res.Stages {
			if stage.Name == engine.StageRerank {
				ran = true
				if stage.Configured != "llm" || stage.Ran != "llm" || stage.Err != nil {
					t.Errorf("rerank stage for %s = %+v, want configured=llm, ran=llm", q.ID, stage)
				}
			}
		}
		if !ran {
			t.Fatalf("question %s: no rerank stage in %+v", q.ID, res.Stages)
		}
		global := res.Outcome.Hits
		grouped := groupByKB(baseHits[i])
		pair := counts[q.Category]
		if hitInTop(global, q, 5) {
			pair[0]++
		}
		if hitInTop(grouped, q, 5) {
			pair[1]++
		}
		counts[q.Category] = pair
	}
	if calls := model.rerankCalls(); calls != len(questions) {
		t.Fatalf("scripted rerank calls = %d, want one per question (%d)", calls, len(questions))
	}

	totalGlobal, totalGrouped := 0, 0
	for _, category := range []string{"docs", "code", "both"} {
		pair := counts[category]
		if pair[0] < pair[1] {
			t.Errorf("category %s regressed: global top-5 hits %d, grouped %d", category, pair[0], pair[1])
		}
		totalGlobal += pair[0]
		totalGrouped += pair[1]
	}
	if totalGlobal < totalGrouped {
		t.Fatalf("global top-5 hit rate %d/%d is below grouped %d/%d",
			totalGlobal, len(questions), totalGrouped, len(questions))
	}
	if totalGlobal == 0 {
		t.Fatal("every ranking returned no labeled hit in the top 5; the evaluation is vacuous")
	}
}
