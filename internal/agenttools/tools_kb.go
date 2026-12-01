// tools_kb.go: the single kbcli tool. kbcli is the retrieval layer only — the
// agent reads evidence files itself through sentia_read_file / sentia_grep and
// writes the answer. The tool is manifest entry number one so every chat and MCP
// projection exposes the same contract.
package agenttools

import (
	"context"
	"strings"

	"github.com/ProjAnvil/kbcli/engine"
	"github.com/projanvil/langchain-golang/core/schema"
)

// KBSearchResult is the service seam result. Stages are collected even when a
// strict search fails, so a failed call still reports what ran. Hits are never
// reordered here: kbcli owns the global ranking.
type KBSearchResult struct {
	Outcome engine.SearchOutcome
	Stages  []engine.StageReport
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

func runKBSearch(ctx context.Context, d *Deps, args map[string]any) (Result, error) {
	query := strings.TrimSpace(argString(args, "query"))
	if query == "" {
		return Result{Content: "query must not be empty"}, nil
	}
	if d == nil || d.KB == nil {
		return Result{Content: "KB_ENGINE_UNAVAILABLE: the knowledge base search service is not configured for this session. Ask the administrator to check the KB engine setup."}, nil
	}
	if d.ProjectID <= 0 {
		return Result{Content: "SELECT_PROJECT: no project is selected for this chat turn. Ask the user to select a project and retry; the tool never guesses a project."}, nil
	}
	// The full handler (evidence, ledger and events) is added in S3.4.
	return Result{Content: "kbcli_search handler is not available in this build"}, nil
}
