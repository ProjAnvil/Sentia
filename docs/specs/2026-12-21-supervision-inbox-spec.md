# 人类监督收件箱（Supervision Inbox）

- 日期：2026-12-21
- 状态：已实现
- 端点：`GET /api/supervision/pending`
- 前端：`web/src/views/Dashboard.vue`

## 1. 问题

AI 产出分散在四个决策面：workflow gate、代码交付审核、设计版本确认、缺陷草稿确认。
Dashboard 只汇总 gate 与协助请求。人类要记住三个页面，监督节点变成记忆负担。

## 2. 做法

一个只读聚合端点，四类队列一次返回：

| 键 | 内容 | 决策动作 | 权限判据（与决策端点一致） |
|---|---|---|---|
| `gates` | `waiting_gate` 节点 | 通过 / 驳回 | 项目范围 + gate 角色 + `gate:confirm` |
| `reviews` | `waiting_review` 交付 | 通过 / 驳回 | `gate:confirm` + 审核角色 + 非本人派发（D6） |
| `designs` | 当前版本且状态为 `draft` / `in_review` | 确认 | `entity:write` |
| `defect_drafts` | 评审 agent 缺陷草稿 | 确认 / 驳回 | `defect:write` |

响应：`{ gates, reviews, designs, defect_drafts, counts }`。
`counts.total` 为四类之和。

## 3. 权限

- 列表先在 SQL 层按 `scopeProjectList` 收窄，再叠加部门项目范围。
- 每条再按决策端点同一动作校验：`canActOnProject(u, action, projectID)`。
- 无项目维度的对象（API 设计、无法解析项目的草稿）只对 sysadmin 返回。
- 列表只显示可执行项，权限不放宽。不可执行项不出现。

## 4. 前端

Dashboard 新增「待确认的产出（n）」卡片。无待办不渲染。30 秒静默轮询。
行内深链：

- 代码交付 → `/projects/:pkey/pipelines/:plkey`
- 设计版本 → `/design/:kind/:designId`
- 缺陷草稿 → `/defects/drafts`

原「待我确认的审批（n）」卡片保留文案，数据改读 `gates`。

## 5. 兼容

`GET /api/gates/pending` 保留，复用同一 `pendingGateRows` 逻辑；新增 `gate:confirm` 校验，只收紧可见性。
