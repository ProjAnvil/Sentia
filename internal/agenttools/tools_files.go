// tools_files.go: Sentia's own file-read tool. kbcli never reads files for the
// agent — evidence lines are opened here, from the current project's knowledge
// bases and the SCV source checkout only. sense.ReadRepoFile owns the traversal
// and binary guards; this file owns root discovery and containment.
package agenttools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/projanvil/langchain-golang/core/schema"

	"sentia/internal/model"
	"sentia/internal/sense"
)

const (
	readDefaultLimit = 200
	readMaxLimit     = 2000
)

// fileEntries is the local file-tool projection. These are Sentia tools, not
// kbcli tools; no kbcli_grep / kbcli_read_file entry exists by design.
func fileEntries() []Entry {
	return []Entry{
		{
			Name:        "sentia_read_file",
			Description: "Read a text file from the current project's knowledge bases or from <DataDir>/scv/repos. Accepts an absolute path (as returned by kbcli_search) or a path relative to one of those roots. Use offset/limit (0-based, default 0/200, cap 2000) to read just the evidence lines.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"path":   schema.String("absolute or root-relative file path"),
				"offset": schema.Integer("0-based first line, default 0"),
				"limit":  schema.Integer("line count, default 200, cap 2000"),
			}, "path"),
			Run: runReadFileTool,
		},
		{
			Name:        "sentia_grep",
			Description: "Search the current project's knowledge bases and <DataDir>/scv/repos with a Go regular expression. Returns file paths relative to the searched root, 1-based line numbers and matching lines. Use it for identifiers and symbols; use sentia_read_file for the surrounding lines.",
			Action:      "feature:read",
			Risk:        RiskReadonly,
			Schema: schema.Object(map[string]schema.Schema{
				"pattern": schema.String("Go regular expression"),
				"root":    schema.String("optional allowed root to search (default: all roots)"),
				"limit":   schema.Integer("max hits, default 50, cap 200"),
			}, "pattern"),
			Run: runGrepTool,
		},
	}
}

func runReadFileTool(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	path := strings.TrimSpace(argString(args, "path"))
	if path == "" {
		return Result{Content: "path must not be empty"}, nil
	}
	offset := argInt(args, "offset", 0)
	if offset < 0 {
		offset = 0
	}
	limit := argInt(args, "limit", readDefaultLimit)
	if limit <= 0 {
		limit = readDefaultLimit
	}
	if limit > readMaxLimit {
		limit = readMaxLimit
	}

	roots := fileRoots(d)
	if len(roots) == 0 {
		return Result{Content: "SELECT_PROJECT: no project is selected, so no knowledge base roots are available. Ask the user to select a project."}, nil
	}
	root, rel, ok := rootForPath(path, roots)
	if !ok {
		if !filepath.IsAbs(path) {
			return Result{Content: "TRAVERSAL: the path escapes the allowed roots. Use a file inside the project's knowledge bases or scv/repos."}, nil
		}
		return Result{Content: "OUTSIDE_ALLOWED_ROOT: " + path + " is not inside the current project's knowledge bases or scv/repos. Ask the user to choose an allowed file."}, nil
	}
	fc, err := sense.ReadRepoFile(root, rel, sense.LineWindow{Offset: offset, Limit: limit})
	if err != nil {
		return Result{Content: readFileFailure(path, err)}, nil
	}
	end := offset
	if fc.Content != "" {
		end += strings.Count(fc.Content, "\n") + 1
	}
	return Result{
		Content: fmt.Sprintf("%s (lines %d-%d of %d)\n%s", fc.Path, offset+1, end, fc.TotalLines, fc.Content),
		Card:    fc,
	}, nil
}

func readFileFailure(path string, err error) string {
	switch {
	case errors.Is(err, sense.ErrTraversal):
		return "TRAVERSAL: " + path + " escapes its root."
	case errors.Is(err, sense.ErrBinary):
		return "FILE_BINARY: " + path + " is a binary file; use a text file."
	case errors.Is(err, sense.ErrTooLarge):
		return "FILE_TOO_LARGE: " + path + " exceeds the 10MB read limit."
	case errors.Is(err, os.ErrNotExist):
		return "FILE_NOT_FOUND: " + path + " does not exist under the allowed roots. Check the path from kbcli_search."
	default:
		return "READ_FAILED: cannot read " + path + ": " + err.Error()
	}
}

