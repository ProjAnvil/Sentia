# Sidebar 信息架构重构规格（Sidebar IA Restructure Spec）

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-12 |
| 状态 | Fully Implemented 2026-11-12（P0+P1+P2+测试补强；§9 P2 勾稽与 §14 销项已于收口任务 T9 写回） |
| 关联 | RBAC v2（菜单注册表/项目叠加）、i18n spec（menu.* 键）、物料关联体系 v2（系统需求实体）、daisyUI 采用 spec（drawer 已建）、错误码体系（新端点须注册码） |
| 诉求来源 | 用户 9 点：设计归组/去仪表盘菜单/主菜单重排+图标+抽屉缩进/流水线入系统需求/物料管理提升+新角色/AI 设置/业界 sidebar 调研/i18n/项目与语言切换器移位 |
| 调研来源 | PM（IA 映射/角色/缺口/分期，实读路由+menu_registry+role_matrix）× UIUX（GitLab/shadcn 等业界模式/图标库选型/红线核查） |

## 1. 决策记录（调研裁定）

- D1 **系统需求 = 新页面**（采 PM）：SystemRequirement（feature×repo 需求单元）是既有实体，apis 是 repo 级 API 清单，语义不同。apis 并入设计管理作子菜单 4（API 契约=设计产物）。用户清单中的「系统需求」不是 apis 改名。
- D2 **dashboard 菜单删除**：`/` 保留 Dashboard.vue 作主页；nav 首链接断言（navigation.spec nav a 第一个='/'）随 P0 授权同步改写；点 logo 回 `/`（aria-label="Sentia 首页"）。
- D3 **Chat 保留主菜单**（用户未提删除；chat:use 全角色）。P2 评估归入知识库 tab。
- D4 **物料管理收窄即用户意图**：新 action `material:write` 仅 admin+新角色 `project_admin`；dev 现经 entity:write 可写 repos/databases 的行为收窄——发布说明标注。
- D5 **图标零依赖**：手工内联 svg 子集（~25 个，lucide 命名/path 对齐），本地 `web/src/ui/Icon.vue` + `icons.ts` 注册表；未来可无痛切 `lucide-vue-next`。
- D6 **用户区下沉 sidebar footer**（头像+名+登出）；header 保留 `span.font-semibold` 标题 + LLM/AI 入口。auth.spec header 用户名断言同步改。
- D7 **子菜单手风琴**（非 hover flyout）；rail 态子菜单临时 flyout。
- D8 **语言切换保留 `<select class="w-20">` 形态**移至 aside footer；i18n.spec 定位前缀 `header`→`aside` 同步改。
- D9 **接口管理（apis）并入设计管理子菜单**（用户确认项）：API 契约=repo 级设计产物，与缓存/数据库/枚举设计同构（同带 feature 挂靠的 repo 级清单）。图标 `braces`。
- D10 **缺陷管理为新功能**（菜单+页面+后端实体），研发流程组内、测试用例之后发布规划之前；图标 `bug`；见 §11。
- D11 **菜单可见性管理采勾选矩阵**（deny-only 收窄），不采拖拽：拖拽换序/换层与 D5 冻结的「菜单结构由 seed 管理」冲突（产品结构非租户配置），且原生 DnD 无触屏/键盘、引包 ~40KB 得不偿失。降级路径：若未来需开放排序，用「上移/下移」按钮。见 §12。
- D12 **可见性模型 deny-only**：`visible = derived(required_action) && !hidden(role, menu)`；管理员界面只收窄不放宽（放宽须去「角色×动作矩阵」），杜绝「菜单可见但 API 403」。admin 对「组织与权限」入口锁定不可隐藏；won't_fix 终态仅 admin 可重开；流水线自动建缺陷默认严重度 major。

## 2. 菜单最终结构

