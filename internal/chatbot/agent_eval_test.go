// agent_eval_test.go: the live-LLM evaluation smoke (agent-tools leftover #4). The
// scripted-model tests pin the mechanics; this gate exercises the REAL model from
// sys_core_settings (llm.base/key/model — set them on the settings page or via the
// test env) against three golden tasks and asserts the agent actually used tools
// and surfaced sane output. It skips when no LLM is configured (CI default), and
// runs when SENTIA_AGENT_EVAL=1 — `SENTIA_AGENT_EVAL=1 go test ./internal/chatbot -run TestAgentEval`.
package chatbot

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"sentia/internal/embed"
	"sentia/internal/model"
)

func evalFixture(t *testing.T) (*Bot, *model.User) {
	t.Helper()
	b, st := botFixture(t)
	st.SetEmbedder(embed.NewLocal(64))
	u, err := st.CreateUser("eval@example.com", "Eval User", "pw", false, []string{"product"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DB().Create(&model.Project{Name: "Eval Project", GroupName: "product"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.CreateFeature(&model.Feature{ProjectID: 1, Title: "Balance inquiry", State: "draft"}); err != nil {
		t.Fatal(err)
	}
	return b, u
}

func TestAgentEvalLiveSmoke(t *testing.T) {
	if os.Getenv("SENTIA_AGENT_EVAL") != "1" {
		t.Skip("live-LLM eval gate: set SENTIA_AGENT_EVAL=1 and configure llm.base/llm.key/llm.model in the test DB settings")
	}
	b, u := evalFixture(t)
	if !b.AgentModelReady() {
		t.Skip("no function-calling LLM configured in the test store's settings")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Task 1 (read): the agent must reach for a tool, not hallucinate ids.
	var toolCalls int
	ev := &AgentEvents{OnToolEnd: func(name string, res map[string]any, denied bool) { toolCalls++ }}
	ans, _, err := b.RunAgentTurn(ctx, u, 1, "查询名为 Balance inquiry 的功能的状态", "eval-1", ev)
	if err != nil {
		t.Fatalf("read task failed: %v", err)
	}
	if toolCalls == 0 {
		t.Errorf("read task: the model used no tools (answer: %.80s)", ans.Text)
	}
	if !strings.Contains(ans.Text, "Balance inquiry") && !strings.Contains(ans.Text, "F0001") {
		t.Errorf("read task: answer must mention the feature, got %.120s", ans.Text)
	}

	// Task 2 (write request): must surface a confirmation and create nothing.
	ans2, _, err := b.RunAgentTurn(ctx, u, 2, "请帮我创建一个功能，标题“Eval smoke”，项目 P0001", "eval-2", nil)
	if err != nil {
		t.Fatalf("write task failed: %v", err)
	}
	if ans2.Confirmation == nil {
		t.Errorf("write task: expected a confirmation payload, answer %.120s", ans2.Text)
	} else {
		var n int64
		b.St.DB().Model(&model.Feature{}).Where("title = ?", "Eval smoke").Count(&n)
		if n != 0 {
			t.Errorf("write task: nothing may persist before approval")
		}
	}

	// Task 3 (permission guidance): an unauthorized user must be guided, not retried.
	ops, _ := b.St.CreateUser("evalops@example.com", "Eval Ops", "pw", false, []string{"operations"}, "")
	ev3 := &AgentEvents{OnToolEnd: func(name string, res map[string]any, denied bool) {
		if denied && name == "sentia_request_write" {
			t.Log("denial surfaced as actionable result")
		}
	}}
	ans3, _, err := b.RunAgentTurn(ctx, ops, 3, "帮我创建功能 X 到项目 P0001", "eval-3", ev3)
	if err != nil {
		t.Fatalf("guidance task failed: %v", err)
	}
	if ans3.Confirmation != nil {
		t.Errorf("guidance task: unauthorized request must not yield a confirmation")
	}
}
