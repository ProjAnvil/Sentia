// Package gitutil 提供纯 Go 的 git 操作：克隆、HEAD 检测、commit diff 摘要。
package gitutil

import (
	"fmt"
	"os"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"
	"github.com/go-git/go-git/v5/plumbing/object"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// IsRemoteURL 判断是否为远程 git 地址。
func IsRemoteURL(url string) bool {
	return strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") ||
		strings.HasPrefix(url, "git@") || strings.HasPrefix(url, "ssh://") || strings.HasSuffix(url, ".git")
}

// CloneOrPull 克隆远程仓库到本地路径（已存在则拉取最新）。
func CloneOrPull(path, url, token string) error {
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
		err = wt.Pull(opts)
		if err == git.NoErrAlreadyUpToDate {
			return nil
		}
		return err
	}
	opts := &git.CloneOptions{URL: url, Depth: 100}
	if token != "" {
		opts.Auth = &githttp.BasicAuth{Username: "sentia", Password: token}
	}
	_, err := git.PlainClone(path, false, opts)
	return err
}

// HeadHash 返回当前 HEAD commit hash。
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

// FileSummary 是单个文件的变化统计。
type FileSummary struct {
	Path    string `json:"path"`
	Add     int    `json:"add"`
	Del     int    `json:"del"`
}

// DiffCommits 计算两个 commit 之间的文件级 diff 摘要（+/- 行数）。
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

// LastCommitDiff 返回 HEAD 相对其父提交的 diff 摘要（无父提交则与空树比较）。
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

// IgnorePatterns 返回仓库 .gitignore 排除模式（供文件索引导入）。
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
