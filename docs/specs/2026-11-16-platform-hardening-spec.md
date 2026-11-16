# 启动收编+Logging+API 改名+遗留清偿规格(Platform Hardening Spec)

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-16 |
| 状态 | v1(用户 11-16 指令直接执行;遗留=scale-readiness P1 清单) |
| 关联 | scale-readiness spec(P1 缓期)、design-auto-perception spec D6/D7(默认目录/迁移机器) |

## 1. 启动修复(用户实测「无法启动」)

复现结论:默认 DataDir 已切 `~/.sentia`,用户数据在旧默认 `./data`;裸跑 serve 起空实例(数据「消失」)。
**修**:启动时一次性收编——当解析出的 DataDir=DefaultDataDir() 且其下无 sentia.db 且 CWD 下 `./data/sentia.db` 存在 → 自动把 `./data` 子树(repos/scv/*.vg/sentia.db/embedlab-cache 等**全部内容**)搬入 `~/.sentia`(复用 storagemigrate 的搬移+校验逻辑,抽取可复用函数),日志明示「migrated legacy ./data → ~/.sentia」;任一条件不满足则按现状。`--data` 显式指定者零影响(e2e/CI)。失败=报错退出(不静默落空实例)。

## 2. Logging(D8/用户指令:「先进的 Go logging 生态」,日志放 ~/.sentia/logs)

**选型=stdlib `log/slog`**(结构化、零依赖;zap/zerolog 为超高性能场景备选,不引入)。
- 新包 `internal/logx`:`Setup(root string, dev bool)` 于进程入口调用:
  - 生产:JSON handler → `<storageRoot()/logs>/sentia-YYYYMMDD.log`,按天+单文件 20MB×保留 14 个轮转(自实现 size+date 轮转,无新依赖);同时 stderr 保留 TEXT 简版(现状行为不丢)。
  - dev(`--dev` 或 env SENTIA_LOG_LEVEL=debug):level=Debug,TEXT handler 双写。
- 接线:`log.Printf/log.Println` 全仓(internal/ 与 cmd/,~60 处)迁 slog(级别映射:scan/perception 进度=Info,失败=Error,降级=Warn,启动横幅=Info);fiber 中间件错误与 `server.Server` 内部 log 一并收口。grep 清零 `log.Printf` 于 internal/(测试文件豁免)。
- 日志目录进 storageRoot():DataDir 迁移时 logs 随迁(加入迁移子树清单)。
- 测试:logx 单测(轮转/级别/双写);迁移接线测试(logs 目录随 storageRoot)。

## 3. API 路线改名(用户裁决:「不希望 endpoint 体现 Redis key;本质是 cache design」)

映射(旧→新;**用户裁决 2026-11-17:无双挂、无 redirect——旧路径直接删除**,cutover 完成):
- `/api/redis-keys*` → `/api/design/cache*`(列表/CRUD/confirm/reject/groups 面不变)
- `/api/database-designs*` → `/api/design/db*`
- `/api/enum-designs*` → `/api/design/enum*`
约束:错误码/审计 action/图谱边/RBAC 矩阵**不动**(改的是 URL 面);前端 useDesignsCrud apiBase、Repos 感知跳转、e2e 选择器同步;旧路径 e2e 断言 404(已删除)。MCP 工具名(sentia.design_upsert_draft 等)不改。

## 4. 遗留清偿(scale-readiness P1 摘选)

- **useServerPage composable**:抽取三页(Repos/Defects/Features)的 fetchSeq/clamp/reset/URL-sync 编排(~90 行×3 → 一份),三页行为测试迁移不动断言意图。
- **audit 时间过滤**:`GET /audit?since=&until=`(RFC3339;复用既有 keyset 分页,过滤在 keyset 之前的 WHERE)+ 前端 Audit 页 since 快捷(今天/7 天/30 天)。
- **组挂靠批量写**:`PUT /api/repos/groups-batch {changes:[{repo_id,group_ids}]}` 单事务循环现有 per-repo 语义;useGroupAttach 改走批量(逐仓 PUT 语义字节等价,ordered-log 测试迁)。
- **T1 窗口 COUNT×5**:structure_status 窗口遍历去 COUNT(遍历变体)。
- **regionLabel/any[] payload**(DataTable):regionLabel prop 默认词典值;page-rows-change payload 类型收紧为泛型 T[]。

## 5. 测试与分期

- 全任务红绿(用户硬要求);e2e:旧路径 404 断言+新路径全量切换后既有套件绿;启动收编 e2e(可选:serve 冒烟级)。
- 分期:P0=T1 启动收编+T2 logging(用户阻塞项);P1=T3 改名+T4 useServerPage;P2=T5 audit/组批量/窗口 COUNT;每任务独立提交。

## 6. 风险

1. log 迁移量大(~60 处):级别错标→只影响日志可读性,不改行为;迁移表进任务报告。
2. ~~双挂窗口~~(2026-11-17 用户否决:无双挂无 redirect,旧路径直接删除,已执行)。
3. 启动收编搬移中断:失败报错退出+原目录不动(复制-校验-删 同 D7 语义)。
