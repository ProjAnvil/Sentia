# 系统需求/任务 文档统一重构（2026-11-20）

用户裁决（当日拍板，七条）：

1. 系统需求页与 spec/plan 文档页表格统一为一个 table 组件（DataTable）。
2. 概念统一：**系统需求就是 spec 文档**。应用只有两类文档：系统需求（spec）与任务（plan）。
3. 「分片版本数」「在跑数」不是用户关心的内容——列与执行中视图全部下线。
4. 不叫冻结态：spec/plan 文档只有 **评审中（reviewing）/定稿（final）** 两个状态，
   **只有人**可以把状态从评审中转为定稿。
5. 文档页表格列：**标题、业务需求（下划线跳转）、系统需求（仅任务页）、所属微服务、状态、更新时间**。
6. 大胆重构，无生产数据迁移（直接切干净，不留双挂/redirect——除 /pipelines 历史地址）。
7. fixture 文档重写为完整 SDD 结构（原种子过于简单）。

## 数据模型

- `app_flow_specs.frozen` → 两表统一 `status TEXT NOT NULL DEFAULT 'reviewing'`
  （'reviewing' | 'final'）。plans 表新增同列。
- 版本语义：**每次保存落一个新 reviewing 版本**；定稿动作只把当前最新版本置 final。
  历史版本各自保留状态（定稿 v1 + 评审中 v2 可共存）。
- 定稿路径（全部人工）：
  - 文档页「定稿」按钮 → `PUT /api/system-requirements/:id/finalize` `{kind: spec|plan}`
    （prd:write；幂等）。
  - B4 网关通过 → `FinalizeAllSpecShards` + 归档 `final_spec` 知识记录；
    B5 网关通过 → `FinalizeAllPlanShards`（网关审批即人工动作）。
  - 其它任何自动路径不得写 final。
- 派发门禁：仅定稿 spec 可作为派发基线（`ErrSpecNotFinal` / `SPEC_NOT_FINAL` 409；
  自动取「最新定稿版」）。

## API 变更

| 端点 | 变更 |
| --- | --- |
| GET /system-requirements | 行=系统需求（即 spec 文档）：`latest_version/latest_status(''或reviewing/final)/has_spec/has_plan/updated_at`；删 `spec_version_count/plan_version_count/running_pipelines/latest_spec_frozen`；`view=executions` 参数删除 |
| GET /tasks（新） | 任务（plan 文档）行：同形状，仅含有 plan 的系统需求 |
| GET /specs、GET /plans | 删除（页面由上两者取代） |
| PUT /system-requirements/:id/finalize | 新增，人工定稿 |
| GET /features/:id/artifacts | `spec_frozen` → `spec_status` |
| 知识归档 | source_type `frozen_spec` → `final_spec`；标题 `[%s] spec 定稿 v%d` |

## 页面

- `/system-requirements`（系统需求）与 `/tasks`（任务）共用 `views/docs/DocsView.vue`
  （DataTable + DetailPanel：版本切换/全文/手工编辑/agent 修订/定稿按钮）。
- 侧栏研发组：系统需求 → 任务 → 实现；`Spec 文档`/`Plan 文档` 菜单删除。
- `/pipelines` redirect 到 `/system-requirements`（执行中视图下线）。
- 全站文案清扫：冻结→定稿；用户可见的「分片」字样移除。
- 详情 URL 可分享：`?sr=<SR key>` 打开右侧面板。

## fixture（internal/demo）

- spec 文档骨架：标题/元信息（所属功能·来源需求·微服务·文档状态）/背景目标/用户场景
  （US+EC）/功能需求（FR MUST/SHOULD）/接口契约（表格+示例）/数据与缓存/验收标准（SC）/
  假设与依赖；v2 修订稿带「修订记录」引注与新增 FR/SC。
- plan 文档骨架：概要/技术上下文/任务分解（Phase + T-id + 优先级）/依赖关系/风险回退/
  估点汇总表。
- 双语包严格同构（zh/en）：spec 文档 20、plan 文档 11、pipeline 标记 12 对齐。
- 种子状态：main=定稿v1+评审中v2；showcase=同（plan 定稿）；volume done=单定稿
  （spec+plan）；running=spec 定稿v1+评审中v2、plan 定稿（B5 已过）；waiting=单评审中。

## 测试

- Go：store/workflow/server/demo 测试按新模型改写（FinalizeSpec 替代 freeze 语义）。
- e2e：`docs.spec.ts`（新，列契约+状态徽标+定稿动作+?sr= 深链+API 形状）、
  `system-requirements.spec.ts`（空态/行渲染/DetailPanel）、navigation/pipelines/
  kanban/feature-archive/i18n 同步。
- 集成 fixture 以 `uv run gen_fixture.py` 重生成。
