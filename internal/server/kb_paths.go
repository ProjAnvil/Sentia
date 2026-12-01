package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// kbRoot returns the project's knowledge-base root, <storageRoot>/kb/<projectKey>.
// Routed through storageRoot() so storage.dataDir relocates it like other consumers.
func (s *Server) kbRoot(projectKey string) string {
	return filepath.Join(s.storageRoot(), "kb", projectKey)
}

// docsKBRoot returns the project's materialized-document KB directory.
func (s *Server) docsKBRoot(projectKey string) string {
	return filepath.Join(s.kbRoot(projectKey), "docs")
}

// HashFolder computes the reconciliation hash of a knowledge-base directory.
// Only regular files count; any path segment starting with "." is excluded
// (hidden metadata, .kbvec and its temporary files). Each file contributes
// its slash-separated relative path and the hex SHA-256 of its content; lines
// are sorted by path and hashed once more.
func HashFolder(root string) (string, error) {
	type fileHash struct {
		path string
		hex  string
	}
	files := []fileHash{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, segment := range strings.Split(rel, string(filepath.Separator)) {
			if strings.HasPrefix(segment, ".") {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		files = append(files, fileHash{
			path: filepath.ToSlash(rel),
			hex:  hex.EncodeToString(sum[:]),
		})
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })

	lines := make([]string, 0, len(files))
	for _, file := range files {
		lines = append(lines, file.path+"\n"+file.hex)
	}
	outer := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(outer[:]), nil
}
