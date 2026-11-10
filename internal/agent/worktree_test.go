package agent

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gitFixture 构造一个"本地 bare 远端 + 已克隆工作副本"的测试环境。
type gitFixture struct {
	tmp    string
	remote string // bare 远端仓库路径
	work   string // 已克隆的工作副本(含一次初始 commit 并已 push)
}

// runTestGit 在测试内直接 exec 系统 git,失败即 Fatal。
func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, errBuf.String())
	}
	return out.String()
}

// newGitFixture 建立测试 fixture;testing.Short() 时跳过(shell git 环境前提)。
func newGitFixture(t *testing.T) *gitFixture {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping: requires system git (use -short to skip)")
	}
	tmp := t.TempDir()
	fx := &gitFixture{
		tmp:    tmp,
		remote: filepath.Join(tmp, "remote.git"),
		work:   filepath.Join(tmp, "work"),
	}
	runTestGit(t, "", "init", "--bare", fx.remote)
	runTestGit(t, "", "clone", fx.remote, fx.work)
	runTestGit(t, fx.work, "config", "user.email", "test@sentia.local")
	runTestGit(t, fx.work, "config", "user.name", "Sentia Test")
	if err := os.WriteFile(filepath.Join(fx.work, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runTestGit(t, fx.work, "add", "-A")
	runTestGit(t, fx.work, "commit", "-m", "init")
	runTestGit(t, fx.work, "push", "origin", "HEAD")
	return fx
}

func TestWorktreeAddBranchAndCommit(t *testing.T) {
	fx := newGitFixture(t)

	base, err := HeadOf(fx.work)
	if err != nil {
		t.Fatalf("HeadOf: %v", err)
	}

	branch := BranchName(42)
	dest := filepath.Join(fx.tmp, "wt")
	wt, err := AddWorktree(fx.work, branch, dest)
	if err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if wt.Dir != dest {
		t.Errorf("wt.Dir = %q, want %q", wt.Dir, dest)
	}
	if wt.Branch != branch {
		t.Errorf("wt.Branch = %q, want %q", wt.Branch, branch)
	}
	if fi, err := os.Stat(dest); err != nil || !fi.IsDir() {
		t.Fatalf("worktree dir %s missing: %v", dest, err)
	}
	if got := runTestGit(t, dest, "symbolic-ref", "--short", "HEAD"); strings.TrimSpace(got) != branch {
		t.Errorf("worktree HEAD = %q, want branch %q", got, branch)
	}

	// 写入新文件 + 修改既有文件,CommitAll 应返回 true;无变更时返回 false。
	if err := os.WriteFile(filepath.Join(dest, "new.txt"), []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatalf("write new.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dest, "README.md"), []byte("hello\nmore1\nmore2\n"), 0o644); err != nil {
		t.Fatalf("rewrite README: %v", err)
	}
	committed, err := CommitAll(dest, "test: add new.txt and extend README")
	if err != nil {
		t.Fatalf("CommitAll: %v", err)
	}
	if !committed {
		t.Fatal("CommitAll = false with pending changes, want true")
	}
	committed, err = CommitAll(dest, "test: nothing to commit")
	if err != nil {
		t.Fatalf("CommitAll (no changes): %v", err)
	}
	if committed {
		t.Fatal("CommitAll = true with no changes, want false")
	}

	// DiffNumstat 统计 new.txt {3,0} 与 README.md {2,0}。
	stats, err := DiffNumstat(dest, base)
	if err != nil {
		t.Fatalf("DiffNumstat: %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("DiffNumstat returned %d entries (%+v), want 2", len(stats), stats)
	}
	byPath := map[string]FileStat{}
	for _, s := range stats {
		byPath[s.Path] = s
	}
	if s := byPath["new.txt"]; s.Add != 3 || s.Del != 0 {
		t.Errorf("new.txt = %+v, want {Add:3 Del:0}", s)
	}
	if s := byPath["README.md"]; s.Add != 2 || s.Del != 0 {
		t.Errorf("README.md = %+v, want {Add:2 Del:0}", s)
	}

	head, err := HeadOf(dest)
	if err != nil {
		t.Fatalf("HeadOf(worktree): %v", err)
	}
	if head == base {
		t.Error("worktree HEAD unchanged after CommitAll")
	}
}

func TestRemoveWorktree(t *testing.T) {
	fx := newGitFixture(t)

	// 干净 worktree:直接移除,分支保留。
	branch := BranchName(7)
	wt, err := AddWorktree(fx.work, branch, filepath.Join(fx.tmp, "wt-clean"))
	if err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := RemoveWorktree(wt, false); err != nil {
		t.Fatalf("RemoveWorktree(clean): %v", err)
	}
	if _, err := os.Stat(wt.Dir); !os.IsNotExist(err) {
		t.Errorf("worktree dir still exists after remove: %v", err)
	}
	runTestGit(t, fx.work, "rev-parse", "--verify", "refs/heads/"+branch) // 分支保留

	// 脏 worktree:无 force 失败,force 成功。
	branch2 := BranchName(8)
	wt2, err := AddWorktree(fx.work, branch2, filepath.Join(fx.tmp, "wt-dirty"))
	if err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt2.Dir, "uncommitted.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatalf("write dirty file: %v", err)
	}
	if err := RemoveWorktree(wt2, false); err == nil {
		t.Error("RemoveWorktree(dirty, force=false) = nil, want error")
	}
	if err := RemoveWorktree(wt2, true); err != nil {
		t.Fatalf("RemoveWorktree(dirty, force=true): %v", err)
	}
	if _, err := os.Stat(wt2.Dir); !os.IsNotExist(err) {
		t.Errorf("dirty worktree dir still exists after force remove: %v", err)
	}
	runTestGit(t, fx.work, "rev-parse", "--verify", "refs/heads/"+branch2)
}

func TestPushBranchToBare(t *testing.T) {
	fx := newGitFixture(t)

	branch := BranchName(99)
	dest := filepath.Join(fx.tmp, "wt")
	wt, err := AddWorktree(fx.work, branch, dest)
	if err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt.Dir, "feat.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("write feat.txt: %v", err)
	}
	if _, err := CommitAll(wt.Dir, "feat: push me"); err != nil {
		t.Fatalf("CommitAll: %v", err)
	}

	if err := PushBranch(wt.Dir, fx.remote, "", branch); err != nil {
		t.Fatalf("PushBranch: %v", err)
	}
	runTestGit(t, fx.remote, "rev-parse", "--verify", "refs/heads/"+branch) // bare 远端已有该分支

	// remoteURL 为空:直接跳过(nil),不触发任何 git push。
	if err := PushBranch(wt.Dir, "", "some-token", branch); err != nil {
		t.Errorf("PushBranch with empty remoteURL = %v, want nil", err)
	}
}

func TestPushBranchNoTokenLeak(t *testing.T) {
	fx := newGitFixture(t)

	branch := BranchName(100)
	dest := filepath.Join(fx.tmp, "wt")
	if _, err := AddWorktree(fx.work, branch, dest); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dest, "feat.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("write feat.txt: %v", err)
	}
	if _, err := CommitAll(dest, "feat: leak check"); err != nil {
		t.Fatalf("CommitAll: %v", err)
	}

	const remoteURL = "https://git.invalid/sentia/repo.git"
	cases := []struct {
		name  string
		token string
	}{
		{"plain-token", "super-secret-token-42"},
		{"url-reserved-chars", "ab%cd/ef+gh"}, // url.UserPassword 会把它百分号编码进 URL
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := PushBranch(dest, remoteURL, tc.token, branch)
			if err == nil {
				t.Fatal("PushBranch to unreachable host = nil, want error")
			}
			msg := err.Error()
			if strings.Contains(msg, tc.token) {
				t.Errorf("PushBranch error leaks raw token: %s", msg)
			}
			if pushURL, ok := withTokenAuth(remoteURL, tc.token); ok && strings.Contains(msg, pushURL) {
				t.Errorf("PushBranch error leaks pushURL (含百分号编码 token): %s", msg)
			}
			// 兜底:x-access-token 凭证段必须整体脱敏为 ****。
			for _, m := range regexp.MustCompile(`x-access-token:[^@]*@`).FindAllString(msg, -1) {
				if m != "x-access-token:****@" {
					t.Errorf("PushBranch error 未脱敏凭证段 %q: %s", m, msg)
				}
			}
			if !strings.Contains(msg, branch) {
				t.Errorf("PushBranch error should mention branch %q: %s", branch, msg)
			}
		})
	}
}

