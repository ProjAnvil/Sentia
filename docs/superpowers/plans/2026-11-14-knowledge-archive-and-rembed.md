# 交付档案 + Embedding 接入 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 冻结/发布自动归档为不可变 knowledge_records 并入向量索引 + FeatureDetail「交付档案」tab + rembed 神经嵌入可配（版本域隔离/切换重建/Settings UI）。

**Architecture:** 两期全栈。期1：store 新表+幂等归档+engine B4/B8 触发+只读两端点+Vue 组件簇+e2e。期2：Embedder 版本域（VecChunk.EmbedderVer 全链过滤）+拷贝式 ReindexDomain+三装配点共享 helper+EMBED_PROVIDER_INVALID+Settings 卡。

**Tech Stack:** Go/Fiber/GORM/SQLite(+sqlite-vec, vec0 测试不可用)、Vue3/daisyUI5/Tailwind、vitest(jsdom docblock)、Playwright、rembed v0.3.1-0.20260826212454-19d673b357bd（已在 go.mod）。

**Spec:** `docs/superpowers/specs/2026-11-14-knowledge-archive-and-rembed-design.md`（单一规格，含合并裁定 #M1-#M5 与全部 G/E 验收编号——执行者必读）

## Global Constraints

- 术语：界面/文档禁「知识库」指代本功能；tab zh「交付档案」en "Delivery Archive"
- vec0 在 go test 不可用（OpenPlain 无虚拟表）——索引层行为只进 e2e/人工验收；store 测试一律 OpenPlain
- 新错误必须注册 internal/errcode 码 + i18n 双语 + errcode_test specTable；Go 注释英文化
- i18n zh-CN 主表新增、en-US 镜像，parity 零差异；键名按 spec §8（fd.tabRecords / features.archive.* / setting['llm.embed_*'] 嵌套标签 / settings.general.embedding*）
- e2e 选择器红线：禁 daisyUI 类名；getByRole/可访问名/data-testid（spec §9 表）
- 覆盖率门禁：Go 新增/改动包 ≥75% 新增函数；web 新组件 vitest ≥70%
- 期1 零 embedding 行为变更（EmbedderVer 只写不读）；期2 不改期1 UI
- spec/plans 是 raw SQL 表（无 gorm 模型），specs 查询沿用 raw-scan 模式（参考 LatestSpec entities.go:896）

## Review Focus（五类输入/失效模式 → 钉住它们的测试）

1. **重冻/重发同内容产生重复行** → T3 幂等测试（G3：行数不变；内容变 +1）
2. **索引失败误回填 indexed_at**（OpenPlain+nil Emb 时 IndexEntity 静默 return nil 陷阱）→ T2 stub Embedder 测试（G4）
3. **跨 feature 越权取详情**（recordId 属他人 feature）→ T4 测试（G6：NOT_FOUND）
4. **切换 provider 后哈希/神经向量混检** → T11 域过滤测试 + T12 G11 + 人工验收 §10.4-3
5. **feature 删除后孤儿行被级联清掉** → T4 测试（G6 后半：行仍在库）

---

## 期1 · 归档全栈

### Task 1: store — KnowledgeRecord 模型与幂等 CRUD

**Files:**
- Modify: `internal/model/types.go`（KnowledgeRecord struct，字段/gorm tag 按 spec §4.1：uniqueIndex idx_kr_dedupe(source_type,source_id,checksum 三列 priority 1/2/3)、idx_kr_source、FeatureID index、IndexedAt *time.Time）
- Modify: `internal/store/store.go` migrateBase AutoMigrate 注册 + 加常量 `const LocalEmbedderVersion = "local-v1"`（期1 归档行 EmbedderVer 与期2 域回填共用；放 store 避免 embed↔store 循环）
- Create: `internal/store/knowledge.go`
- Test: `internal/store/knowledge_test.go`（OpenPlain 模式，参考既有 store 测试开库方式）

