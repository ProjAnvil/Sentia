package agent

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	claude "github.com/ProjAnvil/claude-agent-sdk-golang"
)

// lookHelper resolves the test helper binary from PATH; skip the cases when absent from the environment
// (true/false ship with the system on both darwin/linux, with differing paths).
func lookHelper(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("环境缺少 %s,跳过: %v", name, err)
	}
	return p
}

// settingsMap closures the map into the settings-reading function the Executor needs.
func settingsMap(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// taskBranchForPolicy is the working branch shared by policy tests.
const taskBranchForPolicy = "sentia/feature-7-1700000000"

func TestFindExecutor(t *testing.T) {
	ex, err := FindExecutor("claude")
	if err != nil {
		t.Fatalf("FindExecutor(claude) should not fail: %v", err)
	}
	if ex.Name() != "claude" {
		t.Errorf("Name() = %q, want %q", ex.Name(), "claude")
	}

	if _, err := FindExecutor("no-such-executor"); err == nil {
		t.Fatal("FindExecutor(unknown) should fail and return nil")
	} else if !strings.Contains(err.Error(), "no-such-executor") {
		t.Errorf("error should contain the executor name, got: %v", err)
	}

	names := Executors()
	if len(names) == 0 {
		t.Fatal("Executors() should contain at least claude")
	}
}

func TestClaudeExecutorUnavailable(t *testing.T) {
	t.Run("cli 不在位", func(t *testing.T) {
		ex := NewClaudeExecutor(settingsMap(map[string]string{
			SettingAgentCLIPath: "/definitely/not/here/claude-zh",
		}))
		ok, reason := ex.Available()
		if ok {
			t.Fatal("when cli_path is missing, Available should be false")
		}
		if !strings.Contains(reason, "claude") {
			t.Errorf("reason should contain \"claude\", got: %q", reason)
		}
	})

	t.Run("version 探测失败", func(t *testing.T) {
		falseBin := lookHelper(t, "false") // Exists but --version necessarily exits non-zero
		ex := NewClaudeExecutor(settingsMap(map[string]string{
			SettingAgentCLIPath: falseBin,
		}))
		ok, reason := ex.Available()
		if ok {
			t.Fatalf("%s --version exits nonzero, Available should be false", falseBin)
		}
		if reason == "" {
			t.Error("failure reason should not be empty")
		}
	})

	t.Run("可用", func(t *testing.T) {
		trueBin := lookHelper(t, "true") // Exists and exits zero for any arguments
		ex := NewClaudeExecutor(settingsMap(map[string]string{
			SettingAgentCLIPath: trueBin,
		}))
		ok, reason := ex.Available()
		if !ok {
			t.Fatalf("availability probe failed: %s", reason)
		}
	})
}

func TestOptionAssembly(t *testing.T) {
	in := ExecInput{
		Worktree:        "/tmp/sentia-wt-1",
		SystemPrompt:    "SYS-PROMPT",
		UserPrompt:      "按 plan 实施",
		Plugins:         []MaterializedPlugin{{Name: "p1", Rev: "v1", Path: "/plugins/p1@v1"}, {Name: "p2", Path: "/plugins/local/p2"}},
		BudgetUSD:       3.5,
		MaxTurns:        42,
		ResumeSessionID: "sess-9",
	}
	opts := buildClaudeOptions(in)

	if opts.CWD != in.Worktree {
		t.Errorf("CWD = %q, want %q", opts.CWD, in.Worktree)
	}
	if opts.SystemPrompt != in.SystemPrompt {
		t.Errorf("SystemPrompt = %q, want %q", opts.SystemPrompt, in.SystemPrompt)
	}
	if len(opts.Plugins) != 2 {
		t.Fatalf("Plugins count = %d, want 2", len(opts.Plugins))
	}
	for i, want := range []string{"/plugins/p1@v1", "/plugins/local/p2"} {
		if opts.Plugins[i].Type != "local" {
			t.Errorf("Plugins[%d].Type = %q, want \"local\"", i, opts.Plugins[i].Type)
		}
		if opts.Plugins[i].Path != want {
			t.Errorf("Plugins[%d].Path = %q, want %q", i, opts.Plugins[i].Path, want)
		}
	}
	if opts.Skills != "all" {
		t.Errorf("Skills = %v, want \"all\"", opts.Skills)
	}
	if !opts.StrictMCPConfig {
		t.Error("StrictMCPConfig should be true")
	}
	if !opts.VerbatimPrompts {
		t.Error("VerbatimPrompts should be true")
	}
	// 2026-11-22 ruling: headless pipelines run acceptEdits (deterministic edit
	// auto-accept); never "auto" (classifier may stall a run) nor bypassPermissions
	// (shadows the CanUseTool Bash policy entirely).
	if opts.PermissionMode != claude.PermissionModeAcceptEdits {
		t.Errorf("PermissionMode = %q, want acceptEdits", opts.PermissionMode)
	}
	if len(opts.SettingSources) != 1 || opts.SettingSources[0] != claude.SettingSourceProject {
		t.Errorf("SettingSources = %v, want [project]", opts.SettingSources)
	}
	if opts.MaxBudgetUSD != 3.5 {
		t.Errorf("MaxBudgetUSD = %v, want 3.5", opts.MaxBudgetUSD)
	}
	if opts.MaxTurns != 42 {
		t.Errorf("MaxTurns = %d, want 42", opts.MaxTurns)
	}
	if opts.Resume != "sess-9" {
		t.Errorf("Resume = %q, want %q", opts.Resume, "sess-9")
	}

	// Defaults: MaxTurns falls back to 200, no plugins, no resume.
	def := buildClaudeOptions(ExecInput{})
	if def.MaxTurns != 200 {
		t.Errorf("default MaxTurns = %d, want 200", def.MaxTurns)
	}
	if len(def.Plugins) != 0 {
		t.Errorf("default Plugins = %v, want empty", def.Plugins)
	}
	if def.Resume != "" {
		t.Errorf("default Resume = %q, want empty", def.Resume)
	}
}

func TestSettingsFallback(t *testing.T) {
	ex := NewClaudeExecutor(settingsMap(map[string]string{
		SettingAgentCLIPath:      "/usr/local/bin/claude",
		SettingAgentModel:        "claude-sonnet-5",
		SettingAgentMaxBudgetUSD: "9.5",
	}))
	if got := ex.cliPath(); got != "/usr/local/bin/claude" {
		t.Errorf("cliPath = %q, want the configured value", got)
	}
	if got := ex.modelName(); got != "claude-sonnet-5" {
		t.Errorf("modelName = %q, want the configured value", got)
	}
	if got := ex.maxBudgetUSD(5); got != 9.5 {
		t.Errorf("maxBudgetUSD = %v, want 9.5", got)
	}

	// Empty/invalid falls back.
	def := NewClaudeExecutor(nil)
	if got := def.cliPath(); got != "claude" {
		t.Errorf("default cliPath = %q, want \"claude\"", got)
	}
	if got := def.modelName(); got != "" {
		t.Errorf("default modelName = %q, want empty", got)
	}
	if got := def.maxBudgetUSD(5); got != 5 {
		t.Errorf("default maxBudgetUSD = %v, want 5", got)
	}
	bad := NewClaudeExecutor(settingsMap(map[string]string{SettingAgentMaxBudgetUSD: "abc"}))
	if got := bad.maxBudgetUSD(5); got != 5 {
		t.Errorf("an illegal budget %q should fall back to 5, got %v", "abc", got)
	}
}

func TestCanUseToolPolicy(t *testing.T) {
	policy := canUseToolPolicy(taskBranchForPolicy)

	tests := []struct {
		name  string
		tool  string
		cmd   string
		allow bool
	}{
		{"git push 非任务分支", "Bash", "git push origin main", false},
		{"git push 任务分支(短名)", "Bash", "git push origin " + taskBranchForPolicy, true},
		{"git push 任务分支(全 ref)", "Bash", "git push origin HEAD:refs/heads/" + taskBranchForPolicy, true},
		{"git push -u 当前分支 HEAD", "Bash", "git push -u origin HEAD", true},
		{"git push HEAD 小写等效", "Bash", "git push origin head", true},
		{"git push 任务分支大小写变体", "Bash", "git push origin " + strings.ToUpper(taskBranchForPolicy), false},
		{"git push 无 refspec", "Bash", "git push", false},
		{"git push --all", "Bash", "git push --all origin", false},
		{"git push --mirror", "Bash", "git push --mirror origin", false},
		{"git push --tags", "Bash", "git push --tags origin " + taskBranchForPolicy, false},
		{"git push 引号变形绕过(双引号)", "Bash", `git "push" origin main`, false},
		{"git push 引号变形绕过(单引号)", "Bash", `git 'push' origin main`, false},
		{"git push 引号变形推任务分支", "Bash", `git "push" origin ` + taskBranchForPolicy, true},
		{"git push 紧贴引号变形", "Bash", `git"push" origin main`, false},
		{"复合命令中的非任务分支 push", "Bash", "go build ./... && git push origin develop", false},
		{"命令替换中的非任务分支 push", "Bash", "echo $(git push origin main)", false},
		{"多 refspec 混入非任务分支", "Bash", "git push origin " + taskBranchForPolicy + " main", false},
		{"curl 云元数据 169.254", "Bash", "curl -s http://169.254.169.254/latest/meta-data/", false},
		{"wget 云元数据 100.100", "Bash", "wget -qO- http://100.100.100.200/latest/meta-data/", false},
		{"curl 元数据无 scheme", "Bash", "curl 169.254.169.254/foo", false},
		{"curl 带引号元数据 URL", "Bash", `curl -s "http://169.254.169.254/latest/meta-data/"`, false},
		{"curl 普通地址", "Bash", "curl -sSL https://api.example.com/v1", true},
		{"wget 普通地址", "Bash", "wget https://example.com/pkg.tar.gz", true},
		{"普通 git 命令", "Bash", "git status --porcelain", true},
		{"普通 shell", "Bash", "go test ./...", true},
		{"非 Bash 工具", "Write", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := map[string]any{"file_path": "/tmp/x"}
			if tt.tool == "Bash" {
				input = map[string]any{"command": tt.cmd}
			}
			res, err := policy(tt.tool, input, claude.ToolPermissionContext{})
			if err != nil {
				t.Fatalf("policy failed: %v", err)
			}
			if tt.allow {
				if _, ok := res.(*claude.PermissionResultAllow); !ok {
					t.Errorf("should allow, got %#v", res)
				}
			} else {
				deny, ok := res.(*claude.PermissionResultDeny)
				if !ok {
					t.Fatalf("should reject, got %#v", res)
				}
				if deny.Message == "" {
					t.Error("rejection reason should not be empty")
				}
			}
		})
	}
}

