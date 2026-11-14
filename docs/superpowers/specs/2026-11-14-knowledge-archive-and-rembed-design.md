# 交付档案 + Embedding 接入 · 完整规格（产品+架构+UIUX+测试）

日期：2026-11-14 ｜ 状态：待批准（v3，三份合一单 spec）｜ 分支：`exp/rembed-embedder`（worktree `.worktrees/exp-rembed`，基线含 rembed 实验 e5f07a3）

**本文是唯一规格**：产品、架构、UI/UX、测试矩阵合一。合并不改变任何已拍板定案，冲突处按「仓库实证优先」裁定并在文中标注（合并裁定 #M1-#M5，见附录）。

## 0. 背景、范围与术语

调查结论（2026-11-14）：成品知识（冻结 spec / 发布产物 / 测试结果）全部停留在行式存储，对 chatbot/agent/检索不可见；向量层为 FNV 哈希嵌入，中文语义检索弱（哈希 60% recall@5 vs rembed e5-small 87.5%，embedlab 实测）。本功能一次补齐：

1. **期1 归档全栈**：冻结（B4）与发布（B8）沉淀为不可变 `knowledge_records` 行并入向量索引；FeatureDetail 新增「交付档案」tab 只读消费
2. **期2 rembed 全栈**：`llm.embed_provider: local|rembed` 可配（默认 local），Settings General Embedding 分组，版本域隔离+切换重建

**术语红线（全项目生效）**：界面与文档禁用「知识库」指代本功能（已被 `/knowledge-base` 即 KnowledgeBase.vue RAG 管理页占用）。定名**「交付档案」**（en: Delivery Archive）。

### 用户与时机

| 角色 | 时机 | 需要什么 |
|---|---|---|
| 测试/开发（feature:read） | 验收/排障回溯「当时冻结的 spec」 | 按 feature 查冻结历史与发布包全文 |
| 项目管理/架构（feature:read） | 发布后复盘、审计 | 归档完整（冻结+发布都在）、索引已生效 |
| 运维/admin | 切换嵌入 provider | Settings 配置 rembed，知晓重启生效与首跑网络需求 |

## 1. 目标 / 非目标 / 反目标

**目标**
- B4/B8 自动产出 knowledge_record 并入向量索引（chatbot 立即可检索「当时为什么这么设计」）
- FeatureDetail「交付档案」tab：只读、双语、无障碍对齐现有 tablist 契约
- `llm.embed_provider` 可配 + Embedding 分组完整 UI；嵌入版本域隔离，切换重建、旧域保留可回滚
- 测试全栈：go test 行式断言 + 覆盖率门禁 + Playwright e2e + 人工验收清单

**非目标（防范围回涨）**
- 测试执行结果独立归档触发点（用例汇总已随 release_pkg 进档；test_run 明细 SQL 够用）
- agent TestReport 自动回填 artifacts；agent diff 正文/事件流知识化（git 即存储）
- BM25+RRF 混合检索、查询变换、rerank（另行立项）
- embedding 远程档（openai 兼容 /embeddings）——接口留位，本期只落 local|rembed
- 运行时热切换 embedder（重启生效是产品语义，非缺陷）
- 孤儿档案前端浏览入口、档案导出/删除/管理操作（不可变是本功能的存在理由）

**反目标**
- 不引入新数据库（SQLite + sqlite-vec 不变）
- 不动 SCV 结构图与向量索引「两通道不混置」裁决
- 不参数化 VecChunk 维度（e5-small 原生 384=EmbedDim，vec0 表不动）

## 2. 约束与方案取舍（已拍板）

约束：SQLite 单机真源；vec0 维度建表即固定 384（store.go:115）；IndexEntity 按 (entity_type, entity_id) 删旧插新（index.go:44）；RBAC 经 AllowedRoles；新错误必须注册 errcode 码（注释英文化）；Settings 键注册 store/entities.go:1187 seed 表；**vec0 模块在 go test 二进制不可用**（实证 `no such module: vec0`，store.go:75-80 注释准确——索引层行为无法进 CI，靠 e2e+人工验收兜底）；rembed pin `v0.3.1-0.20260826212454-19d673b357bd` 无 tag，首跑需 HF 网络 ~470MB，缓存后离线。

