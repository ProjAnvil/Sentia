// Package demo 预置 Jiade 银行微缩系统演示数据（PRD 生态映射：Jiade 开箱演示）。
// 生成 7 个微服务示例仓库（含分层源码桩，供感知索引）、API、数据库（可 DDL 快照）、缓存设计、
// SCV 格式四件套知识库（生产同款 sense.KBDocs 管道生成）、枚举/库表设计物料（AI 草稿+人工确认态）、
// 一组实名用户和一个带 PRD 的 feature（workflow 已跑到 B1 gate）。
// i18n（2026-11-19）：所有展示文案走语言包 lang_en.go（默认）/lang_zhcn.go（--lang=zhcn），
// 两包行数与结构键（email/repo/schema/status）严格同构，仅文案不同。
package demo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	_ "github.com/ncruces/go-sqlite3/driver"

	"sentia/internal/knotapi"
	"sentia/internal/logx"
	"sentia/internal/model"
	"sentia/internal/secrets"
	"sentia/internal/sense"
	"sentia/internal/store"
	"sentia/internal/workflow"
)

// Seed 写入演示数据并启动示例 feature 的 workflow。lang selects the content
// bundle (LangEN default / LangZhCN via the demo --lang flag).
func Seed(st *store.Store, eng *workflow.Engine, vault *secrets.Vault, dataDir string, lang Lang) error {
	b := bundleFor(lang)
	repoDir := filepath.Join(dataDir, "demo-repos")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		return err
	}
	// 1. 项目与迭代（volume pass：双 sprint——A 已收尾（10-26~11-08），B 进行中（11-16~11-29））
	project := &model.Project{Name: b.projectName, Description: b.projectDesc, GroupName: "development"}
	if err := st.CreateProject(project); err != nil {
		return err
	}
	sprint := &model.Sprint{ProjectID: project.ID, Name: b.sprintAName, StartDate: "2026-10-26", EndDate: "2026-11-08"}
	if err := st.CreateSprint(sprint); err != nil {
		return err
	}
	sprintB := &model.Sprint{ProjectID: project.ID, Name: b.sprintBName, StartDate: "2026-11-16", EndDate: "2026-11-29"}
	if err := st.CreateSprint(sprintB); err != nil {
		return err
	}
	// 2. 用户
	for _, u := range b.users {
		if _, err := st.CreateUser(u.Email, u.Name, u.Pass, false, []string{u.Group}, model.CredentialStateNormal); err != nil {
			return err
		}
	}
	// 2.1 项目成员（RBAC v2）：产品 owner / 开发·架构 maintainer / 测试·运维 member
	projectRoles := map[string]string{
		"pm@jiade.demo": "owner", "dev@jiade.demo": "maintainer", "arch@jiade.demo": "maintainer",
		"qa@jiade.demo": "member", "ops@jiade.demo": "member",
		"dev2@jiade.demo": "member", "qa2@jiade.demo": "member",
	}
	// Function leads ride the membership rows (2026-11-20 project-owner ruling): the four
	// demo function owners lead their function IN THIS PROJECT — the implicit "lead"
	// overlay role carries template:write; dev2/qa2 stay plain members (no template menu).
	projectLeads := map[string]string{
		"pm@jiade.demo": "product", "dev@jiade.demo": "development",
		"qa@jiade.demo": "testing", "ops@jiade.demo": "operations",
	}
	for email, role := range projectRoles {
		mu, err := st.GetUserByEmail(email)
		if err != nil {
			return err
		}
		if err := st.SetProjectMember(project.ID, mu.ID, role); err != nil {
			return err
		}
		if lead, ok := projectLeads[email]; ok {
			if err := st.SetProjectMemberLead(project.ID, mu.ID, lead); err != nil {
				return err
			}
		}
	}
	// 3. 7 个微服务仓库（本地演示目录 + 分层桩代码）
	repoIDs := map[string]int64{}
	for _, svc := range b.services {
		dir := filepath.Join(repoDir, svc.Name)
		if err := os.MkdirAll(filepath.Join(dir, "cmd", svc.Name), 0o755); err != nil {
			return err
		}
		stub := fmt.Sprintf("package main\n\n// %s — %s%s\n\nfunc main() {}\n", svc.Name, svc.Description, b.stubNote)
		_ = os.WriteFile(filepath.Join(dir, "cmd", svc.Name, "main.go"), []byte(stub), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module jiade/"+svc.Name+"\n\ngo 1.23\n"), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+svc.Name+"\n\n"+svc.Description+"\n"), 0o644)
		for _, f := range b.serviceFiles[svc.Name] {
			path := filepath.Join(dir, filepath.FromSlash(f[0]))
			_ = os.MkdirAll(filepath.Dir(path), 0o755)
			_ = os.WriteFile(path, []byte(f[1]), 0o644)
		}
		repo := &model.Repo{ProjectID: project.ID, Name: svc.Name, URL: dir, BranchStrategy: "trunk-based", DefaultBranch: "main", Description: svc.Description}
		if err := st.CreateRepo(repo, ""); err != nil {
			return err
		}
		repoIDs[svc.Name] = repo.ID
		initGit(dir, svc.Name, b.gitCommitNote)
	}
	// 3.5 服务调用拓扑（repo_calls → 图谱 CALLS 边），按调用方聚合写入
	byFrom := map[string][]model.RepoCall{}
	for _, call := range b.serviceCalls {
		byFrom[call.From] = append(byFrom[call.From], model.RepoCall{
			ToRepoID: repoIDs[call.To], Kind: call.Kind, Note: call.Note,
		})
	}
	for from, calls := range byFrom {
		_ = st.ReplaceRepoCalls(repoIDs[from], calls)
	}
	// 3.6 感知索引（SCV 格式四件套知识库）：每个演示库走生产同款管道——文件索引落 repo_files，
	// sense.KBDocs 生成 README/SUMMARY/ARCHITECTURE/FILE_INDEX 落 kb_docs 并入向量索引。
	// 演示知识库即真实感知产物；B2 系统解析的 kbExcerpt 消费同一份内容。
	for _, svc := range b.services {
		repo, err := st.GetRepo(repoIDs[svc.Name])
		if err != nil {
			return err
		}
		files := walkRepoFiles(filepath.Join(repoDir, svc.Name), repo.ID)
		if err := st.ReplaceRepoFiles(repo.ID, files); err != nil {
			return err
		}
		for kind, content := range sense.KBDocs(repo, files) {
			if err := st.SaveKBDoc(repo.ID, kind, content); err != nil {
				return err
			}
			st.IndexEntity(store.ChunkSource{EntityType: "kb", EntityID: fnvKB(repo.ID, kind),
				Title: fmt.Sprintf("KB %s: %s", kind, repo.Name), Text: content})
		}
	}

	// 4. API 接口：直接写 Knot 表（分组名沿用服务名，schema 转参数树，映射与迁移一致）
	for i, a := range b.apis {
		ka, err := knotapi.ImportLegacyAPI(st.DB(), knotapi.LegacyAPIInput{
			GroupName: a.Repo, Name: a.Name, Method: a.Method, Endpoint: a.Path,
			Type: "http", GroupPath: a.Group, Doc: a.Doc,
			RequestSchema: a.Req, ResponseSchema: a.Resp, Order: i,
		})
		if err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "api", EntityID: int64(ka.ID), Title: "接口 " + a.Name,
			Text: fmt.Sprintf("%s %s %s\n%s", ka.Type, ka.Method, ka.Endpoint, a.Doc)})
	}
	// 4.5 repo ↔ Knot 分组关联：显式写关联表（ADR 0003，不依赖「分组名 = repo 名」）。
	for _, svc := range b.services {
		g, err := knotapi.GetOrCreateGroup(st.DB(), svc.Name)
		if err != nil {
			return err
		}
		if err := st.SetRepoGroups(repoIDs[svc.Name], []uint{g.ID}); err != nil {
			return err
		}
	}
	// 5. 数据库（SQLite 演示库）+ 快照
	dbs := []struct {
		Repo, Name, File string
		DDL              []string
	}{
		{"core-banking", "core_db", "core.db", []string{
			"CREATE TABLE accounts (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, currency TEXT NOT NULL, balance INTEGER NOT NULL DEFAULT 0)",
			"CREATE TABLE ledger_entries (id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL, amount INTEGER NOT NULL, direction TEXT NOT NULL, created_at TEXT)",
			"CREATE TABLE holds (id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL, amount INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'placed')",
		}},
		{"customer", "cust_db", "cust.db", []string{
			"CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, id_card TEXT NOT NULL, kyc_status TEXT NOT NULL DEFAULT 'pending')",
			"CREATE TABLE account_relations (customer_id INTEGER NOT NULL, account_id INTEGER NOT NULL)",
		}},
		{"payment", "pay_db", "pay.db", []string{
			"CREATE TABLE payments (id INTEGER PRIMARY KEY, from_account INTEGER NOT NULL, to_account INTEGER NOT NULL, amount INTEGER NOT NULL, status TEXT NOT NULL, idem_key TEXT UNIQUE)",
			"CREATE TABLE merchants (id INTEGER PRIMARY KEY, name TEXT NOT NULL, mcc TEXT)",
		}},
		{"risk", "risk_db", "risk.db", []string{
			"CREATE TABLE risk_rules (id INTEGER PRIMARY KEY, name TEXT NOT NULL, expr TEXT NOT NULL, enabled INTEGER DEFAULT 1)",
			"CREATE TABLE blacklist (id_card TEXT PRIMARY KEY, level INTEGER)",
			"CREATE TABLE authorizations (id INTEGER PRIMARY KEY, payment_id INTEGER NOT NULL, decision TEXT NOT NULL)",
		}},
		{"loan", "loan_db", "loan.db", []string{
			"CREATE TABLE loans (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, principal INTEGER NOT NULL, status TEXT NOT NULL)",
			"CREATE TABLE repayments (id INTEGER PRIMARY KEY, loan_id INTEGER NOT NULL, amount INTEGER NOT NULL, due_date TEXT)",
		}},
		{"reward", "reward_db", "reward.db", []string{
			"CREATE TABLE points_accounts (customer_id TEXT PRIMARY KEY, balance INTEGER NOT NULL DEFAULT 0)",
		}},
		{"wealth", "wealth_db", "wealth.db", []string{
			"CREATE TABLE holdings (id INTEGER PRIMARY KEY, customer_id TEXT NOT NULL, product_id TEXT NOT NULL, units REAL NOT NULL)",
		}},
	}
	dbIDs := map[string]int64{}
	for _, d := range dbs {
		path := filepath.Join(dataDir, "demo-db", d.File)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		raw, err := sql.Open("sqlite3", "file:"+path)
		if err != nil {
			return err
		}
		for _, ddl := range d.DDL {
			if _, err := raw.Exec(ddl); err != nil {
				raw.Close()
				return err
			}
		}
		raw.Close()
		db := &model.Database{RepoID: repoIDs[d.Repo], Name: d.Name, DBType: "sqlite"}
		dsnEnc, err := vault.Encrypt(path)
		if err != nil {
			return err
		}
		if err := st.CreateDatabase(db, dsnEnc); err != nil {
			return err
		}
		dbIDs[d.Repo] = db.ID
	}
	// 5.5 设计物料 v2（枚举/库表）：AI 感知产出的草稿经人工确认后的存量——大多数
	// confirmed/ai（列名与上方 DDL 快照同源），loan 的两组留 draft 演示「确认/拒绝」流转。
	for _, e := range b.enums {
		row := &model.EnumDesign{RepoID: repoIDs[e.Repo], ProjectID: project.ID, Code: e.Code,
			Name: e.Name, Description: e.Desc, ValuesJSON: e.Values, Source: "ai"}
		if e.Confirmed {
			row.Status = "confirmed"
			if err := st.CreateDesign(store.DesignKindEnum, row); err != nil {
				return err
			}
		} else if _, _, err := st.UpsertDesignDraft(store.DesignKindEnum, row); err != nil {
			return err
		}
	}
	for _, d := range b.dbDesigns {
		row := &model.DatabaseDesign{RepoID: repoIDs[d.Repo], DatabaseID: dbIDs[d.Repo], Name: d.Name,
			Description: d.Desc, TablesJSON: d.Tables, Source: "ai"}
		if d.Confirmed {
			row.Status = "confirmed"
			if err := st.CreateDesign(store.DesignKindDatabase, row); err != nil {
				return err
			}
		} else if _, _, err := st.UpsertDesignDraft(store.DesignKindDatabase, row); err != nil {
			return err
		}
	}
	// 6. Redis key 设计
	for _, k := range b.redisKeys {
		design := &model.RedisKeyDesign{RepoID: repoIDs[k.Repo], KeyPattern: k.Pattern, TTL: k.TTL, ValueStruct: k.Struct, Serialization: k.Ser, Scenario: k.Scene}
		if err := st.CreateRedisKey(design); err != nil {
			return err
		}
		st.IndexEntity(store.ChunkSource{EntityType: "redis_key", EntityID: design.ID, Title: "Redis key " + k.Pattern,
			Text: fmt.Sprintf("key=%s ttl=%s value=%s 序列化=%s 场景=%s", k.Pattern, k.TTL, k.Struct, k.Ser, k.Scene)})
	}
	// 7. 示例 feature + workflow 跑到 B1 gate
	feature := &model.Feature{ProjectID: project.ID, Title: b.mainTitle, Description: b.mainPRD, IterationID: sprint.ID, CreatedBy: "demo"}
	if err := st.CreateFeature(feature); err != nil {
		return err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID, Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + b.mainPRD})
	run, err := st.CreateRun(feature.ID, 0, "demo")
	if err != nil {
		return err
	}
	if err := eng.Resume(context.Background(), run.ID); err != nil {
		logx.Component(logx.ComponentDemo).Warn("demo: workflow B1 warning: " + err.Error())
	}
	// 8. Knowledge-archive prerequisite (e2e / dev instances): the demo run stops at the B1 gate, so
	// the engine archive trigger points (B4 freeze / B8 publish) never fire. Fabricate the "frozen +
	// released" deliverable history with direct store primitives instead: one system requirement
	// shard on core-banking, its frozen spec, one archived release, and two knowledge records —
	// the frozen_spec goes through SaveKnowledgeRecord + IndexKnowledgeRecord (the production vec0
	// binary backfills indexed_at and the chatbot retrieval e2e asserts the archive chunk), while
	// the release_pkg is inserted raw so it stays indexed_at NULL: the pending row the e2e
	// compensation sweep consumes.
	sr := &model.SystemRequirement{
		FeatureID: feature.ID, RepoID: repoIDs["core-banking"], RequirementID: 0,
		Title:       b.mainSRTitle,
		Description: b.mainSRDesc,
		SortOrder:   1, CreatedBy: "demo",
	}
	if err := st.CreateSystemRequirement(sr); err != nil {
		return err
	}
	// Doc status seeding (2026-11-20): v1 is the human-finalized baseline (FinalizeSpec = the
	// only path to final), v2 the newer reviewing draft of the in-flight revision cycle — the
	// finalized history coexists with a newer reviewing row.
	if _, err := st.SaveSpec(feature.ID, sr.ID, b.mainShardSpecV1); err != nil {
		return err
	}
	if err := st.FinalizeSpec(feature.ID, sr.ID); err != nil {
		return err
	}
	if _, err := st.SaveSpec(feature.ID, sr.ID, b.mainShardSpecV2); err != nil {
		return err
	}
	rel := &model.Release{
		FeatureID: feature.ID, Version: "v1.0.0",
		ReleaseNote:  b.mainRelNote,
		RollbackNote: b.mainRelRollback,
		Status:       "archived",
	}
	if err := st.CreateRelease(rel); err != nil {
		return err
	}
	// Archive exactly like the engine's B4 trigger: one final_spec record per shard off
	// LatestFinalSpecShards, save+index (the chatbot retrieval e2e asserts the archive chunk).
	finals, err := st.LatestFinalSpecShards(feature.ID)
	if err != nil {
		return err
	}
	for i := range finals {
		sh := finals[i]
		rec := &model.KnowledgeRecord{
			SourceType: "final_spec", SourceID: sh.SystemRequirementID, FeatureID: feature.ID,
			Title:       fmt.Sprintf(b.kbSpecFinalFmt, feature.Title, sh.Version),
			Content:     sh.Content,
			Checksum:    contentChecksum(sh.Content),
			EmbedderVer: store.LocalEmbedderVersion,
		}
		if err := saveAndIndexKnowledge(st, rec); err != nil {
			return err
		}
	}
	// Release package record, mirroring the engine's B8 trigger content format. A raw insert
	// (no vector index write) keeps indexed_at NULL — the pending row the e2e compensation
	// sweep consumes.
	relContent := rel.ReleaseNote + "\n\n" + rel.RollbackNote + fmt.Sprintf(b.kbCaseSummaryFmt, 0)
	relRec := &model.KnowledgeRecord{
		SourceType: "release_pkg", SourceID: rel.ID, FeatureID: feature.ID,
		Title:       fmt.Sprintf(b.kbReleaseFmt, feature.Title, rel.Version),
		Content:     relContent,
		Checksum:    contentChecksum(relContent),
		EmbedderVer: store.LocalEmbedderVersion,
	}
	if err := st.DB().Create(relRec).Error; err != nil {
		return err
	}
	// 9. Showcase (2026-11-18 ruling): a SECOND feature whose workflow ran the whole
	// B1..B8 chain to completion — every stage carries real artifacts so the workflows
	// page's stage drawer shows concrete content at each step. Fabricated with direct
	// store primitives (same spirit as the archive prerequisite above): the run's eight
	// nodes land done with engine-shaped OutputJSON, gates carry decisions, the feature
	// ends released. The live demo run above stays untouched (B1 waiting) so the pending/
	// gate e2e data contracts hold.
	showcase, err := seedCompletedShowcase(st, project.ID, sprint.ID, repoIDs, b)
	if err != nil {
		return err
	}
	// 8.5 Forum comments on doc details (2026-11-20): a thread under the showcase feature,
	// one under the main feature's spec document and one under the payment shard's plan —
	// anchors are query-based (feature title / repo x sort_order), never seeded IDs.
	if err := seedDocComments(st, feature.ID, showcase.ID, repoIDs["payment"], b); err != nil {
		return err
	}
	// 9.1 The in-flight main feature moves to sprint B (volume narrative: 迭代 2 picked up
	// the parked balance-query work); the two finished features stay in sprint A.
	if err := st.DB().Model(&model.Feature{}).Where("id = ?", feature.ID).Update("iteration_id", sprintB.ID).Error; err != nil {
		return err
	}
	// 10. Volume pass (2026-11-19-demo-banking-fixture spec): two-phase sprint narrative,
	// full-column kanban boards and 5-10+ rows per sidebar page.
	if err := seedVolume(st, project.ID, sprint.ID, sprintB.ID, feature.ID, showcase.ID, repoIDs, dbIDs, b); err != nil {
		return err
	}
	logx.Component(logx.ComponentDemo).Info(fmt.Sprintf("demo seed complete: project=%d services=%d apis=%d users=%d feature=%d run=%d knowledge_groups=%d enum_values=%d db_tables=%d extra_features=%d defects=%d extra_apis=%d",
		project.ID, len(b.services), len(b.apis)+len(b.volAPIs), len(b.users), feature.ID, run.ID, len(b.services),
		len(b.enums)+3, len(b.dbDesigns)+2, len(b.volFeatures), len(b.volDefects), len(b.volAPIs)))
	return nil
}

