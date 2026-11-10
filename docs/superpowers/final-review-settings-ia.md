# 最终全分支评审:设置页 IA + API 分组挂靠(3c20caa..af170ae)

- 评审日期:2026-11-10 · 评审人:最终全分支 reviewer(只读,未改任何源码)
- 输入:计划 `docs/superpowers/plans/2026-11-10-settings-ia-and-repo-group-attachment.md`、台账 `progress.md`、`review-3c20caa..af170ae.diff`(源码部分逐行;dist 按文件清单+特征串抽查)、仓库最终状态(HEAD=af170ae,工作树干净)
- 本次独立复核(只读或 /tmp 临时目录,未重跑测试):
  1. **vite proxy 修复**:对照本机安装的 Vite 5.4.21 源码 `doesProxyContextMatchUrl`:`context[0]==="^" && new RegExp(context).test(url) || url.startsWith(context)` —— `'^/api/'` 确按正则匹配 `/api/*` 且不吞 `/apis`,修复成立(dbbbeee)。
  2. **dist 一致性**:`npx vite build --outDir /tmp/distcheck` 重建后与 `internal/webui/dist` 逐字节 `diff -rq` —— 完全一致(24 assets + index.html);仓库目录未动。
  3. **死链风险链路**:核读 server.go 校验、repo_groups.go 全部读写、knotapi 全目录(确认无分组删除清理钩子)、前端三条回写路径。
  4. **成员端点形状**:model.ProjectMember JSON 标签(user_id/role/user)与 Projects.vue 绑定逐一吻合;Preload("User") 支撑 `m.user?.name`。

## 总体判定

**FINDINGS** —— 无 Critical;**1 项 Important 建议合并前修**(parked ① 死链→400,最小修法约 6 行 + 1 个回归测试);其余 16 项均可留。Review Focus 五条全部真实闭环;dist 与源码字节级同步;跨任务接口/路由/文案一致。

---

## A. 跨任务一致性 —— PASS

- **Task 2 形状 vs 4/5 消费**:`GET /api/repo-groups` → `[{repo_id, group_id}]` snake_case(server.go:852-862,handler 预分配保证空表为 `[]` 非 `null`)。Repos.vue(loadGroupRefs)与 APIs.vue(load)均按 `.repo_id/.group_id` 解构并 `|| []` 兜底——双侧一致,符合 Global Constraints 的新端点命名约定。
- **信封/契约**:两页对 `/knot/groups` 的 `{data}` 信封处理一致;`PUT /repos/:id/groups` body `{groupIds}` 与后端 `BodyParser` 标签一致;`GET /repos/:id/groups` → `{groupIds}` 回显一致。
- **权限**:读侧走 api 组 GET 统一 `feature:read`(server.go:182-199,/repo-groups 不在白名单),与 handleRepoGroups 同为读侧不加 require——与计划 Task 2 Step 5 一致;写侧 `entity:write`、成员 `org:write` 均未动。
- **Task 3 路由 vs 4/5/6 页面位置**:router.ts 8 个 children 与计划表逐项一致,组件齐备(Integrations.vue 新建;Probes.vue 并入探测开关卡);Task 4 落 `/settings/repos`、Task 5 落 `/apis`(不动)、Task 6 落 `/settings/projects`,无错挂。Layout 菜单 9 项齐。
- **命名/文案**:「服务与代码库」在 Settings 菜单、APIs.vue:447 toast、modal 提示三处一致;Repos 列头「API 分组」/按钮「分组挂靠」/modal 两段固定说明与计划逐字一致(含计划明文的半角逗号)。分区名 8 项与计划表逐字一致。
- 唯一不一致(风格级):新增文案一律半角标点,与全库既有全角惯例冲突(见 M-2)。

## B. Parked 项 triage(逐条)

### ① Knot 删分组不清理 repo_groups 死链 → 后续全量 PUT 400【Important,建议合并前修】

**风险链路(全部按最终代码核对,非推测)**:

1. APIs.vue:458 `delGroup` → `DELETE /api/knot/groups/:id`(Knot Mount 外部路由,按约束不可改)。全仓(internal/ + knotapi)无任何分组删除侧的 repo_groups 清理钩子;repo 删除侧有级联(TestDeleteRepoCascadesRepoGroups),**分组删除侧没有**。
2. 死行从两个读口泄给前端:`GET /repos/:id/groups`(ListRepoGroups,repo_groups.go:37-43,无 knot_groups 过滤)、`GET /repo-groups`(ListRepoGroupLinks,:55-61,同)。展示层(chips/侧栏/孤儿区)因按存活对象过滤而天然吸收——**泄漏口集中在回写路径**。
3. 触发 400:handleSetRepoGroups(server.go:834-842)对非空 groupIds 逐一 `CountGroupsByIDs` 校验,含死 ID → 400「存在无效的分组 ID」。受污染 repo 的三条 UI 回写路径全部中招:
   - **Repos 挂靠 modal**:openAttach 回显原始 groupIds(Repos.vue:168)——死 ID 无对应复选框、**不可见但留在 attachIds 里**;saveAttach(:176-186)任何保存(增/减/换)都携带死 ID → 400;
   - **APIs 对称差回写** saveGroupAttach(APIs.vue:414-426):byRepo 建自 /repo-groups 原始数据(:417),受影响 repo 的回写 ids 含死 ID → 400;
   - **建组挂靠** attachNewGroup(:398-407):GET 现状含死 ID → PUT 400。
