package kb

import (
	"strings"
	"testing"
	"time"

	"sentia/internal/model"
)

func kbTemplateTime(t *testing.T) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, "2026-11-20T10:30:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestTemplatesFirstLineAndMetadata(t *testing.T) {
	updated := kbTemplateTime(t)
	feature := model.Feature{Key: "F0001", Title: "Checkout Retry", UpdatedAt: updated}
	req := model.Requirement{Key: "BR0003", Title: "Delayed retry", CreatedAt: updated}
	sr := model.SystemRequirement{Key: "SR0012", Title: "Retry worker", UpdatedAt: updated}
	tc := model.TestCase{Key: "TC0040", Title: "Retry on timeout", CreatedAt: updated}
	release := model.Release{Key: "RL0002", Version: "v1.2.0", CreatedAt: updated}
	prd := model.PRDDocument{ID: 5, OriginalName: "requirements.pdf", UpdatedAt: updated}

	cases := []struct {
		name  string
		doc   MaterialDocument
		title string
	}{
		{"feature.md", FeatureTemplate(feature,
			[]DocRef{{Key: "PRD", Title: "requirements.pdf"}},
			[]DocRef{{Key: req.Key, Title: req.Title}},
			[]DocRef{{Key: sr.Key, Title: sr.Title}}),
			"F0001 · Checkout Retry"},
		{"prd/5.md", PRDTemplate(feature, prd),
			"F0001 · Checkout Retry › PRD 5 · requirements.pdf"},
		{"requirements/BR0003.md", RequirementTemplate(feature, req),
			"F0001 · Checkout Retry › BR0003 · Delayed retry"},
		{"system-requirements/SR0012.md", SystemRequirementTemplate(feature, sr, []string{"order-svc"}, "alice"),
			"F0001 · Checkout Retry › SR0012 · Retry worker"},
		{"specs/SR0012.md", SpecTemplate(feature, sr, 3, "spec body", updated),
			"F0001 · Checkout Retry › SR0012 · Retry worker › Spec v3"},
		{"plans/SR0012.md", PlanTemplate(feature, sr, 2, "plan body", updated),
			"F0001 · Checkout Retry › SR0012 · Retry worker › Plan v2"},
		{"testcases/TC0040.md", TestCaseTemplate(feature, tc),
			"F0001 · Checkout Retry › TC0040 · Retry on timeout"},
		{"exploration.md", ExplorationTemplate(feature, "exploration body", updated),
			"F0001 · Checkout Retry › Exploration"},
		{"acceptance.md", AcceptanceTemplate(feature, "acceptance body", updated),
			"F0001 · Checkout Retry › Acceptance"},
		{"releases/RL0002.md", ReleaseTemplate(feature, release),
			"F0001 · Checkout Retry › RL0002 · v1.2.0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.Split(tc.doc.Render(), "\n")
			if len(lines) < 2 {
				t.Fatalf("rendered doc has %d lines, want at least 2", len(lines))
			}
			if got, want := lines[0], "# "+tc.title; got != want {
				t.Errorf("first line = %q, want %q", got, want)
			}
			if got, want := lines[1], "Updated: 2026-11-20"; got != want {
				t.Errorf("second line = %q, want %q", got, want)
			}
			body := strings.Join(lines, "\n")
			if strings.Contains(body, "---") {
				t.Error("rendered doc must not contain YAML front matter")
			}
			if strings.Contains(strings.ToLower(body), "generated") {
				t.Error("rendered doc must not contain a generated timestamp")
			}
		})
	}
}
