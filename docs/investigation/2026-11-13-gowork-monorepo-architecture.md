# Go workspace（go.work）多 module 仓库的识别与建模——技术调研与方案

版本 v1.0（2026-11-13）· 状态：待评审 · 范围：只读调研，未改动任何代码。

本地验证环境：go1.27.3 darwin/arm64；样本仓库：`/Users/yuhaochen/Documents/codebase/projanvil/` 下的 knot、Vectra、Sentia、langchain_port。

---

## 一、Sentia 现状

### 1.1 目录探测（reposcan 核心）

**`internal/gitutil/discover.go`**（195 行，整个扫描核心就这一个文件）：

- `DiscoveredRepo`（L15-25）：`Name/Path/RemoteURL/Branch/Head/LastCommit/IsRoot/Stack/HasGit`——**没有 module、service 概念，Stack 是单值字符串**。
- `buildMarkers`（L32-39）：`uv.lock→uv, go.mod→Go, pom.xml→Maven, build.gradle(.kts)→Gradle, package.json→Node`，按序探测、取第一个命中（`detectStack` L48 只读目录一级文件名）。
- `skipDescend`（L42-45）：`node_modules/vendor/venv/.venv/dist/target/build/out` 不下钻。
- `DiscoverRepos(root, maxDepth)`（L94）：根自身是项目目录则只返回它（`IsRoot=true`）；否则递归枚举；**已识别为项目的目录不再下钻**（注释原话 "inner monorepo packages are not double-registered"）；`MaxDiscover=200` 封顶。
- `isProjectDir`（L70）= `hasDotGit || detectStack != ""`。

### 1.2 HTTP 层与目录浏览

**`internal/server/server.go`**：

- `handleScanDisk`（L1028）：POST 只读预览，`recursive=true → maxDepth=3`；**不落库**，导入复用 `POST /repos`。
- `handleFSBrowse`（L1071）+ `listSubDirs`（L1113）：Browse 目录浏览器，只列一级子目录（含目录符号链接），空 path 返回 home + 快捷根。
- `markScanItems`（L1137）：与已注册 repo 判重（remote URL 归一化 / 本地路径归一化双轨）、`NameConflict`、结果集内 `Duplicate`。
- `SenseRepo`（L1341）：注册后异步/手动感知——`filepath.WalkDir` 全量收文件（跳过 `.git/node_modules/vendor/dist/隐藏目录`，上限 5000），写 `repo_files` 表；再由 `internal/sense/sense.go` 的 `KBDocs` 生成 README/SUMMARY/ARCHITECTURE/FILE_INDEX 四件套写 `kb_docs` 表并做向量索引。**这个 walk 已经过每个 go.mod/go.work 文件，是天然的解析挂点。**

### 1.3 数据模型（`internal/model/types.go`）

- `Repo`（L140，表 `repos`）：`ProjectID/Name/URL/LocalPath/LastHead/...`——**全站挂靠锚点是 `repo.name`（RepoGroup 的 ADR-0003 注释明确记录了从"group name = repo name"弱链接演进的决策）；表上没有 stack 字段，没有 service 概念**。
- `RepoFile`（L180，表 `repo_files`）：`(RepoID, Path)` 复合主键 + `Size/ContentHash`。
- `RepoCall`（L231，表 `repo_calls`）：`FromRepoID/ToRepoID/Kind(grpc|mq)`——**已存在"服务间关系"概念，但挂在 repo 粒度、只有运行时调用边，没有构建期依赖边**。
- 持久化入口：`internal/store/store.go` L123-139 的 GORM `AutoMigrate` 列表——加表 = 加一个 model struct，命名风格 snake_case 复数、`int64` 自增 ID、`TableName()` 显式声明。

### 1.4 图引擎（`internal/graph/graph.go`）

- 节点 key `Key("repo", id) = "repo:{id}"`；边标签常量 `BELONGS/USES/DEFINES/PROVIDES/CALLS`（CALLS 在 L105 从 `repo_calls` 表物化）。
- `Graph.Impact(entityType, id, depth)`（L267）已具备按边做影响分析的能力——**P2 跨 module 变更影响分析可以直接复用这层**。

### 1.5 「一目录一 repo」不变量

**`internal/gitutil/discover_test.go`**：

