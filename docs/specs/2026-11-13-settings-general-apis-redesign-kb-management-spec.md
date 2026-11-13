# 设置「通用」分区 · API 管理页重写 · 知识库管理与 kb:write 规格

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-13 |
| 状态 | Draft（待评审） |
| 关联 | Sidebar IA 重构 spec 2026-11-12（D8 语言选择器形态/menu_registry/RBAC v2）、i18n spec 2026-11-11（双侧键集零差）、RBAC v2（overlay widen-only/五步清单）、错误码体系（lint-error-codes 四查零容忍）、SCV 代码知识调研 2026-11-13（命名红线）、knot 仓库（/Users/yuhaochen/Documents/codebase/projanvil/knot，导入/导出引擎） |
| 诉求来源 | 三线并行：①语言切换器从侧栏迁入设置页「通用」tab；②API 管理页重写（导入一等公民、去分组强制）；③知识库从纯只读升级为跟项目走的管理（CRUD + 新权限码 kb:write） |
| 调研来源 | PM 实读 Layout.vue / Settings.vue / router.ts / APIs.vue / KnowledgeBase.vue / store.go seed+overlay / server.go KB 路由与守卫 / menu_seed_ia_test.go / rbac_v2_test.go / 四份 e2e spec / knot backend import_detect.go |

## 1. 背景与目标

### 1.1 设置「通用」tab（语言切换器迁入）

侧栏底部区（Layout.vue:279-319）目前承载设置链接、语言 select（294-304，`select.w-20` 形态）、组切换 select 与用户行。语言属于个人偏好，混在全局导航底部与组切换器挤在一行，可发现性差且布局紧张。目标：新建 `web/src/views/settings/General.vue`（路由 `/settings/general`），语言切换（zh-CN/en-US，即时生效+持久化）迁入；侧栏移除该 select（组切换器与用户行保留）。需同步：Settings.vue `SECTION_PATHS`+`FALLBACK` 加 `general` 条目、路由 children、`/settings` 默认 redirect 改指 general、后端 menu_registry seed 新行、i18n `menu.general` 双语、e2e i18n.spec 迁改。

### 1.2 API 管理页重写

`web/src/views/APIs.vue` 为 813 行单文件。后端能力已就绪：Knot 引擎进程内嵌入（server.go:452-456 `s.Knot.Mount(app)`），`POST /api/knot/import` multipart 上传支持 knot-json / Postman v2 / OpenAPI 3.x 三格式自动识别（knot `services/import_detect.go`）+ `dryRun` 表单字段预览（knot `backend/knot.go:142-148`）；导出 group/selected × openapi/html/postman/json。前端导入弹窗与 dryRun 预览**已存在**（APIs.vue:218-250、`doImport` 762），但零分组空态（8-13 行 `v-if="!groups.length"`）整页只留「新建分组」按钮，工具栏及其导入入口在该态不可达——「先建分组」成为强制前置，与导入可自动建组（预览字段 `groupsCreated`）的能力自相矛盾。目标：重写该页——空态与常态统一入口、导入成为一等公民、分组不再强制、813 行拆子组件。

### 1.3 知识库管理与 kb:write

kb_docs 表（RepoID+Kind，Kind∈README/SUMMARY/ARCHITECTURE/FILE_INDEX）已有，repo 经 repos.project_id 挂项目；读侧三端点齐备（server.go:318/319/322：`GET /repos/:id/kb`、`POST /repos/:id/kb` 重生成、`GET /kb` 聚合已按 scopeProjectList 收敛）。前端 KnowledgeBase.vue 纯只读（仅 `api.get('/kb')`）。痛点：重生成守卫是全局 `entity:write`（server.go:1577-1580），而 development 组 seed entity:write=true——普通开发组可触发昂贵的感知流水线，违背「知识库内容由项目管理层维护」的意图。目标：新权限码 `kb:write`（development=false）+ 知识库页升级为按「项目→repo→四件套」组织的管理界面（编辑/手工新建/重生成/删除）。

## 2. 范围划分 P0/P1

| 批次 | 内容 |
| --- | --- |
| **P0** | ①设置通用 tab 全量（路由/seed/i18n/侧栏移除/i18n.spec 迁改）；②API 页重写核心——空态与常态统一入口、导入一等公民（空态可达+dryRun 预览流）、分组非强制、单文件拆子组件、现有 6 例 apis.spec 语义保持；③知识库管理全量——kb:write 权限码五步清单、PUT/DELETE 新端点+POST 守卫切换、管理页 CRUD、四份 e2e 扩写 |
| **P1** | API 页增强：文件拖拽/粘贴上传、导入完成回执并自动定位/选中新分组、导出中心（历史导出快捷重复）；知识库增强：按 repo「全部重生成」批量入口、文档编辑前后 diff 预览 |
| **不做** | 见 §9 非目标 |

