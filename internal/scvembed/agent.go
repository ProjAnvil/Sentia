// Package scvembed drives the SCV engine in-process for agent-mode doc
// generation: Sentia's own langchain-golang agent (model, credentials and
// all) is injected through the supervisor façade, and the engine delivers
// its per-document task as the Human message of one Invoke call — the
// four project documents (README/SUMMARY/ARCHITECTURE/FILE_INDEX) come
// back as assistant messages without an API key ever reaching the engine.
package scvembed

import (
	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/langchain/agents"
)

// NewDocAgent builds the host-side documentation agent for the engine's
// agent-mode doc generation: tool-less (the per-document payload — the
// project-analyzer skill, the structure summary, and the template — is
// self-contained, tools would only burn turns) and checkpoint-free (a
// checkpointer shares thread state across the four per-document Invoke
// calls, letting one document's context pollute the next). The engine
// README prescribes exactly this shape; the perception agent (MCP tools,
// event middleware) is deliberately not reused here.
func NewDocAgent(model language.ChatModel) (*agents.Agent, error) {
	return agents.CreateAgent(model, nil)
}