- `TestProjectIdentityCoexistence`（L275）：钉死不变量——.git 与多个 build marker 共存只出一条记录、stack 按全序取第一个、嵌套 marker（`c/sub/package.json`）不单列。
- `TestDiscoverNoDescendIntoProject`（L244）：项目目录内部的 inner `go.mod` 不二次注册。
- `TestStackPriorityMatrix`（L335）：marker 全序 `uv > go.mod > pom.xml > build.gradle(.kts) > package.json`。
- 前端徽标：`web/src/ui/ScanImportDialog.vue` L90 `<span v-if="it.stack" class="badge badge-ghost badge-sm">{{ it.stack }}</span>`——stack 目前是**扫描预览期瞬态字段，从不持久化**。

### 1.6 一个现存的现实缺口（本次调研发现）

`go.work` **不在** `buildMarkers` 里。后果：一个「无根 go.mod、无 .git」的 workspace 目录（典型如 knot 的布局：根目录只有 `go.work` + 各子 module 目录）在递归扫描中 `detectStack(根)=""` → 根不判为项目 → 扫描器下钻，把 `backend/models/tools/mcp-server` 各含 `go.mod` 的子目录**当成 4 个独立项目登记**，直接违反一目录一 repo 的意图。现有 knot/Vectra 两个样本因根目录有 `.git` 而侥幸不被拆开，但 marker-only 路径（无 git 目录）必然踩中。

另注意：`internal/probe/probe.go` 是**机器环境**探测（uv/python/JDK/agent CLI），与 reposcan 无关，命名易混淆，方案文档里避免用 "probe" 一词指代码扫描。

---

## 二、go.work 机制要点

标注：【L】= 本地命令/实验验证（go1.27.3）；【K】= 知识/官方文档转述。

1. 【L】`go help work`：workspace 由 `go.work` 文件定义，`use` 指令参数是**含 go.mod 的目录**；这些 module 成为构建的 main modules。行导向语法，支持 `use ( ... )` 块。`go` 指令记录写文件时的 Go 版本（目前无语义作用）。**go 命令匹配 use 路径时不解析符号链接**。
2. 【K，Go 1.18 引入】workspace 是 Go 1.18+ 机制；本地 go1.27.3 全部支持。
3. 【L·实验】**workspace 模式下各成员 go.mod 里的 replace 被忽略，只有 go.work 的 replace 生效**。实验：`a/go.mod` 含 `replace example.com/lib => ./broken`（目录不存在），`GOWORK=off go build` 失败（`replacement directory ./broken does not exist`）；在同目录挂上 go.work（无论 `use ./lib` 还是 go.work 内 `replace => ./lib`）后同一构建成功——证明 go.mod 的 replace 在 workspace 模式下被无视。`go help work` 原文亦称 go.work 的 replace "takes precedence over replaces in go.mod files"。
4. 【L·实验】`go env GOWORK` 从 cwd 向上自动发现 go.work（输出 `/tmp/wstest/go.work`）；`GOWORK=off` 可强制单 module 模式。
5. 【L·实验】`use` 指向不存在的目录是**硬错误**：`go: cannot load module missing listed in go.work file: open missing/go.mod: no such file or directory`。
6. 【L·实验】**单 module 仓库也可以有 go.work**：`use .` 合法且可正常构建——go.work 存在 ≠ 多 module。
7. 【L】`go help work sync`：把 workspace build list（MVS 算法）同步回各成员 module 的 go.mod（依赖版本对齐）。
8. 【L】`go work` 子命令：`edit/init/sync/use/vendor`。
9. 【L】`go help tool`：Go 1.24+ 支持在 **go.mod** 里用 `tool` 指令（`go get -tool`）声明工具依赖——解析 go.mod 时需注意 tool 块声明的依赖是"开发工具"而非"库依赖"，物化依赖边时按间接依赖处理。
10. 【K+L】go.work 可以 gitignore 也可以入库，两种实践都常见；本地两个真实样本 knot、Vectra 的 go.work **均入库**（`git ls-files` 确认，非 ignore 状态）。伴随文件 `go.work.sum`（Vectra/knot 均有）。

### 真实样本（本地 sibling 仓库）

