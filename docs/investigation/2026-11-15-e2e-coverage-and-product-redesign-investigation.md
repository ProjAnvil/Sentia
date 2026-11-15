# e2e 全功能覆盖盘点 + UIUX 审查 + 产品重设计建议

- 日期：2026-11-15（02:40 定时批次的自动化审查轮）
- 执行链：存量 e2e 基线实跑 → 功能面×用例覆盖矩阵 → 缺口补用例并实跑 → UIUX subagent 交互审查 → PM subagent 产品建议
- 状态：已完成（本档为交付物；改动全部留在工作树，未 commit）

---

## 1. e2e 基线实跑结果

- 命令：`cd web && npx playwright test`（chromium，双 webServer 冷启动）
- **101 passed + 1 skipped（E2E_SCV=1 门控例），1.5m，零失败、零重试抖动**
- 与既知基线一致（P1a 收尾 89 例 → 成员冷启动/交付档案/embedding 增量至 101+1）

## 2. 功能面 × e2e 覆盖矩阵

| 功能面 | spec（例数） | 覆盖评估 |
|---|---|---|
| 登录 | auth(2) | ✓ |
| 仪表盘+审批卡 | dashboard(3) | ✓ |
| 侧栏 IA/导航/RBAC 菜单 | navigation(5)+sidebar(6)+org-menuvis(5)+rbac(7) | ✓ 富 |
| **repos 页本体（注册表单/校验/落行）** | —（repo-scan 只经 API 造数） | ✗ **G1，本轮补** |
| repos 扫描体验 | repo-scan(5+1 门控) | ✓ |
| 代码浏览 drawer | code-browser(1) | ✓ |
| 知识库（读/管理/重建） | knowledge-base(9) | ✓ 富 |
| API 接口页（knot） | apis(9)+form-validation(1) | ✓ |
| 模板版本化 | templates(3) | ✓ |
| AI 感知派遣 | perception(3) | ✓ |
| 缺陷管理 | defect(8) | ✓ 富 |
| 枚举/库表设计 | designs(2) | ✓ |
| 功能详情/系统需求/pipelines 路由 | feature-detail(2)+system-requirements(3)+pipelines(3) | ✓（流水线本体创建流未覆盖，见 §3） |
| workflow HITL | workflow-pause(1)+confirm-dialog(2)+dashboard 审批 | 部分（gate 确认主链有，节点级编排无） |
| 交付档案 | feature-archive(7) | ✓ |
| 成员冷启动 | onboarding(5) | ✓ |
| **成员/项目管理本体（列表/新建/成员弹窗）** | — | ✗ **G2，本轮补** |
| **设置通用页（语言卡/分组结构）** | 仅 Embedding 卡有 E7-E12 | ✗ **G3，本轮补** |
| **AI 助手对话 UI** | 仅 feature-archive 借 POST /api/chat 一例 | ✗ **G4，本轮补** |
| embedding 设置 | embedding-settings(6) | ✓ |
| i18n | i18n(3) | ✓ |
| 审计/分页 | audit(3)+data-table(1) | ✓ |

## 3. 本轮补充的用例（4 个新 spec，7 例，全部实跑通过）

| 文件 | 用例 | 针对缺口 |
|---|---|---|
| web/e2e/repos-crud.spec.ts | 空提交字段级校验不发请求；名称+本地路径保存落行（auto-perception 到 terminal 后清理） | G1 |
| web/e2e/projects-members.spec.ts | 新建项目空提交校验；API 造项目 → 行可见 + 成员弹窗空态/添加区 | G2（物料域本体首例） |
| web/e2e/settings-general.spec.ts | 语言卡切 English 即时生效/顶栏跟随/刷新保持/切回恢复；Embedding 卡与子导航同页在位 | G3 |
| web/e2e/chat.spec.ts | 发送问题：用户气泡先渲染，degraded 检索回复气泡随后非空落位 | G4 |

实现要点：名称输入无 label 绑定，按「legend 文本 → fieldset → input」结构定位（daisyUI 红线不用样式 class）；projects 列表挂载时拉取，必须先 API 造数再 goto；chat 断言基于 demo 未配 llm.base 的 degraded 分支（feature-archive 先例）。

**仍存的覆盖缺口（未补，记录在案）**
- 流水线本体：新建流水线提交后的节点编排/推进/gate 全链（/pipelines/new 仅断言页面渲染）
- 物料关联域：设计物料与 repo/需求的关联编辑、图谱边（P2 图谱 UI 落地后补）
- Chat 深水区：流式中断重发（resend）、会话切换、引用跳转
- i18n en 的全页扫（现抽查 Dashboard/Repos/Defects 三页）

## 4. UIUX 交互审查（UIUX subagent 产出）

覆盖 7 条主流程约 30 个文件，只读源码推演，全部定位到文件:行。**未发现 P0 级阻断缺陷**；成熟模式（四态契约/usePolling 降级/FeedbackHost 焦点管理/KB 草稿 stash）已在位。问题集中在**反馈一致性、禁用语义、破坏性确认 tone、移动端与键盘可达性**四类。

### 4.1 模式级交互债（A-J，跨流程反复出现）

