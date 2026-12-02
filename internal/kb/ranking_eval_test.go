package kb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/ProjAnvil/kbcli/engine"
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
// labeled questions (docs-only, code-only and both), the global ranked list's
// top-5 hit rate is at least the grouped-by-KB baseline in every category.
func TestA10GlobalRerankDoesNotRegressGroupedByKB(t *testing.T) {
	questions := loadQA20(t)
	docsRoot := t.TempDir()
	codeRoot := t.TempDir()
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

	service, err := engine.Open(engine.Options{AllowDownload: false})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = service.Close() }()
	kbs := []engine.KB{
		{ID: "docs", Root: docsRoot, IndexPath: filepath.Join(docsRoot, ".kbvec")},
		{ID: "code", Root: codeRoot, IndexPath: filepath.Join(codeRoot, ".kbvec")},
	}
	options := engine.IndexOptions{Profile: engine.ProfileCustom}
	for _, kb := range kbs {
		if _, err := service.Index(context.Background(), kb, options, nil); err != nil {
			t.Fatalf("Index %s: %v", kb.ID, err)
		}
		if _, err := os.Stat(kb.IndexPath); err != nil {
			t.Fatalf("Index %s did not create %s: %v; roots are %s and %s", kb.ID, kb.IndexPath, err, docsRoot, codeRoot)
		}
	}
	queryOptions := engine.QueryOptions{
		TopK:             10,
		CandidateK:       50,
		IntentMode:       engine.IntentOff,
		CondenseEnabled:  engine.Bool(false),
		QueryTranslation: engine.QueryTranslationOff,
		QueryTransform:   engine.TransformNone,
		RerankEnabled:    false,
	}

	counts := map[string][2]int{} // category -> {global hits, grouped hits}
	for _, q := range questions {
		outcome, err := service.Search(context.Background(), engine.SearchRequest{
			KBs: kbs, Query: q.Question, Profile: engine.ProfileCustom,
			Options: queryOptions, Policy: engine.PolicyStrict,
		})
		if err != nil {
			t.Fatalf("Search %s: %v", q.ID, err)
		}
		global := outcome.Hits
		grouped := groupByKB(global)
		pair := counts[q.Category]
		if hitInTop(global, q, 5) {
			pair[0]++
		}
		if hitInTop(grouped, q, 5) {
			pair[1]++
		}
		counts[q.Category] = pair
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