| 仓库 | go.work use | 布局模式 | 关键事实 |
|---|---|---|---|
| `knot` | `./backend ./models ./tools ./mcp-server`（go 1.25.5） | **根无 go.mod**，纯容器根；`models` 为公共库（0 个 main.go），backend/tools/mcp-server 各有 main package | 内部依赖采用"**版本化 require + 永久目录 replace**"：`backend/go.mod` L6 `require github.com/ProjAnvil/knot/models v1.1.1` + L23 `replace => ../models`，注释写明"外部消费者解析已发布的 models/vX.Y.Z tag；目录 replace 不需要 go.sum 条目"。部署物在**仓库根**：Dockerfile + 三个 docker-compose*.yml |
| `Vectra` | `. ./mcp ./server`（go 1.27.2） | **根 module 本身是公共库**（`github.com/projanvil/vectra`）+ 两个卫星服务 module | 根 module 唯一的 main.go 在 `examples/go-embedded/` 下——**main package 探测必须限定路径，否则 examples 会造成误报** |
| `Sentia` | 无 go.work | 单 module（`sentia`） | 佐证"多数 Go 仓库就是单 module" |
| `langchain_port/langchain_golang` | 无 go.work | 单 module | 同上 |
| `Porto` | — | 非 Go 仓库 | 排除 |

---

## 三、与 Java/npm 生态对比

| 维度 | Maven 多模块 | Gradle multi-project | npm/pnpm workspace | **Go workspace** |
|---|---|---|---|---|
| 聚合机制 | parent pom `<modules>` 聚合 + 继承 | `settings.gradle` include + 根 build.gradle 配置注入 | 根 package.json `workspaces` glob | go.work `use` **仅声明成员目录** |
| 父子继承 | 有（dependencyManagement/plugin 继承） | 有（subprojects 块注入） | 无（靠约定） | **无任何继承** |
| module 的本质 | 构建单元 + 发布单元（jar 发 Nexus） | 同左 | 发布单元（package） | **只是依赖单元**：`go.mod` 声明 module path + require；没有"聚合构建"概念 |
| 公共库复用 | `mvn install/deploy` 发私有仓库 | 同左 | `npm publish` 私有 registry 或 workspace 协议直链 | **module 版本化发布**（tag → module proxy / 私有 GOPROXY）；monorepo 内日常开发靠 go.work（或目录 replace）免发版 |
| 没有聚合根会怎样 | 构建不完整（parent 缺失报错） | 同左 | 部分工具退化 | **完全正常**——每个 go.mod 独立可构建，go.work 只是开发便利层 |

**本质差异（方案据此设计）**：Maven/Gradle 的多模块结构是"构建系统的正式组成部分"，解析 pom/settings 即得权威模块树；**Go 的 go.work 反过来——它常常不入库（开发者本地生成），权威结构其实是各个 go.mod 的存在与 module path**。因此 Sentia 的识别策略必须"go.work 优先、go.mod 兜底"，不能只依赖 go.work。knot 展示了 Go monorepo 公共库的典型形态：对外是版本化发布的 module（v1.1.1 tag），对内是目录 replace 直连——比 Maven 的 install-then-depend 更松耦合。

---

## 四、「服务 vs 公共库」判定规则（可落地规则表）

**总纲：go.work 的存在本身不代表微服务，它只代表"这些 module 一起开发"。判定只看每个 module 自身是否产出可部署二进制。**

| 规则 | 输入 | 判定 | 说明 |
|---|---|---|---|
| R1 | module 目录根或 `cmd/*/` 一级子目录存在 `main.go` 且文件声明 `package main` | `type=service`（可部署单元候选） | **限定这两个位置**：Vectra 的 `examples/go-embedded/main.go` 证明不限路径会误报；`examples/ testdata/ test/ internal/` 下的 main.go 一律不算 |
| R2 | module 内（限定路径外无 R1 命中）| `type=library` | 如 knot/models、Vectra 根 module |
| R3 | R1 无法执行（解析失败/go.mod 缺失/读目录失败）| `type=unknown` | 宁可未知不可猜 |
| R4 | repo 级：`service module 数 ≥ 2` **且**存在分模块部署证据 | repo 布局 = 微服务集合 | 部署证据分级：强 = module 目录内自有 Dockerfile；中 = 仓库根 compose/k8s manifests 中可按路径/端口对应到各 service module（如 knot 根 compose + 各 module）；弱 = 仅有多个 main。**部署证据是置信度增强项，不是硬门槛**（compose 常在仓库根，Dockerfile 也可能在根） |
| R5 | repo 级：`service module 数 = 1` | repo 布局 = 单服务多模块（common libs + one binary） | 最常见形态 |
| R6 | repo 级：全部 library | repo 布局 = 纯库仓库（如 Vectra 视角可归此类，mcp/server 是卫星） | |
| R7 | repo 级：仅 1 个 module（不管有无 go.work）| repo 布局 = single_module | go.work 可能只是开发者本地 `go work init .`（已验证合法） |
| R8 | module 内多个 `cmd/*/main.go` | 仍是 `service`（一个 module 多个二进制） | 二进制清单存展示字段 |