方案取舍（用户 11-14 拍板 + builder check 后定案）：
- **A 新表** `knowledge_records`（不可变行 + embedder_ver 落位）优于纯补线（丢不可变语义）
- **1 Settings 键+版本域+fail-fast** 优于环境变量（逆 IA）与双写灰度（过度工程）
- builder check 定案：①SourceID 语义（见 §4.1）②IndexEntity 删旧插新按版本域生效（§6.1，回滚硬保证）③拷贝式 `ReindexDomain`（§6.2）④不建 FK 孤儿存续（§4.1）⑤三装配点共享 helper（§6.2）

## 3. 期1 · 产品规格：交付档案 tab

### 3.1 用户故事与验收（Gherkin）

**US-1 查看归档列表**（feature:read 成员回溯成品知识）
```gherkin
Given 功能 #N 已经历过至少一次 B4 冻结和一次 B8 发布
When 我以 feature:read 角色打开 /features/N 并点击「交付档案」tab
Then 我看到记录卡片列表，含：类型徽标（spec 冻结/发布包）、标题、归档时间、索引状态徽标
And 列表按归档时间倒序（最新在前，同刻按 id 降序）
```

**US-2 查看归档全文**（测试工程师对照冻结版本核对实现）
```gherkin
Given 「交付档案」tab 已展示记录列表
When 我点击任一条记录卡片
Then 弹出只读详情（AppModal），content 以等宽 pre 块展示（与 spec tab 查看一致）
And 详情区无任何编辑控件（关闭按钮除外）
```

**US-3 识别索引状态**（架构师确认 chatbot 可检索）
```gherkin
Given 存在 indexed_at 为空的记录（索引失败待补偿）
When 我查看「交付档案」列表
Then 该记录显示「待索引」徽标（badge-warning）
And indexed_at 非空的记录显示「已入索引」（badge-ghost），悬浮显示具体时间（title 属性）
```

**US-4 空态引导**（新成员理解 tab 用途）
```gherkin
Given 功能 #M 从未产生归档记录
When 我打开其「交付档案」tab
Then 我看到空态：「暂无归档记录。spec 冻结（B4）与发布（B8）后将自动归档。」（empty 与 emptyHint 两键各成句，拼接展示）
And 无报错、无残留加载态、不做引导按钮（冻结/发布是流程动作，非本页可发起）
```

### 3.2 信息架构、命名与权限

- **tab 位置**：`releases` 之后、`exec` 之前（档案由 releases 流程产生，语义相邻）：spec → sysreq → plan → exploration → acceptance → cases → releases → **records** → exec
- **命名**：`{ key: 'records', name: 'Records', i18nKey: 'fd.tabRecords' }`，zh「交付档案」/ en "Delivery Archive"；沿用 `tabLabel(tb)` 机制
- **可访问性**：接入现有 `role="tablist"` + 方向键切换（B1 契约），tab `role="tab"` + `aria-selected`，不新增交互模式；tab 对能进入 FeatureDetail 的用户全部可见（页面本身已过 feature:read 门）
- **权限裁定**：查看沿用 **feature:read，不新增权限**（归档是 feature 从属数据，粒度跟随父资源）；**零写端点**（无 PUT/DELETE /records）= 只读硬保证
- **孤儿档案**：记录存续（不建 FK）但 UI 无入口——feature 删除后端点 404 → 前端落既有「找不到该功能」分支；按 source 可达性留 API/SQL 层（审计用），不做孤儿浏览页
- **索引补偿中**：仅显示「待索引」徽标，不提供手动重试（补偿是后台既定机制，UI 不暴露运维动作）
- **重复冻结/重发布**：checksum 幂等对用户透明——内容不变不新增行（「重冻不产生重复记录」即验收点）

### 3.3 API 产品定义