```
顶部区(h-14): [Sentia logo→/] [项目切换 dropdown(aria-label 全局项目范围)] [collapse 按钮 ≥lg]
nav aria-label="主导航":
  分组「研发流程」:
    版本规划 /sprints        (原 sprints 更名; en: Sprints)
    业务需求 /features       (原 features 更名; en: Features)
    系统需求 /system-requirements   (新页 P1; P0 期该菜单暂指 /features?view=sysreq 或隐藏)
    测试用例 /test-cases
    发布规划 /releases       (en: Releases)
  设计管理 (手风琴, drafting-compass):
    API 接口 /apis           (braces)
    缓存设计 /redis-keys     (database-zap)
    数据库设计 /database-designs (database)
    枚举设计 /enum-designs   (list-tree)
  知识库 /knowledge-base     (book-open; 新页 P1)
  物料管理 (boxes; v-if admin|project_admin):
    项目 /settings/projects→/materials/projects   (folder-kanban)
    代码库 →/materials/repos                      (git-branch)
    数据库 →/materials/databases                  (server)
  Chatbot /chat              (message-square; 无权限置灰现状保留)
底部固定区(border-t): 设置 /settings (settings) · 语言 select.w-20 (languages) · 用户行(circle-user-round+log-out)
```

- 图标全集见调研映射表（lucide 名：milestone/clipboard-list/braces→系统需求改 `layers`/flask-conical/rocket/workflow/drafting-compass/database-zap/database/list-tree/book-open/boxes/folder-kanban/git-branch/server/message-square/settings/languages/circle-user-round/log-out/panel-left-close/open/hexagon）。
- 系统需求图标裁定 `layers`（UIUX 表中 braces 归 apis）。

## 3. 后端增量

- **menu_registry schema**：`Group` 扩展（main/main.design/main.materials/settings/settings.ai）或加 `parent_key`；`SeedMenuRegistryOnly` 幂等迁移；dashboard 行 `enabled=false`；pipelines 行 P1 期迁至 system-requirements 附属（P0 保留）。
- **RBAC**：新角色 `project_admin`（中文名「项目管理」）+ 新 action `material:write`；seed：admin/project_admin true，其余 false；projects/repos/databases 三菜单行 `required_action=material:write, scope=global`；`groups_` 增 project_admin 内置组；服务端写校验点从 org:write/entity:write 切 material:write。
- **系统需求全局端点**（P1）：`GET /system-requirements?project_id=`（Join feature/repo；列：Feature 标题/Repo/SR 标题/来源条目/分片版本数/在跑 pipeline 数）；错误走 errcode（`VALIDATION_INVALID_PARAM` 等）。
- **设置分区**：settings 组重组为 `settings.ai`（llm/plugins/templates）与「组织与环境」（probes/org/audit）；SECTION_PATHS 移除三物料分区；旧路由 `/settings/{projects,repos,databases}` redirect 至 `/materials/*`。

## 4. 执行流水线嵌入（P1，采 PM 方案 1）

- FeatureDetail 新增「执行 Executions」tab（该 feature 全部 pipeline：分支/阶段/状态；复用 PipelineDetail 轮询）；系统需求列表页「执行中」筛选视图。
- `/pipelines` redirect `/system-requirements?view=executions`；`/pipelines/new` 保留（入口移执行 tab）；`/pipelines/:id` 详情路由保留（深链不破）。

## 5. 新页面 MVP（P1）

- **系统需求**：DataTable（Feature/Repo/SR 标题/来源/版本数/在跑数）；行点击→FeatureDetail sysreq 锚点；空态引导「在业务需求详情中拆分系统需求」。
- **知识库**：按 repo 分组四件套（README/SUMMARY/ARCHITECTURE/FILE_INDEX，聚合现有 `GET /repos/:id/kb`）；md 渲染（复用 Shiki/或轻量 md）；空态「对代码库执行感知索引」。搜索/跨库聚合 P2。

## 6. Sidebar 交互（采业界共性）

- ≥lg：w-56 展开 ⇄ w-16 rail（仅图标+tooltip+sr-only 文本）；localStorage `sentia_sidebar_collapsed` 持久化；Ctrl/Cmd+B 快捷键（输入框聚焦不劫持）；`prefers-reduced-motion` 瞬时过渡。
- <lg：现有 overlay 抽屉机制原样（checkbox/route 收起/同路由点击收起不变）。
- 手风琴展开态持久化；子项 active 父级自动展开；分组标签 `li.menu-title`（非链接，不扰 nav a 顺序断言——除已授权的 dashboard 删除项）。

