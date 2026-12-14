# banking — Jiade 银行演示场景

对公银行的一套完整研发世界:从 PRD 到工作流交付。

## 内容(seed 后)

- 1 个项目(演示项目)· 7 个 Go 微服务仓库(core-banking / customer / payment / loan / risk / wealth / reward,全部可 `go build`)
- 29 个 API 文档（Knot 管理）、7 个 SQLite 业务库、17 项业务需求、32 条需求明细、23 项系统需求、27 份 Spec、18 份 Plan、24 条验收用例
- 6 组成员角色(pm / dev / qa / ops / arch / project_admin,密码均 `demo123`)+ 系统管理员(`admin@sentia.local`)
- 15 条工作流，保留「对公账户余额查询」评审、已发布的转账限额案例和 6 条历史演示流水线
- 8 条缺陷均包含复现条件、步骤、预期与实际结果、环境和所属仓库。5 条关联已有验收用例，其余 3 条来自评审或联调阶段，未提前生成用例。「积分清零规则透明化」处于 B7 验收中（`in_test`），下方五项开发任务仍处于 `planned`。

## 跑法

```bash
make demo TEMPLATE=bank              # 中文，重建并启动，http://127.0.0.1:8321
make bank                            # 同上，简写
make example TEMPLATE=banking        # 只重建，不启动
make example-serve TEMPLATE=banking LANG=zhcn  # 重建并启动，:8322
make demo LANG=zhcn DATA_DIR=./.examples/bank-dev  # 自选新目录，不删除旧数据
```

## 独立数据目录与 SCV

`make bank`、`make example` 和 `make example-serve` 共用系统临时目录下的 `.sentia_bank`。macOS 通常取 `$TMPDIR`，Windows 用系统临时路径（通常 `%TEMP%`），Linux 通常为 `/tmp`。实际路径在启动时打印。英文版用 `make bank LANG=en`。Windows 也可直接运行 `bin\sentia.exe demo --reset --serve --lang zhcn`。

**重置会清除旧演示的 Provider、数据库和工作树。** 先按 Ctrl+C 停止演示。启动前会检查端口，拒绝重置使用中的实例、符号链接和没有 `.sentia-banking-demo` 标记的非空目录。重置不使用 `DATA_DIR`、`SENTIA_HOME` 或 `SENTIA_DATA` 作为删除目标。旧版项目目录的 `data` 和 `.examples/banking` 不自动清理。

正式版路径优先级为 `--data` > `SENTIA_HOME` > `SENTIA_DATA` > 用户主目录下的 `.sentia`。演示只为子进程指定独立 `SENTIA_HOME`，不改系统用户主目录。临时目录可能被系统回收。

| 相对路径 | 内容 |
| --- | --- |
| `sentia.db`、`.secret_key`、`logs/`、`materials.vg` | 应用数据、实例密钥、日志和物料图 |
| `demo-repos/`、`demo-db/`、`repos/` | 七个 Git 仓库、业务库和按需建立的仓库链接 |
| `scv/analysis/r<仓库ID>/` | 每个仓库的 README、SUMMARY、ARCHITECTURE、FILE_INDEX 四份 Markdown |
| `kb/<项目编号>/docs/` | 按需生成的项目需求文档，与代码分析目录分开 |
| `agent/`、`cache/rembed/` | 执行工作树、Agent 产物和按需下载的向量模型缓存 |

演示离线使用 Sentia 原生扫描结果，同时写入仓库文档表和 SCV 格式目录，并把 `scv/analysis` 注册为项目知识库 **Jiade SCV**。仓库文档可直接阅读；目录知识库首次向量检索仍需在知识库页配置可用的嵌入模型、创建索引，索引文件为 `scv/analysis/.kbvec`。聊天 Provider 不等同于嵌入模型。

正式版的 `SCV_HOME` 固定为启动数据目录下的 `scv/`。原生扫描需安装完整的 [SCV 运行包](../../docs/specs/2026-11-15-scv-agent-docgen-spec.md)，仅配置聊天 Provider 不会安装扫描器。正式版只发现目录，不自动注册；仓库文档接口读取数据库，不会自动导入磁盘 Markdown。演示不会复制个人 SCV 数据、伪造 `structure.vg` 或扫描完成标记。

## 从交付到上线

1. 在同一产品需求下，分别完成各服务的 Agent 评审或人工交付。测试看板可提前查看单个已交付服务，切换到缺陷视图追踪修复。全部服务交付后，产品卡才进入测试。
2. B7 在工作流中提交实际验收环境（例如 `UAT-East`），再由产品审批。重跑后需重新登记。
3. 在发布单中打开 `v2.1.0` 电子签章草稿。核对 17 项：版本、范围、窗口、负责人、配置项、网络权限、中间件权限、缓存权限、数据库权限、库表准备、缓存准备、发布前脚本、发布步骤、发布后脚本、观测、验证、回滚。不适用的项须逐项勾选「留空」，不能直接省略。草稿可以暂存，归档和审批必须完整。
4. B8 审批后仅进入待发布。运维确认开始发布，再完成验证并确认上线。归档和 CI 通知不代表部署成功；演示中的确认操作记录状态，不会实际部署银行服务。

## 下发编码任务

演示启动命令会在 Web 就绪后启动独立 Runner。需要本机有 Git 和 Go。仅在可信的本地环境运行，模型调用可能产生费用。

1. 用系统管理员 `admin@sentia.local` 登录（默认密码 `sentia-admin`，可由 `SENTIA_ADMIN_PASSWORD` 覆盖）。在设置里新增支持工具调用的 OpenAI 兼容 Provider，填写地址、模型、密钥，设为全局默认。无需安装 Claude CLI。
2. 切换到 `dev@jiade.demo` / `demo123`，进入「实现」→「发起实现」。选择下表业务需求、对应系统需求的定稿 Spec 和同名仓库，基线选 `main`，执行器选 `woca`，确认下发。
3. 在实现页查看日志、工作树差异和测试报告。五项均有定稿 Plan 和待执行验收用例，不会在启动时自动调用模型编码。可分别下发，单个 Runner 按队列串行执行。

| 业务需求 | 仓库 | 开发任务 |
| --- | --- | --- |
| 支付失败原因码治理 | `payment` | 商户失败原因与处理建议 |
| 同上 | `core-banking` | 扣款前可用额判定 |
| 同上 | `risk` | 授权结果对外投影 |
| 理财申购手续费积分试算 | `reward` | 积分整百兑换报价 |
| 同上 | `wealth` | 申购手续费半价上限 |

已有数据库不会自动升级演示内容。要保留配置和进度，停止后在两个终端分别将 `SENTIA_HOME` 设为启动时打印的绝对路径，`REMBED_CACHE` 设为该路径下的 `cache/rembed`。先运行 `bin/sentia serve --addr 127.0.0.1:8321`，等 Web 就绪后在另一终端运行 `bin/sentia agent`。不要再次重置。

## 演示脚本

按 `docs/runbooks/production-demo.md` 第 4 节走完整故事线;带图 PRD 样例在 `tests/integration/fixtures/prd-sample.docx`。
