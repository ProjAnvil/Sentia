# 版本规划简化 + 新 Tab 链接 + 论坛评论 + 统一 Markdown 编辑器（2026-11-20 第二批）

用户裁决四条：

1. **版本规划页**：sprint 展开后只显示对应业务需求（点击跳业务需求页），
   不再展开推导微服务。`GET /sprints/:id/services` 端点、SprintServices 推导、
   相关 UI/i18n 全删（直接切干净）。
2. **上级链接新 Tab**：详情页里的上一级跳转改为浏览器新标签页打开——
   DocsView 行内 业务需求/系统需求 链接、FeatureHeaderCard 的 版本规划/项目 chip、
   DefectDetail/PipelineDetail/ReleaseDetailPanel 的 业务需求 链接。
   列表页面包屑（回列表）保持同 Tab。
3. **论坛式评论**：业务需求、系统需求（spec 文档）、任务（plan 文档）详情的每个
   item 下有回复区——像论坛帖子：markdown 正文 + 图片/附件上传（粘贴支持）、
   作者或管理员可编辑（edited 标记）、不可物理删除。
4. **统一 Markdown 编辑器**：全部 markdown 编辑面收敛到
   `ui/MarkdownEditor.vue`（Vditor 4，IR 即时渲染模式）。选型理由：markdown 源文
   保真（后端存 md、DiffView 版本对比、agent 修订都以源文为准；Tiptap 类会把
   markdown 重排破坏 diff）、开箱上传钩子/工具栏、MIT。dist 自托管裁剪拷贝
   （lute/highlight/i18n/css ≈8M，mermaid/katex 等按需缺失仅降级），postinstall
   `scripts/copy-vditor.mjs` 与安装版本锁定。接入点：DocsView 手工编辑、
   SpecTab/PlanTab 草稿、Templates、KnowledgeBase、ReleaseModal。

## 评论数据模型与 API

- 表 `app_flow_comments`（GORM DocComment）：(entity_type, entity_id) 普通复合索引，
  entity_type ∈ feature|spec|plan（spec/plan 同为系统需求 id 但线程独立）；
  body=text；attachments=JSON `[{name,file}]`；author_id 键控编辑权。
- API：`GET|POST /api/comments/:type/:id`（POST multipart：body + files[0..n]，
  白名单 png/jpg/webp/gif/pdf/txt/md/csv/xlsx/docx/zip，单件 ≤10MB；
  octet-stream 视为未声明）；`PUT /api/comments/:id`（作者或 admin）；
  `GET /api/comment-files/:name`（白名单内容类型 + nosniff；图片/pdf inline，
  文档 attachment disposition）。
- 权限：读写都走 feature:read 项目门（能看就能回帖——论坛语义）。
- demo 种子：showcase feature 2 条 + main spec 1 条 + payment plan 1 条（双语 bundle）。

## 测试

- Go：internal/server/comments_test.go（全链：线程/附件上传与回读/内容类型头/
  作者授权/坏类型与未知实体）。
- 集成：run_fixture_tests.py 新增 comments case（线程+附件字节往返+越权 403+编辑）。
- fixture：app_flow_comments 表+种子行随 gen_fixture.py 重生成。

## 追加批（同日晚）：mermaid + 文档资产存储

- **mermaid**：copy-vditor 补 `js/mermaid`（自托管 ~3.4M）；编辑器 IR 内代码块即渲染。
  自研 renderMarkdown 对 ```mermaid 围栏输出 `<pre class="mermaid">`，新增
  `ui/mermaid.ts`（lazy import mermaid，securityLevel strict，单节点失败保源码）挂到
  所有 .md-body 渲染点（评论/KB/模板预览/Chat/发布面板）。
- **文档资产（一篇文档一个文件夹）**：在线 markdown 文档身份 = spec|plan × 系统需求 id；
  存储 `<dataDir>/doc-files/<type>-<id>/assets/<unixnano>.<ext>`（PRD 文件同风格的
  dataDir 根，但按文档分文件夹）。markdown 引用**相对路径** `assets/<file>`。
  - `POST /api/docs/:type/:id/assets`：multipart（files[0..n]）或 JSON `{urls}`
    （在线图抓取）。校验=stdlib：`http.DetectContentType` 魔数前缀 +
    `image.DecodeConfig` 头解析双保险（png/jpg/gif/webp；webp 仅嗅探）。在线抓取带
    SSRF 防护（仅 http(s)、拒私网/环回/链路本地、跳数≤3、15s 超时、5MB 上限），
    权限 prd:write。
  - `GET /api/docs/:type/:id/assets/:name`：feature:read 项目门；内容类型来自魔数、
    inline、nosniff、私有缓存 1d。
  - 编辑器：upload handler 上传后 `insertValue(![](assets/x.png))`；在线图 URL 粘贴 →
    先抓取再插相对引用；IR 内相对路径图片经 blob 加载（带 Authorization）。
- Go 测试：docs_assets_test.go（真 PNG 过/魔数伪装拒/服务头/坏类型/未知 SR/SSRF
  环回拒/在线非图拒/404 上游类/fake scheme 拒）。