**Interfaces (Produces):**
- `SaveKnowledgeRecord(rec *model.KnowledgeRecord) (created bool, err error)` — 先查 (source_type,source_id,checksum) 命中则跳过返回 false
- `ListKnowledgeRecords(featureID int64) ([]model.KnowledgeRecord, error)` — created_at DESC, id DESC
- `ListKnowledgeRecordsBySource(sourceType string, sourceID int64) ([]model.KnowledgeRecord, error)`

- [ ] **Step 1: 写失败测试** `TestSaveKnowledgeRecordIdempotent`：保存 (frozen_spec, sr=0, checksum=c1) → created=true；同三元组再存 → created=false 且 Count=1；改 content(checksum c2) → created=true Count=2。`TestListKnowledgeRecordsOrdering`：插 3 条不同 created_at 断言倒序+id 兜底。`TestListBySource`：frozen_spec sr=1 两行、sr=2 一行、release_pkg r=9 一行，按源聚合正确。
- [ ] **Step 2: 跑测试确认失败**（类型/函数未定义）
- [ ] **Step 3: 实现** model+AutoMigrate+knowledge.go（checksum=hex(sha256(content))，调用方传入；store 不算）
- [ ] **Step 4: 跑测试通过** `go test ./internal/store/ -run 'Knowledge' -v`
- [ ] **Step 5: Commit** `feat(store): knowledge_records model + idempotent archive CRUD`

### Task 2: store — LatestFrozenSpecShards + 索引封装 + 补偿扫描

**Files:**
- Modify: `internal/store/knowledge.go`
- Test: `internal/store/knowledge_test.go`（追加）

**Interfaces (Produces):**
- `type FrozenSpecRow struct { ID int64; SystemRequirementID *int64; Content string; Version int }`
- `LatestFrozenSpecShards(featureID int64) ([]FrozenSpecRow, error)` — 每 shard（含 NULL 组）frozen=1 的最高 version 行（raw SQL，窗口/自连接均可；**禁**复用 LatestSpec(fid,0) 或 LatestFrozenSpecShard(agent.go:515)——spec §4.1 已证两者语义不符）
- `IndexKnowledgeRecord(rec *model.KnowledgeRecord) error` — IndexEntity(ChunkSource{EntityType:"archive", EntityID:rec.ID, Title:rec.Title, Text:rec.Content})，成功才回填 indexed_at=Now 并保存；Emb==nil 时（OpenPlain+nil）**不得回填**（返回 nil 前置判断 s.Emb 是否可写：以 stub Embedder 返回 error 的路径为准）
- `SweepPendingIndexRecords() (n int, err error)` — 扫 indexed_at IS NULL 逐条 IndexKnowledgeRecord，单条失败 log 继续，返回成功数

- [ ] **Step 1: 失败测试**：①`TestLatestFrozenSpecShards`：造 feature 两 shard（sr=1 v2 frozen、sr=1 v1 frozen、NULL 组 v3 frozen、NULL 组 v2 未冻结）→ 返回 [(sr1,v2),(NULL,v3)] 两行；②`TestIndexKnowledgeRecordNoBackfillOnFailure`：注入 stub Embedder（Embed 返回 error）→ IndexKnowledgeRecord 返回错误且行 indexed_at 仍为 nil（G4 核心）；③`TestSweepPendingIndexRecords`：两行 pending + stub Embedder（Embed 返回 error）→ n=0 且两行仍 pending（成功路径 n=2/indexed_at 非空在 OpenPlain 下必挂——vec 写失败回滚，留 e2e/人工验收）
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**（IndexKnowledgeRecord 对 s.Emb==nil 直接 return nil 不回填；对 Embed/vec 错误返回 err 不回填）
- [ ] **Step 4: 通过** `go test ./internal/store/ -run 'Knowledge|FrozenSpecShard|Sweep' -v`
- [ ] **Step 5: Commit** `feat(store): latest frozen shard query + archive index wrapper + pending sweep`

### Task 3: engine — B4/B8 归档触发点

**Files:**
- Modify: `internal/workflow/engine.go`（B4=ConfirmGate nodeID=="B4" 处 engine.go:224,234-238 FreezeAllSpecShards 之后；b8Release engine.go:1210-1272 CreateRelease 之后，**删除 1268-1269 的 IndexEntity("release") 直连调用**）
- Test: `internal/workflow/engine_archive_test.go`（OpenPlain，参考既有 workflow 测试装配）

