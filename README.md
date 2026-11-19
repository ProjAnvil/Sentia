# Sentia

研发物料感知与交付平台。单 Go 二进制，内嵌 Vue SPA + SQLite（含 sqlite-vec 向量索引），一条命令启动。对应《docs-PRD.md》v0.6。

## 技术栈（零 CGO）

| 层 | 选型 |
| --- | --- |
| HTTP | Fiber v2 |
| ORM | GORM + gormlite（ncruces/go-sqlite3，WASM 驱动，官方 GORM 适配） |
| 向量 | sqlite-vec（vec0 虚表），本地哈希 embedder（384 维，可换远端模型） |
| git | go-git v5（纯 Go：远程克隆、HEAD 检测、commit diff） |
| 物料图谱 | projanvil/vectra（嵌入式图引擎：物料关系图、影响面遍历、快照） |
| 前端 | Vue 3 + Vite + Pinia + Tailwind CSS + daisyUI，构建产物 `go:embed` 进二进制（主包 ~108KB gzip 42KB） |
| LLM | OpenAI 兼容端点（可插拔）；未配置时全链路规则降级 |

## 启动

```bash
make demo        # 生成 Jiade 演示数据并启动（默认英文种子；LANG=zhcn 全中文）（演示账号 pm@jiade.demo / demo123）
# 或
make run         # 构建并启动空库（含首次使用引导）
```

常用：`make help` 查看全部命令；`make serve ADDR=:9000 DATA_DIR=./mydata` 可换端口与数据目录；
`make dev` 前端热更新开发；`make reset` 清数据重来。也可直接调二进制：`./bin/sentia serve --addr :8321 --data ./data`。

打开 http://localhost:8321 。管理员 `admin@sentia.local / sentia-admin`；演示账号 `pm@jiade.demo`、`dev@jiade.demo`、`qa@jiade.demo`、`ops@jiade.demo`、`arch@jiade.demo`（密码均 `demo123`，分属五组）。

## 设置（网页配置，无需环境变量）

侧边栏「设置」页可配置：LLM 端点 / API Key（AES-GCM 加密存储）/ 模型、CI 发布 Webhook、
环境探测开关。保存即时生效，无需重启；密钥永不回传明文。环境变量仅作老部署的一次性迁移来源。

| 启动项 | 说明 |
| --- | --- |
| `SENTIA_ADDR` / `--addr` | 监听地址，默认 `:8321` |
| `SENTIA_DATA` / `--data` | 数据目录，默认 `./data` |
| `SENTIA_SECRET` | 凭证加密密钥（16/24/32 字节）；缺省自动生成并存数据目录 |
| `SENTIA_ADMIN_PASSWORD` | 首次启动的管理员密码 |

## 首次使用引导

空库首次登录，仪表盘顶部显示引导清单：配置 LLM（可选）→ 创建项目 → 接入代码库并感知索引 →
邀请成员分组 → 上传 PRD 开工 → 配置 CI Webhook（可选）。每步带「去设置」跳转，全部完成自动消失。

## Agent 执行流水线

两个进程协作：`sentia serve` 提供 Web 与 API，`sentia agent --data <同一数据目录>` 为独立 runner
轮询认领任务（`--once` 跑一轮即退，`--interval` 调轮询间隔），可与 serve 同机或分机部署。

MVP 范围一句话：spec 冻结 → 隔离分支下发（git worktree，`sentia/feature-{id}` 分支）→
agent 编码 → 自动测试 → 人工审核回填（approve 进 in_test / reject 留档重跑）。

- 流水线页面 `/pipelines`：看板汇总 + 列表；详情页含阶段条、轮询日志流、diff 与测试报告页签，
  支持 pause / resume / retry / cancel（retry 对 failed 流水线为全新执行并清 CLI 会话）。
- 插件中心 `/settings/plugins`：登记 marketplace / git 源，浏览市场安装（rev 为空或 `HEAD`
  时安装即解析为真实 hash 落库，pin 可复现），已装插件启用/停用。
- 设置键：`agent.cli_path`（claude CLI 路径，默认 `claude`）、`agent.model`（模型名，空用 CLI
  默认）、`agent.max_budget_usd`（单次执行预算上限，默认 5）。CLI 缺席时执行器探测报 warning，
  下发在建立流水线时即被拒绝。

## 前端开发

```bash
cd web && npm install && npm run dev   # 5173 端口，/api 代理到 :8321
cd web && npm run build                # 产物输出到 internal/webui/dist
```

## PRD 实现对照

### A 层（物料）
- **A1 项目**：建档、归属组、周期；成员多对多与项目内角色
- **A2 代码库**：远程 git 地址自动克隆（go-git，token 加密存储）或本地路径；感知产出文件索引（内容哈希）+ KB 文档；HEAD 变化后定时增量更新；`last_head` 可查
- **A3 API 管理**：HTTP/RPC 两类、分组层级、markdown 文档、嵌套参数 schema、示例；OpenAPI 3.x 导入导出无损往返
- **A4 DB/缓存**：SQLite（sqlite_master）/MySQL/PG（information_schema）只读快照，diff 版本化；Redis key 设计手动录入；DSN 加密
- **A5 用例**：CRUD、挂需求条目、执行结果回填
- **A6 模板**：版本化、SDD（Spec-Driven Development）结构，对齐 GitHub Spec Kit 官方模板（spec/plan/tasks/checklist）；老库启动自动升级模板
- **A7 RBAC**：角色×动作矩阵，即时生效，拒绝记审计
- **A8 周期**：sprint 挂 feature，可列表
- **A9 状态机**：draft → specified → planned → in_test → accepted → released → archived；只能前进；非法跳转拒绝并记审计
- **A10 发布记录**：归档含关联 feature、用例结果、代码 diff（每仓库最近 commit 文件级 +/-）；webhook 投递状态可查可重发
- **A11 环境探测**：uv / python3（含 conda/venv）/ JAVA_HOME；启动时 + 每日定时 + 手动；可整体关闭；注册表可扩展

