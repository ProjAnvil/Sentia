// tools_read.go: the read entries — search over list, model-ready rows (key + title +
// state), the universal read action feature:read (the same gate the GET surface uses).
package agenttools

import (
	"context"
	"fmt"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/model"
)

func readEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_search_entities",
			Description: "Search platform entities (features / defects / sprints) by keyword; returns keys, titles and states. Use it whenever the user asks about the status or existence of a work item — never ask the user for numeric ids.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"query": schema.String("search keywords (title match)"),
				"kind":  schema.String("entity kind: feature | defect | sprint (default feature)"),
				"limit": schema.Integer("max rows to return, default 8, cap 20"),
			}, "query"),
			Run: runSearchEntities,
		},
		{
			Name:        "sentia_get_run_status",
			Description: "Get the workflow-run status of a feature: the latest run, its current node (B1..B8), and — when it waits on a human gate — the gate role whose approval unblocks it. Use it for questions like \"where is F0007 stuck\".",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"feature_key": schema.String("feature key, e.g. F0007"),
			}, "feature_key"),
			Run: runGetRunStatus,
		},
	}
}

// entityRow is the model-ready search hit (Anthropic: keys and titles, not raw ids).
type entityRow struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`
	Extra string `json:"extra,omitempty"`
}

func runSearchEntities(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	query := strings.TrimSpace(argString(args, "query"))
	if query == "" {
		return Result{Content: "query must not be empty"}, nil
	}
	kind := argString(args, "kind")
	if kind == "" {
		kind = "feature"
	}
	limit := argInt(args, "limit", 8)
	if limit < 1 {
		limit = 1
	}
	if limit > 20 {
		limit = 20
	}
	all := d.St.IsSysAdmin(d.User)
	projects := d.St.MemberProjectIDs(d.User.ID)

	var rows []entityRow
	switch kind {
	case "feature":
		var (
			list  []model.Feature
			total int64
			err   error
		)
		if all {
			list, total, err = d.St.ListFeaturesPage(0, query, "", 1, limit)
		} else {
			list, total, err = d.St.ListFeaturesPageScoped(projects, query, "", 1, limit)
		}
		_ = total
		if err != nil {
			return Result{Content: "feature search failed: " + err.Error()}, nil
		}
		for _, f := range list {
			rows = append(rows, entityRow{Key: f.Key, Title: f.Title, State: f.State})
		}
	case "defect":
		var (
			list  []model.Defect
			total int64
			err   error
		)
		if all {
			list, total, err = d.St.ListDefectsPage("", "", 0, 0, query, 1, limit)
		} else {
			list, total, err = d.St.ListDefectsPageScoped("", "", 0, projects, query, 1, limit)
		}
		_ = total
		if err != nil {
			return Result{Content: "defect search failed: " + err.Error()}, nil
		}
		for _, x := range list {
			rows = append(rows, entityRow{Key: x.Key, Title: x.Title, State: x.Status, Extra: x.Severity})
		}
	case "sprint":
		sprints, err := d.St.ListSprints(0)
		if err != nil {
			return Result{Content: "sprint search failed: " + err.Error()}, nil
		}
		allowed := map[int64]bool{}
		if !all {
			for _, id := range projects {
				allowed[id] = true
			}
		}
		q := strings.ToLower(query)
		for _, x := range sprints {
			if !all && !allowed[x.ProjectID] {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(x.Name), q) {
				continue
			}
			rows = append(rows, entityRow{Key: x.Key, Title: x.Name, State: x.StartDate + " ~ " + x.EndDate})
			if len(rows) >= limit {
				break
			}
		}
	default:
		return Result{Content: "kind must be feature | defect | sprint"}, nil
	}

	if len(rows) == 0 {
		return Result{Content: fmt.Sprintf("no %s matched %q", kind, query)}, nil
	}
	var sb strings.Builder
	for i, r := range rows {
		fmt.Fprintf(&sb, "%d. %s %s — %s", i+1, r.Key, r.Title, r.State)
		if r.Extra != "" {
			fmt.Fprintf(&sb, " (%s)", r.Extra)
		}
		sb.WriteString("\n")
	}
	return Result{Content: sb.String()}, nil
}

func runGetRunStatus(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	key := strings.TrimSpace(argString(args, "feature_key"))
	if key == "" {
		return Result{Content: "feature_key must not be empty"}, nil
	}
	f, err := d.St.FeatureByKey(key)
	if err != nil {
		return Result{Content: fmt.Sprintf("feature %s not found; check the key or call sentia_search_entities first", key)}, nil
	}
	runs, err := d.St.ListRuns(f.ID)
	if err != nil {
		return Result{Content: "run lookup failed: " + err.Error()}, nil
	}
	if len(runs) == 0 {
		return Result{Content: fmt.Sprintf("feature %s (%s) has no workflow run yet; it can be started from chat via sentia_start_workflow_run after the user confirms", f.Key, f.Title)}, nil
	}
	run := runs[0] // ListRuns orders newest first
	line := fmt.Sprintf("feature %s %s — latest run %s: status=%s current_node=%s", f.Key, f.Title, run.Key, run.Status, run.CurrentNode)
	if run.Status == "waiting_gate" {
		if node, nerr := d.St.GetNode(run.ID, run.CurrentNode); nerr == nil && node.Status == "waiting_gate" {
			line += fmt.Sprintf(", waiting for the %s gate approval (gate role: %s)", run.CurrentNode, node.GateRole)
		}
	}
	return Result{Content: line, Card: EntityCard{Kind: "run", Key: run.Key, ID: run.ID, Title: f.Title}}, nil
}

// ---------- arg helpers shared by all entries ----------

func argString(args map[string]any, k string) string {
	s, _ := args[k].(string)
	return s
}

func argInt(args map[string]any, k string, def int) int {
	if v, ok := args[k].(float64); ok && v > 0 {
		return int(v)
	}
	return def
}