**Interfaces:**
- Consumes: Task1/2 全部
- Produces: `archiveFrozenSpecs(featureID int64) error`、`archiveReleasePkg(rel *model.Release, pass, fail int, caseLines string) error`（均由引擎内部调用；返回错误仅 log.Warn 不阻塞流程）

- [ ] **Step 1: 失败测试**：①G1：跑 B4 gate 通过 → knowledge_records 有 frozen_spec 行，SourceID=分片 srID（NULL=0），title 含 feature 标题与 v{version}；②G2：跑至 B8 → release_pkg 行 SourceID=rel.ID，content 含 ReleaseNote/RollbackNote/用例汇总行；③G3：同内容重跑 B4 → 行数不变（**旧直连索引移除不做测试断言**——OpenPlain+nil Emb 下新旧代码都是静默 no-op，断言 vacuous；改为 Step 3 的 code-review 检查点：确认 engine.go 原 IndexEntity("release") 两行已删）
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**：archiveFrozenSpecs=LatestFrozenSpecShards 逐行（SourceID: NULL→0 else srID；Checksum=sha256(Content)；**EmbedderVer 传 `store.LocalEmbedderVersion` 常量**（T1 已定义；期2 T11 换 `EmbedderVersion()` helper 闭合）→ SaveKnowledgeRecord created 则 IndexKnowledgeRecord；archiveReleasePkg content=ReleaseNote+"\n\n"+RollbackNote+"\n\n## 用例执行\n- 通过 %d\n- 失败 %d\n"+caseLines
- [ ] **Step 4: 通过** `go test ./internal/workflow/ -run Archive -v`
- [ ] **Step 5: Commit** `feat(workflow): archive frozen specs and release packages on B4/B8`

### Task 4: server — 只读两端点

**Files:**
- Modify: `internal/server/server.go`（/api 组注册 `GET /features/:id/records`、`GET /features/:id/records/:recordId`，落既有 GET 统一 feature:read 门 server.go:240,263-267）
- Test: `internal/server/`（追加既有 server 测试文件模式）

**Interfaces:**
- Consumes: ListKnowledgeRecords
- Produces: `handleFeatureRecords`、`handleFeatureRecordDetail`；响应形状 spec §3.3（列表无 content；详情含 content；404 FEATURE_NOT_FOUND/NOT_FOUND 复用）

- [ ] **Step 1: 失败测试**：G5（字段/倒序/feature 404）、G6（详情全文；跨 feature recordId→NOT_FOUND；feature 删除后端点 404 但 knowledge_records 行仍在库——直接 store 断言）、G7（无 feature:read 角色→既有读门 403 语义）
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**（recordId 用 strconv.ParseInt，归属校验 `rec.FeatureID == featureID`）
- [ ] **Step 4: 通过** `go test ./internal/server/ -run Records -v`
- [ ] **Step 5: Commit** `feat(server): read-only feature records endpoints`

### Task 5: demo seed — e2e 前置造数

**Files:**
- Modify: `internal/demo/demo.go`（Seed 尾部追加步骤；Seed 无守卫=全新库假设，直接追加）
- Test: `internal/demo/`（如无既有测试文件则建 demo_archive_test.go，OpenPlain）

- [ ] **Step 1: 失败测试**：Seed 后（demo 主 feature）specs 有 frozen 行（NULL 组+一个分片）、releases 有 ≥1 行、knowledge_records 有 frozen_spec+release_pkg+**恰好一条 indexed_at=nil 行**
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**：demo 只跑到 B1（demo.go:292-301），engine 触发点不会执行——**全部直写 store 原语**：`SaveSpec(..., freeze=true)` 两 shard + `CreateRelease` + `SaveKnowledgeRecord`(frozen_spec/release_pkg 各一，走 `IndexKnowledgeRecord`——demo 生产二进制 vec0 可用) + 直插一条 `model.KnowledgeRecord{...IndexedAt:nil}`（不走索引，制造 E5 待索引态）
- [ ] **Step 4: 通过** `go test ./internal/demo/ -v`
- [ ] **Step 5: Commit** `feat(demo): seed archived spec/release + one pending-index record for e2e`