| # | 问题 | 要点 |
|---|---|---|
| A | **错误反馈双通道合并成「×2」徽标** | http.ts interceptor + 33 处 view catch 双 toast 去重后渲染「×2」——全站每次操作失败的默认呈现都是错的。单点修复全站收益，优先级最高 |
| B | 破坏性确认 tone 不统一 | 33 处 confirmDialog 无 danger（删 repo/删 API 分组/KB regenerate 覆盖手工编辑均在）；同页双标（Repos del vs scanForce） |
| C | 「不可用」三种禁用语义并存 | btn-disabled class（可聚焦）/ 真 disabled（出 tab 序）/ aria-disabled 仍可点击 |
| D | 角色拒绝表达缺矩阵 | 无权限在同产品分别表达为：灰化+title / section 隐藏 / 菜单灰化可进页 / 无 gate |
| E | 行操作布局三种范式 | More▾ dropdown / 全平铺 / hover 显隐（后者触屏不可达，GroupAside/APIs） |
| F | Tabs 三套实现 | FeatureDetail（完整 tablist+方向键）/ KnowledgeBase（tablist 无键盘）/ Repos KB modal（纯视觉） |
| G | 编辑器 dirty-guard 只有 KB 有 | spec/plan/需求/发布说明编辑切走即丢稿，全站无 beforeunload |
| H | 点击→await→弹窗中间态黑洞 | ApiFormModal.openEdit、Repos showFiles/showKB 等点击后静默等待 |
| I | 表格体系分叉 | DataTable 完整 vs 手写 table（无分页/空态/a11y，ApiTable/FeatureDetail 多处） |
| J | 移动端断点只做到 Layout 层 | Chat 双栏、Settings 子导航、GroupAside hover 操作在 <lg 不可用 |

### 4.2 流程级 P1 摘要（择要，全文见审查报告）

- **Repos**：删除 repo 无 danger；扫描终态跨会话丢失（切页回来无提示）；新建表单无法创建不挂项目的 repo（导入向导可以，双入口分叉）
- **KB**：regenerate 覆盖手工编辑无 danger；dirty guard 不覆盖路由级离开
- **APIs**：删分组/删接口无 danger；分组侧栏 hover 操作触屏不可达、整列无键盘可达性
- **工作流**：用例结果 select 保存失败不回滚；run 切换列表无键盘；「启动工作流+派发」双主 CTA；gate 通过无确认而拒绝反而要理由（不对称）；审批 pending 数无全局承载（不进 header 徽标）
- **设置**：子导航无响应式断点（375px 下内容区约 100px）；Embedding 加载失败静默显示假默认值可被保存
- **Chat**：中文 IME 候选确认回车直接发送（zh-first 产品高频损伤）；双栏无断点；会话列表无键盘可达；流式中无停止按钮；切会话时流内容静默丢失

**修复优先级建议（UIUX 结论）**：A → B/C（一次约定全站收益）→ GroupAside/Chat/Run 列表三处键盘/触屏不可达 → 各页 danger 补齐与 dirty-guard 下沉。

## 5. 产品重设计建议（PM subagent 产出，全文见 docs/investigation/2026-11-15-product-redesign-recommendations.md）

**产品判断**：最大风险 = 信任赤字——产品卖金融级治理（HITL gate/交付归档/Audit），但失败呈现系统性失真（模式 A ×2 误报）、不可逆操作无警示（B）、创作内容可无声丢失（G）、异步终态丢失四处同时失守，且承载核心承诺的流水线编排主链恰是 e2e 盲区。最大机会 = 资产已就绪、动线未成型——六大资产域 e2e 全绿证明供给侧成熟，缺「现在轮到我做什么」（审批/任务全局承载）与「与我相关的东西在哪里」（物料关联/引用跳转）两条动线。

**交互重设计清单**：
- **P0×5**：错误单通道（A）/ danger 确认体系（B）/ dirty-guard 全域化+草稿（G）/ IME 组合期不发送 / 扫描终态持久可见——均附 Gherkin 验收
- **P1×8**：审批全局承载（header 徽标→收件箱）、gate 确认对称、双 CTA 归一、repo 挂靠口径一致化、禁用二态化（C）、角色拒绝矩阵（D）、行操作统一（E）、意图加载（H）
- **P2×4**：Tabs/表格体系收敛（F/I）、搜索命中高亮等打磨
- 每条标注与既有 uiux-p0/p1p2 design 文档的对齐关系（增量而非重开决策）

**产品形态提案**（三选向 + 负面清单）：
1. **工作流收件箱**（M）：审批/待办从 FeatureDetail 局部升为全局一等概念；探针 = header 徽标（S）先行 + 审批人访谈/埋点验证
2. **资产消费动线**（M）：执行 material-relations 已拍板口径，把 repo-KB-API-物料的「溯源路径」编织成主动线；先做溯源演练计时验证
3. **Chat 定位**：建议先冻结观察（C），IME 修复后凭数据在「工具」vs「入口」间裁决；移动端仅承诺「通知+审批可达」
4. **负面清单**（证据不支持）：全响应式移动端、design system 重写、Chat 继续加深、新建审批引擎、物料图谱先行、逐点手改 66 处确认/双 toast

**待决问题**（决策后再启第三波）：repo 挂靠口径、Chat 审计留痕、扫描频率数据、RBAC 矩阵归属、审批 SLA 是否存在。

## 6. 验证与遗留

- 全量回归：基线 101+1 skipped → 补缺后 **108 passed + 1 skipped（1.5m，零失败零回归）**
- vitest：`cd web && npx vitest run` → **218 passed**
- `make lint-error-codes`：PASS 4/4（本轮只加 e2e spec 与文档，无 Go/前端产品码改动）
- 本轮改动未 commit（4 个 e2e spec + 本文档 + PM 建议文档），留在工作树待审
- 遗留风险：新增 4 spec 与共享 server 的数据隔离走「API 造数 + finally DELETE」既定模式，可重复跑；chat 用例依赖 demo degraded 分支，配了 llm.base 的环境行为不同（断言只锚气泡非空，兼容）
