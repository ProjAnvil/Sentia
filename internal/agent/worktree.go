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

// gitCmdTimeout is the timeout of a single git command.
const gitCmdTimeout = 60 * time.Second

// Worktree describes a created git worktree working copy.
type Worktree struct {
	Dir    string // absolute path of the worktree
	Branch string // branch checked out in this worktree
}

// FileStat is the change stat of a single file (line adds/dels).
type FileStat struct {
	Path string
	Add  int
	Del  int
}

// AddWorktree creates a worktree on the cloned working copy repoPath, creating a new
// branch off HEAD and checking it out into destDir (git worktree add -b <branch> <destDir> HEAD).
func AddWorktree(repoPath, branch, destDir string) (*Worktree, error) {
	if fi, err := os.Stat(destDir); err == nil && fi.IsDir() {
		return nil, fmt.Errorf("worktree dest %s already exists", destDir)
	}
	if _, err := runGit(repoPath, "worktree", "add", "-b", branch, destDir, "HEAD"); err != nil {
		return nil, fmt.Errorf("add worktree for branch %s: %w", branch, err)
	}
	return &Worktree{Dir: destDir, Branch: branch}, nil
}

// RemoveWorktree removes the worktree directory (force needed when dirty); the branch is kept, not deleted.
func RemoveWorktree(wt *Worktree, force bool) error {
	if wt == nil || wt.Dir == "" {
		return nil
	}
	// Locate the main repo directory and run remove from the main-repo side (avoid running inside the worktree being deleted).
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

// resolveMainRepo parses the output of rev-parse --git-common-dir into the main repository working directory.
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

// LiveNumstat returns the change set of the WORKING TREE versus base (two-dot diff:
// committed + uncommitted edits, PLUS untracked files — plain git diff never lists
// them) — the implementation workbench's live file list while the agent is still
// coding. Untracked rows count as Add=<line count> (capped scan), Del=0. DiffNumstat
// (three-dot, base...HEAD) stays the end-of-run committed view the runner persists.
func LiveNumstat(worktreeDir, base string) ([]FileStat, error) {
	if base == "" {
		return nil, fmt.Errorf("LiveNumstat: base commit is required")
	}
	out, err := runGit(worktreeDir, "diff", "--numstat", base)
	if err != nil {
		return nil, fmt.Errorf("live numstat vs %s in %s: %w", base, worktreeDir, err)
	}
	stats := []FileStat{}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if fs, ok := parseNumstatLine(line); ok {
			stats = append(stats, fs)
			seen[fs.Path] = true
		}
	}
	others, err := runGit(worktreeDir, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return stats, nil // untracked listing is best-effort
	}
	for _, p := range strings.Split(strings.TrimSpace(others), "\n") {
		if p == "" || seen[p] {
			continue
		}
		stats = append(stats, FileStat{Path: p, Add: countLines(filepath.Join(worktreeDir, p))})
	}
	return stats, nil
}

// countLines counts newline occurrences, capped at 1MB (untracked-file Add stat).
func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	buf := make([]byte, 32*1024)
	lines, scanned := 0, 0
	for {
		n, readErr := f.Read(buf)
		for i := 0; i < n; i++ {
			if buf[i] == '\n' {
				lines++
			}
		}
		scanned += n
		if readErr != nil || scanned >= 1<<20 {
			break
		}
	}
	return lines
}

// DiffNumstat returns file-level diff stats of HEAD versus base in worktreeDir
// (git diff --numstat <base>...HEAD, three-dot). Binary/renamed rows ("-\t-\tpath")
// are parsed tolerantly, counting Add/Del as 0.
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

// parseNumstatLine parses one "add\tdel\tpath" line; an invalid line returns ok=false,
// "-" (binary/renamed) counts as 0.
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

// WorktreePath returns the on-disk worktree dir of a pipeline under the runner layout
// <storageRoot>/agent/worktrees/<pipelineID> (server-side reads — the implementation
// workbench file endpoints — resolve the same path; keep in sync with Runner.runOne).
func WorktreePath(storageRoot string, pipelineID int64) string {
	return filepath.Join(storageRoot, "agent", "worktrees", strconv.FormatInt(pipelineID, 10))
}

// GitShow returns the blob content of path at an arbitrary rev (branch/tag/commit),
// resolved from inside worktreeDir (linked worktrees share the object store, so any
// rev of the main repo is addressable). An absent path at that rev returns an error.
func GitShow(worktreeDir, rev, path string) (string, error) {
	out, err := runGit(worktreeDir, "show", rev+":"+path)
	if err != nil {
		return "", fmt.Errorf("git show %s:%s in %s: %w", rev, path, worktreeDir, err)
	}
	return out, nil
}

// CommitAll stages all changes in worktreeDir and commits as sentia-agent
// (git add -A && git commit). The identity is injected via git -c at command level, never written to repo config —
// a linked worktree's git config lands in the main repo's $GIT_COMMON_DIR/config,
// and writing it would rewrite the user repo's user.name/user.email. With no changes it returns
// (false, nil).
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

// PushBranch pushes worktreeDir's HEAD to refs/heads/<branch> on remoteURL.
// An empty remoteURL returns nil directly (local repo skips the push); a non-empty token rewrites an https
// remote into the https://x-access-token:<token>@… form. The token never appears in
// error text (errors carry only branch and host).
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
	// Note: via runGitRaw rather than runGit, to keep the token-bearing URL out of error messages.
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

// withTokenAuth rewrites an https/http remote URL into the form carrying the x-access-token
// user; non-http(s) remotes (ssh, local paths) are not rewritten, returning ok=false.
func withTokenAuth(remoteURL, token string) (string, bool) {
	u, err := url.Parse(remoteURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", false
	}
	u.User = url.UserPassword("x-access-token", token)
	return u.String(), true
}

// hostOf extracts the host of a remote URL (returns "local" when there is none, e.g. a local path).
func hostOf(remoteURL string) string {
	if u, err := url.Parse(remoteURL); err == nil && u.Host != "" {
		return u.Host
	}
	return "local"
}

// tokenCredRe matches the x-access-token credential segment that might be echoed in output (including the
// percent-encoded form after url.UserPassword); @ is never encoded, usable as a segment terminator.
var tokenCredRe = regexp.MustCompile(`x-access-token:[^@]*@`)

// scrubToken scrubs the token from error text: first replace the raw token and the rewritten full
// pushURL (the latter contains the percent-encoded token, invisible to a plain ReplaceAll on the
// original string), then a regex backstop replaces the whole x-access-token:…@ credential segment with **** —
// some git versions/error paths echo the credentialed URL verbatim into stderr.
func scrubToken(s, token, pushURL string) string {
	if token != "" {
		s = strings.ReplaceAll(s, token, "****")
	}
	if pushURL != "" {
		s = strings.ReplaceAll(s, pushURL, "****")
	}
	return tokenCredRe.ReplaceAllString(s, "x-access-token:****@")
}

// HeadOf returns the HEAD commit hash of the repo at dir.
func HeadOf(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD in %s: %w", dir, err)
	}
	return strings.TrimSpace(out), nil
}

// runGit runs one git command; on failure it folds the command line and stderr (or stdout if empty)
// into the error message for easier debugging.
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

// runGitRaw runs one git command with a 60s timeout and GIT_TERMINAL_PROMPT=0,
// returning stdout/stderr verbatim; the error carries no command-line arguments, for callers that
// control error text and must avoid leaking sensitive parameters (e.g. a token-bearing push URL).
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