### Task 6: 前端 — api/types/labels + i18n 键

**Files:**
- Create: `web/src/api/featureRecords.ts`（listFeatureRecords(featureId)/getFeatureRecord(featureId, recordId)，对齐 api/defects.ts 模式）
- Create: `web/src/views/features/types.ts`（FeatureRecord/FeatureRecordDetail、SOURCE_TYPE 常量）
- Modify: `web/src/ui/labels.ts`（recordTypeName/recordTypeBadgeClass/indexedBadge 三函数，zh 主表/en 镜像，badge-soft badge-info / badge-soft badge-success / badge-warning 规则）
- Modify: `web/src/i18n/zh-CN.ts` + `en-US.ts`（spec §8 期1 键：fd.tabRecords、features.archive.* 全部 14 键）
- Test: `web/src/**/__tests__/*.spec.ts`（**仓库唯一惯例**：vitest.config include `src/**/*.spec.ts`，knotSchema 在 `src/ui/__tests__/knotSchema.spec.ts`——无 colocated .test.ts）

- [ ] **Step 1: 失败测试**：labels 三函数映射断言（frozen_spec/release_pkg/未知类型 fallback）；featureRecords api mock fetch 断言 URL/方法/解析（api 测试参考既有 api 层测试若有，无则仅测 labels+types 并在 T7 补）
- [ ] **Step 2: 确认失败**（cd web && npm run test:unit）
- [ ] **Step 3: 实现** + i18n 双语（parity 零差异）
- [ ] **Step 4: 通过** `npm run test:unit`（i18n parity 由 `src/i18n/__tests__/parity.spec.ts` 随套件跑，无独立脚本）
- [ ] **Step 5: Commit** `feat(web): feature records api/types/labels + i18n`

### Task 7: 前端 — ArchiveTab（含 chips/状态机/空态）+ vitest thresholds

**Files:**
- Create: `web/src/views/features/ArchiveTab.vue`（props featureId；状态机 loading/empty/error/ready；chips join+btn btn-xs 全部/spec 冻结/发布包；skeleton×3；空态 border-dashed+archive-empty testid；错误 alert+重试）
- Create: `web/src/views/features/ArchiveRecordCard.vue`（props record；emit open；卡片布局 spec §5.2；data-testid=`archive-record-${record.id}`；「待索引」badge-warning/「已入索引」badge-ghost+title 时间）
- Modify: `web/vitest.config.ts`（coverage thresholds ≥70%，**include 覆盖全部门禁面**：`src/views/features/**`、`src/views/settings/General.vue`、`src/api/featureRecords.ts`、`src/ui/labels.ts`——审计 #5：只限 views/features 会漏 Embedding 卡与 api/labels）
- Test: `ArchiveTab.test.ts`/`ArchiveRecordCard.test.ts`（// @vitest-environment jsdom docblock）

- [ ] **Step 1: 失败测试**：Card 渲染（类型徽标文案/title/truncate、indexed 两态、点击 emit open）；Tab 状态机（mock api：loading→ready 渲染卡片列表倒序、空态 testid+文案、error→重试按钮重发、chips 过滤仅 spec/仅 release）
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**（自治拉取 onMounted；倒序服务端已排，前端不再排）
- [ ] **Step 4: 通过** `npm run test:unit`；覆盖率 `npm run test:unit:coverage` 断言新文件 ≥70%
- [ ] **Step 5: Commit** `feat(web): archive tab with filter chips and record cards`

### Task 8: 前端 — Modal + FeatureDetail 接入

**Files:**
- Create: `web/src/views/features/ArchiveRecordModal.vue`（props open/featureId/record；懒加载 getFeatureRecord 缓存按 recordId；`<pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[70vh] overflow-auto" data-testid="archive-record-content">`；meta 行=类型徽标+created_at+indexed_at；加载 spinner；失败 alert+重试不自动关；Esc/backdrop/关闭→emit close 焦点还原）
- Modify: `web/src/views/FeatureDetail.vue`（TABS 数组 releases 后插 `{ key: 'records', name: 'Records', i18nKey: 'fd.tabRecords' }`；面板 `<ArchiveTab v-else-if="tab === 'records'" :feature-id="featureId" />`；tablist 契约已具备无需迁移）
- Test: `ArchiveRecordModal.test.ts`（jsdom）

