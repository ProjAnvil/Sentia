// Package graph: the material graph (PRD G1: materials interconnected as a graph).
// Built on the projanvil/vectra embedded graph engine: nodes are materials (type:id), edges are relations.
// The graph is maintained in memory and rebuilt from SQLite after material changes (small data, cheap rebuild),
// with a snapshot to the data directory to speed up cold starts.
package graph

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/projanvil/vectra"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/store"
)

// Labels
const (
	LBelongs    = "BELONGS"    // feature -> project / repo -> project
	LHasReq     = "HAS_REQ"    // feature -> requirement
	LAttach     = "ATTACH"     // requirement -> repo (B2 attachment)
	LProvides   = "PROVIDES"   // repo -> api
	LUses       = "USES"       // repo -> database / redis_key
	LCovers     = "COVERS"     // testcase -> requirement
	LReleaseOf  = "RELEASE_OF" // release -> feature
	LInSprint   = "IN_SPRINT"  // feature -> sprint
	LReferences = "REFERENCES" // api -> redis_key (doc mentions the key pattern)
	LDefines    = "DEFINES"    // repo -> enum_design / database_design / redis_key (confirmed state)
)

// Graph is the Sentia material graph.
type Graph struct {
	mu       sync.Mutex
	g        *vectra.Graph
	snap     string
	rebuild  func() (*vectra.Graph, error)
	debounce *time.Timer
}

// New creates the graph. snap is the snapshot file path (may be empty); st is used for the initial build.
func New(st *store.Store, snap string) *Graph {
	gr := &Graph{snap: snap, g: vectra.New()}
	gr.rebuild = func() (*vectra.Graph, error) { return build(st) }
	gr.mu.Lock()
	loaded := gr.loadSnapshotLocked()
	gr.mu.Unlock()
	if !loaded {
		gr.Refresh()
	}
	return gr
}

// loadSnapshotLocked tries to load the engine graph from gr.snap into gr.g; true when the
// snapshot loaded. A missing or corrupted snapshot returns false and the caller rebuilds.
// Callers hold gr.mu (New calls it on a not-yet-shared instance).
func (gr *Graph) loadSnapshotLocked() bool {
	if gr.snap == "" {
		return false
	}
	f, err := os.Open(gr.snap)
	if err != nil {
		return false
	}
	defer f.Close()
	loaded, err := vectra.Load(f)
	if err != nil {
		logx.Component(logx.ComponentGraph).Warn("graph: snapshot corrupted, rebuilding")
		return false
	}
	gr.g = loaded
	logx.Component(logx.ComponentGraph).Info(fmt.Sprintf("graph: loaded from snapshot (%d nodes / %d edges)", loaded.NodeCount(), loaded.EdgeCount()))
	return true
}

