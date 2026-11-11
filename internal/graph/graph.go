// Package graph 物料图谱（PRD G1：物料互相连接成图）。
// 基于 projanvil/vectra 嵌入式图引擎：节点是物料（type:id），边是关系。
// 图在内存中维护，物料变更后从 SQLite 重建（数据量小，重建廉价），
// 并快照到数据目录加速冷启动。
package graph

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/projanvil/vectra"

	"sentia/internal/knotapi"
	"sentia/internal/model"
	"sentia/internal/store"
)

// Labels
const (
	LBelongs    = "BELONGS"     // feature -> project / repo -> project
	LHasReq     = "HAS_REQ"     // feature -> requirement
	LAttach     = "ATTACH"      // requirement -> repo（B2 挂靠）
	LProvides   = "PROVIDES"    // repo -> api
	LUses       = "USES"        // repo -> database / redis_key
	LCovers     = "COVERS"      // testcase -> requirement
	LReleaseOf  = "RELEASE_OF"  // release -> feature
	LInSprint   = "IN_SPRINT"   // feature -> sprint
	LReferences = "REFERENCES"  // api -> redis_key（文档提及 key 模式）
	LDefines    = "DEFINES"     // repo -> enum_design / database_design / redis_key（确认态）
)

// Graph 是 Sentia 物料图谱。
type Graph struct {
	mu     sync.Mutex
	g      *vectra.Graph
	snap   string
	rebuild func() (*vectra.Graph, error)
	debounce *time.Timer
}

// New 创建图谱。snap 为快照文件路径（可空）；st 用于首次构建。
func New(st *store.Store, snap string) *Graph {
	gr := &Graph{snap: snap, g: vectra.New()}
	gr.rebuild = func() (*vectra.Graph, error) { return build(st) }
	if snap != "" {
		if f, err := os.Open(snap); err == nil {
			loaded, err := vectra.Load(f)
			f.Close()
			if err == nil {
				gr.g = loaded
				log.Printf("graph: 已从快照加载（%d 节点 / %d 边）", loaded.NodeCount(), loaded.EdgeCount())
				return gr
			}
			log.Println("graph: 快照损坏，重建")
		}
	}
	gr.Refresh()
	return gr
}

// build 从 SQLite 全量构建图。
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
		// repo ↔ Knot 分组关联（ADR 0003 关联表）：groupID → 关联 repo 集合，
		// PROVIDES / REFERENCES 边据此连接（repo 改名不断链）。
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
		// A3 数据面在 Knot：接口经关联表挂到 repo（一个分组可关联多个 repo → 多条 PROVIDES 边）。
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
			// 设计物料 v2（规格 §5.3）：redis_key 与 enum/database 同款确认态
			// 门——draft 不入图（无 USES/REFERENCES/DEFINES 边，节点也不建）；
			// confirm 后随全量重建落边。
			if k.Status != store.DesignStatusConfirmed {
				continue
			}
			kk := Key("redis_key", k.ID)
			add(kk, "redis_key", k.KeyPattern)
			_, _ = g.AddEdge(Key("repo", k.RepoID), kk, LUses, nil)
			// 确认态 → DEFINES(repo -> redis_key)（规格 §5.3；legacy USES 保留）。
			_, _ = g.AddEdge(Key("repo", k.RepoID), kk, LDefines,
				map[string]any{"kind": string(store.DesignKindRedisKey)})
			// api Note（旧 DocMarkdown）提及 key 模式 → REFERENCES（api 与 key 挂同一 repo，经关联表判定）
			for _, a := range apis {
				if groupRepos[a.GroupID][k.RepoID] && a.Note != nil && contains(*a.Note, k.KeyPattern) {
					_, _ = g.AddEdge(Key("api", int64(a.ID)), kk, LReferences, nil)
				}
			}
		}
		// 设计物料 v2（Task 6）：确认态设计 → repo DEFINES design（attr kind）。
		// draft 不入图；confirm 落边、reject/delete 删行后随全量重建自然移除
		// （redis_key 的确认态门在上方 keys 循环，同款语义）。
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

// Key 物料节点 key。
func Key(entityType string, id int64) string { return fmt.Sprintf("%s:%d", entityType, id) }

// SplitKey 解析节点 key。
func SplitKey(key string) (string, int64) {
	t, rest, ok := strings.Cut(key, ":")
	if !ok {
		return key, 0
	}
	var id int64
	fmt.Sscanf(rest, "%d", &id)
	return t, id
}

// Refresh 立即重建图（物料变更后调用）。
func (gr *Graph) Refresh() {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	g, err := gr.rebuild()
	if err != nil {
		log.Println("graph: 重建失败: ", err)
		return
	}
	old := gr.g
	gr.g = g
	if old != nil {
		_ = old.Close()
	}
	log.Printf("graph: 已重建（%d 节点 / %d 边）", g.NodeCount(), g.EdgeCount())
	gr.saveLocked()
}

// RefreshDebounced 防抖重建（高频变更场景）。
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

// ImpactItem 是影响面结果条目。
type ImpactItem struct {
	Type   string `json:"type"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Depth  int    `json:"depth"`
	Via    string `json:"via"` // 经由的关系路径（首条边 label）
}

// Impact 双向遍历某物料的关联物料（默认 2 跳）。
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
	// 按深度排序
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Depth < items[j-1].Depth; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	return items, nil
}

// HasEdge 报告 from --label--> to 是否存在（1 跳、按 label 过滤的精确
// 匹配；测试断言 DEFINES/USES 等具体边用）。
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

// Stats 返回图规模。
func (gr *Graph) Stats() (int, int) {
	gr.mu.Lock()
	defer gr.mu.Unlock()
	return gr.g.NodeCount(), gr.g.EdgeCount()
}

// Close 关闭图（退出时）。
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

func contains(s, sub string) bool { return sub != "" && len(s) >= len(sub) && (func() bool { for i := 0; i+len(sub) <= len(s); i++ { if s[i:i+len(sub)] == sub { return true } }; return false })() }