- [ ] **Step 1: 失败测试**：open→懒加载渲染 pre 全文+meta；重复 open 走缓存（fetch 计数 1）；**featureId 变化→缓存失效重新拉取**（spec §5.3）；失败→alert+重试；close→emit。FeatureDetail：tab key 'records' 存在且 i18n 键解析（组件级 smoke，重交互留 e2e）
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**
- [ ] **Step 4: 通过** test:unit + 覆盖率
- [ ] **Step 5: Commit** `feat(web): archive record modal + FeatureDetail records tab`

### Task 9: 期1 — e2e E1-E6 + 覆盖率门禁 + 全量回归

**Files:**
- Create: `web/e2e/feature-archive.spec.ts`
- Test 即交付物

- [ ] **Step 1: 写 e2e**（选择器严格按 spec §9 表；E1 tab 名「交付档案」aria-selected+方向键；E2 卡片 data-testid+类型徽标+倒序（demo 造数）；E3 dialog.modal[open]+heading+archive-record-content 只读、详情区 button 计数仅关闭；E4 新建 feature 空态 archive-empty；E5 getByText('待索引')；E6 切 en tab 名 "Delivery Archive"+空态英文；+归档索引可达性一条：chatbot 问答命中归档内容或对 /api chat 检索断言——按既有 chat e2e 模式）
- [ ] **Step 2: 跑** `cd web && npx playwright test feature-archive`（e2e 走既有 playwright webServer 基建：vite build → go build → demo seed → serve 内嵌 UI，无 dev server）→ 全绿
- [ ] **Step 3: 覆盖率门禁** `go test ./... -coverprofile=cover.out && go tool cover -func=cover.out | grep -E 'knowledge|Archive|Records'`——新增函数 ≥75%（低于者补测试或在本 commit 信息列白名单理由）；web `npm run test:unit:coverage` ≥70%
- [ ] **Step 4: 全量回归** `go test ./...` 绿 + `npx playwright test` 既有套件零回归 + i18n parity
- [ ] **Step 5: Commit** `test(e2e): feature archive E1-E6 + phase-1 coverage gates`

---

## 期2 · rembed 全栈

### Task 10: embed — 版本标识 + provider registry

**Files:**
- Modify: `internal/embed/rembed.go`（加 `Version() string` = "rembed:"+model ref）
- Create: `internal/embed/provider.go`（`NewForProvider(provider, modelRef string) (store.Embedder, error)`：local→NewLocal(384)；rembed→NewRembed(modelRef 或默认 intfloat/multilingual-e5-small)；未知 provider→error；引用 store.LocalEmbedderVersion——T1 已定义）
- Test: `internal/embed/provider_test.go`（rembed 真 Load 不进 CI——rembed 分支仅断言错误传播用非法 ref；Version 断言用已缓存模型的本地环境可选 skip）

- [ ] **Step 1: 失败测试**：G10——NewForProvider("local","")→LocalEmbedder；NewForProvider("foo","")→error；NewForProvider("rembed","./nonexistent")→error 传播；`store.LocalEmbedderVersion == "local-v1"` 常量断言
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过** `go test ./internal/embed/ -v`
- [ ] **Step 5: Commit** `feat(embed): embedder versioning + provider registry`

### Task 11: store — EmbedderVer 列 + 域过滤