**列表** `GET /features/:id/records`
- feature 不存在 → 404 FEATURE_NOT_FOUND（复用既有码，无新错误码）；空列表 200 + 空数组
- 响应：`{ "records": [ { "id", "source_type": "frozen_spec"|"release_pkg", "title", "created_at", "indexed_at" } ] }`，**不含 content**
- 排序 `created_at DESC, id DESC` 固定，不开放 sort 参数
- 不分页（对齐仓库整表返回惯例；量级=分片数×版本数+发布数，十行级）。**分页触发条件写死**：单 feature >200 行再引入 page/page_size（默认 50 上限 100），本期不实现

**详情** `GET /features/:id/records/:recordId`
- 响应：`{ "id", "source_type", "title", "content", "created_at", "indexed_at" }` 全文
- recordId 不存在或不属于该 feature → 404 NOT_FOUND（通用码）；feature 不存在 → FEATURE_NOT_FOUND
- 不提供按 source 独立端点（store 层能力，冻结历史场景由列表标题中的版本号承载）

## 4. 期1 · 架构

### 4.1 数据模型与 store

```go
// internal/model/types.go
type KnowledgeRecord struct {
    ID          int64  `gorm:"primaryKey;autoIncrement"`
    SourceType  string `gorm:"size:32;index:idx_kr_source,priority:1"` // frozen_spec | release_pkg
    SourceID    int64  `gorm:"index:idx_kr_source,priority:2"`         // 稳定身份，见下
    FeatureID   int64  `gorm:"index"`
    Title       string `gorm:"size:255"`
    Content     string `gorm:"type:text"`
    Checksum    string `gorm:"size:64;uniqueIndex:idx_kr_dedupe,priority:3"` // sha256(content)，幂等去重（三列唯一索引，SourceType/SourceID priority 1/2）
    EmbedderVer string `gorm:"size:32"`   // 写入时 Embedder 版本（期2 消费）
    IndexedAt   *time.Time               // nil=未入索引（补偿判据）
    CreatedAt   time.Time
}
func (KnowledgeRecord) TableName() string { return "knowledge_records" }
```

- AutoMigrate 注册 store.go migrateBase。索引实体类型 `"archive"`（ChunkSource.EntityType 新值，AllowedRoles 空=全员）
- **SourceID 语义（builder check 定案）**：`frozen_spec` → 稳定分片身份 `system_requirement_id`（NULL 分片=0），**不用 specs 版本行 id**（SaveSpec 每次必插新行，行 id 不稳定）；`release_pkg` → `release.ID`。同分片内容不变重冻=去重；新版本内容=新记录（归档语义）
- `internal/store/knowledge.go`：
  - `SaveKnowledgeRecord`（幂等 upsert：**先查后插 + 三列唯一索引兜底** `uniqueIndex:(source_type, source_id, checksum)`，对齐 SaveKBDoc 先查语义）
  - `ListKnowledgeRecords(featureID)` / `ListKnowledgeRecordsBySource(sourceType, sourceID)`（两者均有 store 层测试，BySource 不上 HTTP）
  - `IndexKnowledgeRecord`（封装 IndexEntity，成功回填 indexed_at）
  - `LatestFrozenSpecShards(featureID)`（**新增查询**：逐 shard 含 NULL 组取冻结最新行。不能用现成 `LatestFrozenSpecShard`（agent.go:515，`system_requirement_id = ?` 匹配不到 NULL 行）也不能用 `LatestSpec(fid,0)`（shard-agnostic，会把某 shard 行误当 NULL 组重复归档））
- 归档写行+索引失败**不阻塞主流程**：先落行（IndexedAt=nil），索引失败记日志；**补偿扫描挂载点（审计定案）**：`openStoreWithEmbedder` helper 内（三进程统一：serve/demoCmd/agent），启动后后台 goroutine 扫 `indexed_at IS NULL` 行补索引（带日志，一次即止）
- **不建 FK**：feature 删除后记录存续为孤儿档案

### 4.2 触发点（engine）

- **B4 冻结**：`FreezeAllSpecShards(featureID)` 后新增 `archiveFrozenSpecs(featureID)`：逐 shard 读刚冻结的 latest 版本行（content+version），title=`"[feature.Title] spec 冻结 v{version}"`，写 frozen_spec 记录入索引
- **B8 发布**：`CreateRelease` 成功后新增 `archiveReleasePkg(rel, cases 汇总)`：content = ReleaseNote + RollbackNote + 用例执行汇总（pass/fail），写 release_pkg 记录；**删除 b8 原直连的 IndexEntity(release) 调用**（同文本不双索引，索引改由 archive 层承担）；PayloadJSON 不加 record_id（`ListKnowledgeRecordsBySource` 已可达，避免双源）

