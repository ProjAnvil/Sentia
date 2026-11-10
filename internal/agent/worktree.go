package agent

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// gitCmdTimeout 是单条 git 命令的超时时间。
const gitCmdTimeout = 60 * time.Second

// Worktree 描述一个已创建的 git worktree 工作副本。
type Worktree struct {
	Dir    string // worktree 绝对路径
	Branch string // 该 worktree 检出的分支名
}

// FileStat 是单个文件的变化统计(行级增删数)。
type FileStat struct {
	Path string
	Add  int
	Del  int
}

// AddWorktree 在已克隆工作副本 repoPath 上创建 worktree,基于 HEAD 新建
// branch 并检出到 destDir(git worktree add -b <branch> <destDir> HEAD)。
func AddWorktree(repoPath, branch, destDir string) (*Worktree, error) {
	if fi, err := os.Stat(destDir); err == nil && fi.IsDir() {
		return nil, fmt.Errorf("worktree dest %s already exists", destDir)
	}
	if _, err := runGit(repoPath, "worktree", "add", "-b", branch, destDir, "HEAD"); err != nil {
		return nil, fmt.Errorf("add worktree for branch %s: %w", branch, err)
	}
	return &Worktree{Dir: destDir, Branch: branch}, nil
}

// RemoveWorktree 移除 worktree 目录(dirty 时需 force);分支保留,不删除。
func RemoveWorktree(wt *Worktree, force bool) error {
	if wt == nil || wt.Dir == "" {
		return nil
	}
	// 定位主仓库目录,从主仓库侧执行 remove(避免在待删 worktree 内运行)。
	out, err := runGit(wt.Dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return fmt.Errorf("locate main repo for worktree %s: %w", wt.Dir, err)
	}
	mainRepo := resolveMainRepo(wt.Dir, strings.TrimSpace(out))

	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, wt.Dir)
	if _, err := runGit(mainRepo, args...); err != nil {
		return fmt.Errorf("remove worktree %s: %w", wt.Dir, err)
	}
	return nil
}

// resolveMainRepo 把 rev-parse --git-common-dir 的输出解析为主仓库工作目录。
func resolveMainRepo(worktreeDir, commonDir string) string {
	if commonDir == "" {
		return worktreeDir
	}
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(worktreeDir, commonDir)
	}
	if filepath.Base(commonDir) == ".git" {
		return filepath.Dir(commonDir)
	}
	return commonDir
}

// DiffNumstat 返回 worktreeDir 中 HEAD 相对 base 的文件级 diff 统计
// (git diff --numstat <base>...HEAD,三点)。二进制/重命名行("-\t-\tpath")
// 容错解析,Add/Del 记 0。
func DiffNumstat(worktreeDir, base string) ([]FileStat, error) {
	if base == "" {
		return nil, fmt.Errorf("DiffNumstat: base commit is required")
	}
	out, err := runGit(worktreeDir, "diff", "--numstat", base+"...HEAD")
	if err != nil {
		return nil, fmt.Errorf("diff numstat %s...HEAD in %s: %w", base, worktreeDir, err)
	}
	stats := []FileStat{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if fs, ok := parseNumstatLine(line); ok {
			stats = append(stats, fs)
		}
	}
	return stats, nil
}

// parseNumstatLine 解析一行 "add\tdel\tpath";非法行返回 ok=false,
// "-"(二进制/重命名)计 0。
func parseNumstatLine(line string) (FileStat, bool) {
	if line == "" {
		return FileStat{}, false
	}
	parts := strings.Split(line, "\t")
	if len(parts) < 3 {
		return FileStat{}, false
	}
	return FileStat{
		Path: strings.Join(parts[2:], "\t"),
		Add:  atoiOrZero(parts[0]),
		Del:  atoiOrZero(parts[1]),
	}, true
}