**Files:**
- Modify: `internal/model/types.go`（VecChunk 加 `EmbedderVer string gorm:"size:64;index:idx_vec_ver"`）
- Modify: `internal/store/store.go`（migrate：AutoMigrate 后 `UPDATE vec_chunks SET embedder_ver='local-v1' WHERE embedder_ver=''` 存量回填，用 LocalEmbedderVersion 常量）
- Modify: `internal/store/index.go`（IndexEntity：DELETE 加 `AND embedder_ver=?` 当前域、插入写当前域；Search/SearchInSession：既有 vec_chunks JOIN/WHERE 加 `embedder_ver=?`；`embedderVersion()` helper=VersionedEmbedder 断言否则 LocalEmbedderVersion；**Search 的域过滤 SQL 提取为可测构造函数** `domainFilter(ver string) string` 供断言）
- Modify: `internal/workflow/engine.go`（archiveFrozenSpecs/archiveReleasePkg 中 EmbedderVer 改用 `s.EmbedderVersion()`——期1 传常量在此换 helper，闭合审计 #6 前向依赖）
- Test: `internal/store/index_domain_test.go`（OpenPlain）

- [ ] **Step 1: 失败测试**：①回填：旧库行（手工 INSERT embedder_ver=''）migrate 后='local-v1'；②embedderVersion()：NewLocal→"local-v1"，stub VersionedEmbedder→自定义；③IndexEntity 在 OpenPlain 依旧失败（回归不变）；④domainFilter("local-v1") 含 `embedder_ver = 'local-v1'` 片段
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过** `go test ./internal/store/ -v`
- [ ] **Step 5: Commit** `feat(store): embedder version column + domain-scoped index/search`

### Task 12: store — ReindexDomain（拷贝式两层）

**Files:**
- Modify: `internal/store/index.go`（`collectDomainChunks(from string) ([]domainChunk, error)`（vec0 无关：SELECT id,title,chunk_text,entity_type,entity_id,allowed_roles WHERE embedder_ver=from AND entity_type<>'chat'）；`ReindexDomain(from, to string) error`（遍历候选，Emb.Embed(title+"\n"+chunk_text)→逐条插入 to 域 VecChunk+vec 行，事务内，失败即返错不留半行））
- Test: `internal/store/index_domain_test.go` 追加

- [ ] **Step 1: 失败测试**（G11 两层）：①collectDomainChunks：造 from 域三行+chat 一行+to 域一行→只返回三行且含原串；②ReindexDomain 在 OpenPlain（vec0 缺失）→ 返回错误且 to 域零新增（无半行数据）
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过**
- [ ] **Step 5: Commit** `feat(store): copy-based ReindexDomain with chat skip`

### Task 13: server — Settings 键 + 校验 + EMBED_PROVIDER_INVALID

**Files:**
- Modify: `internal/store/entities.go`（KnownSettings 加 `"llm.embed_provider": {false, "Embedding Provider"}`、`"llm.embed_model": {false, "Embedding Model"}`，label 走 i18n 嵌套 setting['...'] 键）
- Modify: `internal/server/server.go`（handlePutSetting：key=="llm.embed_provider" 且值∉{local,rembed}→errcode EMBED_PROVIDER_INVALID 400）
- Modify: `internal/errcode/codes.go`（新码 `EMBED_PROVIDER_INVALID`，HTTP 400，注释英文——**Code 是字符串标识无数字编号**（codes.go:32 形如 `Code = "PERM_DENIED"`），按字母序插入；**errcode_test.go:93 硬编码 `len(specTable)!=53` 须同步 53→54**）
- Modify: `web/src/i18n/zh-CN.ts`/`en-US.ts`（spec §8 期2 键：setting['llm.embed_provider'/'llm.embed_model'] 标签 + settings.general.embedding* + errcode.EMBED_PROVIDER_INVALID）
- Test: server 既有测试文件追加

- [ ] **Step 1: 失败测试**：G8（写 provider=rembed 成功+审计 settings.update）；G9（provider=foo→400 code=EMBED_PROVIDER_INVALID；i18n 双语键存在）；embed_model 任意文本可写、空串可写
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过** `go test ./internal/server/ ./internal/errcode/ -v` + lint-error-codes 门禁
- [ ] **Step 5: Commit** `feat(server): embedding settings keys + EMBED_PROVIDER_INVALID`

### Task 14: 装配 — openStoreWithEmbedder 三处统一

