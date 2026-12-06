# Execution Governance Spec

- 日期：2026-12-06
- 状态：实现中
- 包名：`internal/execgov`
- 设置键：`execgov.policies`
- API 前缀：`/api/execgov`

## 1. 命名

不使用 `runtime` / `runtimegov`。  
避免与 Go runtime、语言运行时混淆。  
统一叫 **Execution Governance**，缩写 `execgov`。

## 2. 范围

统一治理以下执行类型：

- `agent.run`
- `scv.subprocess`
- `scv.embed`
- `kbcli.query`
- `kbcli.index`
- `kbcli.rebuild`
- `tool.command`
- `tool.test`

外部 Python / Node 工具通过 `tool.command` 接入。  
调用方提供命令、参数、工作目录和策略。

## 3. 策略字段

```json
{
  "version": 1,
  "policies": {
    "agent.run": {
      "wall_clock_seconds": 14400,
      "idle_timeout_seconds": 900,
      "grace_period_seconds": 30
    }
  }
}
```

约束：

- `wall_clock_seconds`：1–172800。0 非法。
- `idle_timeout_seconds`：0–86400。0 = 禁用 idle。
- `grace_period_seconds`：0–300。
- `idle < wall`，两者都非零时成立。
- 未知 kind 拒绝。
- 缺失 kind 用默认值补齐。

默认 wall clock：

- `agent.run`：4h
- `scv.subprocess`：12h
- `scv.embed`：12h
- `kbcli.query`：10m
- `kbcli.index`：4h
- `kbcli.rebuild`：4h
- `tool.command`：30m
- `tool.test`：30m

## 4. 核心对象

- `Provider`：读取当前策略。支持静态 Provider 和设置 Provider。
- `Supervisor`：启动一次治理运行。
- `Handle`：
  - `Progress(detail)`：刷新最后进展时间。
  - `Finish(reason, meta)`：结束运行。
  - `Done()`：等待治理结束。
  - `Cause()`：返回取消原因。
- `Reason`：
  - `completed`
  - `failed`
  - `cancelled`
  - `wall_clock_timeout`
  - `idle_timeout`

策略快照在 run 开始时冻结。  
运行中修改设置不影响当前 run。

## 5. 持久化

新增两张表：

- `app_agent_execgov_runs`
- `app_agent_execgov_events`

运行记录字段：

- `id`
- `kind`
- `ref_id`
- `status`
- `started_at`
- `last_progress_at`
- `finished_at`
- `termination_reason`
- `deadline`
- `policy_json`
- `exit_code`
- `error`
- `metadata_json`

事件字段：

- `id`
- `run_id`
- `seq`
- `channel`
- `payload`
- `created_at`

`seq` 在 run 内单调递增。

## 6. API

- `GET /api/execgov/policies`：读取策略与默认值。
- `PUT /api/execgov/policies`：管理员写入策略。
- `GET /api/execgov/runs?kind=&limit=`：查询运行记录。
- `GET /api/execgov/runs/:id/events?after=&limit=`：查询事件。

配置写权限：`matrix:write`，仅管理员。  
查询权限：`feature:read`。

## 7. 接入点

- agent runner：pipeline 级 run，事件桥接，ResultMessage usage 记录。
- scvrun：现有进程组终止逻辑保留，wall clock 改读策略。
- scvembed：现有 event pump 保留，wall clock 改读策略。
- kbcli：query / index / rebuild 外层 context 走策略。
- tool command：通用命令执行器，覆盖 Python / Node 工具。
- tool test：现有 `RunTests` 改用通用命令执行器。

## 8. 风险

- idle 误判。  
  没有真实进度信号时关闭 idle。
- 设置中途变化。  
  策略快照冻结。
- 子进程残留。  
  Unix 使用进程组 SIGTERM → grace → SIGKILL。
- 事件太多。  
  输出按行限流，保留尾部。
