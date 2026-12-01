// tools_kb_test.go: manifest contract of the single kbcli tool. kbcli owns the
// retrieval; Sentia owns the agent loop and the two file tools.
package agenttools

import (
	"strings"
	"testing"

	"github.com/projanvil/langchain-golang/core/schema"
)

func TestKBCLIManifestEntry(t *testing.T) {
	var found []Entry
	for _, e := range Registry() {
		if strings.HasPrefix(e.Name, "kbcli_") {
			found = append(found, e)
		}
	}
	if len(found) != 1 || found[0].Name != "kbcli_search" {
		t.Fatalf("registry must expose exactly one kbcli tool named kbcli_search, got %d entries: %+v", len(found), found)
	}
	e := found[0]
	if e.Risk != RiskReadonly {
		t.Errorf("kbcli_search risk = %q, want %q", e.Risk, RiskReadonly)
	}
	if e.Action != "feature:read" {
		t.Errorf("kbcli_search action = %q, want %q", e.Action, "feature:read")
	}
	required, ok := e.Schema["required"].([]string)
	if !ok || len(required) != 1 || required[0] != "query" {
		t.Fatalf("kbcli_search required args = %v, want exactly [query]", e.Schema["required"])
	}
	props, ok := e.Schema["properties"].(map[string]any)
	if !ok || len(props) != 1 {
		t.Fatalf("kbcli_search properties = %v, want exactly one property", e.Schema["properties"])
	}
	query, ok := props["query"].(schema.Schema)
	if !ok || query["type"] != "string" {
		t.Fatalf("kbcli_search query property = %v, want a string schema", props["query"])
	}
	const wantDesc = "Use the user's original words or a self-contained rewrite"
	if desc, _ := query["description"].(string); !strings.Contains(desc, wantDesc) {
		t.Errorf("kbcli_search query description = %q, want it to contain %q", desc, wantDesc)
	}
}
