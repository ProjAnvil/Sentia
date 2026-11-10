# ADR 0005：worktree 下发与测试分层（agent 执行层基础设施）

- 状态：已接受
- 日期：2026-11-11
- 关联：SPEC-AE（`docs/specs/2026-11-11-agent-execution-layer-spec.md` §7 决策 4–7）、ADR 0003（repo_groups 关联）、ADR 0004（执行器与 runner）、PRD v0.7（B5.5 与两条非目标澄清）、`docs/investigation/2026-11-10-agent-execution-layer-architecture.md`

## 背景

B5.5 要把冻结的 spec 下发到目标 repo 的隔离分支，agent 在其中编码，主分支零变更（G-AE1）；
同 repo 多任务要互不污染。repo 已由 gitutil（纯 Go，go-git）克隆管理，但 **go-git 不支持
worktree**，创建 worktree 必须另寻出路。

PRD 非目标「不自建 CI runner」划了边界：agent 编码后要跑测试，但 Sentia 不能顺势长成 CI 平台
（R6 范围蔓延风险）。

workflow 编排已由 langgraphdo（workflow Engine）承担，B1–B8 的 gate/状态机/驳回回跳是既有
资产；B5.5 是插入步，不能重造编排。agent 还需要 repo 上下文（API 清单）——ADR 0003 已建
repo_groups 关联，knotapi 侧有 `ListAPIsByGroupIDs` 可直接消费。

## 决策

1. **下发方式：git worktree 每任务一分支**，分支命名 `sentia/feature-{fid}-{ts}`（可审计、
   服务端可校验 ref，写权限仅限该授权分支）。go-git 无 worktree 支持 → worktree 相关操作
   shell 出系统 `git`（runner 机器本就装 git 与 Claude Code CLI，可接受）；worktree 操作收敛
   在 runner 单点，gitutil 既有纯 Go 路径继续兜底 fetch/diff。
2. **worktree 生命周期：管理归 runner 职责**（Sentia 服务端不感知 worktree 目录）。**v1 不做
   自动 GC**：失败路径的残留清理随失败处理同步做（失败 GC）；终态 run 的 worktree 保留现场
   供排查与重试（E-7），批量/定时清理后续版本再议。
3. **测试执行双层**：agent 沙箱快测 + 正式验收走已有 CI webhook。
   - 快测层：编码完成后 agent 在沙箱内执行快速测试，v1 以 `go test -json` 起步（JSON 事件流
     解析后回传 test 通道）；结果只作 agent 自纠错信号，**不作验收依据**。
   - 验收层：验收只认既有 CI 的 webhook/回调。守住 PRD「不自建 CI runner」边界：agent 执行层
     的单次验证性执行 ≠ 持续集成，持续集成仍对接外部 CI（PRD v0.7 非目标已澄清）。
4. **与 workflow 关系：workflow 引擎（langgraphdo）不动**。agent 执行（B5.5）是它调用的一个
   外部步：`planned → implementing` 由流水线 dispatching 成功驱动，`implementing → in_test`
   由 B5.5 人工 gate 通过驱动；B 层 gate/状态机/驳回回跳原语全复用，不新造编排概念
   （A9「状态只能由 workflow 节点或 gate 推进」约束不变）。
5. **repo 上下文注入：spec 快照 + repo_groups → knotapi API 清单**（消费
   `ListAPIsByGroupIDs`，走 ADR 0003 建立的关联）拼入 agent 的 prompt 上下文；不新增独立
   上下文通道。

## 备选方案

- **每任务全量 clone 一个仓库**：不依赖 worktree，但同 repo 多任务时磁盘与 fetch 成本高；
  worktree 共享对象库，add/prune 更轻。否决。
- **等待/贡献 go-git 的 worktree 支持**：零 shell 依赖，但上游无时间表，MVP 不能等；worktree
  出口子已收敛 runner 单点 + 失败 GC 控住错误面（R9）。否决——后续 go-git 若支持可在 runner
  单点内无感替换。
- **agent 快测结果直接作验收依据（省 CI 一跳）**：少一层，但把「自纠错信号」与「验收证据」
  混用，弱化「不自建 CI」边界（R6）。否决。
- **agent 执行旁路 workflow 引擎、自建执行编排**：可控性强，但 B 层 gate/驳回/分叉/快照原语
  全部重造，且违背「workflow 是唯一状态推进者」（A9 约束）。否决。

## 后果

- 正面：主分支零变更 + 授权分支白名单可服务端校验（R5 缓解）；双层测试各司其职（自纠错 vs
  验收），CI 边界守得住；workflow 资产零改动；repo 上下文复用 ADR 0003 关联，无新增状态。
- 负面/风险：
  - shell 出系统 git 引入环境依赖与新的错误面（R9）：runner 侧需 git 在位；错误处理收敛
    runner 单点，失败 GC 防残留；
  - v1 不自动 GC：长跑后 runner 磁盘会积累终态 worktree，需人工或后续版本清理（保留现场是
    重试/排查的需要，属可接受运维代价）；
  - 快测 `go test -json` 是 v1 起步口径：非 Go repo 需按 A11 探测结果扩展测试命令
    （SPEC-AE E-3 预留），当前以 Go 为主的演示环境（Jiade）够用。
- 后续：E-7 重试/分叉的 worktree 现场保留策略随 Phase 2 重试功能细化；定时 GC 与磁盘水位
  告警进 runner 后续版本；CI webhook 回填契约与 B6 用例结果（`env_runtime` 标注）对齐。