### 产品经理视角的"上传 PRD 即开工"
- **PRD 上传**：PDF（纯 Go 解析）/ TXT / MD 文件上传或 URL 抓取 → 解析为需求源（`POST /api/features/:id/prd`）
- **一键开工**：功能页「上传 PRD 开工」= 解析 PRD → 创建 feature → 自动执行 B1 拆需求条目
- **角色闭环**：产品可编辑/合并需求条目；开发负责人可调整 B2 服务挂靠（推荐可修改/拒绝）；开发可编辑 spec/plan 保存新版本；架构可查看 spec 全部版本做驳回后快照对比；运维可在确认前编辑发布单回滚说明
- **过程指标**：gate 一次通过率、月均完成 workflow、chatbot 周活跃会话（仪表盘）
- **影响面**：物料图谱（Vectra）双向遍历——改这个接口/服务会影响哪些 feature、用例、发布；chatbot 问"改动 X 会影响什么"自动给图遍历结果；详情页有「影响面」按钮

### B 层（Workflow）
- B1–B8 八节点，每步产出落库为物料；LLM 不可用时规则降级（标题拆条目、关键词推荐、模板渲染、三类用例、覆盖矩阵、发布单）
- SDD 产物：B4 spec = User Stories（P1..Pn，含 Why/Independent Test/Acceptance Scenarios）+ FR-编号 + SC-编号 + Assumptions；B5 plan = Technical Context 九字段 + Constitution Check + Phase 组织任务（T 编号、[P] 并行、[US-n] 追溯）；B6 用例 = Given/When/Then Acceptance Scenario，标题带 [优先级][US]；B8 发布单 = Changes 按 US/FR 逐条追溯 + Migration + Rollback
- 八道 gate：确认人按组校验；驳回必填意见；单步重跑；gate 分叉（并行方案对比，分支继承父快照）；失败暂停可重试
- gate 通过推进 feature 状态机（B4→specified … B8→released）
- B4 内置 evaluator-optimizer 循环（生成→自评→修订，最多 2 轮；LLM 可用时）
- B8 确认后归档 A10 + 触发 CI webhook（M4）

### C 层（组织）
五内置组、一人多组、激活组切换（chatbot 视角与检索加权即时跟随）、角色×动作矩阵

### G1 物料图谱（projanvil/Vectra）
- 节点：全部物料（project/repo/feature/requirement/api/database/redis_key/testcase/release/sprint）
- 边：归属、B1 产出、B2 挂靠、PROVIDES、USES、COVERS、RELEASE_OF、IN_SPRINT、REFERENCES（API 文档提及缓存 key）、CALLS（服务间调用，repo_calls 表，demo 内置 Jiade bank 拓扑）
- 内存图 + 单文件快照（materials.vg）；物料变更防抖重建；`GET /api/graph/impact`

### D 层（Chatbot）
- 全物料 sqlite-vec 索引，与 B3 感知同源；检索 RBAC 过滤
- 按组双层定制：system prompt 角色定义 + 物料类型检索加权
- SSE 流式（prep 非流式、答案流式）；引用可点击跳转
- LLM 不可用时返回检索片段列表；intent 规则兜底
- 会话记忆三层：消息原文 / 消息向量（会话内检索）/ 摘要缓存（last_message_id 复用，超阈值 compaction）

### 非功能
零 CGO 单二进制（`CGO_ENABLED=0` 验证）；append-only 审计；凭证 AES-GCM；出站 LLM 可配脱敏预留；context 预算截断；冷启动空库 < 3s

## 目录

```
cmd/sentia          入口（serve / demo 子命令）
internal/model      GORM 模型与状态机定义
internal/store      GORM 存储、vec 索引、审计（gormlite + sqlite-vec）
internal/server     Fiber 路由与处理器（REST + SSE + 内嵌 SPA + webhook）
internal/workflow   B1–B8 引擎 + gate + B4 evaluator-optimizer
internal/chatbot    RAG 问答（组加权、记忆三层、降级）
internal/sense      感知引擎：KB 四件套（README/SUMMARY/ARCHITECTURE/FILE_INDEX）
internal/gitutil    go-git 封装（克隆/HEAD/commit diff）
internal/llm        OpenAI 兼容 provider（complete/stream/structured）
internal/embed      本地哈希 embedder
internal/probe      A11 环境探测
internal/ddl        A4 DDL 感知
internal/secrets    AES-GCM 凭证加密
internal/demo       Jiade 演示数据
internal/graph      物料图谱（Vectra 封装：重建/影响面/快照）
internal/prddoc     PRD 解析（PDF 抽取 / URL 抓取）
internal/webui      go:embed 前端产物
web/                Vue 3 SPA
docs-PRD.md         产品需求文档 v0.6
```

## 二期（PRD 明确后置）
chatbot 写操作、SCV 产物对接、NL 查询（Bossy）、多租户、OIDC、Jiade 真实源码接入
