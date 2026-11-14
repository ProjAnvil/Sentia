# 成品知识归档 + rembed 嵌入接入 设计

日期：2026-11-14 ｜ 状态：待批准（v2，范围扩大为全栈完整功能）｜ worktree：`exp/rembed-embedder`（含 rembed 实验代码，commit e5f07a3）

配套规格（用户拍板「前后端+测试+产品+UIUX 完整功能」后增补）：
- 产品：`docs/specs/2026-11-14-delivery-archive-and-embedding-product-spec.md`（验收标准 G1-G11/E1-E12、权限/分期裁定）
- UI/UX：`docs/specs/2026-11-14-delivery-archive-and-embedding-uiux-spec.md`（组件拆分/交互态/i18n 全键/e2e 选择器约定）

## 1. 意图与动机

调查结论（2026-11-14 会话）：Sentia 的成品知识——冻结 spec、发布产物、测试结果——全部停留在行式存储，对 chatbot / agent / 检索完全不可见；向量层为 FNV 哈希嵌入，中文语义检索弱。本设计一次补两个缺口：

1. **成品知识归档管道**：冻结与发布两个既有动作沉淀为不可变的 `knowledge_records` 行并投影进向量索引，chatbot 立即可答「当时为什么这么设计」。
2. **rembed 神经嵌入接入**：`internal/embed/rembed.go`（实验已验证：recall@5 60%→87.5%，MRR 43%→90%，查询 3ms，热载 171ms）从实验转正式，成为可配置的 embedder 档位。

## 2. 目标 / 非目标 / 反目标

**目标**
- 冻结 spec（B4 gate）与发布（B8）自动产出 knowledge_record 并入向量索引
- FeatureDetail 新增「档案」tab（`records`，`fd.tabRecords`「档案」）：只读消费归档记录，前后端完整
- `llm.embed_provider: local|rembed` 可配，默认 local 不变（D6 冷启动零依赖语义），Settings General Embedding 分组完整 UI
- 嵌入版本域隔离：哈希/神经向量不可混检索，切换 provider 全量重建，旧域保留可回滚
- 测试全栈：go test 行式断言 + Playwright e2e + 人工验收清单（见产品 spec 测试矩阵）

**非目标（缓期清单）**
- 测试执行结果独立归档触发点（用例汇总已随 release_pkg 进档；test_run 明细 PM 判断 SQL 够用）
- agent TestReport 自动回填 artifacts
- agent diff 正文 / 事件流知识化（PM 裁定：git 即存储，不做）
- BM25+RRF 混合检索、查询变换、rerank（Porto 借鉴清单，另行立项）
- embedding API 远程档（openai 兼容 /embeddings）——接口留位，本期只落 local|rembed
- 运行时热切换 embedder（改配置需重启，UI 文案注明）

**反目标**
- 不引入新数据库（SQLite + sqlite-vec 不变）
- 不动 SCV 结构图与向量索引「两通道不混置」裁决
- 不把 VecChunk 维度参数化（e5-small 原生 384=EmbedDim，vec0 表不动）

## 3. 约束

- SQLite 单机真源；`vec_chunks_vec` vec0 虚拟表维度建表即固定 384（store.go:115）
- `IndexEntity` 按 `(entity_type, entity_id)` 删旧插新（index.go:44），RBAC 经 `AllowedRoles`
- 新错误必须注册 internal/errcode 码；错误注释英文化
- Settings 键注册在 store/entities.go:1187 附近的 seed 表（`{secret bool, label string}`）
- 装配点两处：`cmd/sentia/main.go` 与 `cmd/sentia/agent.go:46` 的 `store.Open(path, embed.NewLocal(...))`——但 provider 选择存于 Settings（DB 内），Open 时读不到
- rembed pin `v0.3.1-0.20260826212454-19d673b357bd`，无 tag；首跑需 HF 网络（~470MB），缓存后离线可用

## 4. 方案取舍（已拍板）

- **A（选定）vs B**：`knowledge_records` 新表（不可变行 + embedder_ver 落位）优于纯补线（丢不可变语义、与 specs 编辑态纠缠）。用户 11-14 拍板 A。
- **1（选定）vs 2/3**：Settings 键 + 版本域隔离 + fail-fast 优于环境变量（逆 /settings/general IA）与双写灰度（过度工程）。用户 11-14 拍板 1。

## 5. 第一期：成品知识归档

### 5.1 数据模型