// seedDocComments lands the demo comment threads: the showcase feature, the main feature's
// spec document and the payment shard's plan (2026-11-20). Authors resolve by email so both
// language worlds carry identical anchors.
func seedDocComments(st *store.Store, mainFeatureID, showcaseFeatureID, paymentRepoID int64, b *seedContent) error {
	var planSR model.SystemRequirement
	if err := st.DB().Where("feature_id = ? AND repo_id = ? AND sort_order = 1", showcaseFeatureID, paymentRepoID).
		First(&planSR).Error; err != nil {
		return err
	}
	targets := map[string][2]any{
		"feature-showcase": {"feature", showcaseFeatureID},
		"spec-main":        {"spec", mainShardSRID(st, mainFeatureID)},
		"plan-showcase0":   {"plan", planSR.ID},
	}
	for _, dc := range b.docComments {
		t, ok := targets[dc.Target]
		if !ok || t[1] == int64(0) {
			continue
		}
		u, err := st.GetUserByEmail(dc.AuthorEmail)
		if err != nil {
			continue
		}
		cm := &model.DocComment{EntityType: t[0].(string), EntityID: t[1].(int64),
			AuthorID: u.ID, Author: u.Name, Body: dc.Body, Attachments: "[]"}
		if err := st.CreateDocComment(cm); err != nil {
			return err
		}
	}
	return nil
}

