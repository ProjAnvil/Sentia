// Package llm defines the LLM client abstraction (Porto pattern):
// Complete / Stream / Structured call styles + rule-based degradation.
// The model is a quality amplifier, not a feature switch (D6): every feature has a degraded path when the LLM is unavailable.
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

// Provider is a pluggable LLM endpoint.
// Four call styles aligned with the Porto pattern: Complete / Stream / Structured / WithTools (layer D).
type Provider interface {
	Available() bool
	Complete(ctx context.Context, system, user string) (string, error)
	Stream(ctx context.Context, system, user string) (<-chan string, <-chan error)
	Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error)
	WithTools(ctx context.Context, system, user string, tools []Tool) (string, error)
}

// Tool is a model-invokable tool (OpenAI function-calling pattern).
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"` // JSON Schema
	Run         func(ctx context.Context, argsJSON string) (string, error)
}

// FromEnv builds a provider from environment variables; unconfigured, it returns an unusable provider (whole-chain degradation).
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
	// JSON mode of the OpenAI-compatible endpoint: asks the model to output JSON only.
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

// maxToolRounds caps the tool-call rounds of WithTools, preventing infinite loops.
const maxToolRounds = 5

// WithTools function calling: the model decides to call tools; execution results are fed back before the final answer is generated.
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

// noop: the degraded provider when the LLM is unconfigured — every call returns ErrUnavailable.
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

// ---------- Dynamic provider: web settings take effect immediately ----------

// SettingGetter is implemented by store.
type SettingGetter interface {
	GetSetting(key string) string
}

// maskOutbound redacts outbound content per the llm.mask setting (one regex per line); invalid lines skipped.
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

// Dynamic builds a provider from sys_core_settings on every call: saving in the web UI takes effect immediately, no restart needed.
type Dynamic struct {
	Src SettingGetter
}

func NewDynamic(src SettingGetter) *Dynamic { return &Dynamic{Src: src} }

// NewDynamicFromStore: convenience constructor for the legacy signature (*store.Store implements SettingGetter).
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

// ---------- Task-scoped providers: per-task agent config slots (2026-11-19) ----------

// Task slot ids (workflow node side of the per-task agent configuration): requirement = B1
// requirements analysis, spec = B4, plan = B5, testcase = B6, release = B8 document generation.
const (
	TaskRequirement = "requirement"
	TaskSpec        = "spec"
	TaskPlan        = "plan"
	TaskTestcase    = "testcase"
	TaskRelease     = "release"
)

// Tasks is the canonical slot list (settings UI iterates this order).
var Tasks = []string{TaskRequirement, TaskSpec, TaskPlan, TaskTestcase, TaskRelease}

// DynamicTask wraps a task-scoped provider: settings keys llm.task.<slot>.{base,model,key}
// override the global llm.* trio for that slot; an empty task base inherits the default
// (the "inherit default" switch in the settings UI writes an empty base). Masking applies
// on every call like Dynamic.
type DynamicTask struct {
	Src  SettingGetter
	Task string
}

// NewDynamicTask builds the task-scoped provider for one slot.
func NewDynamicTask(src SettingGetter, task string) *DynamicTask {
	return &DynamicTask{Src: src, Task: task}
}

// setting reads slot-first, default-fallback: the task key when non-empty, else llm.<field>.
func (d *DynamicTask) setting(field string) string {
	if v := strings.TrimSpace(d.Src.GetSetting("llm.task." + d.Task + "." + field)); v != "" {
		return v
	}
	return d.Src.GetSetting("llm." + field)
}

func (d *DynamicTask) current() Provider {
	base := d.setting("base")
	if base == "" {
		return &noop{}
	}
	model := d.setting("model")
	if model == "" {
		model = "gpt-4o-mini"
	}
	return &openAI{
		base:   strings.TrimRight(base, "/"),
		key:    d.setting("key"),
		model:  model,
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (d *DynamicTask) Available() bool { return d.current().Available() }
func (d *DynamicTask) Complete(ctx context.Context, system, user string) (string, error) {
	return d.current().Complete(ctx, maskOutbound(d.Src, system), maskOutbound(d.Src, user))
}
func (d *DynamicTask) Stream(ctx context.Context, system, user string) (<-chan string, <-chan error) {
	return d.current().Stream(ctx, maskOutbound(d.Src, system), maskOutbound(d.Src, user))
}
func (d *DynamicTask) Structured(ctx context.Context, system, user string, schema map[string]any) (json.RawMessage, error) {
	return d.current().Structured(ctx, maskOutbound(d.Src, system), maskOutbound(d.Src, user), schema)
}
func (d *DynamicTask) WithTools(ctx context.Context, system, user string, tools []Tool) (string, error) {
	return d.current().WithTools(ctx, maskOutbound(d.Src, system), maskOutbound(d.Src, user), tools)
}

// maskOutbound is the free function half of Dynamic.maskOutbound (shared with DynamicTask).
func maskOutbound(src SettingGetter, s string) string {
	d := &Dynamic{Src: src}
	return d.maskOutbound(s)
}

// TestConnection runs a short-timeout connectivity test with the current settings.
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