## 3. 工作 A：设置「通用」tab 设计

- **路由**（web/src/router.ts settings children）：`{ path: 'general', component: settings/General.vue }` 置于 integrations 之前；`/settings` redirect 由 `/settings/integrations` 改为 `/settings/general`（general 所需权限为 feature:read，全员可见，作为默认着陆页安全）。
- **SECTION_PATHS/FALLBACK**（Settings.vue:43-58）：两处均加 `general: '/settings/general'`；FALLBACK 条目 `{ key: 'general', denied: [] }`（语言是登录态功能，无写权限门）。注意 Settings 页菜单来自 `auth.settingMenus` 经 SECTION_PATHS 过滤——只改其一会导致 registry 模式下 general 不渲染。
- **menu_registry seed**（store.go:424 起）：新行 `{Key:'general', Label:'General', Group:'settings.general', Scope:'global', RequiredAction:'feature:read', Sort:1, Enabled:true}`；新分组值 `settings.general` 桶序置于 settings.ai/settings.env 之前。upsert ON CONFLICT 幂等，存量库重启即收敛。
- **General.vue 内容（P0 仅语言）**：复用现语言切换逻辑（locale 持久化、即时生效）；**保持 `select select-bordered select-xs w-20` class 形态与 aria-label 不变**（沿用 sidebar IA spec D8 的 e2e 保形策略，将 i18n.spec 改写面降到最低）。页面文案新键 `general.*` 入 zh-CN/en-US 词典（双侧零差），分区名 `menu.general`（通用/General）。
- **侧栏**：删除 Layout.vue:294-304 语言 select 块（292-303 注释一并清理）；组切换 select 与用户行原样；rail 态 footer 本就隐藏 select，无需改。
- **e2e 迁改**：i18n.spec.ts 共三处 `aside select.w-20`（11、38 行及 EN 整页抽查用例）+ 一处 `aside select[aria-label="Language"]`（22 行）——统一改为先 `goto('/settings/general')` 再页内 `select.w-20` 定位。已核实 navigation/sidebar/auth spec 无语言 select 引用，零改。

## 4. 工作 B：API 管理页重写（验收标准）

信息架构：页面骨架固定（页头工具栏 + 左分组栏 + 右表格），空态不再是独立分支而是表格区的空行引导；813 行单文件拆为子组件（建议拆分：工具栏/分组侧栏/接口表/新建编辑弹窗/导入弹窗/导出弹窗，命名实现自定）。写权限沿用 `entity:write`（APIs.vue:371-372 范式不动；repo↔knot 分组关联维持 entity:write 是 sidebar IA S1 的既定裁定，见 server.go:323-329 注释）。

验收标准（Gherkin）：

- **AC-B1 空态含导入入口**：Given 零分组零接口，When 访问 /apis，Then 工具栏照常渲染「新建接口/新建分组/导入」三入口（导出按数据量禁用），页面空态区给导入引导文案；三入口写守卫（btn-disabled+deniedText）与常态一致。
- **AC-B2 导入 dryRun 预览流**：Given 任意分组状态，When 上传合法文件（三种格式各验一例）点「预览」，Then 预览面板显示格式徽标、将建分组数、合并分组数、接口数、参数数、警告列表；点「确认导入」后数据落库、弹窗关闭、列表刷新。
- **AC-B3 分组非强制（导入路径）**：Given 零分组，When 直接走导入并确认，Then 不被任何「先建分组」阻断，分组由导入自动创建（groupsCreated>0），完成后左栏出现新分组。原 8-13 行整页空态删除。
- **AC-B4 分组非强制（手工路径保持）**：Given 无选中分组，When 新建接口，Then modal 显式选组（占位必选校验）——现状行为保持（apis.spec 第 56 行用例继续绿）。
- **AC-B5 现有行为等价**：跨分组服务端搜索（GET /knot/apis）、分组改名/删除/挂靠、导出 group/selected × openapi/html/postman/json 四格式、PM 只读态禁用——现有 6 例 apis.spec 全绿且不依赖本规格新增断言。
- **AC-B6 e2e 定位约束**：不引入 data-testid；沿用 role+文本+CSS 定位（团队约定）。
- **AC-B7 i18n**：重写后页面零裸文案，apis.* 键集 zh/en 双侧同步。

## 5. 权限矩阵：kb:write

### 5.1 全局 seed（角色名抄自 store.go:273-306）

