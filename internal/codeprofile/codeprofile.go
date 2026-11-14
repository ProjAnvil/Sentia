// Package codeprofile is the read side of the SCV structure graph: it
// loads the engine-built structure.vg snapshot in-process via vectra
// (same pin as the engine's loader, v0.14.4) and exposes thin query
// helpers. The write side is scvrun; this package never spawns anything.
package codeprofile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/projanvil/vectra"
)

// ErrNotBuilt is returned when a repo has no structure.vg yet (never
// scanned, or scanned with the engine absent — the degrade path).
var ErrNotBuilt = errors.New("codeprofile: structure graph not built for repo")

// The four D-2 list-field states (scan-frontend spec 1.4). Status derives
// the three pure-disk ones; Unavailable is the engine-absent override the
// server layer applies on top (an install state, not a disk state).
const (
	StatusUnavailable = "unavailable"
	StatusNone        = "none"
	StatusFresh       = "fresh"
	StatusStale       = "stale"
)

// metadataFile is the engine-written sidecar (engine/internal/run/metadata.go,
// a port of scv_util.py write-metadata); it sits next to structure.vg in
// the analysis dir.
const metadataFile = ".scv_metadata.json"

// dir is the per-repo analysis directory: <scvHome>/analysis/r<id>/.
func dir(scvHome string, repoID int64) string {
	return filepath.Join(scvHome, "analysis", fmt.Sprintf("r%d", repoID))
}

// Path is the one-repo-one-directory layout: <scvHome>/analysis/r<id>/
// structure.vg, matching the scvrun project naming.
func Path(scvHome string, repoID int64) string {
	return filepath.Join(dir(scvHome, repoID), "structure.vg")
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

// AnalyzedCommit reads the engine-written last_analyzed_commit from the
// analysis-dir metadata sidecar. Empty when the file is absent, unparseable
// or keyless — same tolerance as the engine's own readMetadata; callers
// treat "unknown" as not-at-HEAD.
func AnalyzedCommit(scvHome string, repoID int64) string {
	data, err := os.ReadFile(filepath.Join(dir(scvHome, repoID), metadataFile))
	if err != nil {
		return ""
	}
	var meta map[string]any
	if json.Unmarshal(data, &meta) != nil {
		return ""
	}
	commit, _ := meta["last_analyzed_commit"].(string)
	return commit
}

// Status derives the pure-disk snapshot state for the D-2 list field
// (scan-frontend spec 1.4). It never consults the engine binary: the
// server layer overlays StatusUnavailable when the runner is absent.
// Decision order: no structure.vg -> none; otherwise read the metadata
// sidecar's last_analyzed_commit (a small JSON, parse failure tolerated
// as stale); head != "" and commit == head -> fresh; head == "" and the
// snapshot exists -> fresh with weak semantics (built, but no @HEAD
// claim — non-git mounts carry no commit identity); everything else ->
// stale.
func Status(scvHome string, repoID int64, head string) string {
	if !Exists(scvHome, repoID) {
		return StatusNone
	}
	if head == "" || AnalyzedCommit(scvHome, repoID) == head {
		return StatusFresh
	}
	return StatusStale
}

// DumpNode is one wire-ready node of a dumped structure graph: the vectra
// key (stable identity across snapshots), the label (File/Type/...) and
// the human-facing name from props["name"] when present.
type DumpNode struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Name  string `json:"name,omitempty"`
}

// DumpEdge is one wire-ready edge, endpoints as node keys — internal
// numeric IDs never cross the API boundary.
type DumpEdge struct {
	Src   string `json:"src"`
	Dst   string `json:"dst"`
	Label string `json:"label"`
}

// GraphDump is the full node/edge enumeration behind GET /repos/:id/structure.
type GraphDump struct {
	Nodes []DumpNode
	Edges []DumpEdge
}

// Dump loads the snapshot and enumerates every node and edge through
// vectra's Cypher subset (the enumeration surface the pinned version
// exposes; NodeByKey/EdgesOf are per-key lookups, not scans). Missing
// snapshot maps to ErrNotBuilt; a present-but-unloadable file is returned
// verbatim, and a load that succeeds but cannot be enumerated is wrapped —
// both surface as unreadable-graph to the caller.
func Dump(scvHome string, repoID int64) (*GraphDump, error) {
	g, err := Load(scvHome, repoID)
	if err != nil {
		return nil, err
	}
	nodeRes, err := g.Cypher("MATCH (n) RETURN n")
	if err != nil {
		return nil, fmt.Errorf("enumerate nodes: %w", err)
	}
	edgeRes, err := g.Cypher("MATCH (a)-[r]->(b) RETURN a, r, b")
	if err != nil {
		return nil, fmt.Errorf("enumerate edges: %w", err)
	}
	dump := &GraphDump{Nodes: make([]DumpNode, 0, len(nodeRes.Rows)), Edges: make([]DumpEdge, 0, len(edgeRes.Rows))}
	for _, row := range nodeRes.Rows {
		n, ok := row["n"].(vectra.Node)
		if !ok {
			continue
		}
		name, _ := n.Props["name"].(string)
		dump.Nodes = append(dump.Nodes, DumpNode{Key: n.Key, Label: n.Label, Name: name})
	}
	for _, row := range edgeRes.Rows {
		e, ok := row["r"].(vectra.Edge)
		a, aok := row["a"].(vectra.Node)
		b, bok := row["b"].(vectra.Node)
		if !ok || !aok || !bok {
			continue
		}
		dump.Edges = append(dump.Edges, DumpEdge{Src: a.Key, Dst: b.Key, Label: e.Label})
	}
	return dump, nil
}
