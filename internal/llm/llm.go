// Package llm 定义 LLM 客户端抽象（Porto 范式）：
// Complete / Stream / Structured 三种调用 + 规则降级。
// 模型是质量放大器，不是功能开关（D6）：LLM 不可用时所有功能有降级路径。
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

var ErrUnavailable = errors.New("LLM unavailable")

// Provider 是可插拔 LLM 端点。
// 四种调用对齐 Porto 范式：Complete / Stream / Structured / WithTools（D 层）。
type Provider interface {
	Available() bool
	Complete(ctx context.Context, system, user string) (string, error)
	Stream(ctx context.Context, system, user string) (<-chan string, <-chan error)
	Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error)
	WithTools(ctx context.Context, system, user string, tools []Tool) (string, error)
}

// Tool 是模型可调用工具（OpenAI function calling 范式）。
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"` // JSON Schema
	Run         func(ctx context.Context, argsJSON string) (string, error)
}

// FromEnv 按环境变量构造 provider；未配置时返回不可用的 provider（全链路降级）。
// SENTIA_LLM_BASE / SENTIA_LLM_KEY / SENTIA_LLM_MODEL
func FromEnv() Provider {
	base := os.Getenv("SENTIA_LLM_BASE")
	key := os.Getenv("SENTIA_LLM_KEY")
	model := os.Getenv("SENTIA_LLM_MODEL")
	if model == "" {
		model = "gpt-4o-mini"
	}
	if base == "" {
		return &noop{}
	}
	return &openAI{base: strings.TrimRight(base, "/"), key: key, model: model, client: &http.Client{Timeout: 120 * time.Second}}
}

type openAI struct {
	base   string
	key    string
	model  string
	client *http.Client
}

func (o *openAI) Available() bool { return true }

type chatMsg struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type toolSpec struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters,omitempty"`
	} `json:"function"`
}

type chatReq struct {
	Model    string     `json:"model"`
	Messages []chatMsg  `json:"messages"`
	Tools    []toolSpec `json:"tools,omitempty"`
	Stream   bool       `json:"stream"`
}

func (o *openAI) call(ctx context.Context, req chatReq) (*http.Response, error) {
	b, _ := json.Marshal(req)
	r, err := http.NewRequestWithContext(ctx, "POST", o.base+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if o.key != "" {
		r.Header.Set("Authorization", "Bearer "+o.key)
	}
	resp, err := o.client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return nil, fmt.Errorf("%w: status %d: %s", ErrUnavailable, resp.StatusCode, body)
	}
	return resp, nil
}

func (o *openAI) Complete(ctx context.Context, system, user string) (string, error) {
	resp, err := o.call(ctx, chatReq{Model: o.model, Messages: []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}}})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Choices []struct {
			Message chatMsg `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("LLM returned empty result")
	}
	return out.Choices[0].Message.Content, nil
}

func (o *openAI) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	out := make(chan string, 16)
	errc := make(chan error, 1)
	go func() {
		defer close(out)
		defer close(errc)
		resp, err := o.call(ctx, chatReq{Model: o.model, Stream: true,
			Messages: []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}}})
		if err != nil {
			errc <- err
			return
		}
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "[DONE]" {
				return
			}
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(data), &chunk) == nil && len(chunk.Choices) > 0 {
				if c := chunk.Choices[0].Delta.Content; c != "" {
					select {
					case out <- c:
					case <-ctx.Done():
						return
					}
				}
			}
		}
		if err := sc.Err(); err != nil {
			errc <- err
		}
	}()
	return out, errc
}

func (o *openAI) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	// OpenAI 兼容端点的 JSON mode：要求模型只输出 JSON。
	prompt := user + "\n\n只输出符合以下 JSON Schema 的 JSON，不要输出其他内容：\n" + mustMarshal(schema)
	s, err := o.Complete(ctx, system, prompt)
	if err != nil {
		return nil, err
	}
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("LLM output is not valid JSON: %v", err)
	}
	return raw, nil
}

// maxToolRounds 限制 WithTools 的工具调用轮数，防止死循环。
const maxToolRounds = 5

// WithTools function calling：模型决定调用工具，执行结果回灌后再生成最终回答。
func (o *openAI) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	specs := make([]toolSpec, len(tools))
	for i, t := range tools {
		specs[i].Type = "function"
		specs[i].Function.Name = t.Name
		specs[i].Function.Description = t.Description
		specs[i].Function.Parameters = t.Parameters
	}
	msgs := []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}}
	for round := 0; round < maxToolRounds; round++ {
		resp, err := o.call(ctx, chatReq{Model: o.model, Messages: msgs, Tools: specs})
		if err != nil {
			return "", err
		}
		var out struct {
			Choices []struct {
				Message chatMsg `json:"message"`
			} `json:"choices"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			resp.Body.Close()
			return "", err
		}
		resp.Body.Close()
		if len(out.Choices) == 0 {
			return "", errors.New("LLM returned empty result")
		}
		m := out.Choices[0].Message
		if len(m.ToolCalls) == 0 {
			return m.Content, nil
		}
		msgs = append(msgs, m)
		for _, tc := range m.ToolCalls {
			result := fmt.Sprintf("工具 %s 不存在", tc.Function.Name)
			for _, t := range tools {
				if t.Name == tc.Function.Name && t.Run != nil {
					r, err := t.Run(ctx, tc.Function.Arguments)
					if err != nil {
						r = "执行出错: " + err.Error()
					}
					result = r
					break
				}
			}
			msgs = append(msgs, chatMsg{Role: "tool", ToolCallID: tc.ID, Content: result})
		}
	}
	return "", fmt.Errorf("tool calls exceeded %d rounds, aborting", maxToolRounds)
}

func mustMarshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// noop：LLM 未配置时的降级 provider，所有调用返回 ErrUnavailable。
type noop struct{}

func (n *noop) Available() bool { return false }
func (n *noop) Complete(ctx context.Context, system, user string) (string, error) {
	return "", ErrUnavailable
}
func (n *noop) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	out := make(chan string)
	errc := make(chan error, 1)
	close(out)
	errc <- ErrUnavailable
	close(errc)
	return out, errc
}
func (n *noop) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	return nil, ErrUnavailable
}
func (n *noop) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	return "", ErrUnavailable
}

// ---------- 动态 provider：网页设置即时生效 ----------

// SettingGetter 由 store 实现。
type SettingGetter interface {
	GetSetting(key string) string
}

// maskOutbound 按 llm.mask 设置（每行一条正则）脱敏出站内容；无效行跳过。
func (d *Dynamic) maskOutbound(s string) string {
	rules := d.Src.GetSetting("llm.mask")
	if strings.TrimSpace(rules) == "" || s == "" {
		return s
	}
	for _, line := range strings.Split(rules, "\n") {
		pat := strings.TrimSpace(line)
		if pat == "" {
			continue
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			continue
		}
		s = re.ReplaceAllString(s, "[已脱敏]")
	}
	return s
}

// Dynamic 每次调用都从设置读取配置构建 provider：网页保存后立即生效，无需重启。
type Dynamic struct {
	Src SettingGetter
}

func NewDynamic(src SettingGetter) *Dynamic { return &Dynamic{Src: src} }

// NewDynamicFromStore 兼容旧签名的便捷构造（*store.Store 实现 SettingGetter）。
func (d *Dynamic) current() Provider {
	base := d.Src.GetSetting("llm.base")
	if base == "" {
		return &noop{}
	}
	model := d.Src.GetSetting("llm.model")
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &openAI{
		base:   strings.TrimRight(base, "/"),
		key:    d.Src.GetSetting("llm.key"),
		model:  model,
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (d *Dynamic) Available() bool { return d.current().Available() }
func (d *Dynamic) Complete(ctx context.Context, system, user string) (string, error) {
	return d.current().Complete(ctx, d.maskOutbound(system), d.maskOutbound(user))
}
func (d *Dynamic) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	return d.current().Stream(ctx, d.maskOutbound(system), d.maskOutbound(user))
}
func (d *Dynamic) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	return d.current().Structured(ctx, d.maskOutbound(system), d.maskOutbound(user), schema)
}
func (d *Dynamic) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	return d.current().WithTools(ctx, d.maskOutbound(system), d.maskOutbound(user), tools)
}

// TestConnection 用当前设置做一次短超时连通性测试。
func (d *Dynamic) TestConnection(ctx context.Context) (string, error) {
	if !d.Available() {
		return "", ErrUnavailable
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p := d.current()
	if o, ok := p.(*openAI); ok {
		o.client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := p.Complete(cctx, "你是连通性测试。", "只回复：ok")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}