| 角色 | kb:write seed | 参照：entity:write 现值 | 说明 |
| --- | --- | --- | --- |
| admin | **true** | true | 超管全量 |
| project_admin | **false** | 无（持 material:write） | 物料域角色；KB 写经项目 overlay 获得（见 5.2），不全局给 |
| product | **false** | false（283 行） | 维持只读 |
| development | **false** | true（276 行） | **本规格核心收窄**：普通开发组对知识库仅只读 |
| testing | **false** | false | 只读 |
| operations | **false** | false | 只读 |
| architect | **false** | false | 只读 |

### 5.2 项目 overlay 放宽清单：**加入**（裁定）

store.go:321-332 overlays 追加 `{"owner","kb:write",true}`、`{"maintainer","kb:write",true}`。理由：

1. KB 写操作对象是 repo，repo 经 repos.project_id 挂项目；owner/maintainer 已持 entity:write/org:write/gate:confirm overlay，可管理项目物料却不能维护其 KB 会形成割裂。
2. 重新生成触发感知流水线（agent 成本），限定在「自己的项目」内恰好是 overlay 的语义；widen-only 不破坏任何全局收紧。
3. 先例：repo↔knot 分组关联即「全局收窄 + overlay 可写」组合（server.go:323-329 注释）。

### 5.3 读侧策略

不动。`GET /kb` 与 `GET /repos/:id/kb` 维持 /api 组 feature:read 统一 GET 门 + scopeProjectList 项目收敛（server.go:1554-1561 注释即此约定），与 repos 文件读一致。

### 5.4 新权限码五步清单落位

1. **seed 矩阵**：store.go matrix 追加 7 行（§5.1 表）+ overlays 追加 2 行（§5.2）。
2. **menu_registry**：knowledge-base 菜单行已存在且挂 feature:read，kb:write 不挂菜单——此步**免**。
3. **handler 守卫**：`handleGenKB` 由 `s.require(c,"entity:write")` 改 `s.requireProject(c,"kb:write",repo.ProjectID)`；新 PUT/DELETE 同用 requireProject（repo 无项目时退全局矩阵判定，与 requireProject 既有语义一致）。
4. **i18n 动作标签**：zh-CN.ts/en-US.ts action 字典补 `'kb:write': '管理知识库'` / `'Manage knowledge base'`（Org 矩阵页展示）。
5. **测试**：见 §7。

## 6. 知识库管理与 CRUD 端点清单

### 6.1 页面行为（KnowledgeBase.vue 升级）

- 组织结构：跟随全局项目范围（项目切换器语义），「项目内 repo 列表 → 选中 repo → 四件套文档」，数据源沿用 `GET /kb` 聚合（一次往返）。
- 管理动作：repo 级「重新生成」（二次确认，文案说明将触发感知流水线覆盖机器产物）；文档级「编辑」（AppModal+md 源码编辑，可复用 `web/src/ui/markdown.ts` 预览，保存即 PUT）、「删除」（confirmDialog）。
- **产品裁定 D-KB1**：FILE_INDEX 为感知流水线机器产物，**禁止手工编辑**（编辑必被下次重生成覆盖，徒增困惑），仅允许重生成/删除；README/SUMMARY/ARCHITECTURE 可编辑。PUT 对 FILE_INDEX 返回 VALIDATION_INVALID_PARAM。
- 缺失 kind 可手工补建（PUT upsert 语义，见下表）。
- 无 kb:write 者：全部写按钮 btn-disabled + `rbacDeniedText(['kb:write'])` 范式；现有只读浏览、四件套 tabs、跨库搜索三例 e2e 行为保持。

### 6.2 端点清单

| 方法 | 路径 | 守卫 | 成功 | 失败码 | 审计 |
| --- | --- | --- | --- | --- | --- |
| GET | /kb（现有，不改） | /api 组 feature:read GET 门 + scopeProjectList | 200 聚合 | VALIDATION_INVALID_PARAM（project_id）/ INTERNAL_ERROR | — |
| GET | /repos/:id/kb（现有，不改） | 同上读门 | 200 docs | REPO_NOT_FOUND | — |
| POST | /repos/:id/kb（现有；守卫 entity:write → requireProject kb:write） | kb:write | 200 重生成后 docs | REPO_NOT_FOUND / UPSTREAM_UNAVAILABLE | repo.sense（现有） |
| PUT | /repos/:id/kb/:kind（**新**，upsert：编辑或补建缺失 kind） | kb:write | 200 doc | VALIDATION_INVALID_PARAM（kind 越域/FILE_INDEX/空 content）/ REPO_NOT_FOUND / INTERNAL_ERROR | repo.kb.update |
| DELETE | /repos/:id/kb/:kind（**新**） | kb:write | 200（删除确认信封，风格从项目惯例） | REPO_NOT_FOUND / KB_NOT_FOUND | repo.kb.delete |

kind 域固定 README/SUMMARY/ARCHITECTURE/FILE_INDEX（kb_docs 表既有约束）。

### 6.3 错误码结论：零新码