// fileRoots mirrors S2.9's KB layout without importing kb (which would cycle):
// docs KB of the selected project, its manual bases, then SCV source checkouts.
func fileRoots(d *Deps) []string {
	if d == nil || d.St == nil || d.ProjectID <= 0 || d.StorageRoot == "" {
		return nil
	}
	roots := []string{}
	project, err := d.St.GetProject(d.ProjectID)
	if err == nil {
		key := project.Key
		if key == "" {
			key = fmt.Sprintf("P%04d", d.ProjectID)
		}
		roots = append(roots, filepath.Join(d.StorageRoot, "kb", key, "docs"))
	}
	if bases, err := d.St.ListProjectKBBases(d.ProjectID); err == nil {
		for _, base := range bases {
			var index model.KBIndex
			if d.St.DB().Where("id = ?", base.IndexID).First(&index).Error == nil && index.RootPath != "" {
				roots = append(roots, index.RootPath)
			}
		}
	}
	if d.SCVHome != "" {
		roots = append(roots, filepath.Join(d.SCVHome, "repos"))
	}
	return roots
}

// rootForPath picks the most specific containing root for an absolute path, or
// the first root holding an existing file for a relative path.
func rootForPath(path string, roots []string) (string, string, bool) {
	if filepath.IsAbs(path) {
		bestRoot, bestRel := "", ""
		for _, root := range roots {
			rel, ok := relativeToRoot(root, path)
			if ok && len(root) > len(bestRoot) {
				bestRoot, bestRel = root, rel
			}
		}
		return bestRoot, bestRel, bestRoot != ""
	}
	clean := filepath.Clean(path)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", "", false
	}
	for _, root := range roots {
		if _, err := os.Stat(filepath.Join(root, clean)); err == nil {
			return root, clean, true
		}
	}
	// Let ReadRepoFile report the missing file under the first root.
	return roots[0], clean, true
}

// realPath resolves symlinks the same way the store's KB index keys do; a
// missing file resolves through its parent so containment still works.
func realPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	dir, base := filepath.Split(abs)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Join(resolved, base)
	}
	return abs
}

func runGrepTool(_ context.Context, d *Deps, args map[string]any) (Result, error) {
	pattern := strings.TrimSpace(argString(args, "pattern"))
	if pattern == "" {
		return Result{Content: "pattern must not be empty"}, nil
	}
	limit := argInt(args, "limit", 50)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	roots := fileRoots(d)
	if len(roots) == 0 {
		return Result{Content: "SELECT_PROJECT: no project is selected, so no knowledge base roots are available. Ask the user to select a project."}, nil
	}
	searchRoots := roots
	if requested := strings.TrimSpace(argString(args, "root")); requested != "" {
		real := realPath(requested)
		searchRoots = nil
		for _, root := range roots {
			if realPath(root) == real {
				searchRoots = []string{root}
				break
			}
		}
		if len(searchRoots) == 0 {
			return Result{Content: "OUTSIDE_ALLOWED_ROOT: " + requested + " is not an allowed knowledge base or scv/repos root."}, nil
		}
	}

	var hits []sense.GrepHit
	for _, root := range searchRoots {
		found, err := sense.Grep(root, pattern, sense.GrepOptions{
			MaxHits: limit - len(hits), MaxLines: 2000, MaxFileBytes: 2 << 20,
		})
		if err != nil {
			return Result{Content: "INVALID_PATTERN: " + err.Error() + " Use a valid Go regular expression."}, nil
		}
		hits = append(hits, found...)
		if len(hits) >= limit {
			break
		}
	}
	if len(hits) == 0 {
		return Result{Content: fmt.Sprintf("no matches for %q in the allowed roots", pattern)}, nil
	}
	var sb strings.Builder
	for _, h := range hits {
		fmt.Fprintf(&sb, "%s:%d: %s\n", h.Path, h.Line, h.Text)
	}
	return Result{Content: sb.String(), Card: hits}, nil
}

func relativeToRoot(root, path string) (string, bool) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	pathAbs, err := filepath.Abs(realPath(path))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(realPath(rootAbs), pathAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}
