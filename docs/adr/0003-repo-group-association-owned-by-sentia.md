# ADR 0003：repo 与 Knot 分组的关联由 Sentia 自维护（关联表）

- 状态：已接受
- 日期：2026-11-10
- 关联：ADR 0002、A2（代码库）/ A3（API 管理，Knot 数据面）/ 图谱（G1）/ workflow B3 / demo seed

## 背景

ADR 0002 把 A3 数据面切到 Knot 后，repo 与 Knot 分组只剩「同名」弱关联（分组名 = repo 名），
四处依赖这一约定：

- repo 列表 `api_count`：`knot_apis JOIN knot_groups ON kg.name = r.name`；
- 图谱 PROVIDES / REFERENCES 边：`repoIDByName[api.GroupName]` 映射；
- workflow B3 探索：`knotapi.ListAPIs(db, repo.Name)`；
- demo seed：靠「分组名 = repo 名」隐式成立。

缺陷：repo 一旦改名即与分组脱钩（api_count 归零、图谱断边、B3 探索丢失接口），
且一个 repo 无法关联多个分组。修复方向有二：Knot 侧加宿主字段（污染上游、耦合宿主
概念），或 Sentia 自建关联表。**用户决策：由 Sentia 自己维护关联关系，Knot 侧不加任何字段。**

## 决策

1. **新实体 `model.RepoGroup`（表 `repo_groups`）**：复合主键 `(repo_id, group_id)`，
   进 store AutoMigrate。关联按 ID 存储，与名字彻底解耦；repo 改名不再需要任何同步。
2. **store 方法**（`internal/store/repo_groups.go`）：`SetRepoGroups`（全量替换，去重 +
   事务）、`ListRepoGroups`、`GroupRepos`、`CountAPIsByRepo`（经关联表 join `knot_apis`）。
   knot 表未建（首启窗口）或查询失败时安全返回零值，与 `knotapi.ListAPIs` 容错约定一致。
3. **同名弱关联全部替换**：
   - `ListRepos` 的 `api_count` 子查询改走关联表；顺带修复存量 bug——`Repo` 的
     `project_name/file_count/api_count/db_count` 带 `gorm:"-"`，直接 `Scan` 恒空/恒 0，
     现扫进带列标签的行结构后回填，单条 SQL 不加往返；
   - 图谱 build 用 `groupID → repo 集合` 映射连 PROVIDES（一对多分组支持多边）与
     REFERENCES（api 与 key 同 repo）边；
   - workflow B3 改 `knotapi.ListAPIsByGroupIDs(db, groupIDs)`（`ListAPIs` 旧签名保留兼容）；
   - `DeleteRepo` 级联删 `repo_groups` 行（事务），Knot 分组/接口数据不动；
     repo 改名 handler 无需任何同步。
4. **一次性回填 `knotapi.BackfillRepoGroups`**：升级后存量库关联表为空，对每个 repo 找
   同名 `knot_group` 补关联行（幂等：先查后插 + 主键冲突忽略；只补不删，已有显式关联
   不受影响）。`server.New` 在 `MigrateLegacyAPIs` 之后调用；demo seed 改为显式写关联表。
5. **管理接口**：`GET /api/repos/:id/groups`（返回 `{groupIds}`）与
   `PUT /api/repos/:id/groups`（body `{groupIds:[...]}` 全量替换；校验分组存在；
   权限同 repo 更新 `entity:write`；变更后防抖重建图谱）。

## 备选方案

- **Knot 侧加宿主字段（如 group.repo_id）**：查询少一次 join，但把宿主概念焊进上游
  models，Knot 每次升级都要回归宿主语义。否决——用户已拍板 Knot 保持零宿主耦合。
- **改名时联动改分组名**（ADR 0002 的后续设想）：保住同名约定，但依然一 repo 一分组、
  且用户在 Knot 侧手动改分组名仍会脱钩。否决——治标。

## 后果

- 正面：repo 改名/删除安全（关联按 ID，改名零同步，删除只清关联行）；一个 repo 可关联
  多个分组、一个分组可挂多个 repo；`api_count` 首次真实回填（DTO 存量 bug 一并修复）；
  Knot 保持无外部耦合，升级面不变。
- 负面/风险：
  - 关联成为独立状态：Knot 侧新建分组不会自动关联任何 repo，需经
    `PUT /api/repos/:id/groups`（或回填兜不住的存量场景人工补）；
  - 新建 repo 默认无关联（`api_count` 0），属预期行为而非 bug；
  - 升级依赖一次性回填：同名匹配是最佳猜测，历史上改过名的 repo 需人工核对
    （回填只补不删，不会造成破坏）。
- 后续：前端 repo 详情页接 `GET/PUT /api/repos/:id/groups`（前端任务）。