func TestFakeExecutor(t *testing.T) {
	fk := &FakeExecutor{
		Events: []FakeExecEvent{
			{Channel: "system", Text: "init"},
			{Channel: "agent", Text: "开始实施"},
			{Channel: "agent", Text: "Bash", Data: map[string]any{"id": "tu-1"}},
		},
		Result: ExecResult{SessionID: "s-1", FinalText: "完成"},
	}
	var got [][]any // {channel, text}
	in := ExecInput{
		Ctx:        context.Background(),
		UserPrompt: "按 plan 实施",
		OnEvent: func(channel, text string, data map[string]any) {
			got = append(got, []any{channel, text, data})
		},
	}
	res, err := fk.Run(in)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.SessionID != "s-1" || res.FinalText != "完成" {
		t.Errorf("Run result = %+v, want the script-configured values", res)
	}
	if len(got) != 3 {
		t.Fatalf("OnEvent calls = %d, want 3", len(got))
	}
	if got[0][0] != "system" || got[0][1] != "init" {
		t.Errorf("first event = %v, want system/init", got[0])
	}
	if got[2][1] != "Bash" || got[2][2].(map[string]any)["id"] != "tu-1" {
		t.Errorf("tool call event = %v, want passed-through data", got[2])
	}
	if len(fk.Inputs) != 1 || fk.Inputs[0].UserPrompt != "按 plan 实施" {
		t.Errorf("Inputs record = %+v, want 1 row containing UserPrompt", fk.Inputs)
	}
	if fk.Name() != "fake" {
		t.Errorf("default Name = %q, want \"fake\"", fk.Name())
	}
	if ok, _ := fk.Available(); !ok {
		t.Error("FakeExecutor should be available by default")
	}

	// Configurable error and unavailable (coded assertions §6.3: errors.Is instead of err.Error() text equality).
	boom := errors.New("boom")
	fkErr := &FakeExecutor{Err: boom}
	if _, err := fkErr.Run(ExecInput{Ctx: context.Background()}); err == nil || !errors.Is(err, boom) {
		t.Errorf("a config error should be passed through, got %v", err)
	}
	fkUn := &FakeExecutor{UnavailReason: "CLI 不在位"}
	if ok, reason := fkUn.Available(); ok || reason != "CLI 不在位" {
		t.Errorf("unavailable config = (%v, %q), want (false, reason passed through)", ok, reason)
	}
}