辅助信号（仅入库不参与判定）：module 是否在 go.work `use` 列表中（`workspace_member`）、module path 是否被同 repo 其它 module require（被依赖次数 = 公共库权重）。

---

## 五、数据模型方案

原则：**repo 仍是一目录一 repo 的登记单元与全站挂靠锚点（repo.name 不动），module 是 repo 的下钻维度**——不新建"service 实体表"，service 是 module 的类型值。贴合现有 GORM + snake_case + `int64` 自增 + `TableName()` 风格，与 `RepoCall`/`RepoFile` 同族。

### 5.1 新增 `model.RepoModule`（表 `repo_modules`）

```
ID            int64  主键自增
RepoID        int64  索引（挂 repos，类比 KBDoc.RepoID）
Path          string 模块目录相对 repo 根的 slash 路径；根模块用 "."（size:255，唯一键 (repo_id, path)）
ModulePath    string go.mod 声明的 module path，如 github.com/ProjAnvil/knot/models（size:255）
GoVersion     string go.mod 的 go 指令值（size:32）
Type          string service | library | unknown（size:16；枚举对齐 RepoCall.Kind 的字符串枚举风格）
HasMain       bool   R1 是否命中
MainPackages  string JSON 数组文本：["cmd/server","."]（type:text，展示/审计用，不参与逻辑）
WorkspaceMember bool 是否出现在 go.work 的 use 列表
CreatedAt     time.Time
```

### 5.2 新增 `model.RepoModuleDep`（表 `repo_module_deps`）

```
FromModuleID int64 复合主键（照 RepoCall 的 From/To 风格）
ToModuleID   int64 复合主键
RequireVer   string go.mod require 的版本号（size:64，如 v1.1.1；仅 replace 直连无版本时留空）
ViaReplace   bool   边是否由 directory replace 建立（knot 模式）
```

### 5.3 `model.Repo` 增列（不动既有列）

```
ModuleLayout string single_module | workspace_multi | orphan_multi | unknown（size:32，default ''）
```
`workspace_multi` = 有 go.work 且 use ≥2；`orphan_multi` = 无 go.work 但发现多个 go.mod（见边界 C6）。派生计数（ServiceCount/LibraryCount/ModuleCount）用 `gorm:"-"` 瞬态字段，随详情接口返回。

### 5.4 图引擎扩展（P1/P2）

- 新节点类型 `Key("repo_module", id)`；新边标签 `LRequires = "REQUIRES"`（module→module）与 `LBelongs`（module→repo，复用现有标签语义）。
- repo→repo 的 CALLS 边保持不变；P2 可将 CALLS 边端点细化到 service module（`FromRepoID` 语义映射到该 repo 的 service module 节点）。
- 收益：`Graph.Impact("repo_module", id, depth)` 立即可做"改 knot/models 影响哪些服务"。

### 5.5 ADR 要点（建议随方案入库 docs/adr/0006）

- 决策：module 是 repo 子结构而非独立实体；一目录一 repo 不变量与 repo.name 全站挂靠不变。
- 被否方案：a) 把每个 module 登记为独立 repo——破坏不变量、与 git 边界冲突；b) 新建 services 表——与 RepoCall/挂靠体系语义打架，且 service 判定是启发式的，不配独立实体表。
- 后果：repo 详情页需新增 module 子区块；徽标体系扩展 module type。

---

## 六、扫描流程改动点

均位于现有两个环节，不新增遍历：

**A. 目录探测期（discover.go，只影响预览 UI）**
1. `buildMarkers` 增加 `{"go.work", "Go"}`（排在 go.mod 之后、pom.xml 之前）——修复 1.6 节缺口：无 git 的 workspace 根目录被正确识别为单个项目，不再被拆成 N 个 module 目录。`detectStack` 其余逻辑不动。
2. `DiscoveredRepo` 增瞬态字段 `ModuleCount int` / `Workspace bool` / `Layout string`：识别为项目目录后轻量解析根 go.work（如存在），供预览行展示"Go workspace · 4 modules"徽标信息。**不在此阶段做 main package 探测**（预览必须快）。
3. 不变量测试补两条：`go.work 根目录 + 子 module go.mod → 恰一条记录`；`go.work 存在 → Stack = "Go"`。