```go
// internal/model/types.go
type KnowledgeRecord struct {
    ID          int64  `gorm:"primaryKey;autoIncrement"`
    SourceType  string `gorm:"size:32;index:idx_kr_source,priority:1"` // frozen_spec | release_pkg
    SourceID    int64  `gorm:"index:idx_kr_source,priority:2"`         // spec 行 id / release id
    FeatureID   int64  `gorm:"index"`
    Title       string `gorm:"size:255"`
    Content     string `gorm:"type:text"`
    Checksum    string `gorm:"size:64"`   // sha256(content)，幂等去重
    EmbedderVer string `gorm:"size:32"`   // 写入时 Embedder 版本（第二期用）
    IndexedAt   *time.Time               // nil=未入索引（补偿判据）
    CreatedAt   time.Time
}
func (KnowledgeRecord) TableName() string { return "knowledge_records" }
```

AutoMigrate 注册进 store.go migrateBase。索引实体类型用 `"archive"`（ChunkSource.EntityType 新值，SearchChunk 天然透出；AllowedRoles 留空=全员可见）。

### 5.2 store 层

`internal/store/knowledge.go` 新文件：

- `SaveKnowledgeRecord(rec)`：按 `(source_type, source_id, checksum)` 幂等 upsert——同 checksum 已存在则跳过。**SourceID 语义（builder check 定案）**：`frozen_spec` 用稳定分片身份 `system_requirement_id`（NULL 分片=0），**不用 specs 版本行 id**（SaveSpec 每次必插新行，行 id 不稳定，用它幂等失效）；`release_pkg` 用 `release.ID`（稳定）。同一分片内容不变重冻=去重；新版本内容=新记录（符合归档语义）
- `ListKnowledgeRecords(featureID)` / `ListKnowledgeRecordsBySource(sourceType, sourceID)`：只读查询。`BySource` 对 frozen_spec 即「该分片的冻结历史」
- `IndexKnowledgeRecord(rec)`：薄封装 `IndexEntity(ChunkSource{EntityType:"archive", ...})`，成功后回填 `indexed_at`
- 归档写行+索引失败不阻塞主流程：触发点先落行（IndexedAt=nil），索引失败记日志，下次触发或启动补偿扫 `indexed_at IS NULL` 行补索引
- **级联（builder check 定案）**：`knowledge_records` 不建 FK，feature 删除后记录存续为孤儿档案（不可变归档的本意），`GET /features/:id/records` 随 feature 404 但按 source 查询仍可达

### 5.3 触发点

**冻结（B4）**：engine B4 gate 通过处调 `FreezeAllSpecShards(featureID)` 后，新增 `archiveFrozenSpecs(featureID)`：逐 shard 读出刚冻结的 latest 版本行（content+version），拼 title=`"[feature.Title] spec 冻结 v{version}"`，写 `frozen_spec` 记录并入索引。注意：重复冻结（gate 重过）靠 checksum 幂等。

**发布（B8）**：`b8Release` 中 `CreateRelease` 成功后，新增 `archiveReleasePkg(rel, cases 汇总)`：content = ReleaseNote + RollbackNote + 用例执行汇总（pass/fail 明细行），写 `release_pkg` 记录；**原 b8 直接的 `IndexEntity(release)` 调用删除**，索引改由 archive 层承担（同一文本不双索引）。Release.PayloadJSON 追加 `"record_id"` 便于反查（可省——`ListKnowledgeRecordsBySource("release_pkg", rel.ID)` 已可达；决定：不加，避免双源）。

### 5.4 API（只读，供档案 tab）

- `GET /features/:id/records`：按 feature 聚合归档记录列表（id/source_type/source_id/title/created_at/indexed_at，**不含 content**），`created_at DESC, id DESC` 固定排序，不分页（对齐仓库整表返回惯例；单 feature 记录 >200 行再引入分页，触发条件写死在产品 spec）
- `GET /features/:id/records/:recordId`：单条全文（content 含 markdown 文本）
- 权限：`feature:read`（不新增 archive:read，产品 spec 裁定）；归档零写端点=只读硬保证
- 无新错误码（404 复用 FEATURE_NOT_FOUND / NOT_FOUND）
- 孤儿档案：feature 删除后记录存续（§5.2 级联裁定），UI 无入口（随 feature 404），仅 API/SQL 按 source 可达

### 5.5 前端：FeatureDetail「档案」tab（产品 spec §1-2 + UIUX spec §1 全文为准）

- tab：`{ key: 'records', name: 'Archive', i18nKey: 'fd.tabRecords' }`，位置 releases 之后、exec 之前；补 role=tablist/tab + 方向键导航
- 组件：`web/src/views/features/`（ArchiveTab / ArchiveRecordCard / ArchiveRecordModal / types.ts）+ `api/featureRecords.ts` + labels.ts 徽标增量
- 信息架构：created_at 倒序单一时间轴 + 3 过滤 chips；详情 AppModal 懒加载 + renderMarkdown
- i18n `features.archive.*` / `fd.tabRecords` 双语全键清单见 UIUX spec §4（命名冲突已裁定：tab 走 `fd.*` 现有命名空间）