// mainShardSRID resolves the main feature's (only) system requirement — 0 when absent.
func mainShardSRID(st *store.Store, featureID int64) int64 {
	var sr model.SystemRequirement
	if err := st.DB().Where("feature_id = ?", featureID).Order("sort_order, id").First(&sr).Error; err != nil {
		return 0
	}
	return sr.ID
}

// seedCompletedShowcase fabricates the fully-completed workflow showcase feature
// (transfer-limit management) and returns its row for downstream volume anchors.
func seedCompletedShowcase(st *store.Store, projectID, sprintID int64, repoIDs map[string]int64, b *seedContent) (*model.Feature, error) {
	feature := &model.Feature{ProjectID: projectID, Title: b.showcaseTitle, Description: b.showcasePRD, IterationID: sprintID, CreatedBy: "demo"}
	if err := st.CreateFeature(feature); err != nil {
		return nil, err
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID, Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + b.showcasePRD})

	// B1 (requirements analysis): two requirement entries.
	reqs := make([]model.Requirement, len(b.showcaseReqs))
	for i, r := range b.showcaseReqs {
		reqs[i] = model.Requirement{FeatureID: feature.ID, Title: r.Title, Description: r.Desc, Ambiguity: r.Ambiguity}
		reqs[i].CreatedAt = store.Now()
	}
	if err := st.ReplaceRequirements(feature.ID, reqs); err != nil {
		return nil, err
	}
	// B2 (system resolution): entry x repo assignments (payment+risk take the transfer check, customer owns config).
	if err := st.SetRequirementRepos(reqs[0].ID, []model.RequirementRepo{
		{RequirementID: reqs[0].ID, RepoID: repoIDs["payment"], RepoName: "payment", Reason: b.showcaseReasons[0]},
		{RequirementID: reqs[0].ID, RepoID: repoIDs["risk"], RepoName: "risk", Reason: b.showcaseReasons[1]},
	}); err != nil {
		return nil, err
	}
	if err := st.SetRequirementRepos(reqs[1].ID, []model.RequirementRepo{
		{RequirementID: reqs[1].ID, RepoID: repoIDs["customer"], RepoName: "customer", Reason: b.showcaseReasons[2]},
	}); err != nil {
		return nil, err
	}
	if err := st.SetFeatureRepos(feature.ID, []int64{repoIDs["payment"], repoIDs["risk"], repoIDs["customer"]}); err != nil {
		return nil, err
	}

	// System-requirement shards (one per assignment).
	// Implementation-page fixture: the dev lead (dev@jiade.demo) owns the showcase shards —
	// keyed by user id (2026-11-19 ruling).
	devLead, derr := st.GetUserByEmail("dev@jiade.demo")
	var devLeadID int64
	if derr == nil {
		devLeadID = devLead.ID
	}
	srIDs := make([]int64, len(b.showcaseShards))
	for i, d := range b.showcaseShards {
		sr := &model.SystemRequirement{
			FeatureID: feature.ID, RepoID: repoIDs[d.Repo], RequirementID: reqs[d.ReqIdx].ID,
			Title: d.Title, Description: d.Desc, SortOrder: i + 1, CreatedBy: "demo",
			AssigneeID: devLeadID,
		}
		if err := st.CreateSystemRequirement(sr); err != nil {
			return nil, err
		}
		srIDs[i] = sr.ID
	}

	// B3 (code survey): exploration report.
	if err := st.SaveExplorationReport(feature.ID, b.showcaseExploration); err != nil {
		return nil, err
	}

	// B4/B5 doc states (2026-11-20): spec v1 finalized at the B4 gate, v2 the newer reviewing
	// draft of the post-release revision cycle; plans finalized at the B5 gate (the feature ran
	// the full chain, so its plans are final).
	for i, d := range b.showcaseShards {
		if _, err := st.SaveSpec(feature.ID, srIDs[i], d.Spec); err != nil {
			return nil, err
		}
		if err := st.FinalizeSpec(feature.ID, srIDs[i]); err != nil {
			return nil, err
		}
		if _, err := st.SaveSpec(feature.ID, srIDs[i], d.SpecV2); err != nil {
			return nil, err
		}
		if _, err := st.SavePlan(feature.ID, srIDs[i], d.Plan); err != nil {
			return nil, err
		}
		if err := st.FinalizePlan(feature.ID, srIDs[i]); err != nil {
			return nil, err
		}
	}

	// B6: test cases per shard with results.
	for _, c := range b.showcaseCases {
		tc := model.TestCase{
			FeatureID: feature.ID, RequirementID: reqs[c.ReqIdx].ID, SystemRequirementID: srIDs[c.ShardIdx],
			Title: c.Title, Preconditions: c.Pre, Steps: c.Steps, Expected: c.Expected,
			EnvRuntime: b.testEnv, Result: c.Result,
		}
		if err := st.CreateTestCase(&tc); err != nil {
			return nil, err
		}
	}

	// B7: acceptance report.
	if err := st.SaveAcceptanceReport(feature.ID, b.showcaseAcceptance); err != nil {
		return nil, err
	}

	// B8: archived release.
	rel := &model.Release{
		FeatureID: feature.ID, Version: "v1.1.0",
		ReleaseNote:  b.showcaseRelNote,
		RollbackNote: b.showcaseRelRollback,
		Status:       "archived",
	}
	if err := st.CreateRelease(rel); err != nil {
		return nil, err
	}

	// Run: all eight nodes done with engine-shaped outputs, gate decisions recorded.
	run, err := st.CreateRun(feature.ID, 0, "demo")
	if err != nil {
		return nil, err
	}
	nodeOutputs := []struct {
		node   string
		output string
	}{
		{"B1", fmt.Sprintf(`{"requirement_count":%d}`, len(reqs))},
		{"B2", fmt.Sprintf(`{"requirement_count":%d}`, len(reqs))},
		{"B3", fmt.Sprintf(`{"report_chars":%d}`, len(b.showcaseExploration))},
		{"B4", fmt.Sprintf(`{"sharded":true,"specs":[{"system_requirement_id":%d,"repo_id":%d,"spec_version":2},{"system_requirement_id":%d,"repo_id":%d,"spec_version":2},{"system_requirement_id":%d,"repo_id":%d,"spec_version":2}],"template":"Spec Default","template_version":1}`,
			srIDs[0], repoIDs["payment"], srIDs[1], repoIDs["risk"], srIDs[2], repoIDs["customer"])},
		{"B5", fmt.Sprintf(`{"sharded":true,"plans":[{"system_requirement_id":%d,"repo_id":%d,"plan_version":1},{"system_requirement_id":%d,"repo_id":%d,"plan_version":1},{"system_requirement_id":%d,"repo_id":%d,"plan_version":1}],"template":"Plan Default","template_version":1}`,
			srIDs[0], repoIDs["payment"], srIDs[1], repoIDs["risk"], srIDs[2], repoIDs["customer"])},
		{"B6", fmt.Sprintf(`{"case_count":%d,"sharded":true,"template":"Testcase Default","template_version":1}`, len(b.showcaseCases))},
		{"B7", `{"uncovered":0,"system_requirement_count":3}`},
		{"B8", fmt.Sprintf(`{"release_version":"v1.1.0","release_id":%d}`, rel.ID)},
	}
	for _, n := range nodeOutputs {
		// Each stage walks waiting_gate → approved (DecideGate requires the waiting state
		// and lands done + gate comment), then the engine-shaped output snapshot rides the
		// done row (SetNodeStatus touches status/output/error only, comment survives).
		if _, err := st.SetNodeStatus(run.ID, n.node, "waiting_gate", "", ""); err != nil {
			return nil, err
		}
		if err := st.DecideGate(run.ID, n.node, true, b.gatePassComment, "demo", 1, ""); err != nil {
			return nil, err
		}
		if _, err := st.SetNodeStatus(run.ID, n.node, "done", n.output, ""); err != nil {
			return nil, err
		}
	}
	if err := st.SetRunStatus(run.ID, "done", ""); err != nil {
		return nil, err
	}
	// Feature ends released (the B8 publish state).
	for _, to := range []string{"specified", "planned", "in_test", "accepted", "released"} {
		if err := st.AdvanceFeature(feature.ID, to, "demo", 1); err != nil {
			return nil, err
		}
	}
	st.IndexEntity(store.ChunkSource{EntityType: "feature", EntityID: feature.ID,
		Title: "Feature: " + feature.Title, Text: feature.Title + "\n" + b.showcasePRD})
	return feature, nil
}