KB_NOT_FOUND（codes.go:58）、REPO_NOT_FOUND（47）、VALIDATION_INVALID_*（32-34）、UPSTREAM_UNAVAILABLE、INTERNAL_ERROR 全部已注册——注册表维持 50 码，lint-error-codes 门禁四查零增量（含 Go+web 注释禁汉字）。

## 7. 测试计划

**Go 单测/集成**

- internal/store/rbac_v2_test.go：新增 TestKBWriteDomain（参照 TestMaterialWriteDomain）：seed 断言 §5.1 七角色值 + overlay owner/maintainer 经 widen-only 放行；TestSeedDevReadonlyByDefault 扩 kb:write=false 断言。
- internal/store/menu_seed_ia_test.go：seed 期望表加 general 行；若有用例断言分组桶数量/顺序，随 settings.general+1 同步（实施时核对 48-55 行期望表）。
- internal/server：新增 kb 管理集成测试（PUT upsert/编辑、DELETE、FILE_INDEX 编辑拒、POST 守卫切换后 dev 403 / owner overlay 200），参照 kb_aggregate_test.go 的 designReq 范式。
- errcode：无新码，errcode 完整性测试与门禁计数不变。

**e2e（新增/改写）**

| spec | 改动 |
| --- | --- |
| i18n.spec.ts | 改写：三处 `aside select.w-20` 及 aria-label 定位迁至 /settings/general 页内（class 形态保持）；EN 整页抽查用例前置语言切换步骤同步；新增 menu.general 双语断言 |
| apis.spec.ts | 新增：AC-B1 空态三入口（零分组态导入可达）、AC-B2/B3 dryRun 预览→确认→自动建组落库链路（三格式至少一例实测上传）；现有 6 例语义保持 |
| knowledge-base.spec.ts | 新增：管理态编辑 README/补建缺失 SUMMARY/删除/重生成确认流；dev 只读按钮禁用；FILE_INDEX 无编辑入口 |
| rbac.spec.ts | 新增：dev 触发重生成 403（kb:write=false）；owner 项目内放行；Org 矩阵页出现 kb:write 动作标签（zh/en 各一） |

## 8. 风险与命名注意事项

- **命名红线**：SCV 调研（docs/investigation/2026-11-13-…product-investigation.md 第 17 条）规定 SCV「结构图/代码档案」域**禁用「知识库」一词**。本规格对象是既有 RAG 知识库（/knowledge-base 页），使用「知识库」合法；但新增 i18n 键一律收在 `kb.*` 命名空间，SCV 相关文案（未来落地）不得复用 kb.* 键或「知识库」字样，防止两域混淆。
- **收窄发布说明**：POST /repos/:id/kb 守卫切换使 development 失去重生成能力（entity:write=true 不再覆盖此端点）——与 sidebar IA D4 物料收窄同型，发布说明必须标注。
- **注释语言**：随行 Go/web 代码注释必须英文（lint-error-codes 门禁禁汉字注释）；本规格文档本身为中文，不受此限。
- i18n 双侧键集零差：general.*、menu.general、kb.*、apis.* 新键 zh/en 同步提交，禁止页面裸文案。
- e2e 无 data-testid 约定：所有新断言用 role+文本+CSS；语言 select 保持 select.w-20 形态是 i18n.spec 改写的减震器，勿顺手改样式。
- menu_registry 新行靠既有 ON CONFLICT upsert 收敛存量库，无需独立迁移；重复启动无副作用。
- dryRun 预览与确认导入间文件内容理论上可变——现状单弹窗内完成两步，风险可忽略，不设防。

## 9. 非目标（本批明确不做）

- SCV 结构图/代码档案（独立产品线，见调研文档；其 P0 消费者是编码 agent 与 /mcp 工具面）。
- 语言扩展：仅 zh-CN/en-US，不加第三语言，也不做 i18n 框架改造。
- 通用 tab 的主题切换/时区/通知等其他偏好项（结构留白，按需后补）。
- API 页写权限模型变更：不引入 api:write，写侧维持 entity:write（含 knot 写路由）。
- 知识库全文搜索后端化/向量检索：维持现有客户端过滤。
- knot 导入格式扩展（三格式之外）与 knot 引擎本身的任何改动。
- Chat 入口归属调整（sidebar IA P2 已评估：维持独立）。

## 10. 待决问题

1. overlay 是否同时放 owner+maintainer（本规格建议都放；若感知流水线成本敏感，可降级为先 owner）。
2. PUT/DELETE 审计事件名（建议 repo.kb.update / repo.kb.delete，与 repo.sense 并列）是否需要独立审计筛选位。
3. 通用 tab 是否后续承接「默认着陆页/默认项目」偏好（本批不做，仅留结构）。
