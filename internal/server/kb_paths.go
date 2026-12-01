package server

import (
	"path/filepath"

	"sentia/internal/kb"
	"sentia/internal/store"
)

// kbRoot returns the project's knowledge-base root, <storageRoot>/kb/<projectKey>.
// Routed through storageRoot() so storage.dataDir relocates it like other consumers.
func (s *Server) kbRoot(projectKey string) string {
	return KBRootFor(s.St, s.DataDir, projectKey)
}

// KBRootFor is the exported form used by startup wiring so the scheduler and
// the search service resolve the same storage root as the server.
func KBRootFor(st *store.Store, dataDir, projectKey string) string {
	return filepath.Join(resolveStorageRoot(st, dataDir), "kb", projectKey)
}

// docsKBRoot returns the project's materialized-document KB directory.
func (s *Server) docsKBRoot(projectKey string) string {
	return filepath.Join(s.kbRoot(projectKey), "docs")
}

// HashFolder keeps the S1.5 server API while the implementation lives with
// the KB status mapper, so both callers use one hashing rule.
func HashFolder(root string) (string, error) {
	return kb.HashFolder(root)
}
