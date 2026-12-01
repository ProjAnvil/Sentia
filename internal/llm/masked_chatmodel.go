package llm

import (
	"context"

	"github.com/projanvil/langchain-golang/core/language"
	"github.com/projanvil/langchain-golang/core/messages"
	"github.com/projanvil/langchain-golang/core/runnables"
	"github.com/projanvil/langchain-golang/core/schema"
	"github.com/projanvil/langchain-golang/core/tools"

	"sentia/internal/store"
)

// maskedChatModel redacts outbound message text before the inner model sees it.
type maskedChatModel struct {
	src   SettingGetter
	inner language.ChatModel
}

// MaskChatModel wraps m so that message Content and TextBlock.Text are masked
// per the llm.mask setting. Tool calls and metadata are forwarded untouched.
func MaskChatModel(st *store.Store, m language.ChatModel) language.ChatModel {
	return &maskedChatModel{src: st, inner: m}
}

// maskInput returns a copy of input with its text content masked. The caller's
// messages and content blocks are left unchanged.
func (c *maskedChatModel) maskInput(input []messages.Message) []messages.Message {
	out := make([]messages.Message, len(input))
	copy(out, input)
	for i := range out {
		out[i].Content = maskOutbound(c.src, out[i].Content)
		if len(out[i].ContentBlocks) == 0 {
			continue
		}
		blocks := make([]messages.ContentBlock, len(out[i].ContentBlocks))
		copy(blocks, out[i].ContentBlocks)
		for j, block := range blocks {
			if text, ok := block.(messages.TextBlock); ok {
				text.Text = maskOutbound(c.src, text.Text)
				blocks[j] = text
			}
		}
		out[i].ContentBlocks = blocks
	}
	return out
}

func (c *maskedChatModel) Invoke(ctx context.Context, input []messages.Message, opts ...runnables.Option) (messages.Message, error) {
	return c.inner.Invoke(ctx, c.maskInput(input), opts...)
}

func (c *maskedChatModel) Batch(ctx context.Context, inputs [][]messages.Message, opts ...runnables.Option) ([]messages.Message, error) {
	masked := make([][]messages.Message, len(inputs))
	for i, input := range inputs {
		masked[i] = c.maskInput(input)
	}
	return c.inner.Batch(ctx, masked, opts...)
}

func (c *maskedChatModel) Stream(ctx context.Context, input []messages.Message, opts ...runnables.Option) (runnables.Stream[messages.Message], error) {
	return c.inner.Stream(ctx, c.maskInput(input), opts...)
}

func (c *maskedChatModel) InputSchema() schema.Schema {
	return c.inner.InputSchema()
}

func (c *maskedChatModel) OutputSchema() schema.Schema {
	return c.inner.OutputSchema()
}

func (c *maskedChatModel) BindTools(boundTools []tools.Tool) (language.ChatModel, error) {
	bound, err := c.inner.BindTools(boundTools)
	if err != nil {
		return nil, err
	}
	return &maskedChatModel{src: c.src, inner: bound}, nil
}

func (c *maskedChatModel) Capabilities() language.ChatModelCapabilities {
	return c.inner.Capabilities()
}