## 7. e2e 红线（授权改写清单）

| spec | 改动 | 保形 |
| --- | --- | --- |
| navigation | 菜单文案断言随更名改（迭代→版本规划等）；nav 首链接断言删（dashboard 菜单移除，D2） | nav aria-label/`<a>` 形态/label[for=nav-drawer]/header span.font-semibold 不动 |
| rbac | 项目切换器定位 `header` 前缀去除 | aria-label=全局项目范围 + role=button 结构保留 |
| i18n | 语言 select 定位 `header`→`aside` | select.w-20 + aria-label 双语逻辑不动 |
| auth | header containsText 用户名 → getByText | header 元素与标题 span 保留 |
| i18n 新增 | menu.* 新键（知识库/物料管理/分组名/版本规划等）zh+en 双侧 | menuLabel 单源机制不动 |

## 8. 模板 md 编辑器（P1，AI 设置内）

Templates.vue 左右分栏：左 md 源码编辑、右实时预览；保存即新版本（复用 version/is_default/Rollout）；五 kind 变量占位符清单展示；diff 对比上一版；只读角色仅预览。权限沿用 `entity:write`。

## 9. 分期与验收

- **P0（纯重组）**：registry schema+迁移、Layout 二级渲染+图标+collapse rail+底部区、dashboard 下线、更名×3、apis/设计归组、物料管理提升+material:write+project_admin、路由 redirect、i18n、e2e 四 spec 同步。验收：旧深链全 redirect；project_admin/dev 菜单矩阵符合；全量 e2e 绿。
- **P1（新页面）**：系统需求页+全局端点、Feature 执行 tab+/pipelines redirect、知识库页、模板编辑器、缺陷管理（§11）、菜单可见性管理（§12）。验收：SR 列表与 FeatureDetail sysreq 数据一致；执行 tab 与 PipelineDetail 行为等价；kb 两态；defect e2e 五例；菜单可见性默认零变更；错误码注册。
  - 验收对照（2026-11-12 收口实测，全落）：SR 列表/空态引导/执行中筛选/行点击 → `?tab=sysreq` 深链（web/e2e/system-requirements.spec.ts）；执行 tab 复用 PipelineDetail 的 stage 语义与 5s 轮询契约（web/src/ui/pipelineStage.ts 原样抽出）+ fid watch 同组件换 feature 即时重取；知识库空态/数据态两态（web/e2e/knowledge-base.spec.ts）；defect e2e 五例（web/e2e/defect.spec.ts：创建/流转/NotFound 深链/无 defect:write 禁用+403/menus 含 defects）；菜单可见性默认零变更（rbac.spec 空覆盖表全过）+ 防呆拒 admin/未知 key/未知角色（menuvis_test.go）；错误码 DEFECT_NOT_FOUND/DEFECT_STATE_INVALID 已注册（48→50，词典/门禁同步）。
- **P2**：知识库搜索/跨库聚合、Chat 归属评估、主页承载项目概览改版。
  - P2 勾稽（2026-11-12 收口写回）：**知识库搜索/跨库聚合=已实现（客户端方案）**——KnowledgeBase.vue 对 GET /kb 聚合做仓库名/doc kind/doc 内容三路 case-insensitive 过滤（useDebouncedSearch 防抖+竞态守卫；空关键词即全量跨库视图），e2e knowledge-base.spec 覆盖两态+搜索。**Chat 归属=评估结论：维持主菜单独立入口**——问答是独立心智（对话式取用全库上下文，非浏览式查档），并入知识库 tab 化收益低；chat:use 不足的置灰策略已表达权限语义，不再改版。**主页改版=不另立项**——现 Dashboard 已承载项目/北极星指标概览，深度改版随 M2 gate 待办区随行评估。

## 11. 缺陷管理（D10，P1）