**B. 感知期（server.go SenseRepo + 新解析器，落库）**
1. `SenseRepo` 的 `filepath.WalkDir` 已经过每个文件——命中 `go.work`/`go.mod` 时把内容收入收集器（零额外 IO）。
2. 新增纯函数解析器（建议 `internal/gitutil/gowork.go` 或 `internal/sense/gomod.go`）：用 `golang.org/x/mod/modfile` 的 `ParseWork`/`Parse` 做离线解析（**不 shell out 到 go 命令**——感知必须可离线、可对未 go build 的半成品仓库工作）。产出：module 清单、module path、go 版本、require 列表、replace 列表、use 列表。
3. main package 探测（R1）：对每个 module 目录，仅在「模块根」与「`cmd/` 一级子目录」两个位置找 `main.go` 并读文件头确认 `package main`；单 module 探测上限（如 50 个候选文件）防炸。
4. 依赖边物化：对每个 module 的 require 列表，module path 命中**同 repo 其它 module** 的 → 一跳内部边；directory replace 指向 repo 内相对路径的同样物化并标 `ViaReplace=true`（knot 的 require v1.1.1 + replace ../models 两条信息都保留）。跨 repo 的 require 不物化（那是 GOPROXY 的事）。
5. 落库照 `ReplaceRepoFiles`/`ReplaceRepoCalls` 的整表替换语义新增 `ReplaceRepoModules`/`ReplaceRepoModuleDeps`（store/entities.go 风格），AutoMigrate 注册两个新 model；完成后 `touchGraph()` 触发图重建（现有机制）。
6. 增量逻辑不动：`repoSenseSkip` 仍按 HEAD 判断；HEAD 变了才重扫。

---

## 七、边界 case 清单

| # | 场景 | 处理策略 |
|---|---|---|
| C1 | 无 go.work 的多 go.mod 仓库 | **go.mod 兜底**：感知期 WalkDir 收集到的所有 go.mod（排除 vendor/skip 目录）独立成 module；`ModuleLayout=orphan_multi`；type 判定照常。go.work 只是布局线索，不是存在性前提 |
| C2 | go.work `use` 指向不存在的目录 | go 命令会硬错（已验证），但解析器不能崩：忽略该条 use 并在 module 记录外打一个扫描警告（可用 KB doc 或日志承载）；其余成员照常建模 |
| C3 | vendor 目录 | discover 的 `skipDescend` 与 SenseRepo 的 walk 均已跳过 `vendor/`——vendor 内的 go.mod 天然不进收集器，无需新逻辑；文档中注明这一既有行为覆盖了 `go work vendor` 产物 |
| C4 | 嵌套 module（module 目录内再含子目录 go.mod，如 Vectra `examples/` 内或 module 下 SDK 子 module） | 每个 go.mod 都是独立 module 记录（Path 反映层级）；R1 的路径限定天然避免 examples 误判 service。上限保护：单 repo module 数封顶（如 100），超出记警告 |
| C5 | 只有一个 `use .` 的 go.work | 合法且常见（本地验证可构建）→ `ModuleLayout=single_module`，不误报 workspace_multi。**go.work 存在性不进入任何判定规则**（总纲） |
| C6 | go.work 未入库（本地 gitignore）但仓库里有多个 go.mod | 感知期以仓库文件系统为准：clone 下来的工作区若开发者本地生成过 go.work 且被 clone 排除，则走 C1 的 go.mod 兜底路径，`orphan_multi`——两种路径收敛到同一份 module 数据 |
| C7 | go.work 的 replace 指向仓库外路径（`use ../sibling` 跨仓库） | use/replace 解析出的目录超出 repo 根的成员**不建模**（越界即另一目录一 repo 的领地），记警告；go.work 内仍只登记界内成员 |
| C8 | workspace 模式下 go.mod replace 失效（如 knot 的 replace 在 go.work 模式下被忽略） | 不影响建模：我们同时读 require（版本）与 replace（路径）两条声明并都物化，`ViaReplace` 区分；语义差异写入字段注释 |
| C9 | 单 go.mod 但 `tool` 指令（Go 1.24+）引入的工具依赖 | tool 块产生的 require 视为开发工具依赖，不物化 module 依赖边（避免把 stringer/golangci-lint 之类算成库依赖） |
| C10 | module path 撞名：两个 module 声明同一 module path | 以 (repo_id, path) 目录为主键、module path 仅作匹配键；撞名时依赖边匹配到首个并记警告 |
| C11 | 非 Go 主导仓库里散落 go.mod（如前端仓库的某工具脚本目录） | 感知期照建 module 记录（数据无偏见）；仅当 repo stack = Go 时详情页默认展开 module 区块，其他 stack 折叠 |
| C12 | 超大仓库 walk 被 5000 文件上限截断 | 若截断发生在收集齐全部 go.mod 之前（module 数骤降为 1 且文件数恰在上限），感知结果标 `partial`，module 数据不覆盖已有完整记录（避免好数据被截断数据冲掉） |