## 5. 期1 · UI/UX

**合并裁定 #M1（仓库实证）**：FeatureDetail 内容渲染全部用 `<pre>` 块（FeatureDetail.vue:343/344/596：spec/plan/release_note 均如此），renderMarkdown 仅 Templates/KnowledgeBase 使用——详情取 **pre 块**（PM 规格），弃 UIUX 初稿的 prose 方案。

### 5.1 布局裁定：单一时间轴

created_at 倒序卡片流（同刻 id 降序兜底），**不按 source_type 分组**——档案核心问题是「这个 feature 最近发生了什么」，冻结 v3 与其后 release_pkg 有因果时序，分组割裂上下文；单 feature 记录量中等，某类仅 1 条时分组头视觉开销大于信息量。daisyUI timeline 组件在异构卡片中密度列表可读性劣于普通卡片流，不用。顶部 3 个过滤 chips（全部/spec 冻结/发布包），`join + btn btn-xs`，激活 `btn-active`。

### 5.2 记录卡片与详情

```
┌──────────────────────────────────────────────┐
│ [spec 冻结]  对公账户余额查询 spec 冻结 v3      已入索引 │ ← 类型徽标 + title(font-medium,truncate) + 索引徽标(右)
│ 2026-11-12 14:30                              │ ← created_at(font-mono text-xs text-base-content/50)
└──────────────────────────────────────────────┘
```

- 类型徽标进 `ui/labels.ts`：frozen_spec → `badge-soft badge-info`「spec 冻结」；release_pkg → `badge-soft badge-success`「发布包」
- 索引徽标：indexed_at 非空 → `badge-ghost badge-xs`「已入索引」+ title 悬浮时间；空 → `badge-warning badge-xs`「待索引」（warning=未完成，非故障）
- 整卡可点（cursor-pointer，hover bg-base-200/60），点击开 AppModal（maxW max-w-3xl）懒加载详情：`<pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[70vh] overflow-auto">`，modal aria-label=记录 title，标题下 meta 行（类型徽标+created_at+indexed_at）；Esc/backdrop/关闭按钮退出，焦点还原卡片

### 5.3 状态与边缘

| 状态 | 处理 |
|---|---|
| 加载 | skeleton ×3（卡片形状） |
| 空 | `border border-dashed border-base-300 rounded` 居中（对齐 PresetProvision 空态）+ US-4 文案 |
| 失败 | 原位 `alert alert-error py-2` + 重试 btn btn-xs，「档案加载失败：{msg}」 |
| 详情加载中 | modal 内 spinner + 占位 |
| 详情失败/404 | modal 内 alert + 重试（modal 不自动关） |
| 超长 content | pre max-h-[70vh] overflow-auto，不截断 |
| 缓存 | 详情按 recordId 首开缓存；feature 切换即失效 |

微交互：tab 切换 100ms 内出骨架；chip 过滤 150ms ease-out；卡片 hover 100ms / active scale-[0.995] 80ms；modal 200ms 淡入，content <300ms 直渲染否则 spinner。

### 5.4 组件拆分（新建 `web/src/views/features/`，对齐 views/apis/ 先例）

| 文件 | 职责 |
|---|---|
| `ArchiveTab.vue` | props: featureId；状态机 loading/empty/error/ready + chips；自治拉取 |
| `ArchiveRecordCard.vue` | props: record；emit open(record)；纯展示 |
| `ArchiveRecordModal.vue` | props: open/featureId/record；懒加载详情；emit close |
| `types.ts` | FeatureRecord 类型 + source_type/indexed 常量 |
| `api/featureRecords.ts` | listFeatureRecords(id) / getFeatureRecord(id, recordId)，对齐 api/defects.ts 域拆分 |
| `ui/labels.ts` 增量 | recordTypeName / recordTypeBadgeClass / indexedBadgeClass |