// build builds the graph wholesale from SQLite.
func build(st *store.Store) (*vectra.Graph, error) {
	g := vectra.New()
	err := g.Batch(func(g *vectra.Graph) {
		add := func(key, label, name string) {
			_, _ = g.AddNode(key, label, map[string]any{"name": name})
		}
		projects, _ := st.ListProjects()
		for _, p := range projects {
			k := Key("project", p.ID)
			add(k, "project", p.Name)
		}
		repos, _ := st.ListRepos(0)
		for _, r := range repos {
			add(Key("repo", r.ID), "repo", r.Name)
			_, _ = g.AddEdge(Key("repo", r.ID), Key("project", r.ProjectID), LBelongs, nil)
		}
		// repo <-> Knot group associations (ADR 0003 association table): groupID -> set of associated repos;
		// PROVIDES / REFERENCES edges connect through it (repo renames never break the link).
		groupRepos := map[uint]map[int64]bool{}
		for _, r := range repos {
			for _, gid := range st.ListRepoGroups(r.ID) {
				if groupRepos[gid] == nil {
					groupRepos[gid] = map[int64]bool{}
				}
				groupRepos[gid][r.ID] = true
			}
		}
		features, _ := st.ListFeatures(0)
		for _, f := range features {
			add(Key("feature", f.ID), "feature", f.Title)
			_, _ = g.AddEdge(Key("feature", f.ID), Key("project", f.ProjectID), LBelongs, nil)
			if f.IterationID > 0 {
				_, _ = g.AddEdge(Key("feature", f.ID), Key("sprint", f.IterationID), LInSprint, nil)
			}
		}
		calls, _ := st.ListAllRepoCalls()
		for _, call := range calls {
			_, _ = g.AddEdge(Key("repo", call.FromRepoID), Key("repo", call.ToRepoID), "CALLS",
				map[string]any{"kind": call.Kind, "note": call.Note})
		}
		sprints, _ := st.ListSprints(0)
		for _, sp := range sprints {
			add(Key("sprint", sp.ID), "sprint", sp.Name)
		}
		// The A3 data plane lives in Knot: APIs attach to repos via the association table (one group may associate several repos -> multiple PROVIDES edges).
		apis, _ := knotapi.ListAPIs(st.DB(), "")
		for _, a := range apis {
			ak := Key("api", int64(a.ID))
			add(ak, "api", a.Name)
			for rid := range groupRepos[a.GroupID] {
				_, _ = g.AddEdge(Key("repo", rid), ak, LProvides, nil)
			}
		}
		dbs, _ := st.ListDatabases()
		for _, d := range dbs {
			add(Key("database", d.ID), "database", d.Name)
			_, _ = g.AddEdge(Key("repo", d.RepoID), Key("database", d.ID), LUses, nil)
		}
		keys, _ := st.ListRedisKeys(0)
		for _, k := range keys {
			// Design materials v2 (spec §5.3): redis_key gets the same confirmed-state gate as
			// enum/database — drafts do not enter the graph (no USES/REFERENCES/DEFINES edges, no node
			// either); after confirm the edges land via the full rebuild.
			if k.Status != store.DesignStatusConfirmed {
				continue
			}
			kk := Key("redis_key", k.ID)
			add(kk, "redis_key", k.KeyPattern)
			_, _ = g.AddEdge(Key("repo", k.RepoID), kk, LUses, nil)
			// confirmed state -> DEFINES(repo -> redis_key) (spec §5.3; legacy USES kept).
			_, _ = g.AddEdge(Key("repo", k.RepoID), kk, LDefines,
				map[string]any{"kind": string(store.DesignKindRedisKey)})
			// api Note (legacy DocMarkdown) mentions the key pattern -> REFERENCES (api and key attach to the same repo, decided via the association table)
			for _, a := range apis {
				if groupRepos[a.GroupID][k.RepoID] && a.Note != nil && contains(*a.Note, k.KeyPattern) {
					_, _ = g.AddEdge(Key("api", int64(a.ID)), kk, LReferences, nil)
				}
			}
		}
		// Design materials v2 (Task 6): confirmed designs -> repo DEFINES design (attr kind).
		// Drafts do not enter the graph; confirm lands the edge, and reject/delete removes the row so the
		// full rebuild naturally drops the edge (the redis_key confirmed-state gate is in the keys loop above, same semantics).
		designs, _ := st.ListDesigns(store.DesignKindEnum, 0)
		if rows, ok := designs.([]model.EnumDesign); ok {
			for _, e := range rows {
				if e.Status != store.DesignStatusConfirmed {
					continue
				}
				k := Key("enum_design", e.ID)
				add(k, "enum_design", e.Code)
				_, _ = g.AddEdge(Key("repo", e.RepoID), k, LDefines,
					map[string]any{"kind": string(store.DesignKindEnum)})
			}
		}
		designs, _ = st.ListDesigns(store.DesignKindDatabase, 0)
		if rows, ok := designs.([]model.DatabaseDesign); ok {
			for _, d := range rows {
				if d.Status != store.DesignStatusConfirmed {
					continue
				}
				k := Key("database_design", d.ID)
				add(k, "database_design", d.Name)
				_, _ = g.AddEdge(Key("repo", d.RepoID), k, LDefines,
					map[string]any{"kind": string(store.DesignKindDatabase)})
			}
		}
		for _, f := range features {
			reqs, _ := st.ListRequirements(f.ID)
			for _, r := range reqs {
				rk := Key("requirement", r.ID)
				add(rk, "requirement", r.Title)
				_, _ = g.AddEdge(Key("feature", f.ID), rk, LHasReq, nil)
				for _, rr := range r.Repos {
					_, _ = g.AddEdge(rk, Key("repo", rr.RepoID), LAttach, nil)
				}
			}
			cases, _ := st.ListTestCases(f.ID, 0)
			for _, c := range cases {
				add(Key("testcase", c.ID), "testcase", c.Title)
				if c.RequirementID > 0 {
					_, _ = g.AddEdge(Key("testcase", c.ID), Key("requirement", c.RequirementID), LCovers, nil)
				}
			}
			rels, _ := st.ListReleases(f.ID, 0)
			for _, rl := range rels {
				add(Key("release", rl.ID), "release", rl.Version)
				_, _ = g.AddEdge(Key("release", rl.ID), Key("feature", f.ID), LReleaseOf, nil)
			}
		}
	})
	if err != nil {
		return nil, err
	}
	_ = g.Seal()
	return g, nil
}

// Key is a material node key.
func Key(entityType string, id int64) string { return fmt.Sprintf("%s:%d", entityType, id) }

// SplitKey parses a node key.
func SplitKey(key string) (string, int64) {
	t, rest, ok := strings.Cut(key, ":")
	if !ok {
		return key, 0
	}
	var id int64
	fmt.Sscanf(rest, "%d", &id)
	return t, id
}

// Refresh rebuilds the graph immediately (called after material changes).
func (gr *Graph) Refresh() {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	gr.rebuildLocked()
}

