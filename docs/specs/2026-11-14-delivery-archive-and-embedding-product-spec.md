# 交付档案 tab + Embedding 设置 产品规格

日期：2026-11-14 ｜ 状态：已定稿（产品裁决齐备，无开放问题） ｜ 分支：`exp/rembed-embedder`
上游基线：`docs/superpowers/specs/2026-11-14-knowledge-archive-and-rembed-design.md`（已批准，本文不推翻其任何定案）

## 0. 背景与范围

用户 2026-11-14 拍板将基线设计中缓期的两项 UI 拉进本期，范围扩大为「完整功能：前后端+测试+产品+UIUX」：

1. **FeatureDetail「交付档案」tab**（基线 §2 非目标中「FeatureDetail 档案 tab UI」项，现提前）
2. **Settings General「Embedding」分组**（基线 §6.3 UI 项的产品化定义）

本文交付：用户故事与验收标准、信息架构与命名、权限裁定、API 产品定义、交互规则（状态与文案策略）、测试验收矩阵、分期方案。技术实现细节（表结构、索引域隔离机制、重建算法）以基线为准，本文不重复裁定。

**术语红线（产品裁决，全项目生效）**：界面与文档禁用「知识库」一词指代本功能——该词已被 `/knowledge-base`（KnowledgeBase.vue，RAG 语料管理页）占用。本功能定名**「交付档案」**（en: **Delivery Archive**），语义 = 冻结 spec 与发布产物沉淀出的不可变记录。

## 1. 用户与时机

| 角色 | 时机 | 需要什么 |
|---|---|---|
| 测试/开发（feature:read） | 验收或排障时回溯「当时冻结的 spec 是什么」 | 按 feature 查看冻结 spec 历史与发布产物包全文 |
| 项目管理/架构（feature:read） | 发布后复盘、审计 | 确认归档完整（冻结+发布都在）、索引已生效（chatbot 可检索） |
| 运维/admin | 切换嵌入 provider | 在 Settings 配置 rembed，明确知道重启才生效、首跑需网络 |

## 2. 期1：FeatureDetail「交付档案」tab

### 2.1 用户故事与验收标准

**US-1 查看归档列表**
作为一个拥有 feature:read 权限的成员，我希望在功能详情页打开「交付档案」tab，看到该功能全部归档记录（冻结 spec 与发布产物包），以便不查数据库就能回溯成品知识。

验收标准（Gherkin）：
```gherkin
Given 功能 #N 已经历过至少一次 B4 冻结和一次 B8 发布
When 我以 feature:read 角色打开 /features/N 并点击「交付档案」tab
Then 我看到记录列表，含列：类型（spec 冻结/发布包）、标题、归档时间、索引状态
And 列表按归档时间倒序排列（最新在前）
```

**US-2 查看归档全文**
作为一个测试工程师，我希望点开某条归档记录看到 content 全文，以便对照冻结版本核对当前实现。

```gherkin
Given 「交付档案」tab 已展示记录列表
When 我点击任一条记录
Then 该记录展开（或进入详情区）显示只读全文，格式与 spec 查看一致（等宽 pre 块）
And 全文区域不出现任何编辑控件（无按钮、无 textarea）
```

**US-3 识别索引状态**
作为一个架构师，我希望从列表直接看出哪些记录已进入向量索引，以便确认 chatbot 能检索到它们。

```gherkin
Given 存在 indexed_at 为空的记录（索引失败待补偿）
When 我查看「交付档案」列表
Then 该记录索引状态列显示「待索引」样式（badge-warning）
And indexed_at 非空的记录显示「已索引」（badge-success），悬浮提示具体时间
```

**US-4 空态引导**
作为一个新成员，我打开从未冻结/发布过的功能档案 tab 时看到明确空态，以便理解这个 tab 的用途。

```gherkin
Given 功能 #M 从未产生归档记录
When 我打开其「交付档案」tab
Then 我看到空态文案：「暂无归档记录。spec 冻结（B4）与发布（B8）后将自动归档。」
And 页面不报错、无残留加载态
```

### 2.2 信息架构与命名