---

## 八、分阶段落地

### P0：识别 + 展示（最小可用）

- 范围：`buildMarkers` 加 go.work（修 1.6 缺口）；预览行 ModuleCount/Workspace 瞬态字段；`repo_modules` 表 + go.work/go.mod 解析 + type 判定（R1-R3）；repo 详情/KB SUMMARY 展示 module 清单与 type 徽标（前端照 ScanImportDialog 的 badge-ghost 风格）；`ModuleLayout` 列。
- 验收标准：
  1. 递归扫描一个无 .git 的 go.work 容器根目录，结果恰一条记录、Stack=Go（不变量测试新增用例通过）。
  2. 对 knot 感知后：4 个 module，models=library，backend/tools/mcp-server=service，layout=workspace_multi。
  3. 对 Vectra 感知后：根 module=library（examples/main.go 不误报），mcp/server=service。
  4. 对 Sentia 自身：single_module、恰 1 条 module 记录。
  5. `TestProjectIdentityCoexistence` 原有用例全部不回归。

### P1：依赖边 + 徽标

- 范围：`repo_module_deps` 表 + 内部 require/replace 物化（C8/C9 规则）；图引擎 `repo_module` 节点 + REQUIRES/BELONGS 边；扫描预览与详情页徽标细化（service/library/微服务集合/单服务多模块）；RepoCall 展示挂到 service module 维度。
- 验收标准：
  1. knot 感知后存在边 backend→models、tools→models（其中至少 tools 边 `ViaReplace=true` 且 RequireVer=v1.0.0），无跨 repo 边、无 tool 依赖边。
  2. 图 Stats 中新增 repo_module 节点与 REQUIRES 边计数；删库重建图幂等。
  3. 孤儿 module（被引用但目录已被删）在重建后不残留边。
  4. C1/C5/C6 三类边界各有测试用例锁定 layout 值。

### P2：图 + 跨 module 变更影响分析

- 范围：`Graph.Impact("repo_module", id, depth)` 接入前端影响分析面板；与 CALLS 边、FeatureRepo 挂靠联动（改公共库 → 受影响 service → 受影响 feature/需求的关联展示）；KB ARCHITECTURE 文档加入 module 拓扑描述。
- 验收标准：
  1. 对 knot/models 触发影响分析，深度 2 内返回 backend/tools/mcp-server 及其 CALLS 下游。
  2. module 数据随每次 SenseRepo 增量刷新，Impact 结果与最新 go.mod 一致。
  3. E2E：修改一个 library module 的路径（模拟移动目录）后重感知，旧 module 记录与边被替换而非累积。

---

## 九、风险

1. **误判风险（主风险）**：main package 探测是启发式，非 `cmd/` 约定的仓库（Makefile 构建多二进制、main 在任意目录）会漏判 service → 降级为 library。缓解：type 只是建议性标签且允许 unknown；P2 可用「repo 根 Dockerfile/compose 提到的构建目标路径」做二次校正。
2. **感知成本**：main 探测读文件头、x/mod 解析 go.mod 都是小 IO，但百 module 级 monorepo 会放大；已有 5000 文件截断与 MaxDiscover 类比，需加 module 数上限（C4）并保持预览期零探测（A 段只数 use 条数）。
3. **数据时效**：module 结构随重构漂移；依赖整表替换语义（Replace*）保证幂等，但 C12 截断场景必须防好数据被冲掉。
4. **go.work 不入库普遍性**：只认 go.work 会漏 orphan_multi（C6/C1），必须 go.mod 兜底——这是与 Maven 建模直觉最大的差异点，方案已内置。
5. **生态外溢**：`internal/probe` 与新解析器命名易混（前者是机器环境探测）；建议新代码落在 gitutil/sense 域内并避免再用 "probe" 一词，纯命名纪律问题。
6. **不变量回归**：go.work 加入 buildMarkers 改变了 `TestStackPriorityMatrix` 的全序（go.work 插入后须重排），需同步更新矩阵测试，属可控改动。
