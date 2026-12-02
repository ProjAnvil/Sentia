// tools_kb.go: the single kbcli tool. kbcli is the retrieval layer only — the
// agent reads evidence files itself through sentia_read_file / sentia_grep and
// writes the answer. The tool is manifest entry number one so every chat and MCP
// projection exposes the same contract.
package agenttools

import (
	"context"
	"fmt"
	"strings"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/textutil"
)

// KBSearchResult is the service seam result. Stages are collected even when a
// strict search fails, so a failed call still reports what ran. Hits are never
// reordered here: kbcli owns the global ranking.
type KBSearchResult struct {
	Outcome  engine.SearchOutcome
	Stages   []engine.StageReport
	Notices  []string          // skipped KBs and why the user must act
	Statuses map[string]string // host index status by engine KB id
}

// KBSearcher is the injected seam the handler calls. A concrete kb.Service
// implements it; tests substitute a fake without loading an engine.
type KBSearcher interface {
	Search(ctx context.Context, projectID, sessionID int64, query, language string) (KBSearchResult, error)
}

// kbEntries is the kbcli projection of the manifest. Only kbcli_search exists:
// file reads and greps stay Sentia tools, never kbcli ones.
func kbEntries() []Entry {
	return []Entry{
		{
			Name:        "kbcli_search",
			Description: "Search the current project's knowledge bases for evidence. Use the user's original words or a self-contained rewrite as the query. Returns one globally ranked list with evidence numbers, knowledge base ids, paths, line ranges and titles.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"query": schema.String("Use the user's original words or a self-contained rewrite"),
			}, "query"),
			Run: runKBSearch,
		},
	}
}

// KBSearchCard is the structured payload the chat UI and the persisted event
// log read: stage reports live on the existing tool_end event, evidence rides
// the existing citations event, and both stay in app_chat_messages.events.
type KBSearchCard struct {
	Kind     string           `json:"kind"`
	Stages   []map[string]any `json:"stages,omitempty"`
	Evidence []map[string]any `json:"evidence,omitempty"`
	Indexes  []map[string]any `json:"indexes,omitempty"`
}

func runKBSearch(ctx context.Context, d *Deps, args map[string]any) (res Result, err error) {
	auditResult := "invalid_query"
	auditHits := 0
	var auditStages []engine.StageReport
	defer func() {
		if d == nil || d.St == nil {
			return
		}
		detail := fmt.Sprintf("project=%d session=%d result=%s hits=%d stages=%s",
			d.ProjectID, d.SessionID, auditResult, auditHits, stageSummary(auditStages))
		d.St.AuditVia(userID(d), userName(d), "chat.kb_search", "kb", 0, detail, "agent", d.RequestID)
	}()

	query := strings.TrimSpace(argString(args, "query"))
	if query == "" {
		return Result{Content: "query must not be empty"}, nil
	}
	if d == nil || d.KB == nil {
		auditResult = "unavailable"
		return Result{Content: "KB_ENGINE_UNAVAILABLE: the knowledge base search service is not configured for this session. Ask the administrator to check the KB engine setup."}, nil
	}
	if d.ProjectID <= 0 {
		auditResult = "no_project"
		return Result{Content: "SELECT_PROJECT: no project is selected for this chat turn. Ask the user to select a project and retry; the tool never guesses a project."}, nil
	}
	result, err := d.KB.Search(ctx, d.ProjectID, d.SessionID, query, d.Language)
	auditStages = result.Stages
	auditHits = len(result.Outcome.Hits)
	if err != nil {
		auditResult = "failed"
		return Result{
			Content: "KB_ENGINE_UNAVAILABLE: knowledge base search failed (" + err.Error() +
				"). Ask the administrator to check the KB engine and index status. No evidence was returned.",
			Card: KBSearchCard{Kind: "kb_search", Stages: stageMaps(result.Stages)},
		}, nil
	}

	auditResult = "ok"
	card := KBSearchCard{
		Kind:    "kb_search",
		Stages:  stageMaps(result.Stages),
		Indexes: indexMaps(result.Outcome.KBs, result.Statuses),
	}
	ledger := d.Ledger
	if ledger == nil {
		ledger = engine.NewLedger()
	}
	numbers, _ := ledger.Register(result.Outcome.Hits)
	var sb strings.Builder
	for i, h := range result.Outcome.Hits {
		number := numbers[i]
		lines := lineLabel(h)
		if lines == "" {
			lines = "unknown lines"
		}
		fmt.Fprintf(&sb, "[%d] (%s) %s:%s — %s\n", number, h.KB, h.Path, lines, evidenceTitle(h))
		fmt.Fprintf(&sb, "%s\n", textutil.Truncate(h.Text, 300))
		card.Evidence = append(card.Evidence, map[string]any{
			"number":  number,
			"kb":      h.KB,
			"path":    h.Path,
			"source":  h.Source,
			"lines":   lineLabel(h),
			"title":   h.Title,
			"heading": h.Heading,
			"excerpt": textutil.Truncate(h.Text, 300),
		})
	}
	if len(result.Outcome.Hits) == 0 {
		sb.WriteString("No evidence was found in the selected project's knowledge bases.\n")
	}
	for _, notice := range result.Notices {
		sb.WriteString(notice + "\n")
	}
	for _, info := range result.Outcome.KBs {
		status := result.Statuses[info.KB]
		staleFields := append([]string(nil), info.StaleFields...)
		if status == "building" || status == "updating" || status == "has_updates" {
			staleFields = append(staleFields, status)
		}
		stale := len(staleFields) > 0
		marker := "current"
		if stale {
			marker = "stale: " + strings.Join(staleFields, ", ")
		}
		fmt.Fprintf(&sb, "index %s: built %s, status %s\n", info.KB, info.BuiltAt.UTC().Format("2006-01-02T15:04:05Z"), marker)
	}
	return Result{Content: sb.String(), Card: card}, nil
}