- **位置**：tab 顺序插入到 `releases` 之后、`exec` 之前（现顺序 spec → sysreq → plan → exploration → acceptance → cases → releases → **records** → exec）。理由：档案由 releases 流程产生，语义相邻；exec 是跨域管线视图收尾。
- **命名**：`{ key: 'records', name: 'Records', i18nKey: 'fd.tabRecords' }`，zh-CN「交付档案」/ en-US "Delivery Archive"。沿用 `tabLabel(tb)` 机制（i18nKey 优先，name 仅兜底）。
- **可访问性**：接入现有 `role="tablist"` 容器与方向键切换（B1 契约），tab 自身 `role="tab"` + `aria-selected`，不新增交互模式。
- **权限可见性**：tab 对所有能进入 FeatureDetail 的用户可见（进入页面本身已过 feature:read 门，无按权限隐藏 tab 的必要）。

### 2.3 权限裁定

- **查看：沿用 feature:read，不新增权限**。`GET /features/:id/records*` 挂在 /api 组内，自动落现有读侧统一门（server.go A7：every GET requires feature:read）。不为只读视图发明 `archive:read`——归档是 feature 的从属数据，权限粒度跟随父资源。
- **归档只读**：本期不提供任何写端点（无 PUT/DELETE /records）。UI 不渲染编辑入口即为产品层的只读保证；后端无写路由为硬保证。
- **Settings 写权限现状见 §3.4。**

### 2.4 API 产品定义

**列表**：`GET /features/:id/records`
- 前置：feature 存在（否则 404 FEATURE_NOT_FOUND，复用既有码，本功能无新错误码）
- 响应：`{ "records": [ { "id", "source_type": "frozen_spec"|"release_pkg", "title", "created_at", "indexed_at" } ] }`，**不含 content**（列表轻量，全文按需取）
- **排序（裁定）**：`created_at DESC, id DESC` 固定排序，不开放 sort 参数
- **分页（裁定）**：不做分页。依据：现有列表端点（/features/:id/specs、/runs 等）全部整表返回，是代码库既定惯例；单 feature 归档量级 = 冻结分片数 × 版本数 + 发布数，十行级。**追加分页的触发条件写死**：单 feature 记录数 > 200 时再引入 `page/page_size`（届时 `page_size` 默认 50、上限 100）——本期不实现
- 空列表返回 200 + 空数组（沿用基线 §5.4：无新错误码）

**详情**：`GET /features/:id/records/:recordId`
- 响应：`{ "id", "source_type", "title", "content", "created_at", "indexed_at" }`，content 为全文
- recordId 不存在或不属于该 feature：404 NOT_FOUND（复用通用码）；feature 不存在：404 FEATURE_NOT_FOUND
- 不提供按 source 的独立查询端点：基线 §5.2 的 `ListKnowledgeRecordsBySource` 是 store 层能力，服务冻结历史场景在本 UI 中由列表 + 标题中的版本号承载，不暴露 HTTP 面

### 2.5 状态与边界行为

| 场景 | 产品行为 |
|---|---|
| 加载中 | 列表区显示既有骨架/加载样式，tab 切换不阻塞其他 tab |
| 空态 | US-4 文案（i18n 双语），不做引导按钮（冻结/发布是流程动作，非本页可发起） |
| 孤儿档案（feature 已删除） | 记录在库与索引中存续（基线定案：不建 FK），但 `GET /features/:id/records` 随 feature 404 → 前端落到既有「找不到该功能」页（复用 feature-detail 现有 404 分支）。**裁定：不提供孤儿档案的前端入口**——按 source 的可达性留给后端 API/SQL 层（审计排障用），不做「已删除功能的档案浏览页」 |
| 索引补偿中 | 待索引记录仅显示「待索引」徽章，不提供手动重试按钮（补偿扫描是后台既定机制，UI 不暴露运维动作） |
| 重复冻结/重发布 | checksum 幂等去重对用户透明：内容不变不新增行，用户视角「重冻不产生重复记录」即为验收点 |

## 3. 期2：Settings General「Embedding」分组

### 3.1 用户故事

**US-5 配置嵌入 provider**
作为 admin，我希望在 /settings/general 的 Embedding 分组里把嵌入 provider 从 local 切到 rembed 并指定模型，以便提升中文语义检索质量。

```gherkin
Given 我以 admin 登录并打开 /settings/general
When 我在 Embedding 分组将 provider 选为 rembed、模型填 intfloat/multilingual-e5-small 并保存
Then 保存成功 toast 提示「已保存，重启服务后生效」
And 下次重启后 rembed 生效（首次启动需联网下载模型）
```

