# 组内多角色看板（Kanban）产品规格

日期：2026-11-19 ｜ 状态：Draft ｜ 作者：PM
## 2026-12-13 更新：角色阶段看板

以下规则替代原稿中的视角、卡片与列定义。看板只读，详细工作流节点和文档状态留在详情中。`GET /api/kanban` 在项目权限过滤后按阶段归类，每列最多展示 200 张卡。

| 视角 | 卡片及阶段 | “只看我的” |
| --- | --- | --- |
| 产品 `pm` | 每项产品需求一张卡，显示已交付数/总数。未启动→开发→测试→环境验收→发布完成。B7 登记环境后进入环境验收，通过后标注待发布 | 需求创建人 |
| 研发 `dev` | 每项系统需求独立展示：设计→开发→已完成。最新流水线成功或人工确认交付才算完成，重新派发后重新计算 | 系统需求负责人 |
| 测试 `qa` | 已交付系统需求：待测试→测试中→待回归→已通过。已修复缺陷待回归；有用例且全部通过、没有关联的未关闭缺陷才算通过 | 最新工作流 B6 负责人 |
| 测试 `qa&defects=1` | 缺陷：待处理→修复中→待验证→已关闭 | 报告人或负责人 |
| 运维 `ops` | 发布单：发布准备→待发布→发布中→已发布。通知异常只显示标签，归档或 CI 回调都不能确认生产上线 | 关联需求创建人 |