FeatureDetail 改动：TABS 追加 records 项（§3.2）；面板区 `<ArchiveTab v-else-if="tab === 'records'" :feature-id="featureId" />`。tablist 契约（role=tablist/tab/aria-selected + ArrowLeft/Right）**已具备**（FeatureDetail.vue:230-239, 1120-1125，审计核实），新 tab 自动继承，无需额外迁移工作。

## 6. 期2 · 产品+UIUX：Embedding 设置

### 6.1 用户故事

**US-5 配置嵌入 provider**
```gherkin
Given 我以 admin 登录并打开 /settings/general
When 我在 Embedding 分组将 provider 选为 rembed、模型填 intfloat/multilingual-e5-small 并保存
Then 保存成功 toast「已保存，重启服务后生效」
And 下次重启后 rembed 生效（首次启动需联网下载模型约 470MB，缓存后离线可用）
```

### 6.2 交互规则

- **控件**：provider select（仅 local/rembed，枚举=后端校验）+ model 文本输入（placeholder `intfloat/multilingual-e5-small`，空值保存=恢复默认）；General 页语言卡之下第二张卡，fieldset/legend 模式逐像素一致
- **保存语义（合并裁定 #M2）**：沿用 Integrations.vue 模式——显式「保存」按钮**逐键** `PUT /settings`（llm.embed_provider、llm.embed_model 各一次），成功/失败 toast 走 `errMsg(e)`。不即时生效（provider 切换是重运维动作，控件语义必须与「需重启」生效语义一致）
- **重启提示常驻（合并裁定 #M3）**：hint 行常驻 fieldset 下方（非仅保存后 toast）——「更改需重启服务后生效」。这是配置后果而非操作反馈，应在改动前知晓。弃「保存后 badge」方案
- **rembed 网络提醒**：provider=rembed 时条件显示 hint：「rembed 首次启动需联网下载模型（约 470MB），下载完成后缓存离线可用」；切回 local 隐藏
- **非法值**：select 天然枚举不可提交非法值；绕过 UI 直发 API 由后端拒——`EMBED_PROVIDER_INVALID`（400，errcode 全流程：codes.go + i18n 双语 + specTable），前端 toast 展示 i18n 后消息。model 自由文本不做前端格式校验（HF ref 宽松）
- **默认值**：未配置时 provider 显示 local、model 显示 placeholder（不回写 DB）
- **权限**：沿用 `PUT /settings` admin-only（handlePutSetting 的 IsAdmin → PERM_DENIED 门），不引入 llm:write 细分
- 保存按钮 loading（`loading loading-spinner loading-sm` + disabled + aria-busy）防双击

## 7. 期2 · 架构

### 7.1 Embedder 版本标识与域隔离

```go
type VersionedEmbedder interface { Embedder; Version() string }
// LocalEmbedder 不实现 → 兜底 "local-v1"
// RembedEmbedder 实现 → "rembed:" + model ref
```

- VecChunk 加列 `EmbedderVer string gorm:"size:64;index:idx_vec_ver"`；AutoMigrate + 存量回填 `"local-v1"`（一条 UPDATE）
- `IndexEntity` 写入当前版本，且**删旧插新按域生效**（DELETE 收紧为 entity_type+entity_id+embedder_ver=当前域）：旧域成冻结快照，回滚从 best-effort 变硬保证；每域各一份行（最多两域，可忽略）
- `Search`/`SearchInSession` 增加 `AND embedder_ver = ?`（chat 跨版本混检同样不安全）

### 7.2 切换与重建