func TestDiffNumstatRenamesOrBinary(t *testing.T) {
	// 解析层:重命名/二进制行 "-\t-\tpath" 容错,add/del 记 0。
	tests := []struct {
		name string
		line string
		want FileStat
	}{
		{"normal", "3\t1\ta.txt", FileStat{Path: "a.txt", Add: 3, Del: 1}},
		{"binary", "-\t-\tbin.dat", FileStat{Path: "bin.dat", Add: 0, Del: 0}},
		{"path with spaces", "0\t5\tdocs/some file.md", FileStat{Path: "docs/some file.md", Add: 0, Del: 5}},
		{"rename", "2\t0\told.txt => new.txt", FileStat{Path: "old.txt => new.txt", Add: 2, Del: 0}},
		{"rename brace", "1\t1\tsrc/{old => new}.go", FileStat{Path: "src/{old => new}.go", Add: 1, Del: 1}},
		{"malformed", "not-a-numstat-line", FileStat{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseNumstatLine(tt.line)
			if tt.name == "malformed" {
				if ok {
					t.Errorf("parseNumstatLine(%q) = %+v, ok=true; want ok=false", tt.line, got)
				}
				return
			}
			if got != tt.want {
				t.Errorf("parseNumstatLine(%q) = %+v, want %+v", tt.line, got, tt.want)
			}
		})
	}

	// 端到端:二进制文件在 numstat 中为 "-\t-\t",Add/Del 记 0。
	fx := newGitFixture(t)
	base, err := HeadOf(fx.work)
	if err != nil {
		t.Fatalf("HeadOf: %v", err)
	}
	dest := filepath.Join(fx.tmp, "wt")
	if _, err := AddWorktree(fx.work, BranchName(11), dest); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	bin := bytes.Repeat([]byte{0x00, 0x01, 0x02}, 64)
	if err := os.WriteFile(filepath.Join(dest, "blob.bin"), bin, 0o644); err != nil {
		t.Fatalf("write blob.bin: %v", err)
	}
	if _, err := CommitAll(dest, "binary file"); err != nil {
		t.Fatalf("CommitAll: %v", err)
	}
	stats, err := DiffNumstat(dest, base)
	if err != nil {
		t.Fatalf("DiffNumstat: %v", err)
	}
	var found *FileStat
	for i, s := range stats {
		if s.Path == "blob.bin" {
			found = &stats[i]
		}
	}
	if found == nil {
		t.Fatalf("blob.bin not in numstat: %+v", stats)
	}
	if found.Add != 0 || found.Del != 0 {
		t.Errorf("blob.bin = %+v, want zero Add/Del for binary", *found)
	}
}