func evidenceTitle(h engine.Hit) string {
	if h.Heading != "" {
		return h.Heading
	}
	return h.Title
}

func lineLabel(h engine.Hit) string {
	if h.Lines.Start > 0 {
		if h.Lines.End > h.Lines.Start {
			return fmt.Sprintf("%d-%d", h.Lines.Start, h.Lines.End)
		}
		return fmt.Sprintf("%d", h.Lines.Start)
	}
	if h.Page > 0 {
		return fmt.Sprintf("page %d", h.Page)
	}
	return ""
}

// stageSummary renders the engine's typed stage reports for the audit trail:
// name, configured/ran values and the error code when a stage failed. It never
// reorders or drops a stage.
func stageSummary(reports []engine.StageReport) string {
	parts := make([]string, 0, len(reports))
	for _, r := range reports {
		part := string(r.Name) + ":configured=" + string(r.Configured) + ",ran=" + string(r.Ran)
		if r.Err != nil {
			part += ",error=" + string(r.Err.Code)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ";")
}

func stageMaps(reports []engine.StageReport) []map[string]any {
	out := make([]map[string]any, 0, len(reports))
	for _, r := range reports {
		entry := map[string]any{
			"name":        string(r.Name),
			"configured":  string(r.Configured),
			"ran":         string(r.Ran),
			"duration_ms": r.Duration.Milliseconds(),
		}
		if r.Err != nil {
			entry["error"] = r.Err.Error()
			entry["error_code"] = string(r.Err.Code)
		}
		out = append(out, entry)
	}
	return out
}

func indexMaps(infos []engine.IndexInfo, statuses map[string]string) []map[string]any {
	out := make([]map[string]any, 0, len(infos))
	for _, info := range infos {
		fields := append([]string(nil), info.StaleFields...)
		if status := statuses[info.KB]; status == "building" || status == "updating" || status == "has_updates" {
			fields = append(fields, status)
		}
		entry := map[string]any{
			"kb":           info.KB,
			"chunks":       info.Chunks,
			"built_at":     info.BuiltAt.UTC().Format("2006-01-02T15:04:05Z"),
			"stale":        len(fields) > 0,
			"stale_fields": fields,
		}
		if status := statuses[info.KB]; status != "" {
			entry["status"] = status
		}
		out = append(out, entry)
	}
	return out
}