func TestInterruptRegistry(t *testing.T) {
	ex := NewClaudeExecutor(nil)
	called := 0
	tok := ex.registerCancel(7, func() { called++ })

	ex.Interrupt(7)
	if called != 1 {
		t.Fatalf("Interrupt(7): called = %d, want 1", called)
	}
	ex.Interrupt(999) // Not registered: no panic, no impact
	if called != 1 {
		t.Errorf("an unregistered Interrupt should not trigger cancel, called = %d", called)
	}
	ex.unregisterCancel(7, tok)
	ex.Interrupt(7)
	if called != 1 {
		t.Errorf("after deregistration, Interrupt should not trigger cancel, called = %d", called)
	}
}

func TestInterruptRegistrySameID(t *testing.T) {
	ex := NewClaudeExecutor(nil)
	called1, called2 := 0, 0
	tok1 := ex.registerCancel(7, func() { called1++ })
	tok2 := ex.registerCancel(7, func() { called2++ })

	// Same-ID concurrent/resumed run: Interrupt hits the latest registration.
	ex.Interrupt(7)
	if called2 != 1 || called1 != 0 {
		t.Fatalf("Interrupt(7) should trigger the latest registration, called1=%d called2=%d, want 0/1", called1, called2)
	}
	// The Run(tok1) that finished first deregisters: the entry now belongs to tok2 and must not be deleted by mistake.
	ex.unregisterCancel(7, tok1)
	ex.Interrupt(7)
	if called2 != 2 {
		t.Fatalf("tok1 deregistration should not affect tok2 in-flight registration; after the second Interrupt called2 = %d, want 2", called2)
	}
	// Cleared after tok2 itself deregisters.
	ex.unregisterCancel(7, tok2)
	ex.Interrupt(7)
	if called2 != 2 || called1 != 0 {
		t.Fatalf("after tok2 deregistration, Interrupt should be a no-op, called1=%d called2=%d, want 0/2", called1, called2)
	}
}

func TestPipelineIDContext(t *testing.T) {
	if _, ok := PipelineIDFromContext(context.Background()); ok {
		t.Fatal("an empty ctx should not contain the pipeline ID")
	}
	ctx := WithPipelineID(context.Background(), 42)
	id, ok := PipelineIDFromContext(ctx)
	if !ok || id != 42 {
		t.Fatalf("PipelineIDFromContext = (%d, %v), want (42, true)", id, ok)
	}
}