**Files:**
- Create: `cmd/sentia/open.go`（`openStoreWithEmbedder(dataDir string) (*store.Store, error)`：Open(NewLocal)→SetVault→Seed 由调用方顺序保持→读 llm.embed_provider/llm.embed_model→rembed 则 NewForProvider（失败 log.Fatal 含 REMBED_CACHE 提示与首跑网络说明）→SetEmbedder→`go st.SweepPendingIndexRecords()`（带日志一次即止）→目标域 count==0 且 >0 存量行则 ReindexDomain(LocalVersion, cur)（同步+日志耗时）；注意：Seed 在 Open 后由调用方调用的现状——helper 收口 Open+provider+补偿+重建，Seed 位置不变）
- Modify: `internal/store/store.go`（`SetEmbedder(emb Embedder)` + `EmbedderVersion() string` + `CountDomainChunks(ver string) int64`）
- Modify: `cmd/sentia/main.go` serve 与 demoCmd 两处、`cmd/sentia/agent.go:46` 一处——改调 helper
- Test: `cmd/sentia/open_test.go`（可测面：provider=local/缺省路径全链 + provider=rembed 但 NewForProvider 失败→os.Exit 前错误信息（提取 decider 函数 `selectEmbedder(st) (store.Embedder, string, error)` 便于单测，不真 os.Exit））

- [ ] **Step 1: 失败测试**：selectEmbedder 默认/local→LocalEmbedder+LocalEmbedderVersion；rembed+非法 ref→error 含 REMBED_CACHE（三装配点改造**不做源码 grep 断言**——脆化，留 Step 3 code-review 检查点：main.go 两处+agent.go 一处均改调 helper、无 store.Open 直调残留）
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过** `go build ./cmd/... && go test ./cmd/... -v`
- [ ] **Step 5: Commit** `feat(cmd): unified openStoreWithEmbedder across serve/demo/agent`

### Task 15: 前端 — General.vue Embedding 卡

**Files:**
- Modify: `web/src/views/settings/General.vue`（语言卡之下第二张卡：fieldset「Embedding」+常驻重启 hint（M3）+provider select（label[for] 绑定「Embedding 提供方」）+rembed 条件 alert-info 网络提醒+model input（placeholder intfloat/multilingual-e5-small）+显式保存按钮逐键 PUT（M2，Integrations.vue:89 模式）+toast errMsg；保存 loading 防双击）
- Test: `General.embedding.test.ts`（jsdom）

- [ ] **Step 1: 失败测试**：渲染（legend/常驻重启 hint/select 两项/model placeholder）；选 rembed→网络提醒出现、选 local→消失；保存→两次 PUT 断言（llm.embed_provider、llm.embed_model）+ **loading 期按钮 disabled+aria-busy（防双击，spec §6.2）**；失败 toast data-code=EMBED_PROVIDER_INVALID；空 model trim 后仍可保存（空=默认）
- [ ] **Step 2: 确认失败** → **Step 3: 实现** → **Step 4: 通过** test:unit+覆盖率
- [ ] **Step 5: Commit** `feat(web): embedding settings card with restart-hint semantics`

### Task 16: 期2 — e2e E7-E12 + 覆盖率 + 人工验收清单

**Files:**
- Create: `web/e2e/embedding-settings.spec.ts`

- [ ] **Step 1: 写 e2e**（spec §9 #7-#12：E7 getByLabel('Embedding 提供方')+常驻重启 hint；E8 选 rembed→/首次启动需联网/ 出现、local 消失；E9 保存 toast「重启服务后生效」+回读 GET；E10 API 直发 provider=foo→400 data-code=EMBED_PROVIDER_INVALID；E11 非 admin→PERM_DENIED；E12=全量套件）
- [ ] **Step 2: 跑绿** `npx playwright test embedding-settings`
- [ ] **Step 3: 覆盖率门禁**（同 Task 9 Step 3 口径，含 internal/embed、cmd/sentia 新增面）
- [ ] **Step 4: 全量回归** go test ./... + 全量 e2e + i18n parity + lint-error-codes
- [ ] **Step 5: Commit** `test(e2e): embedding settings E7-E12 + phase-2 gates`
- [ ] **Step 6: 人工验收清单输出**（spec §10.4 四条，写进最终 PR/汇报描述——真机 local→rembed→回滚→断网首跑）