- **菜单/seed**：`{Key:'defects', Group:研发流程, Sort: test-cases 与 releases 之间, RequiredAction:'feature:read', Scope:'project'}`——全员可见，不触 rbac.spec not.toContain 断言。图标 `bug`。
- **列表页**（DataTable 范式）：列=标题(点进详情)/严重度/状态/来源/关联功能/代码库；筛选=状态/严重度/关联 feature；搜索自带。严重度 badge：blocker=`badge-error`、major=`badge-warning`、minor=`badge-info`；状态：open=ghost/in_progress=info/fixed=warning/verified=success/won't_fix=neutral。labels.ts 新增 `defectSeverity*/defectStatus*`（同 testResult* 范式）。新建按钮挂新 action `defect:write`（seed：testing/development/admin=true）。
- **详情页**：独立路由 `/defects/:id`（贴 FeatureDetail 四态+breadcrumbs+header card）；关联 chip（feature/repo/pipeline run/test case，jump.js 跳转）；字段编辑走 AppModal。
- **状态机**：open→in_progress→fixed→verified；fixed→open（打回）；any→won't_fix（终态，admin 可重开）。流转按钮组（同 PipelineDetail act 范式）；非法流转服务端拒。状态历史=简单列表（badge+操作人+相对时间，不用 timeline），数据源 `GET /defects/:id/events`。
- **MVP/P1 切分**：MVP 手动创建（标题*/严重度*/状态/来源=手动/feature_id/repo/描述/复现步骤三段——字段对齐 TestCase）；P1 流水线测试 fail 自动建缺陷（去重键 `(pipeline_run_id, test_case_id)` upsert；verified 遇同 case 新 fail 自动重开）。
- **后端**：`defects` 表 + defect_events；API CRUD+events；errcode 注册 `DEFECT_NOT_FOUND`/`DEFECT_STATE_INVALID`（48→50 码，词典/门禁同步）。
- **i18n/e2e**：`menu.defects`（缺陷管理/Defects）+ `defect.*` 全套双语；defect.spec.ts：创建/完整流转/NotFound 深链/无 defect:write 禁用+403/menus 含 defects。

## 12. 菜单可见性管理（D11/D12，P1，Org.vue 第三 tab）

- **交互**：勾选矩阵（行=菜单项按分组缩进+key、列=角色、cell=checkbox），与现有「角色×动作矩阵」同 tab 组（人员|角色×动作矩阵|菜单可见性）。三态语义：派生可见未覆盖→可取消（写 hidden）；已覆盖隐藏→可勾回（DELETE）；派生不可见→disabled+title 引导去矩阵页。分组头行 `bg-base-200/50` colspan。
- **保存**：逐 cell 脏操作（PUT/DELETE `/menu-visibility`），toast+失败回滚；「恢复全部默认」按钮+confirmDialog。审计 `menuvis.update`。
- **后端**：新表 `menu_visibility(role, menu_key, hidden)` deny-only；VisibleMenus 追加 `&& !IsMenuHidden(role,key)`（admin 豁免）；`GET/PUT/DELETE /menu-visibility`（matrix:write）。表空=现状 100% 兼容。
- **防呆**：admin×org 菜单锁定不可隐藏（防自锁）。
- **e2e**：现有 rbac.spec 建立在空覆盖表上默认全过；新增：隐藏→重登→/api/menus 不含 key+深链重定向。
- **红线**：MenuRegistry 禁止加 allowed 字段（RBAC v2 DR1 双权限源）。

## 13. 风险

- dev 物料写权限收窄（D4，发布说明）。
- menu_registry 迁移幂等（SeedMenuRegistryOnly 已有机制复用）。
- i18n backfill 二次迁移保持幂等。
- collapse rail 与 <lg 抽屉是两套机制，不得共用 checkbox。
- errcode 注册表扩容（48→50）须同步 zh/en 词典、errcode_test 完整性清单与门禁计数。

## 14. 实施偏差与遗留（2026-11-12 收口写回）

落地与 §1-§12 的偏差（均为实现裁定或有意降级，非功能缺失）：

