package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWithTools verifies the function-calling loop: in the first round the model requests a tool; in the second round it gives the final answer after receiving the result.
func TestWithTools(t *testing.T) {
	var gotTools []toolSpec
	var toolResult string
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req chatReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			gotTools = req.Tools
			json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{
					"role": "assistant",
					"tool_calls": []map[string]any{{
						"id":   "call_1",
						"type": "function",
						"function": map[string]any{
							"name":      "lookup",
							"arguments": `{"query":"acct"}`,
						},
					}},
				}}},
			})
			return
		}
		// round 2: must carry assistant(tool_calls) + tool messages
		if len(req.Messages) != 4 || req.Messages[3].Role != "tool" || req.Messages[3].ToolCallID != "call_1" {
			t.Errorf("第二轮消息不对: %+v", req.Messages)
		}
		toolResult = req.Messages[3].Content
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "最终回答"}}},
		})
	}))
	defer srv.Close()

	o := &openAI{base: srv.URL, model: "m", client: srv.Client()}
	ans, err := o.WithTools(context.Background(), "sys", "user", []Tool{{
		Name:        "lookup",
		Description: "查物料",
		Parameters:  map[string]any{"type": "object"},
		Run: func(ctx context.Context, args string) (string, error) {
			if args != `{"query":"acct"}` {
				t.Errorf("工具参数不对: %s", args)
			}
			return "工具结果", nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if ans != "最终回答" {
		t.Errorf("回答不对: %s", ans)
	}
	if len(gotTools) != 1 || gotTools[0].Function.Name != "lookup" {
		t.Errorf("工具声明没传出: %+v", gotTools)
	}
	if toolResult != "工具结果" {
		t.Errorf("工具结果没回灌: %s", toolResult)
	}
}

// TestWithToolsNoCall: no tool loop when the model answers directly.
func TestWithToolsNoCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": "直接回答"}}},
		})
	}))
	defer srv.Close()
	o := &openAI{base: srv.URL, model: "m", client: srv.Client()}
	ans, err := o.WithTools(context.Background(), "s", "u", nil)
	if err != nil || ans != "直接回答" {
		t.Fatalf("ans=%q err=%v", ans, err)
	}
}

// TestMaskOutbound verifies the llm.mask scrubbing rules take effect before the request goes outbound.
func TestMaskOutbound(t *testing.T) {
	get := mapGetter(func(key string) string {
		if key == "llm.mask" {
			return "\\d{11}\nAKIA[0-9A-Z]+"
		}
		return ""
	})
	d := &Dynamic{Src: get}
	out := d.maskOutbound("手机号 13812345678，密钥 AKIAIOSFODNN7EXAMPLE 完")
	if strings.Contains(out, "13812345678") || strings.Contains(out, "AKIAIOSFODNN7EXAMPLE") {
		t.Errorf("脱敏失败: %s", out)
	}
	if !strings.Contains(out, "[已脱敏]") {
		t.Errorf("缺少替换标记: %s", out)
	}
}

type mapGetter func(key string) string

func (f mapGetter) GetSetting(key string) string { return f(key) }

var _ = io.Discard

// ---------- settings-shaped logic (cleanup coverage pass, 2026-11-20) ----------

type mapSrc map[string]string

func (m mapSrc) GetSetting(key string) string { return m[key] }

func TestMaskOutboundRules(t *testing.T) {
	d := &Dynamic{Src: mapSrc{"llm.mask": strings.Join([]string{"sk-[A-Za-z0-9]+", "((broken", `\bPII\w*`}, "\n")}}
	got := d.maskOutbound("token sk-abc123 and PIIphone here")
	if strings.Contains(got, "sk-abc123") || !strings.Contains(got, "[已脱敏]") {
		t.Fatalf("valid rules must redact, got %q", got)
	}
	if strings.Contains(got, "PIIphone") {
		t.Fatalf("the rule after an invalid line must still apply, got %q", got)
	}
	if got := (&Dynamic{Src: mapSrc{}}).maskOutbound("sk-1"); got != "sk-1" {
		t.Fatalf("no mask setting must pass through, got %q", got)
	}
	if got := d.maskOutbound(""); got != "" {
		t.Fatalf("empty input must stay empty, got %q", got)
	}
}

func TestTaskSettingOverrideChain(t *testing.T) {
	src := mapSrc{
		"llm.base": "https://global.example/v1", "llm.key": "gk", "llm.model": "gm",
		"llm.task.spec.base": "https://spec.example/v1", "llm.task.spec.model": "sm",
	}
	d := NewDynamicTask(src, "spec")
	if got := d.setting("base"); got != "https://spec.example/v1" {
		t.Fatalf("task base must win, got %q", got)
	}
	if got := d.setting("key"); got != "gk" {
		t.Fatalf("empty task key must inherit the default, got %q", got)
	}
	if got := d.setting("model"); got != "sm" {
		t.Fatalf("task model must win, got %q", got)
	}
	src["llm.task.spec.model"] = "   "
	if got := d.setting("model"); got != "gm" {
		t.Fatalf("whitespace slot value must inherit the default, got %q", got)
	}
	if got := NewDynamicTask(src, "release").setting("base"); got != "https://global.example/v1" {
		t.Fatalf("unmapped task must inherit, got %q", got)
	}
}

func TestDynamicUnavailableWithoutBase(t *testing.T) {
	if NewDynamic(mapSrc{}).Available() {
		t.Fatal("no llm.base setting means unavailable")
	}
	if !NewDynamic(mapSrc{"llm.base": "https://x.example/v1"}).Available() {
		t.Fatal("a configured base must be available")
	}
}
