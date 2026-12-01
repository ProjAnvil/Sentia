// tools_kb.go: the single kbcli tool. kbcli is the retrieval layer only — the
// agent reads evidence files itself through sentia_read_file / sentia_grep and
// writes the answer. The tool is manifest entry number one so every chat and MCP
// projection exposes the same contract.
package agenttools

import (
	"context"

	"github.com/projanvil/langchain-golang/core/schema"
)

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

// runKBSearch is the S3.1 manifest seam; the handler is implemented in S3.4.
func runKBSearch(_ context.Context, _ *Deps, _ map[string]any) (Result, error) {
	return Result{Content: "kbcli_search handler is not available in this build"}, nil
}
