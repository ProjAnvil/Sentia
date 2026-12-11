package llm

import (
	"context"
	"testing"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	"github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/store"
)

// recordingChatModel captures every input it receives so tests can inspect
// what a wrapper forwarded to the inner model.
type recordingChatModel struct {
	invokes [][]messages.Message
	batches [][][]messages.Message
	streams [][]messages.Message
	bound   []tools.Tool
}

func (r *recordingChatModel) Invoke(_ context.Context, input []messages.Message, _ ...runnables.Option) (messages.Message, error) {
	r.invokes = append(r.invokes, append([]messages.Message(nil), input...))
	return messages.AI("reply"), nil
}

func (r *recordingChatModel) Batch(_ context.Context, inputs [][]messages.Message, _ ...runnables.Option) ([]messages.Message, error) {
	r.batches = append(r.batches, inputs)
	return make([]messages.Message, len(inputs)), nil
}

func (r *recordingChatModel) Stream(_ context.Context, input []messages.Message, _ ...runnables.Option) (runnables.Stream[messages.Message], error) {
	r.streams = append(r.streams, append([]messages.Message(nil), input...))
	return runnables.NewSliceStream([]messages.Message{messages.AI("reply")}), nil
}

func (r *recordingChatModel) InputSchema() schema.Schema {
	return schema.Schema{"type": "array", "description": "inner input"}
}

func (r *recordingChatModel) OutputSchema() schema.Schema {
	return schema.Schema{"type": "object", "description": "inner output"}
}

func (r *recordingChatModel) BindTools(boundTools []tools.Tool) (language.ChatModel, error) {
	r.bound = append([]tools.Tool(nil), boundTools...)
	return r, nil
}

func (r *recordingChatModel) Capabilities() language.ChatModelCapabilities {
	return language.ChatModelCapabilities{Streaming: true, ToolCalling: true}
}

func maskTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenPlain(t.TempDir()+"/mask.db", nil)
	if err != nil {
		t.Fatalf("open store for masking: %v", err)
	}
	if err := st.SetSetting("llm.mask", `sk-[A-Za-z0-9]+`); err != nil {
		t.Fatalf("set llm.mask: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func maskedTestMessage() messages.Message {
	return messages.Message{
		Role:          messages.RoleHuman,
		Content:       "use sk-abc123",
		ContentBlocks: []messages.ContentBlock{messages.TextBlock{Text: "also sk-def456"}},
		Name:          "sk-name-keep",
		ToolCalls: []messages.ToolCall{{
			ID: "call-1", Name: "sk-tool-keep", Args: map[string]any{"key": "sk-arg-keep"},
		}},
		AdditionalKwargs: map[string]any{"note": "sk-metadata-keep"},
	}
}

func TestMaskChatModelMasksInvokeInput(t *testing.T) {
	inner := &recordingChatModel{}
	wrapped := MaskChatModel(maskTestStore(t), inner)
	input := []messages.Message{maskedTestMessage()}

	if _, err := wrapped.Invoke(context.Background(), input); err != nil {
		t.Fatalf("Invoke through masked model: %v", err)
	}
	if len(inner.invokes) != 1 || len(inner.invokes[0]) != 1 {
		t.Fatalf("inner received %d invoke calls, want one call with one message", len(inner.invokes))
	}
	got := inner.invokes[0][0]
	if got.Content != "use [REDACTED]" {
		t.Errorf("forwarded Content = %q, want the masked text %q", got.Content, "use [REDACTED]")
	}
	if len(got.ContentBlocks) != 1 {
		t.Fatalf("forwarded %d content blocks, want 1", len(got.ContentBlocks))
	}
	text, ok := got.ContentBlocks[0].(messages.TextBlock)
	if !ok {
		t.Fatalf("forwarded block is %T, want messages.TextBlock", got.ContentBlocks[0])
	}
	if text.Text != "also [REDACTED]" {
		t.Errorf("forwarded TextBlock.Text = %q, want the masked text %q", text.Text, "also [REDACTED]")
	}
	if got.Name != "sk-name-keep" {
		t.Errorf("forwarded Name = %q, want %q: only text content may be masked", got.Name, "sk-name-keep")
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].Name != "sk-tool-keep" || got.ToolCalls[0].Args["key"] != "sk-arg-keep" {
		t.Errorf("forwarded ToolCalls = %+v, want the original tool call untouched", got.ToolCalls)
	}
	if got.AdditionalKwargs["note"] != "sk-metadata-keep" {
		t.Errorf("forwarded AdditionalKwargs = %+v, want the original metadata untouched", got.AdditionalKwargs)
	}
	if input[0].Content != "use sk-abc123" {
		t.Errorf("caller input was mutated: Content = %q, want %q", input[0].Content, "use sk-abc123")
	}
}

func TestMaskChatModelMasksBatchAndStreamInputs(t *testing.T) {
	inner := &recordingChatModel{}
	wrapped := MaskChatModel(maskTestStore(t), inner)
	inputs := [][]messages.Message{
		{{Role: messages.RoleHuman, Content: "first sk-abc123"}},
		{{Role: messages.RoleHuman, Content: "second sk-def456"}},
	}

	if _, err := wrapped.Batch(context.Background(), inputs); err != nil {
		t.Fatalf("Batch through masked model: %v", err)
	}
	if len(inner.batches) != 1 || len(inner.batches[0]) != 2 {
		t.Fatalf("inner received %d batch calls, want one call with two inputs", len(inner.batches))
	}
	if got := inner.batches[0][0][0].Content; got != "first [REDACTED]" {
		t.Errorf("first batch input Content = %q, want %q", got, "first [REDACTED]")
	}
	if got := inner.batches[0][1][0].Content; got != "second [REDACTED]" {
		t.Errorf("second batch input Content = %q, want %q", got, "second [REDACTED]")
	}

	if _, err := wrapped.Stream(context.Background(), []messages.Message{{Role: messages.RoleHuman, Content: "stream sk-ghi789"}}); err != nil {
		t.Fatalf("Stream through masked model: %v", err)
	}
	if len(inner.streams) != 1 || len(inner.streams[0]) != 1 {
		t.Fatalf("inner received %d stream calls, want one call with one message", len(inner.streams))
	}
	if got := inner.streams[0][0].Content; got != "stream [REDACTED]" {
		t.Errorf("stream input Content = %q, want %q", got, "stream [REDACTED]")
	}
}

func TestMaskChatModelDelegatesModelMethods(t *testing.T) {
	inner := &recordingChatModel{}
	wrapped := MaskChatModel(maskTestStore(t), inner)

	if got := wrapped.InputSchema(); got["description"] != "inner input" {
		t.Errorf("InputSchema = %v, want the inner model schema", got)
	}
	if got := wrapped.OutputSchema(); got["description"] != "inner output" {
		t.Errorf("OutputSchema = %v, want the inner model schema", got)
	}
	if got := wrapped.Capabilities(); !got.Streaming || !got.ToolCalling {
		t.Errorf("Capabilities = %+v, want the inner model capabilities", got)
	}

	tool, err := tools.NewSimple("lookup", "look up a document", func(context.Context, string) (tools.Result, error) {
		return tools.Result{}, nil
	})
	if err != nil {
		t.Fatalf("build test tool: %v", err)
	}
	bound, err := wrapped.BindTools([]tools.Tool{tool})
	if err != nil {
		t.Fatalf("BindTools: %v", err)
	}
	if len(inner.bound) != 1 || inner.bound[0].Name() != "lookup" {
		t.Errorf("inner bound tools = %+v, want the tool named lookup", inner.bound)
	}
	if _, err := bound.Invoke(context.Background(), []messages.Message{{Role: messages.RoleHuman, Content: "sk-bound123"}}); err != nil {
		t.Fatalf("Invoke on bound model: %v", err)
	}
	if got := inner.invokes[0][0].Content; got != "[REDACTED]" {
		t.Errorf("bound model forwarded Content = %q, want %q: masking must survive BindTools", got, "[REDACTED]")
	}
}