### 3.2 交互规则

- **控件**：provider 为 select（选项仅 local / rembed，枚举与后端校验一致）；model 为文本输入，占位符 `intfloat/multilingual-e5-small`（未配置时后端默认即此值）。分组用 General.vue 现有 fieldset/legend 模式，置于语言分组之下。
- **保存语义**：沿用 Integrations.vue 模式——显式「保存」按钮逐键 `PUT /settings`（llm.embed_provider、llm.embed_model 各一次），成功 toast、失败 toast 走 `errMsg(e)`。不改成即选即存（切换 provider 是重运维动作，必须显式确认）。
- **重启生效提示（文案策略裁定）**：提示**常驻**于分组内（fieldset 下方 hint 行，非仅保存后 toast）——「更改需重启服务后生效」，zh/en 双语。理由：这是配置后果而非操作反馈，用户应在改动前知晓。
- **rembed 首跑网络提醒**：provider 选中 rembed 时，分组内条件显示追加 hint：「rembed 首次启动需联网下载模型（约 470MB），下载完成后缓存离线可用」。切回 local 即隐藏。
- **非法值校验展示**：前端 select 天然枚举不可能提交非法值；绕过 UI 直发 API 的非法 provider 由后端拒——`EMBED_PROVIDER_INVALID`（400，基线定案，走 errcode 全流程：codes.go + i18n 双语 + specTable），前端 toast 展示 i18n 后的错误消息。model 为自由文本不做前端格式校验（HF ref 格式宽松），空值保存 = 恢复默认。
- **默认值展示**：未配置时 provider 显示 local、model 显示占位符（不回写 DB）。

### 3.3 i18n

新增键：`setting['llm.embed_provider']` / `setting['llm.embed_model']`（嵌套对象形式，沿用 T9 修复后的字典结构，zh/en 双语）；`settings.general.embeddingLegend / embeddingRestartHint / embeddingRembedNetHint / embeddingSavedToast`。fd.* 见 §2.2/§2.5。全部双语一次到位，不留英文硬编码。

### 3.4 权限

沿用现状：`PUT /settings` 为 **admin only**（handlePutSetting 的 `u.IsAdmin` → PERM_DENIED 门），本期不引入 `llm:write` 级别的细分——Embedding 分组与 LLM 配置同属系统级运维配置，权限粒度不变。GET 侧 /settings 亦在 admin 页面路由下，无新增门。

## 4. 测试验收矩阵

### 4.1 go test（行式断言，OpenPlain，vec0 不可用为既定约束）

期1（归档）：
| # | 断言 |
|---|---|
| G1 | B4 冻结后 knowledge_records 出现 frozen_spec 行，SourceID = system_requirement_id（NULL 分片=0），title 含 feature 名与版本号 |
| G2 | B8 发布后出现 release_pkg 行，SourceID = release.ID，content 含 ReleaseNote/RollbackNote/用例汇总 |
| G3 | checksum 幂等：同内容重冻/重发布行数不变；内容变更后行数 +1 |
| G4 | OpenPlain 下索引失败不阻塞：落行成功且 indexed_at 为 nil，补偿扫描 stub 计数正确 |
| G5 | `GET /features/:id/records` 返回列表字段（无 content）、created_at DESC；feature 不存在 → FEATURE_NOT_FOUND |
| G6 | `GET /features/:id/records/:rid` 返回 content 全文；跨 feature 的 rid → NOT_FOUND；feature 删除后 → FEATURE_NOT_FOUND（孤儿行仍在库） |
| G7 | 非 feature:read 角色调 records 端点 → 读侧门拒绝（403 语义沿既有 gate） |

期2（rembed）：
| # | 断言 |
|---|---|
| G8 | `PUT /settings` provider=rembed/local 写入成功且审计 settings.update |
| G9 | provider 非枚举值 → 400 EMBED_PROVIDER_INVALID（i18n 双语文案存在性一并断言） |
| G10 | RembedEmbedder.Version() 返回 `rembed:<model>`；LocalEmbedder 兜底 `local-v1`；registry 选择：默认 local、rembed 构造失败传播 |
| G11 | ReindexDomain SQL 语义（OpenPlain + 手工构造 vec_chunks 行）：迁入目标域、跳过 entity_type='chat'、原域保留 |