// TestScrubToken 直接针对清洗函数做确定性测试:git 2.37+ 的 transport 错误
// 会自动脱敏凭证(见 e2e TestPushBranchNoTokenLeak),单元层用合成 stderr
// 覆盖旧版本/其他错误路径下"带凭证 URL 被原样回显"的场景。
func TestScrubToken(t *testing.T) {
	const remoteURL = "https://git.invalid/sentia/repo.git"
	token := "ab%cd/ef+gh" // 含 URL 保留字符;Go 的 url.UserPassword 至少把 % 编码为 %25
	//(/ + 保持原样),凭证段因此不含原始 token 串,单靠原串匹配清洗不到。
	pushURL, ok := withTokenAuth(remoteURL, token)
	if !ok || !strings.Contains(pushURL, "ab%25cd") || strings.Contains(pushURL, "x-access-token:"+token+"@") {
		t.Fatalf("fixture sanity: pushURL = %q, want percent-encoded credential", pushURL)
	}

	tests := []struct {
		name string
		in   string
	}{
		{"raw-token", "fatal: Authentication failed for '" + token + "'"},
		{"encoded-pushURL", "fatal: unable to access '" + pushURL + "/': Could not resolve host: git.invalid"},
		{"other-credential-echo", "remote: hook logged https://x-access-token:leaked%2Fcreds@git.invalid/x"},
		{"no-credential", "fatal: Could not resolve host: git.invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrubToken(tt.in, token, pushURL)
			if strings.Contains(got, token) {
				t.Errorf("scrubToken leaks raw token: %s", got)
			}
			if strings.Contains(got, pushURL) {
				t.Errorf("scrubToken leaks pushURL (含百分号编码 token): %s", got)
			}
			for _, m := range regexp.MustCompile(`x-access-token:[^@]*@`).FindAllString(got, -1) {
				if m != "x-access-token:****@" {
					t.Errorf("credential segment not masked: %q in %s", m, got)
				}
			}
		})
	}

	// 无凭证文本应原样保留。
	if got := scrubToken(tests[3].in, token, pushURL); got != tests[3].in {
		t.Errorf("scrubToken altered credential-free text: %q", got)
	}
}

func TestBranchName(t *testing.T) {
	name := BranchName(42)
	if !strings.HasPrefix(name, BranchPrefix) {
		t.Errorf("BranchName = %q, want prefix %q", name, BranchPrefix)
	}
	re := regexp.MustCompile(`^sentia/feature-42-[0-9]{10}$`)
	if !re.MatchString(name) {
		t.Errorf("BranchName = %q, want match %v", name, re)
	}
}