- `SetEmbedder(emb)`（startup 专用，监听前调用）+ `EmbedderVersion()` 读法
- **拷贝式 `ReindexDomain(from, to)`**：遍历 from 域全部 vec_chunks 行（跳过 entity_type='chat'），以 `Title + "\n" + ChunkText` 原输入串过新 Embedder 写入 to 域——与增量索引输入串逐字节一致（IndexEntity 的 embed 输入就是 Title+"\n"+chunk），向量等价；零跨包重收集。旧 `ReindexAll(collect)` 保留给既有调用方不动
- 启动序列：`store.Open(…, embed.NewLocal(384))` → 读 provider → rembed 则 `embed.NewRembed(model)`（**失败 log.Fatal**，错误含 REMBED_CACHE 路径与首跑网络提示——显式选择不静默降级）→ `SetEmbedder` → 目标域行数 0 则 `ReindexDomain("local-v1", 新域)`（同步+日志耗时）
- 回滚 = 改回 local 重启：local-v1 域行仍在，Search 自动回域；rembed 域留存（切回时域有行则跳过重建）
- **三装配点共享 helper** `openStoreWithEmbedder(dataDir)`：main.go serve / main.go demoCmd / cmd/sentia/agent.go 三处统一序列

### 7.3 Settings 与错误码

- 新键注册 seed 表：`llm.embed_provider`（明文「Embedding Provider」）、`llm.embed_model`（明文，默认 intfloat/multilingual-e5-small）
- `PUT /settings` 校验 provider 枚举，非法 → 新错误码 `EMBED_PROVIDER_INVALID`（400）

## 8. i18n 全键清单（zh 主表 / en 镜像，双侧零差异门禁）

**合并裁定 #M4**：tab 名与 settings 键名取 PM 实勘命名（`fd.tabRecords`、`settings.general.embedding*`、`setting['llm.embed_provider']` 嵌套标签），组件内部键挂 `features.archive.*`。

| 键 | zh-CN | en-US |
|---|---|---|
| `fd.tabRecords` | 交付档案 | Delivery Archive |
| `features.archive.subtitle` | 按 feature 聚合的 spec 冻结与发布包只读记录 | Read-only history of spec freezes and release packages |
| `features.archive.filterAll` | 全部 | All |
| `features.archive.filterSpec` | spec 冻结 | Spec Freezes |
| `features.archive.filterRelease` | 发布包 | Release Packages |
| `features.archive.typeSpec` | spec 冻结 | Spec Freeze |
| `features.archive.typeRelease` | 发布包 | Release Package |
| `features.archive.indexed` | 已入索引 | Indexed |
| `features.archive.pending` | 待索引 | Pending index |
| `features.archive.empty` | 暂无归档记录 | No archive records yet |
| `features.archive.emptyHint` | spec 冻结（B4）与发布（B8）后将自动归档 | Freeze a spec (B4) or publish (B8) and records will appear here |
| `features.archive.loadError` | 档案加载失败：{msg} | Failed to load archive: {msg} |
| `features.archive.retry` | 重试 | Retry |
| `features.archive.detailLoading` | 加载记录内容中… | Loading record content… |
| `features.archive.detailError` | 内容加载失败：{msg} | Failed to load content: {msg} |
| `setting['llm.embed_provider']` | Embedding 提供方 | Embedding provider |
| `setting['llm.embed_model']` | Embedding 模型 | Embedding model |
| `settings.general.embeddingLegend` | Embedding | Embedding |
| `settings.general.embeddingHint` | 语义检索的向量模型配置 | Vector model settings for semantic search |
| `settings.general.embeddingRestartHint` | 更改需重启服务后生效 | Changes take effect after a service restart |
| `settings.general.embeddingRembedNetHint` | rembed 首次启动需联网下载模型（约 470MB），下载完成后缓存离线可用 | First start of rembed downloads model files (~470MB); cached offline afterwards |
| `settings.general.embeddingSavedToast` | 已保存，重启服务后生效 | Saved. Restart the service to take effect |
| `settings.general.embeddingSave` | 保存 | Save |
| `settings.general.providerLocal` | 本地（local） | Local |
| `settings.general.providerRembed` | rembed | rembed |
| `settings.general.modelPlaceholder` | intfloat/multilingual-e5-small | intfloat/multilingual-e5-small |
| `errcode.EMBED_PROVIDER_INVALID` | 提供方无效，请从下拉列表中选择 | Invalid provider. Please choose from the list |

## 9. e2e 可测性约定（红线：禁 daisyUI 类名/纯样式类选择器）