4. **影响面**:删分组是本分支 UI 的一等操作;一旦发生,该 repo 的挂靠编辑即「随机失败」,错误文案无从指引。无数据损失(PUT 整体被拒);api_count/图谱不受死行污染(CountAPIsByRepo 走 join,死组无 apis)。隐性恢复路径仅「全不勾保存」(空数组跳过校验顺带清死行),用户不可发现。
5. **裁决与最小修法**(存储读层过滤;PUT 校验保留为安全网;全量替换语义在下次保存时顺带自愈死行):

```go
// repo_groups.go —— 两个读方法过滤已删除分组,HasTable 守卫照抄同文件 CountAPIsByRepo 的既有模式
func (s *Store) ListRepoGroups(repoID int64) []uint {
	out := []uint{}
	if !s.db.Migrator().HasTable("knot_groups") {
		return out // knot 表未建(首启窗口)
	}
	_ = s.db.Model(&model.RepoGroup{}).
		Where("repo_id = ? AND group_id IN (SELECT id FROM knot_groups)", repoID).
		Order("group_id").Pluck("group_id", &out).Error
	return out
}
// ListRepoGroupLinks 同理追加 Where("group_id IN (SELECT id FROM knot_groups)")
```

   配一个镜像 TestDeleteRepoCascadesRepoGroups 的回归测试(删 knot 分组后两读口不再返回死 ID)。
   **不建议**改 handleSetRepoGroups 静默丢弃死 ID——校验是防客户端 bug 的契约,弱化它换静默丢数据;也**不建议**前端过滤(两个页面 + 回显口逻辑分散,死行仍留库)。

### ② Dashboard/Chat/FeatureDetail push 旧路径【Minor,可留】

实测:Chat.vue:157,162 与 FeatureDetail.vue:505,510 push `/repos`、`/databases`;**Dashboard.vue 未发现任何旧路径 push**(台账表述略宽)。router.ts:34-40 静态 redirect 永久有效,链路不断,代价仅一次多余跳转。可与 M-2 一起归入后续清理 wave,不阻塞。

### 其余 parked 项 —— 均可留(并入 M 系列,见下)

| 来源 | 项 | 对应 |
| --- | --- | --- |
| task-2 | store 读层吞错惯例 / handler 无 HTTP 层测试 / 测试全字段比较 | M-10 |
| task-3 | 半角括号文案 / flex-1 无效类 / 旧路径 push | M-2 / M-11 / M-1 |
| task-4 | 孤儿列表页面级缓存 / 保存无防抖 / 空 catch 风格 / 无关 toast 外观(已 fix1 解决) | M-9 / M-4 / M-15 / 已关闭 |
| task-5 | M1 保存中可取消 / M2 部分失败无汇总 / M3 报告前提更正 | M-5 / M-6 / M-12 |
| task-6 | M2 loadMembers fire-and-forget / 角色 free text | M-7 / M-8 |
| task-7 | 一次性 /settings/repos→integrations 跳转未复现 | M-13 |

## C. Review Focus 五条闭环核验 —— 全部 PASS

| # | 焦点 | 结论 | 证据 |
| --- | --- | --- | --- |
| 1 | 空数组清空 | **PASS** | Repos.vue:176-186 saveAttach 无条件 PUT `attachIds`(可为空,无静默跳过);后端 SetRepoGroups(repo_groups.go:11-35)空列表=事务内先删不插;Task 7 Gherkin「空数组清空 ✓」UI+API 双侧 |
| 2 | 孤儿分组可见 | **PASS** | APIs.vue:36 `badge-warning 未挂靠`(repoNamesOf 空);Repos.vue:145-149 + :106-109 modal 孤儿警示区(动态显隐);数据源即 Task 2 端点,闭环;Task 7 浏览器验证 |
| 3 | 分组侧不误伤 | **PASS** | saveGroupAttach 对称差两循环互斥(「原挂不选」/「新选原不挂」不可能重复入 affected),回写基于最新全量映射仅增删 G;attachNewGroup GET→追加防重;四情形推演 + 13/13 curl + Task 7 换绑 [2,3] 不丢组;本评审逐行复核逻辑无缺陷 |
| 4 | 旧深链不 404 | **PASS** | router.ts:34-40 七条旧路径 redirect + :21 `/settings→/settings/integrations`,共 8 条全齐;Chat/FeatureDetail 旧 push 亦被兜住(见 ②);Task 7 深链复测过 |
| 5 | 改名不断链 | **PASS** | renameGroup 回显取自 repoLinks 当前值(非空);saveGroup 仅 PATCH name,勾选未变时对称差为空自然零 PUT;存储按 ID 关联且注释明示「repo 改名不断链」(repo_groups.go:2);Task 7 回显验证 |

