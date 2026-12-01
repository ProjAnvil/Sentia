package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	"sentia/internal/errcode"
	"sentia/internal/gitutil"
)

// kbDiscoverCandidate is one directory a user may add as a knowledge base.
type kbDiscoverCandidate struct {
	Path   string `json:"path"`
	Source string `json:"source"` // home | storage
}

// kbSCVRepo is one repository directory SCV has cloned.
type kbSCVRepo struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Head  string `json:"head"`
	Added bool   `json:"added"`
}

// kbSCVSource is one SCV home's disk layout and its repositories.
type kbSCVSource struct {
	Home     string      `json:"home"`
	Analysis string      `json:"analysis"`
	ReposDir string      `json:"repos_dir"`
	Repos    []kbSCVRepo `json:"repos"`
}

// kbSCVResponse exposes both known SCV homes; the top-level fields mirror the
// first (home) source for clients that only need one.
type kbSCVResponse struct {
	kbSCVSource
	Sources []kbSCVSource `json:"sources"`
}

// realSCVPath resolves a discovered directory to its real path so two spellings
// of the same directory collapse into one candidate.
func realSCVPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// scvHomeLayout resolves the user-home SCV layout from config.json's
// output_dir, falling back to ~/.scv/analysis. No environment variable
// overrides the home; SCV itself hard-codes ~/.scv.
func scvHomeLayout() (home, analysis, reposDir string, ok bool) {
	userHome, err := os.UserHomeDir()
	if err != nil || userHome == "" {
		return "", "", "", false
	}
	home = filepath.Join(userHome, ".scv")
	analysis = filepath.Join(home, "analysis")
	reposDir = filepath.Join(home, "repos")

	data, err := os.ReadFile(filepath.Join(home, "config.json"))
	if err == nil {
		var cfg struct {
			OutputDir string `json:"output_dir"`
		}
		if json.Unmarshal(data, &cfg) == nil && cfg.OutputDir != "" {
			dir := cfg.OutputDir
			switch {
			case strings.HasPrefix(dir, "~/"):
				dir = filepath.Join(userHome, strings.TrimPrefix(dir, "~/"))
			case !filepath.IsAbs(dir):
				dir = filepath.Join(home, dir)
			}
			analysis = dir
		}
	}
	return home, analysis, reposDir, true
}

// scvLayouts returns the home and storage SCV layouts in discovery order,
// collapsing two layouts that resolve to the same real home.
func (s *Server) scvLayouts() []kbSCVSource {
	layouts := []kbSCVSource{}
	add := func(home, analysis, reposDir string, ok bool) {
		if !ok {
			return
		}
		realHome := realSCVPath(home)
		for _, existing := range layouts {
			if realSCVPath(existing.Home) == realHome {
				return
			}
		}
		layouts = append(layouts, kbSCVSource{
			Home:     realHome,
			Analysis: realSCVPath(analysis),
			ReposDir: realSCVPath(reposDir),
			Repos:    []kbSCVRepo{},
		})
	}
	add(scvHomeLayout())

	storageHome := filepath.Join(s.storageRoot(), "scv")
	add(storageHome, filepath.Join(storageHome, "analysis"), filepath.Join(storageHome, "repos"), true)
	return layouts
}

// handleKBDiscover only lists candidate directories. It never writes an index
// or creates a knowledge-base row; the user must add one explicitly.
func (s *Server) handleKBDiscover(c *fiber.Ctx) error {
	seen := map[string]bool{}
	candidates := []kbDiscoverCandidate{}
	layouts := s.scvLayouts()
	for i, layout := range layouts {
		source := "home"
		if i > 0 {
			source = "storage"
		}
		real := realSCVPath(layout.Analysis)
		if seen[real] {
			continue
		}
		if stat, err := os.Stat(real); err != nil || !stat.IsDir() {
			continue
		}
		seen[real] = true
		candidates = append(candidates, kbDiscoverCandidate{Path: real, Source: source})
	}
	return c.JSON(struct {
		Candidates []kbDiscoverCandidate `json:"candidates"`
	}{Candidates: candidates})
}

// handleReposSCV reports SCV's home/analysis/repos directories and the repos
// found under them. HEAD is best effort: a non-git directory is still listed
// with an empty head. "added" answers whether a Sentia repo already points at
// that directory; this endpoint never registers anything.
func (s *Server) handleReposSCV(c *fiber.Ctx) error {
	repos, err := s.St.ListRepos(0)
	if err != nil {
		return errcode.FailWrap(c, err, errcode.INTERNAL_ERROR, err)
	}
	addedPaths := make([]string, 0, len(repos)*2)
	for _, repo := range repos {
		for _, path := range []string{repo.URL, repo.LocalPath} {
			if path != "" {
				addedPaths = append(addedPaths, realSCVPath(path))
			}
		}
	}

	layouts := s.scvLayouts()
	for i := range layouts {
		entries, err := os.ReadDir(layouts[i].ReposDir)
		if err != nil {
			continue // a missing repos dir yields an empty list, not a 500
		}
		for _, entry := range entries {
			path := filepath.Join(layouts[i].ReposDir, entry.Name())
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() {
				continue
			}
			real := realSCVPath(path)
			head, _ := gitutil.HeadHash(real)
			added := false
			for _, addedPath := range addedPaths {
				if addedPath == real {
					added = true
					break
				}
			}
			layouts[i].Repos = append(layouts[i].Repos, kbSCVRepo{
				Name: entry.Name(), Path: real, Head: head, Added: added,
			})
		}
	}

	resp := kbSCVResponse{Sources: layouts}
	if len(layouts) > 0 {
		resp.kbSCVSource = layouts[0]
	}
	return c.JSON(resp)
}