| # | 目标 | 选择器 |
|---|---|---|
| 1 | 档案 tab | `getByRole('tab', { name: '交付档案' })`（en: 'Delivery Archive'），点击后 aria-selected=true，方向键可达 |
| 2 | 记录卡片 | `data-testid="archive-record-${id}"`（对齐 preset-card-${key} 先例） |
| 3 | 空态 | `data-testid="archive-empty"` |
| 4 | 详情 modal | `dialog.modal[open]` + heading 含记录 title |
| 5 | 详情正文 | `data-testid="archive-record-content"`（pre 块） |
| 6 | 索引徽标 | 卡片内 `getByText('待索引')`（文案唯一） |
| 7 | provider select | `getByLabel('Embedding 提供方')`（label[for]） |
| 8 | model input | `getByLabel('Embedding 模型')` |
| 9 | 保存按钮 | 卡片容器内 `getByRole('button', { name: '保存' })` |
| 10 | 400 错误 | toast/alert `data-code="EMBED_PROVIDER_INVALID"` |
| 11 | 重启 hint | `getByText(/重启服务后生效/)`（常驻，合并裁定 #M3 对应断言） |
| 12 | rembed 网络提醒 | `getByText(/首次启动需联网/)`，选 local 时不可见 |

## 10. 测试验收矩阵

### 10.1 go test（行式断言，OpenPlain；vec0 不可用为既定约束）

期1：
| # | 断言 |
|---|---|
| G1 | B4 冻结后 knowledge_records 出现 frozen_spec 行，SourceID=system_requirement_id（NULL 分片=0），title 含 feature 名与版本号 |
| G2 | B8 发布后出现 release_pkg 行，SourceID=release.ID，content 含 ReleaseNote/RollbackNote/用例汇总 |
| G3 | checksum 幂等：同内容重冻/重发布行数不变；内容变更后 +1；`ListKnowledgeRecordsBySource` store 层查询正确（frozen_spec 按分片聚合、release_pkg 按 release 聚合） |
| G4 | 索引失败不阻塞：**注入 stub Embedder（Embed 返回 error）**下落行成功且 indexed_at 保持 nil（注意：OpenPlain+nil Emb 时 IndexEntity 静默 return nil，naive 实现会误回填——本条专门防这个）；补偿扫描 stub 计数正确 |
| G5 | 列表端点返回字段（无 content）、created_at DESC；feature 不存在 → FEATURE_NOT_FOUND |
| G6 | 详情端点返回全文；跨 feature rid → NOT_FOUND；feature 删除后 → FEATURE_NOT_FOUND（孤儿行仍在库） |
| G7 | 非 feature:read 角色 → 读侧门拒绝 |

期2：
| # | 断言 |
|---|---|
| G8 | PUT /settings provider 写入成功且审计 settings.update |
| G9 | provider 非枚举值 → 400 EMBED_PROVIDER_INVALID（i18n 双语文案存在性一并断言） |
| G10 | RembedEmbedder.Version()=`rembed:<model>`；LocalEmbedder 兜底 local-v1；registry 默认 local、rembed 构造失败传播 |
| G11 | ReindexDomain 拆两层测（审计定案，OpenPlain 下写目标域必失败故不端到端）：①候选行收集函数（vec0 无关）：选 from 域、跳过 entity_type='chat'、含 Title+ChunkText 原串；②写路径失败传播：OpenPlain（vec0 表缺失）+ stub Embedder 断言错误冒泡不落半行数据 |

### 10.2 覆盖率门禁（用户要求，本期新增）

- Go：新增/改动包（internal/store、internal/embed、internal/workflow 归档函数、internal/server 新端点）行覆盖率 **≥75%**，`go test ./... -coverprofile` + `go tool cover -func` 校验新增函数；不达标的函数在 PR 说明列白名单与理由
- 前端：新组件（ArchiveTab/Card/Modal、Embedding 分组）vitest 行覆盖率 **≥70%**（`test:unit:coverage` 脚本与 @vitest/coverage-v8 已在 web/package.json，**需在 vitest.config.ts 补 coverage thresholds 块**；组件测试按仓库既有约定逐文件 `// @vitest-environment jsdom` docblock）；api/featureRecords.ts 与 labels 增量函数全覆盖
- 覆盖率报告不阻塞既有代码的存量数字，只约束本期新增面

