// paths.go: data-directory resolution (default root, storage override, per-repo dirs) shared by cmd and the server.
package server

import (
	"fmt"
	"os"
	"path/filepath"
	"sentia/internal/store"
)

// directory cannot be determined (degenerate environments) it falls back to the legacy "./data".
func DefaultDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "./data"
	}
	return filepath.Join(home, ".sentia")
}

// settingStorageDataDir is the settings key (D7) overriding the startup data directory for
// the path-joining storage consumers: a non-empty ABSOLUTE path wins, anything else falls
// back to the startup DataDir (empty = follow the startup root).
const settingStorageDataDir = "storage.dataDir"

// materialsVGFile is the material graph snapshot file name under the storage root.
const materialsVGFile = "materials.vg"

// resolveStorageRoot resolves the effective storage root (D7): the storage.dataDir setting
// wins while it is a non-empty ABSOLUTE path — a relative value would resolve against the
// process CWD (rejected per the filepath discipline, D8) — anything else falls back to the
// startup dataDir. Reads the store on every call so setting changes apply without a restart.
func resolveStorageRoot(st *store.Store, dataDir string) string {
	if v := st.GetSetting(settingStorageDataDir); v != "" && filepath.IsAbs(v) {
		return v
	}
	return dataDir
}

// StorageRootFor returns the effective storage root for CLI consumers (the sentia
// worktrees inspector, 2026-11-22): the same resolution rule as Server.storageRoot —
// storage.dataDir (non-empty absolute) wins over the startup dataDir.
func StorageRootFor(st *store.Store, dataDir string) string {
	return resolveStorageRoot(st, dataDir)
}

// storageRoot returns the effective storage root for the path-joining consumers (repos dir,
// scv home, materials.vg): the storage.dataDir setting (non-empty absolute) wins over the
// startup DataDir, re-read from the DB on every call — a settings change takes effect on the
// next use, no restart. NOT for the store/vault themselves (they live at the startup DataDir
// and never move at runtime) and not for the open graph (its vg path is read at open/reload
// time only, see reloadGraph).
func (s *Server) storageRoot() string {
	return resolveStorageRoot(s.St, s.DataDir)
}

// MaterialsGraphPath returns the materials.vg snapshot path under the effective storage root
// (D7). Exported so cmd/sentia opens the initial graph at the same path the Server later
// reloads to — main.go keeps constructing the graph, the path derivation lives server-side.
// The path is read at open/reload time only: changing storage.dataDir does not hot-swap the
// open graph (reloadGraph does, explicitly).
func MaterialsGraphPath(st *store.Store, dataDir string) string {
	return filepath.Join(resolveStorageRoot(st, dataDir), materialsVGFile)
}

// repoDir returns the local-copy dir of a repo, <storageRoot>/repos/<id> (D7): the single
// path assembler for the repos tree (T3 review flagged the join being repeated in ~3 places
// — registration rollback, materialization, and lazy resolution must not drift). Routed
// through storageRoot() so the storage.dataDir setting relocates every consumer at once;
// read per use (hot).
func (s *Server) repoDir(id int64) string {
	return filepath.Join(s.storageRoot(), "repos", fmt.Sprintf("%d", id))
}

// scvHome returns the SCV structure home, <storageRoot>/scv (D7): shared by the structure
// read side (scvStructureHome) and the agent-mode engine branch so snapshots always resolve
// under the effective root. Read per use (hot). (The scvembed Deps.Home and scvrun.Detect
// are bound at construction time — the exec-engine detection stays startup-pinned by design.)
func (s *Server) scvHome() string {
	return filepath.Join(s.storageRoot(), "scv")
}

// reloadGraph re-derives the materials.vg path from storageRoot() and reopens the graph
// there (D7): the old engine handle is closed WITHOUT saving to the old path (the T5
// storage migration moves the vg file before calling this; saving would recreate a stray
// copy at the old root) and the graph loads the snapshot at the new root, rebuilding from
// SQLite when it is not there yet. Explicit-only — a storage.dataDir change alone never
// hot-swaps the open graph (the vg path is read at open/reload time). The *graph.Graph
// handle is unchanged (Graph.Reopen swaps the engine graph under its own lock): every
// holder — the chatbot bot, cmd/sentia's deferred Close — keeps a valid, saving handle;
// replacing the instance would strand them on a closed graph.