已交付的服务可以单独开始测试；全部系统需求交付后，产品需求才进入测试。B7 重跑须重新提交环境。B8 审批完成后由运维分别确认开始发布和完成上线。阶段划分参考 [Azure Boards 看板列设计](https://learn.microsoft.com/azure/devops/boards/boards/add-columns?view=azure-devops)。

管理员可见全部四个视角，`operations` 组可见运维视角，其他组可见范围不变。点击发布卡打开对应版本详情。

## 2026-11-19 原始草案

---

## §1 目标与非目标

### 1.1 目标
1. 新页面 `Kanban` 挂在侧栏旗舰区（`main.flagship`，chat + workflows 之后，`internal/store/store.go:564-565`）。
2. 三个看板视图（view）：PM（业务需求 BR）、Dev（系统需求 SR）、QA（缺陷 DF），列 = 各自生命周期阶段。
3. 视角 = 用户所在组（group）；范围 = 当前选中 project（顶栏项目切换器，`web/src/stores/project.ts`）。
4. 每张卡片可点击，跳到嵌套 key 路由详情页（`/projects/:pkey/features/:fkey` 等，`web/src/router.ts:17-19`）。
5. 顶部 checkbox「只看分配给我的」（`mine`），多角色用户可在可见看板间切换（tabs）。

### 1.2 非目标（本版不做）
- 拖拽移列 / 看板上直接改状态（状态流转仍走各详情页既有端点；看板为只读投影视图）。
- WIP 限制、泳道、跨项目聚合、卡片筛选器（severity 之外的）。
- 写操作与通知。

### 1.3 「当前版本」范围调研结论与取舍
- **事实**：`Release` 是 per-feature 的发布记录（`FeatureID`，`internal/model/types.go:456-470`），不是聚合"当前版本"的容器；`Sprint` 是 project 级迭代（`types.go:444-454`），`Feature.IterationID` 引用它（`types.go:433`），但**没有** `is_current`/current 语义承载。
- **取舍**：MVP 范围 = 当前选中 project 全量（`?project_id=` 走 DR4 语义，`internal/server/server.go:260-262`）。Sprint 过滤（`Feature.IterationID = ?`）列为 P1，不在本 spec 定稿。
- 覆盖侧栏"全部项目"（project_id=0）时看板仍可用，卡片 pkey 各自解析。

---

## §2 三个看板的列定义（状态映射表）

### 2.1 PM 看板（数据源：`requirements` → `features` → 生效 `workflow_runs`）

卡片 = Requirement（key `BR0001…`）。列由「该 BR 所属 Feature 的生效 run」推导。
**生效 run 判定**（同 feature 多 run 时）：取 `branch_of = 0`（trunk，`types.go:556`）的最新 run；若 trunk 已终态（done/rejected）且存在更新的活跃 branch run，则取最新活跃 run。卡片附 `run_key`、`run_status` 徽标。

| 列 id | 列名 | 数据源字段 → 列判定 |
|---|---|---|
| `no_run` | 未启动 | Feature 无任何 `workflow_runs` 行（`ListRuns` 空集，`internal/store/workflow.go:142-150`） |
| `B1` | 需求分析 | 生效 run `current_node='B1'`（标题/_gate 角色对照 `WorkflowSteps`，`types.go:754-763`；product gate） |
| `B2` | 系统解析 | `current_node='B2'`（development gate） |
| `B3` | 代码探查 | `current_node='B3'`（development gate） |
| `B4` | 生成 spec | `current_node='B4'`（architect gate；产物 = `specs` 表分片） |
| `B5` | 生成 plan | `current_node='B5'`（development gate；产物 = `plans` 表分片） |
| `B6` | 测试用例 | `current_node='B6'`（testing gate；产物 = `test_cases`，`types.go:317-337`） |
| `B7` | 验收 | `current_node='B7'`（product gate） |
| `B8` | 发布文档 | `current_node='B8'`（operations gate；产物 = `releases`） |
| `done` | 已完成 | 生效 run `status='done'` |
| `blocked` | 驳回/暂停/失败 | 生效 run `status ∈ {rejected, paused, failed}`（`types.go:554`；`waiting_gate` 不单列，作为 B* 列上的徽标） |

列内卡片排序：`workflow_runs.updated_at DESC`。B* 列卡片显示副标签：`waiting_gate`→「待评审」、`running`→「进行中」。

### 2.2 Dev 看板（数据源：`system_requirements` + `specs`/`plans`/`agent_pipelines` 分片关联）

卡片 = SystemRequirement（key `SR0001…`）。分片关联（material-linkage §9.4）：`specs.system_requirement_id` / `plans.system_requirement_id`（DDL `internal/store/store.go:210-224`，索引 `store.go:251-253`）、`agent_pipelines.system_requirement_id`（`types.go:800`，0 = legacy 全量 spec）。B5 按 SR 一 plan（`internal/workflow/engine.go:930-963`）。
列判定基于 `ListSystemRequirementsGlobal` 既有投影（`internal/store/system_requirements.go:116-145`），需新增 `plan_version_count` 子查询（与 `spec_version_count` 同型，`system_requirements.go:121`）。

| 列 id | 列名 | 数据源字段 → 列判定 |
|---|---|---|
| `no_spec` | 未生成 spec | `spec_version_count = 0`（`SysReqListItem`，`system_requirements.go:88`） |
| `spec` | spec 已生成 | `spec_version_count > 0 AND plan_version_count = 0` |
| `plan` | plan 已生成 | `plan_version_count > 0` 且无 pipeline 或 `latest_pipeline_id = 0`（`system_requirements.go:124`） |
| `implementing` | 实现中 | 最新 pipeline `status ∈ {queued, dispatching, coding, testing, reporting}`（状态域 `types.go:810-811`；运行集 = `pipelineRunningStatuses` `internal/store/agent.go:16` **加 queued**——注意 `running_pipelines` 计数不含 queued，看板判定用 `latest_pipeline_status`） |
| `waiting_review` | 待评审 | 最新 pipeline `status = 'waiting_review'` |
| `success` | 已完成 | 最新 pipeline `status = 'success'` |
| `failed` | 失败/已取消 | 最新 pipeline `status ∈ {failed, paused, cancelled, rejected}` |

卡片副信息：`repo_name`（`system_requirements.go:83`）、assignee。列内排序：`latest spec/plan created_at` 与 `system_requirements.updated_at` 取最新者 DESC。

### 2.3 QA 看板（数据源：`defects`）

卡片 = Defect（key `DF0001…`）。列 = `Defect.Status` 一一映射（`DefectStatuses`，`internal/model/types.go:691`；状态机 `defectTransitions` `types.go:700-710`）。

| 列 id | 列名 | 数据源字段 → 列判定 |
|---|---|---|
| `open` | 待处理 | `status = 'open'` |
| `in_progress` | 修复中 | `status = 'in_progress'` |
| `fixed` | 待验证 | `status = 'fixed'` |
| `verified` | 已验证 | `status = 'verified'` |
| `rejected` | 已拒绝（退回） | `status = 'rejected'`（**非终态**：开发拒单，`rejected → {open, wont_fix}`，`types.go:709`；卡片展示 `reject_reason` 摘要） |
| `wont_fix` | 不修复（终态） | `status = 'wont_fix'`（终态；reopen 仅 admin，`internal/server/defects.go:201-203`） |

卡片副信息：severity（blocker/major/minor，`types.go:348`）、assignee。列内排序：`updated_at DESC`。

---

## §3 API 设计

### 3.1 取舍与定稿
- 备选 A：单端点 `GET /api/kanban?view=pm|dev|qa&mine=bool`（+ `?project_id=` 走既有 scope）。
- 备选 B：三端点 `/kanban/pm` `/kanban/dev` `/kanban/qa`。
- **定稿 A（单端点）**。理由：三视图响应同构（columns+cards），view 校验集中一处；前端切 tab 只改 query，与 `/system-requirements?view=all|executions` 先例一致（`web/src/views/SystemRequirements.vue:86-108`）；三端点徒增路由与权限样板。B 的"按视图独立演进"优势目前用不上。

### 3.2 端点定义
```
GET /api/kanban?view=pm|dev|qa&mine=true|false[&project_id=N]
权限：feature:read（与 /defects、/runs 列表一致，defects.go:3-4）
```
- `view` 缺省 = 按用户组推导的默认视图（§5.2）；非法值 → `VALIDATION_INVALID_PARAM`（400，`errcode/codes.go:207`；实施时核实，非 409）。
- 无对应角色而请求该 view → `PERM_DENIED`（403）。
- 项目范围：复用 `scopeProjectList`（DR4：非 sysadmin 收窄到成员项目并集，`server.go:260-262`）。
- 分页：**不做分页**（看板语义），单视图卡片总量按 `PageQuery.Size` 上限 200 截断（`internal/store/entities.go:209-242`），超出时响应带 `truncated: true`。取舍理由：当前数据量级小；分页看板破坏列完整性。

### 3.3 响应结构（信封由 `apiEnvelopeMiddleware` 统一包裹为 `{code,message,data,request_id}`，`internal/server/envelope.go:48-96`）
```json
{
  "view": "dev",
  "mine": false,
  "truncated": false,
  "columns": [{ "id": "no_spec", "title": "未生成 spec" }],
  "cards": [{
    "key": "SR0003",            // 卡片主键（BR/SR/DF）
    "id": 42,                   // 数字 id（前端 entityKeys 已缓存 key，直供路由）
    "title": "转账限额校验 @ payment",
    "column_id": "implementing",
    "route": "/projects/P0001/features/F0007",   // 见 3.4
    "assignee_id": 6, "assignee": "王开发",
    "updated_at": "2026-11-19T08:00:00Z",
    "meta": { "feature_key": "F0007", "feature_title": "行内转账限额管理",
              "repo_name": "payment", "badge": "running" }
  }]
}
```
`meta.badge`：PM 视图为 run_status；Dev 视图为 latest_pipeline_status；QA 视图为 severity。

### 3.4 卡片跳转路由（后端下发完整 route，前端不做二次解析）
| 视图 | 路由模板 | 依据 |
|---|---|---|
| pm | `/projects/{pkey}/features/{fkey}` | FeatureDetail，`web/src/router.ts:17` |
| dev | `/projects/{pkey}/features/{fkey}?tab=requirements`（落在 FeatureDetail 系统需求区；P0 无独立 SR 详情路由） | `router.ts:17`；SR key 附在 `meta.sr_key` |
| qa | `/projects/{pkey}/defects/{dkey}` | DefectDetail，`router.ts:18` |

后端 JOIN `projects.key` / `features.key` 生成；`_` 前端已有 `featureUrl/defectUrl`（`web/src/ui/entityKeys.ts:260-278`）兜底，双保险。
Dev 卡片 P0 跳 FeatureDetail 是取舍：SR 无独立详情页（SR 编辑在 FeatureDetail 内，`router.ts:21-26` 均为列表页）。**OPEN QUESTION Q3**：是否为 SR 建 `/projects/:pkey/features/:fkey/srs/:skey` 详情路由。

---

## §4 「我的」过滤语义（`mine=true`）

| 视图 | 过滤条件 | 依据与说明 |
|---|---|---|
| pm | `features.created_by = 当前用户 name` | Requirement **没有** CreatedBy（`types.go:488-499` 已核实）。备选：`workflow_runs.created_by`。**定稿 Feature.CreatedBy**（`types.go:434`）：语义 = "谁提的这个需求"，且能覆盖未启动 run 的卡片；run.created_by 更像"谁启动的流程"（可能是 admin 代启）。副作用：name 是字符串（历史设计），匹配规则 = 与 `u.Name` 全等，重名/改名会漏——**OPEN QUESTION Q1** |
| dev | `system_requirements.assignee_id = 当前用户 id` | `types.go:538`；与 `/implementation` 页过滤完全一致（`server.go:4673-4680`） |
| qa | `defects.created_by = u.Name OR defects.assignee_id = u.ID` | 用户原话是"自己提出的缺陷"（`Defect.CreatedBy`，`types.go:361`，name 字符串）；补 OR `AssigneeID`（`types.go:359`，user id）因为 rejected 卡片流转语义是"退回注册人"，而被指派的 QA 也要盯自己负责的卡 |

`mine` 只影响 cards，不影响 columns（空列仍渲染）。checkbox 状态同步进 URL query（`?mine=1`），刷新可恢复。

---

## §5 角色判定、看板可见性与切换

### 5.1 组 → 看板可见性（服务端判定，前端照 render）
组名即英文 key（`GroupDisplayMap`，`types.go:43-48`）；判定用 `groupOfUser` 先例（`server.go:4720-4731`，`/implementation` 用 architect 组同款）：

| 看板 | 可见组 | 理由 |
|---|---|---|
| pm | `product`，admin | prd:write 持有者 = product/admin（`store.go:411-412`）；组直判比权限位稳（prd:write 有 project overlay 变数） |
| dev | `development`、`architect`，admin | SR.assignee 主要是开发；architect 是 B4 gate 角色 + shard 全可见（`server.go:4673` seeAll 先例） |
| qa | `testing`、`development`，admin | defect:write = testing/development/admin（`store.go:426-427`） |

**建议采纳上表**；若想更收敛，qa 只给 `testing`（development 已有 dev 板）——**OPEN QUESTION Q2**。

### 5.2 切换交互：定稿 daisyUI `tabs tabs-boxed`，不用 alert
- 多角色用户在页面顶部用 tabs 切换；不建议告警框（alert 是提示语义，且 daisyUI tabs + URL query 有 `/system-requirements?view=` 先例，`SystemRequirements.vue:86-108`）。
- 默认 view：`User.ActiveGroup`（`types.go:21`）命中的看板；无命中取权限内第一个（pm→dev→qa）。
- 无对应角色的看板 **tab 隐藏**；仅一个可见时不渲染 tabs。前端组信息来自 `auth.groups`（`/auth/me`，`web/src/stores/auth.ts:81-82`），服务端做同一判定兜底（前端隐藏只是展示层，防直连 API）。
- 菜单入口注册：`menu_registry` 新增 `{key: "kanban", label: "Kanban", group: "main.flagship", scope: "project", required_action: "feature:read", sort: 3, enabled: true}`（seed 加一行，`store.go:561-624` 幂等 upsert，重启收敛）；前端 `MENU_PATHS.kanban = '/kanban'`、`MENU_ICONS.kanban = 'kanban'`（lucide kanban 图标，`web/src/views/Layout.vue:321-339`；FALLBACK 数组补 `{key:'kanban', sort:3}`）；路由 `{ path: 'kanban', component: Kanban.vue }`（`router.ts` Layout children）。可见性随 `required_action=feature:read` 全员可见，组差异在页内 tabs 体现（与 materials 只读可见先例同构，`auth.go:415-419`）。

---

## §6 边界与异常

| # | 场景 | 处理 |
|---|---|---|
| 1 | BR 所属 Feature 无 run | PM 列 `no_run`（未启动），不丢卡 |
| 2 | 同 Feature 多 run / branch run（`branch_of`，`types.go:556`） | §2.1 生效 run 规则：活跃优先、trunk 优先、否则最新；卡片 `meta.badge` 标 `branch` 来源 run_key |
| 3 | SR 无任何 spec 分片（B4 未跑 / 手工建 SR） | Dev 列 `no_spec` |
| 4 | SR 的 repo 被删除 | `ListSystemRequirementsGlobal` 是 `JOIN repos`（INNER，`system_requirements.go:129`），该 SR 不出现——与 /system-requirements 页行为一致，看板不改写 |
| 5 | `agent_pipelines.system_requirement_id = 0`（legacy 全量 spec pipeline） | 不归属任何 SR 卡片，Dev 看板不展示（无分片锚点）；P1 可在 PM 板 run 徽标侧体现 |
| 6 | wont_fix vs rejected 终态分列 | 严格两列（§2.3）：`rejected` 非终态可回 `open`；`wont_fix` 终态。列头加终态标记 |
| 7 | Defect.FeatureID=0 | 创建端已强制 >0（`defects.go:119-122`），防御性丢弃并记 audit 无需——直接不查入（WHERE feature_id>0） |
| 8 | `mine=1` 但 pm/qa 匹配的是 name 字符串 | 重名/改名漏卡；卡片上方提示"按创建人姓名匹配"，Q1 迁移后消除 |
| 9 | project_id=0（全部项目） | 正常返回；pkey 各自 JOIN 解析；卡片 route 可能跨不同 P key |
| 10 | 单列 >200 张 | 截断 + `truncated:true`，列头显示"仅显示最近 200" |
| 11 | 视图数据为空 | 列骨架照常渲染，卡片区空态文案（"当前项目暂无 BR/SR/DF"） |
| 12 | API 错误 | 沿用 errcode 信封 `{code,message,data:null,request_id}`（`envelope.go`）；401/403 走全局拦截 |

---

## §7 验收清单

1. 菜单：侧栏旗舰区渲染 Kanban（chat→workflows→kanban 顺序），`GET /menus` 返回新行；`menu_visibility` 隐藏某角色后入口消失（deny-only overlay，`auth.go:397-419`）。
2. PM 板：demo 种子（`internal/demo/demo.go:420-424`，run 停在 B1 gate）→ 卡片落「B1 需求分析」列且徽标「待评审」。
3. Dev 板：demo 分片（`demo.go:592-615`，SR+AssigneeID+冻结 spec）→ spec 列/plan 列判定正确；`mine=1` 时 dev 账号只见自己的 SR。
4. QA 板：手工造 open/fixed/rejected/wont_fix 各一 → 四列各一张，rejected 卡显示 reject_reason。
5. 卡片跳转：BR/SR 卡 → `/projects/P0001/features/F0007`；DF 卡 → `/projects/P0001/defects/DF0001`；浏览器回退不丢 `?view=&mine=`。
6. 角色切换：product 用户只见 PM tab；product+testing 双组用户见 PM/QA 两个 tab，默认落在 active_group 对应板；development 直连 `?view=pm` 得 403。
7. `mine` checkbox：三视图语义各自生效（§4 表）；URL 同步。
8. 信封：成功响应 `{"code":"OK","message":"ok","data":{...},"request_id":...}`；非法 view → `VALIDATION_INVALID_PARAM`（400）。
9. 分页上限：造 >200 张卡的列，返回 200 + `truncated:true`。
10. i18n：列名/空态走 `menu.*` 风格字典（en baseline + zh），无硬编码中文残留于 DB。

---

## 附：OPEN QUESTION 汇总
- **Q1**：`Requirement` 无 `CreatedBy`，PM「我的」暂用 `features.created_by`（name 字符串匹配）。是否为 `requirements` 增加 `created_by_id`（int64，2026-11-19 ruling 风格）？建议 P1 加列迁移，MVP 先用现名匹配。
- **Q2**：QA 板可见组是否含 `development`（现 defect:write 持有者）还是仅 `testing`？影响 tab 数量与噪音。
- **Q3**：Dev 卡片跳转 P0 落 FeatureDetail；是否需要独立 SR 详情路由（`/projects/:pkey/features/:fkey/srs/:skey`）？
- **Q4**：Sprint（"当前迭代"）过滤何时引入（`Feature.IterationID`，P1）。