### 10.3 Playwright e2e（真实服务，vec0 可用）

期1（E1-E6）：E1 tab 存在可切换+方向键；E2 归档列表渲染（卡片含类型徽标文案、倒序，data-testid 定位）；E3 详情全文（只读 pre、详情区无编辑控件——**关闭按钮除外**，合并裁定 #M5）；E4 空态；E5 索引徽章（待索引可见）；E6 i18n 切 en（tab 名/空态/hint 英文）。另加一条归档索引可达性（chatbot 检索路径或 vec 断言）。

**E 系列前置数据（审计定案）**：demo seed 现只跑到 B1 gate（demo.go:292-301），不产生冻结/发布——**扩展 demo seed 直写造数**：对 demo 主 feature 直写 `SaveSpec(freeze=true)`（含 NULL 组与一个分片）+ `CreateRelease`，产生已冻结+已发布 feature；E5 的「待索引」行由 demo 直插一条 `indexed_at=nil` 的 knowledge_record（GORM Create 不走 IndexKnowledgeRecord，天然待索引）。
期2（E7-E12）：E7 Embedding 分组渲染+重启 hint 常驻；E8 rembed 网络提醒条件显隐；E9 保存成功 toast+回读；E10 API 直发非法 provider → 400 data-code；E11 非 admin → PERM_DENIED；E12 全量 e2e 零回归。

### 10.4 人工验收（不进 CI，写进 PR 描述）

1. 真实实例 local 建索引 → 切 rembed 重启：观察 ReindexDomain 日志与耗时（量级 < 数千 chunk，~3ms/chunk）
2. chatbot 中文同义查询质量对比（embedlab 基准 recall@5 60%→87.5%）
3. 切回 local 重启：回滚域切换生效
4. 断网首跑 rembed：报错含 REMBED_CACHE 路径与首跑网络提示；联网跑通后断网重启可离线加载

## 11. 分期交付（每期端到端完整可交付）

**期1 = 归档全栈**：model+store+触发点 → 两端点 → FeatureDetail records tab + views/features/ 组件簇 + i18n → G1-G7 + 覆盖率门禁 + E1-E6 + 归档索引可达性 e2e。期1 不含任何 embedding 行为变更（EmbedderVer 字段落位但只写不读）。
**期2 = rembed 全栈**：版本域+Search 过滤+ReindexDomain → Settings 键+EMBED_PROVIDER_INVALID+三装配 helper → General.vue Embedding 卡 + i18n → G8-G11 + 覆盖率门禁 + E7-E12 + §10.4 人工验收。

每期独立可提交、`go test ./...` 绿、覆盖率门禁过、既有 Playwright 零回归、i18n parity 门禁过。期2 不回头改期1 UI——两期边界即 §3-5 / §6-7 章节边界。

## 12. 风险

1. ReindexDomain 同步阻塞启动：万级 chunk 分钟级——当前量级安全，超限改后台 goroutine（缓期）
2. rembed 无发版 API 漂移：pseudo-version 锁死，升级显式 go get + embedlab 复测
3. chat 会话记忆不跨域：切换后旧会话记忆丢失（短生命周期+罕见运维动作，可接受）
4. 多进程并发首切竞窗：主/副进程同时 ReindexDomain 靠幂等兜底，接受不加锁，日志可见
5. 索引层核心属性（域隔离）不可 CI 验证：vec0 测试限制的既定代价，e2e+人工验收兜底；未来 sqlite-vec 测试可用化后补回归
6. B4 重跑幂等依赖 checksum+稳定分片 SourceID；内容真变（新版本）=新记录，符合语义

## 附：合并裁定索引（#M1-#M5）

- #M1 详情渲染 pre 块（FeatureDetail.vue:343/344/596 实证），弃 prose
- #M2 Embedding 保存逐键 PUT（Integrations 模式），弃联合提交
- #M3 重启提示常驻 hint，弃保存后 badge
- #M4 tab/settings 键名取 PM 实勘（fd.tabRecords / settings.general.embedding* / setting['llm.embed_*'] 嵌套标签），组件键挂 features.archive.*
- #M5 E3「无编辑控件」排除 modal 关闭按钮
