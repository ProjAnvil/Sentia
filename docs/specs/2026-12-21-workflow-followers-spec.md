# 工作流关注人员（Workflow Followers）

- 日期：2026-12-21
- 状态：已实现
- 端点前缀：`/api/watch`
- 前端：`/watched-workflows`，入口 `Workflows.vue` →「关注人员」

## 1. 角色

| 角色 | 判定 | 能力 |
|---|---|---|
| 参与者 | 发起人（`workflow.start` 审计，旧数据回退 `created_by` 名称）、gate 决策人（`gate.approve` / `gate.reject` / `gate.assign` 审计）、节点被指派人（`assignee_id`）、sysadmin | 添加/移除关注人员；看变化；评论 |
| 关注人员 | `app_flow_run_watchers` 行 | 只看变化；在允许评论的节点详情评论 |
| 项目读者 | `feature:read` + 项目边界 | 只看变化；评论 |

参与者从工作流已有记录推导，不新建 RBAC 动作。

## 2. 数据

- `app_flow_run_watchers`：`run_id` / `user_id` / `added_by` / `created_at`，链上唯一。
- `app_flow_node_comments`：`run_id` / `node_id` / `author_id` / `author` / `body` / `created_at`。
- 变化审计白名单：`workflow.start`、`workflow.pause`、`workflow.resume`、`workflow.rerun`、`workflow.branch`、`gate.approve`、`gate.reject`、`gate.assign`、`workflow.watcher.add/remove`、`workflow.node.comment`。

## 3. 端点

| 方法 / 路径 | 判据 |
|---|---|
| `GET /api/watch/runs` | 登录；列表只含本人关注或参与的运行 |
| `GET /api/watch/runs/:id` | 参与者 / 关注人 / 项目读者 / sysadmin |
| `GET /api/watch/runs/:id/candidates` | 参与者 / sysadmin |
| `POST /api/watch/runs/:id/watchers` | 参与者 / sysadmin；记审计 |
| `DELETE /api/watch/runs/:id/watchers/:uid` | 参与者 / sysadmin；记审计 |
| `GET|POST /api/watch/runs/:id/nodes/:node/comments` | 上述读判据；节点状态非 `pending` / 空 |

`/api/watch/*` 的 GET 从通用 `feature:read` 网关豁免。每个 handler 自带 `watchIdentityOf` 判据。原有 `/api/runs/*` 路由与 `authzRules` 不动。

## 4. 边界

- 关注人不获得 `feature:read`、`gate:confirm`、项目成员身份。
- 变化投影不含 `input_json` / `output_json` / artifacts。
- 评论是关注人唯一可写动作；正文 ≤4000 字，无附件。
- 待执行节点没有详情，不开放评论。
- `/api/menus` 对有观看关系的用户开一个闸门；返回仍是 `VisibleMenus` 过滤结果。
