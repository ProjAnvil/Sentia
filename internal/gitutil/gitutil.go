// Package gitutil provides pure-Go git operations: clone, HEAD detection, commit diff summaries.
package gitutil

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
	"github.com/go-git/go-git/v5/plumbing/object"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// IsRemoteURL reports whether the address is a remote git URL.
func IsRemoteURL(url string) bool {
	return strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") ||
		strings.HasPrefix(url, "git@") || strings.HasPrefix(url, "ssh://") || strings.HasSuffix(url, ".git")
}

// EnsureLink makes dir a link to target (symlink on unix, junction on Windows).
// It is idempotent: when dir already links to target it returns nil. When dir
// exists but points elsewhere (or is a regular path) an error is returned so an
// existing entry is never silently replaced.
func EnsureLink(dir, target string) error {
	if runtime.GOOS == "windows" {
		return ensureLinkWindows(dir, target)
	}
	if existing, err := os.Readlink(dir); err == nil {
		if existing == target {
			return nil
		}
		return fmt.Errorf("link %s already points to %s, want %s", dir, existing, target)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read link %s: %w", dir, err)
	}
	return os.Symlink(target, dir)
}

// ensureLinkWindows creates or verifies a directory junction with mklink /J:
// creating symlinks on Windows requires administrator privileges, junctions do not.
// Junction targets read back through os.Readlink may carry the \\?\ volume prefix,
// which is stripped before comparing with the requested target.
func ensureLinkWindows(dir, target string) error {
	if existing, err := os.Readlink(dir); err == nil {
		if strings.TrimPrefix(existing, `\\?\`) == target {
			return nil
		}
		return fmt.Errorf("link %s already points to %s, want %s", dir, existing, target)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read link %s: %w", dir, err)
	}
	out, err := exec.Command("cmd", "/c", "mklink", "/J", dir, target).CombinedOutput()
	if err != nil {
		return fmt.Errorf("mklink junction %s -> %s: %w: %s", dir, target, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// CloneOrPull clones a remote repository to a local path (pulls latest when it already exists).
func CloneOrPull(path, url, token string) error {
	return CloneOrPullCtx(context.Background(), path, url, token)
}

// CloneOrPullCtx is CloneOrPull with context propagation: transport operations are
// aborted when ctx expires or is cancelled, and the context error (deadline
// exceeded / cancelled) is chained into the returned error.
func CloneOrPullCtx(ctx context.Context, path, url, token string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("clone/pull %s: %w", url, err)
	}
	if _, err := os.Stat(path); err == nil {
		repo, err := git.PlainOpen(path)
		if err != nil {
			return err
		}
		wt, err := repo.Worktree()
		if err != nil {
			return err
		}
		opts := &git.PullOptions{}
		if token != "" {
			opts.Auth = &githttp.BasicAuth{Username: "sentia", Password: token}
		}
		err = wt.PullContext(ctx, opts)
		if err == git.NoErrAlreadyUpToDate {
			return nil
		}
		if err != nil {
			return wrapCtxErr(ctx, "pull", url, err)
		}
		return nil
	}
	opts := &git.CloneOptions{URL: url, Depth: 100}
	if token != "" {
		opts.Auth = &githttp.BasicAuth{Username: "sentia", Password: token}
	}
	if _, err := git.PlainCloneContext(ctx, path, false, opts); err != nil {
		return wrapCtxErr(ctx, "clone", url, err)
	}
	return nil
}

// wrapCtxErr keeps the underlying go-git error but, when ctx expired or was
// cancelled in the meantime, also chains the context error so callers can detect
// the timeout via errors.Is(err, context.DeadlineExceeded).
func wrapCtxErr(ctx context.Context, op, url string, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return fmt.Errorf("%s %s: %w; %w", op, url, err, cerr)
	}
	return err
}

// HeadHash returns the current HEAD commit hash.
func HeadHash(path string) (string, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return "", err
	}
	head, err := repo.Head()
	if err != nil {
		return "", err
	}
	return head.Hash().String(), nil
}

// FileSummary is the change stat of a single file.
type FileSummary struct {
	Path string `json:"path"`
	Add  int    `json:"add"`
	Del  int    `json:"del"`
}

// DiffCommits computes the file-level diff summary between two commits (+/- lines).
func DiffCommits(path, fromHash, toHash string) ([]FileSummary, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	from, err := repo.CommitObject(plumbing.NewHash(fromHash))
	if err != nil {
		return nil, fmt.Errorf("from commit: %w", err)
	}
	to, err := repo.CommitObject(plumbing.NewHash(toHash))
	if err != nil {
		return nil, fmt.Errorf("to commit: %w", err)
	}
	fromTree, err := from.Tree()
	if err != nil {
		return nil, err
	}
	toTree, err := to.Tree()
	if err != nil {
		return nil, err
	}
	changes, err := object.DiffTree(fromTree, toTree)
	if err != nil {
		return nil, err
	}
	out := []FileSummary{}
	for _, ch := range changes {
		fs := FileSummary{}
		if ch.From.Name != "" {
			fs.Path = ch.From.Name
		} else {
			fs.Path = ch.To.Name
		}
		patch, err := ch.Patch()
		if err != nil {
			out = append(out, fs)
			continue
		}
		for _, fp := range patch.FilePatches() {
			for _, chunk := range fp.Chunks() {
				lines := strings.Count(chunk.Content(), "\n")
				switch chunk.Type() {
				case diff.Add:
					fs.Add += lines
				case diff.Delete:
					fs.Del += lines
				}
			}
		}
		out = append(out, fs)
	}
	return out, nil
}

// LastCommitDiff returns the diff summary of HEAD versus its parent (compared against the empty tree when parentless).
func LastCommitDiff(path string) (head string, files []FileSummary, err error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return "", nil, err
	}
	headRef, err := repo.Head()
	if err != nil {
		return "", nil, err
	}
	head = headRef.Hash().String()
	commit, err := repo.CommitObject(headRef.Hash())
	if err != nil {
		return head, nil, err
	}
	var fromTree, toTree *object.Tree
	toTree, err = commit.Tree()
	if err != nil {
		return head, nil, err
	}
	parentErr := true
	if len(commit.ParentHashes) > 0 {
		if parent, err := repo.CommitObject(commit.ParentHashes[0]); err == nil {
			if t, err := parent.Tree(); err == nil {
				fromTree = t
				parentErr = false
			}
		}
	}
	if parentErr {
		fromTree = &object.Tree{}
	}
	changes, err := object.DiffTree(fromTree, toTree)
	if err != nil {
		return head, nil, err
	}
	files = []FileSummary{}
	for _, ch := range changes {
		fs := FileSummary{}
		if ch.From.Name != "" {
			fs.Path = ch.From.Name
		} else {
			fs.Path = ch.To.Name
		}
		patch, err := ch.Patch()
		if err != nil {
			files = append(files, fs)
			continue
		}
		for _, fp := range patch.FilePatches() {
			for _, chunk := range fp.Chunks() {
				lines := strings.Count(chunk.Content(), "\n")
				switch chunk.Type() {
				case diff.Add:
					fs.Add += lines
				case diff.Delete:
					fs.Del += lines
				}
			}
		}
		files = append(files, fs)
	}
	return head, files, nil
}

// IgnorePatterns returns the repository's .gitignore exclusion patterns (for file-index import).
func IgnorePatterns(path string) []gitignore.Pattern {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil
	}
	wt, err := repo.Worktree()
	if err != nil {
		return nil
	}
	return wt.Excludes
}
