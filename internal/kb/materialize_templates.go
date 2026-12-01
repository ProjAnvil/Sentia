package kb

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"sentia/internal/model"
)

// MaterialDocument is one file's in-memory content before it is compared with
// the manifest and written to disk.
type MaterialDocument struct {
	TitlePath string
	UpdatedAt time.Time
	Body      string
}

// DocRef is a numbered link shown under a feature document.
type DocRef struct {
	Key   string
	Title string
}

// Render produces the shared KB file shape: a full title path on line one,
// the entity's own update time on line two, then the body. No front matter and
// no wall-clock generation stamp — unchanged documents keep byte-identical
// content across re-materialization.
func (d MaterialDocument) Render() string {
	title := strings.ReplaceAll(strings.TrimSpace(d.TitlePath), "\n", " ")
	var out strings.Builder
	out.WriteString("# ")
	out.WriteString(title)
	out.WriteString("\nUpdated: ")
	out.WriteString(d.UpdatedAt.UTC().Format("2006-01-02"))
	out.WriteString("\n\n")
	if body := strings.TrimSpace(d.Body); body != "" {
		out.WriteString(body)
		out.WriteString("\n")
	}
	return out.String()
}

func titlePart(key, title string) string {
	switch {
	case key != "" && title != "":
		return key + " · " + title
	case key != "":
		return key
	default:
		return title
	}
}

func titlePath(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " › ")
}

func featureTitle(f model.Feature) string { return titlePart(f.Key, f.Title) }

func docList(heading string, refs []DocRef) string {
	if len(refs) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n## ")
	out.WriteString(heading)
	out.WriteString("\n")
	for _, ref := range refs {
		out.WriteString("- ")
		out.WriteString(titlePart(ref.Key, ref.Title))
		out.WriteString("\n")
	}
	return out.String()
}

// FeatureTemplate renders feature.md with links to every child document.
func FeatureTemplate(f model.Feature, prds, requirements, systems []DocRef) MaterialDocument {
	body := strings.TrimSpace(f.Description)
	if f.State != "" {
		body += "\n\nStatus: " + f.State
	}
	body += docList("PRDs", prds)
	body += docList("Requirements", requirements)
	body += docList("System Requirements", systems)
	return MaterialDocument{TitlePath: featureTitle(f), UpdatedAt: f.UpdatedAt, Body: body}
}

// PRDTemplate renders prd/<docID>.md from the parsed product, never the source file.
func PRDTemplate(f model.Feature, d model.PRDDocument) MaterialDocument {
	body := fmt.Sprintf("Original: %s\nFormat: %s\nUploaded by: %s\n\n%s",
		d.OriginalName, d.Ext, d.CreatedBy, d.ParsedMarkdown)
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart("PRD "+strconv.FormatInt(d.ID, 10), d.OriginalName)),
		UpdatedAt: d.UpdatedAt,
		Body:      body,
	}
}

// RequirementTemplate renders requirements/<BR>.md.
func RequirementTemplate(f model.Feature, r model.Requirement) MaterialDocument {
	body := r.Description
	if r.Ambiguity != "" {
		body += "\n\nAmbiguity: " + r.Ambiguity
	}
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(r.Key, r.Title)),
		UpdatedAt: r.CreatedAt,
		Body:      body,
	}
}

// SystemRequirementTemplate renders system-requirements/<SR>.md with its repo and owner.
func SystemRequirementTemplate(f model.Feature, sr model.SystemRequirement, repoNames []string, assignee string) MaterialDocument {
	body := sr.Description
	if len(repoNames) > 0 {
		body += "\n\nRepos: " + strings.Join(repoNames, ", ")
	}
	if assignee != "" {
		body += "\nOwner: " + assignee
	}
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(sr.Key, sr.Title)),
		UpdatedAt: sr.UpdatedAt,
		Body:      body,
	}
}

// SpecTemplate renders specs/<SR>.md from the latest final version only.
func SpecTemplate(f model.Feature, sr model.SystemRequirement, version int, content string, updatedAt time.Time) MaterialDocument {
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(sr.Key, sr.Title), "Spec v"+strconv.Itoa(version)),
		UpdatedAt: updatedAt,
		Body:      content,
	}
}

// PlanTemplate renders plans/<SR>.md from the latest final version only.
func PlanTemplate(f model.Feature, sr model.SystemRequirement, version int, content string, updatedAt time.Time) MaterialDocument {
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(sr.Key, sr.Title), "Plan v"+strconv.Itoa(version)),
		UpdatedAt: updatedAt,
		Body:      content,
	}
}

// TestCaseTemplate renders testcases/<TC>.md.
func TestCaseTemplate(f model.Feature, tc model.TestCase) MaterialDocument {
	body := strings.Join([]string{
		"Preconditions: " + tc.Preconditions,
		"Steps: " + tc.Steps,
		"Expected: " + tc.Expected,
	}, "\n")
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(tc.Key, tc.Title)),
		UpdatedAt: tc.CreatedAt,
		Body:      body,
	}
}

// ExplorationTemplate renders exploration.md from the latest report body.
func ExplorationTemplate(f model.Feature, content string, updatedAt time.Time) MaterialDocument {
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), "Exploration"),
		UpdatedAt: updatedAt,
		Body:      content,
	}
}

// AcceptanceTemplate renders acceptance.md from the latest report body.
func AcceptanceTemplate(f model.Feature, content string, updatedAt time.Time) MaterialDocument {
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), "Acceptance"),
		UpdatedAt: updatedAt,
		Body:      content,
	}
}

// ReleaseTemplate renders releases/<RL>.md.
func ReleaseTemplate(f model.Feature, r model.Release) MaterialDocument {
	body := strings.TrimSpace("Version: " + r.Version + "\n\n" + r.ReleaseNote)
	if r.RollbackNote != "" {
		body += "\n\nRollback: " + r.RollbackNote
	}
	return MaterialDocument{
		TitlePath: titlePath(featureTitle(f), titlePart(r.Key, r.Version)),
		UpdatedAt: r.CreatedAt,
		Body:      body,
	}
}