// rebuildLocked swaps in a wholesale rebuild from SQLite and saves the snapshot (the body of
// Refresh under the lock; Reopen reuses it after retargeting snap).
func (gr *Graph) rebuildLocked() {
	g, err := gr.rebuild()
	if err != nil {
		logx.Component(logx.ComponentGraph).Error("graph: rebuild failed: " + err.Error())
		return
	}
	old := gr.g
	gr.g = g
	if old != nil {
		_ = old.Close()
	}
	logx.Component(logx.ComponentGraph).Info(fmt.Sprintf("graph: rebuilt (%d nodes / %d edges)", g.NodeCount(), g.EdgeCount()))
	gr.saveLocked()
}

// Reopen retargets the graph to a new snapshot path (D7 storage.dataDir migration): the
// current engine graph is closed WITHOUT saving to the old path (the migration moved the
// snapshot file already — saving would recreate a stray copy at the old root), snap is
// updated, and the graph loads the snapshot at the new path or rebuilds from SQLite when
// none exists there yet. The *Graph pointer stays valid for every holder (the chatbot bot,
// cmd/sentia's deferred Close keeps saving to the CURRENT path) — replacing the instance
// would strand holders on a closed graph.
func (gr *Graph) Reopen(snap string) {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	if gr.debounce != nil {
		gr.debounce.Stop()
		gr.debounce = nil
	}
	if gr.g != nil {
		_ = gr.g.Close()
	}
	gr.snap = snap
	gr.g = vectra.New()
	if gr.loadSnapshotLocked() {
		return
	}
	gr.rebuildLocked()
}

// RefreshDebounced: debounced rebuild (high-frequency change scenarios).
func (gr *Graph) RefreshDebounced() {
	gr.mu.Lock()
	if gr.debounce != nil {
		gr.debounce.Stop()
	}
	gr.debounce = time.AfterFunc(300*time.Millisecond, gr.Refresh)
	gr.mu.Unlock()
}

func (gr *Graph) saveLocked() {
	if gr.snap == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(gr.snap), 0o755); err != nil {
		return
	}
	_ = gr.g.SaveFile(gr.snap)
}

// ImpactItem is one impact-surface result entry.
type ImpactItem struct {
	Type  string `json:"type"`
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
	Via   string `json:"via"` // the relation path taken (first edge label)
}

// Impact traverses a material's related materials bidirectionally (default 2 hops).
func (gr *Graph) Impact(entityType string, id int64, depth int) ([]ImpactItem, error) {
	if depth <= 0 {
		depth = 2
	}
	gr.mu.Lock()
	g := gr.g
	gr.mu.Unlock()
	key := Key(entityType, id)
	if _, ok := g.NodeByKey(key); !ok {
		return nil, errors.New("material not in graph")
	}
	seen := map[string]int{}
	items := []ImpactItem{}
	collect := func(dir string) error {
		q := g.Query().From(key)
		if dir == "out" {
			q = q.Out()
		} else {
			q = q.In()
		}
		res, err := q.MaxDepth(uint32(depth)).Run()
		if err != nil {
			return err
		}
		layers := res.Layers
		for d, ids := range layers {
			for _, nid := range ids {
				n, ok := g.NodeByID(nid)
				if !ok || n.Key == key {
					continue
				}
				if _, dup := seen[n.Key]; dup {
					if seen[n.Key] > d+1 {
						seen[n.Key] = d + 1
					}
					continue
				}
				seen[n.Key] = d + 1
				t, eid := SplitKey(n.Key)
				name, _ := n.Props["name"].(string)
				items = append(items, ImpactItem{Type: t, ID: eid, Name: name, Depth: d + 1, Via: dir})
			}
		}
		return nil
	}
	if err := collect("out"); err != nil {
		return nil, err
	}
	if err := collect("in"); err != nil {
		return nil, err
	}
	// sort by depth
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Depth < items[j-1].Depth; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	return items, nil
}

// HasEdge reports whether from --label--> to exists (1-hop, exact match filtered by
// label; for test assertions on specific edges like DEFINES/USES).
func (gr *Graph) HasEdge(fromKey, toKey, label string) bool {
	gr.mu.Lock()
	g := gr.g
	gr.mu.Unlock()
	res, err := g.Query().From(fromKey).Out(label).MaxDepth(1).Run()
	if err != nil {
		return false
	}
	for _, ids := range res.Layers {
		for _, nid := range ids {
			if n, ok := g.NodeByID(nid); ok && n.Key == toKey {
				return true
			}
		}
	}
	return false
}

// Stats returns the graph size.
func (gr *Graph) Stats() (int, int) {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	return gr.g.NodeCount(), gr.g.EdgeCount()
}

// Close shuts the graph down (at exit).
func (gr *Graph) Close() error {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	if gr.debounce != nil {
		gr.debounce.Stop()
	}
	gr.saveLocked()
	if gr.g != nil {
		return gr.g.Close()
	}
	return nil
}

func contains(s, sub string) bool {
	return sub != "" && len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