### 4.2 Playwright e2e（真实服务，vec0 可用）

**选择器红线**：禁 daisyUI 类名选择器（`.tab`、`.badge-*` 等），一律 getByRole + 可访问名（zh 基线文案）或 data-testid。

| # | 用例 | 关键选择器/断言 |
|---|---|---|
| E1 | 档案 tab 存在且可切换 | `getByRole('tab', { name: '交付档案' })` 点击后 `aria-selected=true`，方向键可达（B1） |
| E2 | 归档列表渲染 | demo/seed 流程后 tab 内 `getByRole('row')` 含 frozen_spec 与 release_pkg 类型徽章文案、倒序 |
| E3 | 详情全文 | 点击某行 → 只读 pre 可见且与列表页 content 一致；无编辑控件（`getByRole('button')` 在详情区计数为 0） |
| E4 | 空态 | 新建 feature → tab 显示空态文案（i18n zh 断言） |
| E5 | 索引徽章 | 造一条 indexed_at nil 行（或补偿窗口）→ 「待索引」badge 可见（按文案/`data-testid="rec-index-badge"` 断言，不断类名） |
| E6 | i18n 切换 | 切 en-US → tab 名 "Delivery Archive"、空态/hint 英文 |
| E7 | Embedding 分组渲染 | admin 进 /settings/general → fieldset legend「Embedding」、重启 hint 常驻 |
| E8 | rembed 网络提醒 | 选 rembed → 首跑网络 hint 出现；选 local → 消失 |
| E9 | 保存成功 | 填合法值保存 → toast 含「重启后生效」；`GET /settings` 回读 provider/model |
| E10 | 非法 provider 拒绝 | （API 直发）PUT provider=foo → 400 EMBED_PROVIDER_INVALID，toast 展示 i18n 消息 |
| E11 | 非 admin 拒绝 | 非 admin 打开保存 → PERM_DENIED toast |
| E12 | 既有套件不回归 | 全量 e2e 跑绿（基线 §8 要求） |

E1–E6 期1交付；E7–E12 期2交付（E7–E11 可合并为 2-3 条 spec 用例，条目为断言清单）。

### 4.3 人工验收（不进 CI，写进 PR 描述；基线 §6.4 沿用）

1. 真实实例 local 建索引 → 切 rembed 重启：观察 ReindexDomain 日志与耗时（量级 < 数千 chunk）
2. chatbot 中文同义查询质量对比（embedlab 基准：recall@5 60%→87.5%）
3. 切回 local 重启：回滚域切换生效，旧会话外检索恢复 local 域
4. 断网首跑 rembed：报错信息含 REMBED_CACHE 路径与首跑需网络提示；联网跑通后断网重启可离线加载

## 5. 分期（各自端到端可交付）

**期1 = 归档全栈**：knowledge_records model+store+触发点（基线 §5）→ `GET /features/:id/records` 两端点 → FeatureDetail 交付档案 tab + i18n → G1–G7 + E1–E6 + e2e 归档索引可达性一条（基线 §5.5）。UI 与后端同期合入，不留「API 已上 UI 缓发」的中间态。
**期2 = rembed 全栈**：版本域+Search 过滤+ReindexDomain（基线 §6.1/6.2）→ Settings 键 + EMBED_PROVIDER_INVALID → General.vue Embedding 分组 + i18n → G8–G11 + E7–E12 + §4.3 人工验收。

每期独立可提交、全套 `go test ./...` 绿、既有 e2e 不回归。期1 不含任何 embedding 行为变更（EmbedderVer 字段落位但只写不读），期2 不回头改期1 UI——两期边界即 §2/§3 章节边界。

## 6. 非目标重申（本期不做，防范围回涨）

- 测试执行结果独立归档触发点（用例汇总已随 release_pkg 进档；test_run 明细 SQL 够用）
- agent diff 正文 / 事件流知识化（PM 裁定：git 即存储）
- BM25+RRF 混合检索、查询变换、rerank（另行立项）
- embedding 远程档（openai 兼容 /embeddings）——本期仅 local|rembed
- 运行时热切换 embedder（重启生效是产品语义，非缺陷）
- 孤儿档案的前端浏览入口、档案导出/下载、归档记录删除与管理操作（不可变是本功能的存在理由）