func atoiOrZero(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// CommitAll 在 worktreeDir 内暂存全部变更并以 sentia-agent 身份提交
// (git add -A && git commit)。身份经 git -c 命令级注入,不写仓库配置——
// linked worktree 的 git config 会落到主仓库的 $GIT_COMMON_DIR/config,
// 写 config 会改写用户仓库的 user.name/user.email。无变更时返回
// (false, nil)。
func CommitAll(worktreeDir, msg string) (bool, error) {
	if _, err := runGit(worktreeDir, "add", "-A"); err != nil {
		return false, fmt.Errorf("git add -A in %s: %w", worktreeDir, err)
	}
	out, err := runGit(worktreeDir, "status", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("git status in %s: %w", worktreeDir, err)
	}
	if strings.TrimSpace(out) == "" {
		return false, nil
	}
	if _, err := runGit(worktreeDir,
		"-c", "user.name="+agentGitUser, "-c", "user.email="+agentGitEmail,
		"commit", "-m", msg); err != nil {
		return false, fmt.Errorf("git commit in %s: %w", worktreeDir, err)
	}
	return true, nil
}

// PushBranch 把 worktreeDir 的 HEAD 推送到 remoteURL 的 refs/heads/<branch>。
// remoteURL 为空直接返回 nil(本地 repo 跳过推送);token 非空时把 https
// 远端改写为 https://x-access-token:<token>@… 形式。token 绝不出现在
// 错误文案中(错误只含 branch 与 host)。
func PushBranch(worktreeDir, remoteURL, token, branch string) error {
	if remoteURL == "" {
		return nil
	}
	pushURL := remoteURL
	if token != "" {
		if u, ok := withTokenAuth(remoteURL, token); ok {
			pushURL = u
		}
	}
	// 注意:经由 runGitRaw 而非 runGit,避免含 token 的 URL 被拼进错误信息。
	_, stderr, err := runGitRaw(worktreeDir, []string{"push", pushURL, "HEAD:refs/heads/" + branch})
	if err == nil {
		return nil
	}
	detail := strings.TrimSpace(stderr)
	if detail == "" {
		detail = err.Error()
	}
	detail = scrubToken(detail, token, pushURL)
	return fmt.Errorf("git push branch %s to %s: %s", branch, hostOf(remoteURL), detail)
}

// withTokenAuth 把 https/http 远端 URL 改写为携带 x-access-token 用户的
// 形式;非 http(s) 远端(如 ssh、本地路径)不改写,返回 ok=false。
func withTokenAuth(remoteURL, token string) (string, bool) {
	u, err := url.Parse(remoteURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", false
	}
	u.User = url.UserPassword("x-access-token", token)
	return u.String(), true
}

// hostOf 提取远端 URL 的 host(本地路径等无 host 时返回 "local")。
func hostOf(remoteURL string) string {
	if u, err := url.Parse(remoteURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "local"
}

// tokenCredRe 匹配输出中可能被回显的 x-access-token 凭证段(含 token 被
// url.UserPassword 百分号编码后的形态);@ 不会被编码,可作段终止符。
var tokenCredRe = regexp.MustCompile(`x-access-token:[^@]*@`)

// scrubToken 把 token 从错误文本中清除:先替换原始 token 与改写后的完整
// pushURL(后者包含 token 的百分号编码形式,ReplaceAll 原串匹配不到),
// 再用正则兜底把整个 x-access-token:…@ 凭证段替换为 ****——git 某些
// 版本/错误路径会把带凭证的 URL 原样回显进 stderr。
func scrubToken(s, token, pushURL string) string {
	if token != "" {
		s = strings.ReplaceAll(s, token, "****")
	}
	if pushURL != "" {
		s = strings.ReplaceAll(s, pushURL, "****")
	}
	return tokenCredRe.ReplaceAllString(s, "x-access-token:****@")
}

// HeadOf 返回 dir 所在仓库的 HEAD commit hash。
func HeadOf(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD in %s: %w", dir, err)
	}
	return strings.TrimSpace(out), nil
}

// runGit 执行一条 git 命令,出错时把命令行、stderr(为空则 stdout)
// 并入错误信息便于排查。
func runGit(dir string, args ...string) (string, error) {
	stdout, stderr, err := runGitRaw(dir, args)
	if err != nil {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = strings.TrimSpace(stdout)
		}
		if detail != "" {
			return stdout, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, detail)
		}
		return stdout, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout, nil
}

// runGitRaw 执行一条带 60s 超时与 GIT_TERMINAL_PROMPT=0 的 git 命令,
// 原样返回 stdout/stderr;错误不携带命令行参数,供需要控制错误文案、
// 避免泄露敏感参数(如含 token 的 push URL)的调用方使用。
func runGitRaw(dir string, args []string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if runErr := cmd.Run(); runErr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return outBuf.String(), errBuf.String(), fmt.Errorf("git %s timed out after %s", args[0], gitCmdTimeout)
		}
		return outBuf.String(), errBuf.String(), runErr
	}
	return outBuf.String(), errBuf.String(), nil
}