### 5.6 测试

**vec0 实测约束（builder check 后实证）**：vec0 模块在 `go test` 二进制中不可用（探针测试 `no such module: vec0`，store.go:75-80 注释准确），IndexEntity/Search 在 go test 里无法运行。测试策略据此分层：

- **go test（OpenPlain，纯行式断言）**：B4 冻结后 knowledge_records 有 frozen_spec 行（分片 SourceID 正确）；B8 后有 release_pkg 行；checksum 幂等（同内容重冻不增行、改内容增行）；补偿扫描逻辑（stub 计数）。OpenPlain 下 IndexEntity 本来就失败——正好天然覆盖「索引失败不阻塞主流程、indexed_at 留 nil」路径
- **e2e（真实服务，vec0 可用）**：归档记录入索引后的 Search 可达性走 chatbot 检索路径或直接 vec 断言，作为一期验收项补一条
- 既有 demo seed / e2e 不回归（归档随流程自然累积）

## 6. 第二期：rembed 接入与嵌入版本域

### 6.1 Embedder 版本标识与域隔离语义

- `store.Embedder` 接口不动（`Dim()/Embed()`）。新增可选接口：

```go
type VersionedEmbedder interface { Embedder; Version() string }
// LocalEmbedder 不实现 → 兜底 "local-v1"
// RembedEmbedder 实现 → "rembed:" + model ref（如 "rembed:intfloat/multilingual-e5-small"）
```

- `VecChunk` 加列 `EmbedderVer string gorm:"size:64;index:idx_vec_ver"`；AutoMigrate 加列，存量行回填 `"local-v1"`（migration 里一条 UPDATE）
- `IndexEntity` 写入 `s.embedderVersion()`，且**删旧插新按版本域生效**（builder check 定案）：DELETE 条件从 `(entity_type, entity_id)` 收紧为 `(entity_type, entity_id, embedder_ver=当前域)`。旧域成为冻结快照——rembed 期间被编辑的实体在 local-v1 域保留旧向量，回滚后仍可检索，回滚从 best-effort 变硬保证；代价是每域各存一份行（现实最多两域，可忽略）
- `Search`/`SearchInSession` 增加 `AND embedder_ver = ?` 过滤（chat 会话内记忆跨版本混检同样不安全）

### 6.2 切换与重建

- Store 新增 `SetEmbedder(emb Embedder)`（startup 装配期专用，监听启动前调用，无锁争用）与 `EmbedderVersion()` 读法
- **重建机制（builder check 定案：拷贝式域重建，替代全清式 ReindexAll）**：现有 `ReindexAll`（index.go:257）先 `DELETE FROM vec_chunks` 全清再经回调重收集，与「旧域保留可回滚」冲突，且重收集需要复制散布在 engine/server/demo 17+ 处的文本拼装。改为新方法 `ReindexDomain(from, to string) error`：遍历当前域全部 `vec_chunks` 行（跳过 `entity_type='chat'`——会话记忆短生命周期，不跨域迁移），以 `Title + "\n" + ChunkText` 原输入串逐行过新 Embedder 写入新域。与增量索引输入串逐字节一致（IndexEntity 的 embed 输入就是 `Title+"\n"+chunk`），向量结果等价；实现只依赖本表，零跨包重收集。旧 `ReindexAll(collect)` 保留给既有调用方不动
- 启动序列：`store.Open(…, embed.NewLocal(384))` → `st.GetSetting("llm.embed_provider")` → 若 `rembed`：`embed.NewRembed(model)`（失败 `log.Fatal`，错误信息带 REMBED_CACHE 路径与首跑需网络的提示）→ `st.SetEmbedder(emb)` → 若 `vec_chunks` 中目标域行数为 0 → `ReindexDomain("local-v1", 新域)`（同步，日志耗时；量级 < 数千 chunk，神经嵌入 ~3ms/chunk）
- 回滚 = 配置改回 local 重启：local-v1 域行仍在（含 rembed 期间未动的实体与被编辑实体的冻结快照），Search 自动回该域；rembed 域行留存不清理（幂等：切回 rembed 时该域已有行则跳过重建）
- **装配点（builder check 勘误：三处非两处）**：main.go serve、main.go demoCmd、agent.go——抽共享 helper `openStoreWithEmbedder(dataDir) (*Store, error)` 统一「Open → 读 provider → 构造 → SetEmbedder → 域空则重建」序列，三处共用

### 6.3 Settings 与装配

