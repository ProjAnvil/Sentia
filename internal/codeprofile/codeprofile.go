// Package codeprofile is the read side of the SCV structure graph: it
// loads the engine-built structure.vg snapshot in-process via vectra
// (same pin as the engine's loader, v0.14.4) and exposes thin query
// helpers. The write side is scvrun; this package never spawns anything.
package codeprofile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/projanvil/vectra"
)

// ErrNotBuilt is returned when a repo has no structure.vg yet (never
// scanned, or scanned with the engine absent — the degrade path).
var ErrNotBuilt = errors.New("codeprofile: structure graph not built for repo")

// Path is the one-repo-one-directory layout: <scvHome>/analysis/r<id>/
// structure.vg, matching the scvrun project naming.
func Path(scvHome string, repoID int64) string {
	return filepath.Join(scvHome, "analysis", fmt.Sprintf("r%d", repoID), "structure.vg")
}

// Exists reports whether the snapshot is on disk (cheap probe for UI
// and API conditionals without loading the graph).
func Exists(scvHome string, repoID int64) bool {
	_, err := os.Stat(Path(scvHome, repoID))
	return err == nil
}

// Load reads the snapshot into memory. A missing file maps to
// ErrNotBuilt; a present-but-unreadable file (version skew after an
// engine upgrade) is returned verbatim for the caller to surface as a
// rescan hint.
func Load(scvHome string, repoID int64) (*vectra.Graph, error) {
	g, err := vectra.LoadFile(Path(scvHome, repoID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotBuilt
		}
		return nil, err
	}
	return g, nil
}

// Summary is the cheap overview of one structure graph.
type Summary struct {
	Nodes int `json:"nodes"`
	Edges int `json:"edges"`
}

// Summarize loads the graph and returns its node/edge counts, or
// ErrNotBuilt when absent.
func Summarize(scvHome string, repoID int64) (*Summary, error) {
	g, err := Load(scvHome, repoID)
	if err != nil {
		return nil, err
	}
	return &Summary{Nodes: g.NodeCount(), Edges: g.EdgeCount()}, nil
}