1. **rail 态子菜单 flyout（已按 D7 原案实现，原「降级 P2」注记作废）**：rail 态设计管理/物料管理组为 daisyUI `dropdown dropdown-hover dropdown-end dropdown-right` 纯 CSS flyout（hover/focus-within 开合；Esc/子项点击经 blur 收起；面板带 menu-title 头、`max-h-72 overflow-y-auto` 对齐项目切换器）；触发器带 `aria-expanded`/`aria-controls`（T9 收口——JS 仅镜像 hover/focus 态供 ARIA 读取，开合本体仍纯 CSS）。全栏态保持 details 手风琴（§6）。
2. **Pipelines.vue 删除**：列表页组件整体删除（非仅下线入口），`/pipelines` redirect `/system-requirements?view=executions`；stage-dot/状态着色帮助函数原样抽出 `web/src/ui/pipelineStage.ts` 供两处复用。`/pipelines/new`、`/pipelines/:id` 深链保留。
3. **pipelines 菜单行 enabled=false**：menu_registry 行保留但停用（回滚=翻回 enabled），未按 §3 迁为 system-requirements 附属行。
4. **running 计数收敛后端语义**：「在跑数」由后端 SQL 子查询产出（`running_pipelines` 计数字段），`view=executions` 亦服务端过滤（只留 running>0 分片），前端不拼装。
5. **feature_id=0 的缺陷项目不可见（已清偿）**：创建端已强制 `feature_id > 0`（VALIDATION_INVALID_PARAM 拒绝，defects.go「a defect must be born attached to a real feature」），存量孤儿随级联（见 6）出清——feature_id=0 路径不复存在。
6. **孤儿策略（已裁定并落地）**：feature 删除级联清理其 defects+defect_events（events 经 defect-id 子查询先删；缺陷无宿主 feature 即无存立价值）；**test_cases 有意保留**——历史执行证据的存续价值高于宿主 feature（entities.go DeleteFeature 注释为 ledger 裁定原文）。
7. **Templates 页 i18n 债（已偿，T3）**：模板编辑器页已接入 vue-i18n（useI18n+t()，键入 tpl.* 词典），非本 spec 范围的遗留不再存在。
8. **main.kb 新组值**：知识库非 §2 图中的「组间平级独立项」渲染，而是新 group 值 `main.kb`（registry 单行 bucket），Layout 按桶序渲染为单链接项—— avoids 与 flow/design 组 sort 互相干扰。
9. **GET /menu-visibility 读门=登录即可**（与 GET /matrix 一致）：§12 未写读门，落地取「读开放、写 matrix:write」，与矩阵页同约定；前端 tab 仍以 matrix:write 控操作面。
10. **知识库文档渲染（已实现，T5）**：§5「md 渲染（复用 Shiki/或轻量 md）」落地为自研 `web/src/ui/markdown.ts` renderMarkdown（escape-first XSS-safe，零新依赖，代码围栏转 pre/code 白空格保留）+ `.md-body` 全局排版；P2 搜索/跨库聚合同步落地（客户端过滤，见 §9 P2 勾稽）——原「pre 白文本暂代+md 随 P2 评估」注记作废。
11. **缺陷自动联动（已实现，T1）**：§11「P1 流水线测试 fail 自动建缺陷」已落地——`UpsertAutoDefect` 按 `(pipeline_run_id, test_case_id)` 去重 upsert（open/in_progress/fixed 吸收重复 fail；verified 遇同 case 新 fail 自动重开；wont_fix 终态不受机器流转），defaults major，defects_auto_test 全语义覆盖。
12. **弃 Layout 全局深链守卫**：菜单可见性为导航级可见性而非页面访问控制（B2 只读浏览策略）——深链重定向沿用 Settings.vue 既有机制，不加全局路由守卫。
13. **T9 收口顺修（2026-11-12）**：i18n settingLabel 点号键修复（两字典 setting 节点号键改嵌套对象，`tKey('setting','llm.base')` 的 vue-i18n 点分路径可达，labels.spec 锚定改为修复后行为）；flyout 触发器与项目切换器补 `aria-expanded`/`aria-controls`；KnowledgeBase `watch(repos)→search.refresh()` 对齐 DataTable 数据源刷新再过滤模式（均已并入上文对应条目）。