- 新键注册 seed 表：`llm.embed_provider`（明文，label「Embedding Provider」，local|rembed）、`llm.embed_model`（明文，默认 `intfloat/multilingual-e5-small`）
- `PUT /settings` 校验 provider 枚举，非法值注册新错误码 `EMBED_PROVIDER_INVALID`（400；errcode 全流程：codes.go + i18n 双语 + specTable）
- 三处装配点（§6.2 helper）同序列改造；`cmd/sentia/agent.go` 是无 web 的副进程，同样读 Settings（共享 DB）
- UI：Settings General 第二张卡「Embedding」——显式保存按钮（非即时生效，控件语义对齐生效语义）、重启提示 badge、rembed 条件下载提醒、`data-code="EMBED_PROVIDER_INVALID"` 内联错误。完整交互/i18n/选择器规格见 UIUX spec §2

### 6.4 测试

（vec0 在 go test 不可用，见 §5.6 实证——索引层行为无法进 CI，分层如下）

- embed 单测：RembedEmbedder.Version()；registry 选择逻辑（local 默认、rembed 构造失败传播）
- store 单测（可测部分）：ReindexDomain 的 SQL 语义用 OpenPlain + 手工构造 `vec_chunks` 行断言迁移行为（不触发 vec0 写路径——ReindexDomain 写入目标域需 vec0，故域迁移端到端只能走下条）；补偿扫描 stub
- server 单测：PUT /settings 非法 provider → EMBED_PROVIDER_INVALID；GET /features/:id/records 透出记录
- **人工验收清单（不进 CI，写进 PR 描述）**：真实实例 local 建索引 → 切 rembed 重启（观察 ReindexDomain 日志与耗时）→ chatbot 中文同义查询质量对比（embedlab 已给基准）→ 切回 local 验证回滚域切换
- rembed 真模型不进 CI（网络依赖）：单测用接口 stub；embedlab 保留作人工基准工具

## 7. 风险

1. **ReindexDomain 同步阻塞启动**：数据大时（万级 chunk）分钟级——当前量级安全；超限改后台 goroutine + 进度日志（缓期）
2. **rembed 无发版 API 漂移**：pseudo-version 锁死；升级走显式 go get + embedlab 复测
3. **chat 会话记忆不跨域**：ReindexDomain 跳过 chat 行 + SearchInSession 过滤当前域 → 切换后旧会话记忆丢失（可接受：会话短生命周期，切换是罕见运维动作）
4. **B4 重跑幂等**：依赖 checksum + 稳定分片 SourceID；冻结内容真的变了（新版本号）= 新记录，符合语义
5. **多进程并发重建**：主进程与 agent.go 副进程同时冷切 rembed 时可能并发 ReindexDomain——域行数门控在两进程间有竞窗，靠 IndexEntity/插入幂等兜底重复计算；真冲突概率低（首切一次性动作），接受不加分布式锁，日志可见
6. **索引层核心属性（域隔离）不可 CI 验证**：vec0 测试限制的既定代价，由人工验收清单兜底（见 §6.4）；若未来 sqlite-vec 测试可用化（binding 注册进测试二进制），补域隔离回归测试

## 8. 交付物与分期（产品 spec §4 对齐：每期端到端完整可交付）

**期1 · 归档全栈**（后端+档案 tab+e2e）
- model+store：knowledge_records 表/幂等 upsert/补偿扫描/级联裁定
- engine：B4 archiveFrozenSpecs、B8 archiveReleasePkg（删旧直连索引）
- API：GET /features/:id/records + /:recordId（feature:read）
- 前端：FeatureDetail records tab + views/features/ 组件簇 + i18n 双语
- 测试：go test 行式断言（产品 spec G1-G11 相关项）+ Playwright e2e（档案 tab E 系列：列表/空态/详情 modal/过滤）

**期2 · rembed 全栈**（后端+Settings UI+e2e+人工验收）
- embed：VersionedEmbedder/RembedEmbedder.Version；vec_chunks embedder_ver 列+存量回填；IndexEntity/Search 域过滤；ReindexDomain 拷贝式重建
- server：llm.embed_provider/llm.embed_model 键+EMBED_PROVIDER_INVALID+三装配点 helper
- 前端：Settings General Embedding 卡（显式保存/重启 badge/下载提醒/内联错误）+ i18n
- 测试：go test（选择逻辑/校验/ReindexDomain SQL 语义）+ e2e（Embedding 保存/400/重启 badge）+ 人工验收清单（真实切 rembed→重建→检索质量→切回回滚）

每期独立可提交、全套 `go test ./...` 绿、既有 Playwright 套件零回归、i18n parity 门禁过。