// contentChecksum mirrors the engine archive checksum: hex(sha256(content)).
func contentChecksum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// saveAndIndexKnowledge persists one knowledge record (idempotent on the dedupe triple) and, when a
// new row was created, writes it into the vector index. Index failures are warn-only: indexed_at
// stays NULL and the compensation sweep retries — mirroring the engine's saveAndIndexKnowledge.
func saveAndIndexKnowledge(st *store.Store, rec *model.KnowledgeRecord) error {
	created, err := st.SaveKnowledgeRecord(rec)
	if err != nil || !created {
		return err
	}
	if err := st.IndexKnowledgeRecord(rec); err != nil {
		logx.Component(logx.ComponentDemo).Warn(fmt.Sprintf("demo: archive index write warning (record %d): %v", rec.ID, err))
	}
	return nil
}

// initGit 把演示目录初始化为 git 仓库并提交一次（让 HEAD/diff 可用）。
func initGit(dir, name, note string) {
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		return
	}
	wt, err := repo.Worktree()
	if err != nil {
		return
	}
	if _, err := wt.Add("."); err != nil {
		return
	}
	_, _ = wt.Commit("init: "+name+" "+note, &git.CommitOptions{
		Author: &object.Signature{Name: "Jiade Demo", Email: "demo@jiade.local"},
	})
}

// walkRepoFiles collects the file index for one demo repo (path/size/content-hash),
// mirroring the production scan walk (.git skipped; small files hashed by content).
func walkRepoFiles(root string, repoID int64) []model.RepoFile {
	files := []model.RepoFile{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		h := sha256.New()
		if info.Size() < 2<<20 {
			if b, rerr := os.ReadFile(p); rerr == nil {
				h.Write(b)
			} else {
				h.Write([]byte(rel))
			}
		} else {
			h.Write([]byte(rel))
		}
		files = append(files, model.RepoFile{
			RepoID: repoID, Path: filepath.ToSlash(rel), Size: info.Size(),
			ContentHash: hex.EncodeToString(h.Sum(nil))[:8],
		})
		return nil
	})
	return files
}

// fnvKB mirrors the server's kb entity-ID derivation (repo_id × kind) so demo KB
// chunks land on the same identity the production scan path writes.
func fnvKB(repoID int64, kind string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(fmt.Sprintf("%d:%s", repoID, kind)))
	return int64(h.Sum64() % (1 << 62))
}