## D. dist 产物一致性 —— PASS

- af170ae 提交内容核对:旧 hash 全删、新 hash 全增、index.html 指向新入口(index-7g6jTHjh.js / index-f--KziTI.css);emptyOutDir 无残留(新旧各 24 assets)。
- 特征串抽查:`repo-groups`/`分组挂靠`/`未挂靠`/`项目成员`/`服务与代码库` 分别命中 APIs、Repos、Projects、Settings 的新 bundle。
- **字节级验证**:本次评审以同 node_modules 在 /tmp 重建,与 `internal/webui/dist` `diff -rq` 完全一致(DIST-IN-SYNC);源码自 af170ae 后无改动。vite.config 的 proxy 改动不参与构建产物,且已核实对 Vite 5.4.21 行为正确。

---

## 分级发现

### Critical(无)

### Important(建议合并前修)

- **I-1** 即 parked ①:Knot 删分组留死链 → 受污染 repo 的三条挂靠回写路径全量 PUT 400。位置:internal/store/repo_groups.go:37-43、:55-61(读层不过滤死链)/ web/src/views/Repos.vue:168(原始回显)/ web/src/views/APIs.vue:403、:417(映射含死 ID)。修法见 B①(读层过滤 + 回归测试)。

### Minor(16 项,均可留)

- **M-1** Chat.vue:157,162 / FeatureDetail.vue:505,510 push 旧路径(redirect 永久兜底;Dashboard 实测无)。
- **M-2** 新增文案半角标点与全库全角惯例不一致;含 Layout.vue:52「功能（Feature）」→「功能(Feature)」的半角回归(brief 逐字所致,台账已列 fix wave 候选)。
- **M-3** 对齐报告正文判定列未按计划 Task 7 Step 3 更新:docs/prd-frontend-alignment.md:38(A1-2/C3 仍「缺失」)、:41(A2-3 仍「缺失」)、L124 缺失清单,与顶部「落地记录」(L10)矛盾;commit 信息「回写已完成」略超实事。5 分钟文档修正,不阻塞。
- **M-4** Repos saveAttach 无防抖:全量替换幂等,双击无害。
- **M-5** APIs 保存中可点取消:与既有 modal 行为一致(台账 M1)。
- **M-6** 挂靠部分失败无「已完成 N/M」汇总:modal 留开 + 基于最新映射重试自愈,拦截器有单点错误 toast(台账 M2)。
- **M-7** Projects loadMembers fire-and-forget:失败仅拦截器 toast,列表可能滞留旧值(台账 M2)。
- **M-8** 成员角色 free text:后端 SetProjectMember 确无枚举(model 仅 size:64 default:member),前端下拉+占位已尽力;垃圾角色串可入库,展示层无害。
- **M-9** 孤儿列表为页面级缓存:跨页改动需刷新本页(本页保存路径已刷新)。
- **M-10** Task 2 三项(读层吞错惯例 / handler 无 HTTP 层测试 / 测试全字段比较):与文件惯例一致、浏览器冒烟已补强。
- **M-11** Settings.vue 根节点 flex-1 相对非 flex 的 `<main>`(Layout.vue:34)为无效类:纯外观,布局不受损。
- **M-12** Task 5 M3(报告论证前提更正):纸面项,无代码影响。
- **M-13** 一次性异常(/settings/repos 首访曾跳 integrations,pre-seed 空库,不复现):全仓仅精确 `/settings` 会 redirect,无代码路径可解释;疑 dev 会话瞬态。记录监控,复现再查。
- **M-14** addMember 无 user/project 存在性前置校验(后端 FirstOrCreate 可造孤儿行):既有端点行为,前端下拉已约束输入,非本分支引入。
- **M-15** saveAttach/saveGroupAttach 空 catch:注释明示拦截器统一 toast,与 http.ts 实现核实相符,风格选择。
- **M-16** .gitignore 增 `data/` 后 `data/*.db*` 行冗余:无害。

### 做得好的

- 对称差回写算法正确且注释写明不变量(「绝不丢 repo 的其他分组」);建组 POST 成功即关 modal 防重复建组、失败留开可续传——错误路径设计有想法。
- openAttach/openMembers/saveGroup 三处竞态守卫齐,注释解释 why 而非 what。
- 死链在展示层被天然吸收(chips/侧栏均按存活对象过滤),唯一泄漏口正是回写路径——问题边界清晰,读层修一处即全闭环。
- TDD 证据链、逐任务 review/fix round 台账完整;dist 用 emptyOutDir 干净重建,无孤儿 hash。

## 后续步骤

1. **(合并前)** 按 I-1 最小修法在 repo_groups.go 两个读方法过滤死链 + 镜像回归测试;`go test ./internal/store/`。
2. (合并后)M-3 文档判定列更正;M-2/M-1 标点与旧路径 push 清理 wave。
3. (观察)M-13 若复现,抓路由时间线再议。
