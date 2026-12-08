# 纯图片资产：一次上传 + 只读 Lightbox 规格

| 项 | 值 |
| --- | --- |
| 日期 | 2026-12-06 |
| 状态 | v3 最小可上线（用户 2026-12-06 裁决） |
| 范围 | 评论 composer、item 表单、spec/plan 编辑器、只读展示面、Lightbox |
| 门禁 | `CGO_ENABLED=0 GOOS=windows`。不引入 cgo、Python 运行时、MCP server、新 errcode |
| 前版 | v1 与 v2 全文已删除。三方审计结论归档于 `.workbuddy/memory/2026-12-06.md`，不再是本 spec 的一部分 |

## 0. 裁决

本版只做四件事：贴、发、看、点开放大。

1. **一次请求**。粘贴期只在浏览器。点发送时一个 multipart 完成上传与保存。
2. **一张表**。只建 `image_assets`。不建引用表，不建状态机。
3. **正文存稳定 URL**。`/api/image-assets/<id>/file`。不写相对路径。
4. **不自动删文件**。删文件不可逆。本版 `image-files/` 只增不减。
5. **AI 转录不做**。Vision、OCR、向量索引、去重全部不做。

一次请求是本版的核心。它消掉 claim、pending、过期、清扫、转录、索引这套独立生命周期。

## 1. 上传契约

### 1.1 请求

按端点发一个 multipart。字段固定：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `body` | form string | 正文。含 `draft:<uuid>` 占位 |
| `files[0..n]` | form file | 图片字节。`n+1 <= 8` |
| `draftIds[0..n]` | form string | 与 `files[i]` 一一对应。值为裸 uuid，不带 `draft:` 前缀 |
| `ctx` | form string | 见 §1.4。仅 item 表单需要 |

`body` 用 `FormValue` 读，与 multipart 不冲突。现有 `comments.go:107` 已是此写法。

### 1.2 三方集合校验

设 `D` = 正文中全部 `draft:<uuid>` 的 uuid 集合。`I` = `draftIds[i]` 集合。

服务端依次校验：

1. `len(files) == len(draftIds)`。
2. `I` 无重复。
3. `D == I`。缺一即 `VALIDATION_INVALID_PARAM`。
4. 每个 `draftId` 格式合法 uuid。

禁止用数组位置推断映射。映射键只有 `draftId`。

### 1.3 响应

`201`，裸数组。不包 `rows`。

```json
[
  {
    "draftId": "9f1c…",
    "id": 42,
    "url": "/api/image-assets/42/file",
    "width": 1600,
    "height": 900
  }
]
```

`draftId` 回显给客户端做完整性校验。客户端不自行替换正文。服务端替换后写库，客户端重载取回。

校验规则：正文每个 `draft:` 恰有一行，无多余行。失败则整请求报错。

### 1.4 端点与 owner 映射

`owner_type/owner_id` 表示权限域，不表示所属记录。同一实体下多张图共享同一 owner，权限一致。

| 端点 | 改动 | `owner_type` | `owner_id` | 读侧 gate |
| --- | --- | --- | --- | --- |
| `POST /docs/:type/:id/comments` | multipart 加 `files`/`draftIds` | `:type`（feature / defect） | `:id` | `projectOfDocComment` + `feature:read` |
| `PUT /system-requirements/:id/content` | JSON 改 multipart，字段 `kind`/`content`/`files`/`draftIds` | `system_requirement` | `:id`（SR id） | `projectOfSystemRequirement` + `prd:write` |
| `POST /defects`、`/features`、`/testcases` 的保存 | 先插实体拿 id，同一请求带图 | `defect` / `feature` / `testcase` | 新建实体 id | 对应 `projectOf*` + `mdAssetAction` |

`handleSaveSpec` / `handleSavePlan`（`specplan_handlers.go:29-99`，URL id = feature id，body 带 `system_requirement_id`）**本版不改**，保持 JSON 不带图。只改 DocsView 实际调用的 `PUT /system-requirements/:id/content`。

`docAssetDir`（`docs_assets.go:36-47`）的 `:id` 是 SR id。新链路不用它。

### 1.5 服务端顺序（补偿式事务）

文件写不在 DB 事务内。顺序固定：

1. 解析 multipart，跑 §1.2 校验，跑 §1.4 权限校验。
2. 逐图 `Verify`（§5）。全部在内存完成，不落盘。
3. 生成 UUID 与最终路径（§3）。
4. `MkdirAll(0750)`，逐个原子写：同目录 `os.CreateTemp` → `Chmod(0640)` → `Write` → `Sync` → `Close` → `os.Rename`。
5. 任一写失败：删本轮已写文件，返 `INTERNAL_ERROR`。
6. DB 事务：插 `image_assets` 行 → 按 `draftId` 把正文 `draft:<uuid>` 换成 `/api/image-assets/<id>/file` → 插或更新业务实体 → `commit`。
7. DB 失败：删本轮全部已写文件，回滚。

先落盘后写 DB。进程崩在 4–6 之间会留下无行孤儿文件。它不进任何正文，页面读不到，本版不清理。这是「不自动删」的代价，已接受。

### 1.6 权限动作表

不新增动作，不新增 errcode。复用现有：

| ctx | action | 项目解析 |
| --- | --- | --- |
| comment | `feature:read`（project-scoped） | `docCommentTarget` / `projectOfDocComment` |
| spec / plan | `prd:write` | `projectOfSystemRequirement` |
| defect | `defect:write` | `mdAssetAction` |
| feature | `feature:write` | `mdAssetAction` |
| testcase | `testcase:write` | `mdAssetAction` |
| chat | 本版不接内联图 | — |

`chat:write` 不存在。真实动作是 `chat:use`（`chat_handlers.go:99,268`）。本版不改 chat。

## 2. 数据模型

只建一张表。`internal/model` 包，风格对齐 `types.go`：`time.Time`、snake_case `json` tag、`TableName` 常量。

```go
type ImageAsset struct {
    ID        int64     `json:"id" gorm:"primaryKey"`
    UUID      string    `json:"uuid" gorm:"uniqueIndex;size:36"`
    Ext       string    `json:"ext" gorm:"size:8"`      // "png" | "jpg"，不带点
    MimeType  string    `json:"mime_type" gorm:"size:32"`
    Width     int       `json:"width"`
    Height    int       `json:"height"`
    Size      int64     `json:"size"`
    SHA256    string    `json:"sha256" gorm:"size:64"`
    OwnerType string    `json:"owner_type" gorm:"index:idx_owner,priority:1;size:32"`
    OwnerID   int64     `json:"owner_id" gorm:"index:idx_owner,priority:2"`
    CreatedBy int64     `json:"created_by"`
    CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
}
```

无 `Status`。无 `ExpiresAt`。无 `Transcript*`。无 `image_asset_refs` 表。

注册到 `migrateBase`（`store.go:176-206`），用 `&model.ImageAsset{}`。TableName 用常量加入 `internal/model/table.go`。

删业务实体时**不删行、不删文件**。本版无级联。

## 3. 存储

单一目录：`<storageRoot>/image-files/<uuid>.<ext>`。用 `s.storageRoot()`，不用 `s.DataDir`。`storageRoot()` 会从 DB 读 `storage.dataDir` 并回退 startup 值（`paths.go:28-37`）。

不按文档建目录。不按 owner 分目录。物理路径不进正文。

`storageMigrateItems`（`storagemigrate.go:235-258`）补一项：

```go
{"image-files", filepath.Join(srcRoot, "image-files"), true}
```

candidate 需要 `name/path/dir`。`migrateItem` 会生成 `dst/size`。既有五套上传目录是否一并补，另案。

**不自动删文件**。无引用表时无法判定安全删除集。清理需要单独一轮 spec。

## 4. 读取

`GET /api/image-assets/:id/file`。

1. 按 `id` 查 `image_assets`。无行 → `404`。
2. 按 `owner_type/owner_id` 过与所属实体相同的 gate（§1.6）。不按路径鉴权。
3. 读 `<storageRoot>/image-files/<uuid>.<ext>`。缺文件 → `404`。
4. `Content-Type` 取 DB `MimeType`。加 `X-Content-Type-Options: nosniff`、`Content-Disposition: inline`。

不做 `410`。不做占位图。文件不该消失；真消失即异常，前端 `<img>` 显示破图。

CSP 设在主应用域：`img-src 'self' blob:`。设在图片二进制响应上浏览器不执行。

跨实体引用：用户把 A 实体图片 URL 贴进 B 实体正文时，服务端保存时校验 `owner` 与当前实体一致，不一致即拒。本版不做共享。

### 4.1 读侧改造点

`assets/` 相对引用全部退役。逐点改：

| 位置 | 改动 |
| --- | --- |
| `web/src/views/features/FeatureHeaderCard.vue:37` | `mdAssetUrl` 不再剥 `assets/` |
| `web/src/views/DefectDetail.vue:397` | 同上 |
| `web/src/ui/MarkdownEditor.vue:223-226` | `assetApiPath` 不再映射到 `/md-files/` |
| `DefectDetail.vue:218`、`FeatureHeaderCard.vue:197` | `:asset-url` 注入点改语义或移除 |
| `MarkdownEditor.vue:234`、`MarkdownView.vue:52` | hydrate 选择器改 `img[src^="/api/image-assets/"]` |
| `MarkdownEditor.vue:282` | observer `attributeFilter` 同步 |
| `MarkdownEditor.vue:293-295` | `stopAssetHydration` 回写逻辑同步 |
| `web/src/ui/__tests__/MarkdownEditor.spec.ts` | 12 处 `assets/` 期望值同步 |

正文已是绝对 API 路径。`assetUrl` prop 只保留为空值兼容，不再做路径映射。

`data:` 透明 GIF 只作 DOM 占位（`MarkdownView.vue:69`），不写 Markdown 源。allowlist 拒 `data:` 与它不冲突。

## 5. 安全

### 5.1 Verify

新增 `internal/imageasset.Verify`。签名与结构：

```go
type Meta struct {
    Clean  []byte
    Format string // "png" | "jpeg"
    Mime   string // "image/png" | "image/jpeg"
    Ext    string // "png" | "jpg"，不带前导点
    Width  int
    Height int
    Size   int64
    SHA256 string
}

func Verify(raw []byte) (Meta, error)
```

常量：`MaxBytes = 10 << 20`、`MaxPixels = 40_000_000`、`MaxEdge = 12_000`、`MaxImages = 8`。

顺序固定：

1. `io.LimitReader` 限流读。超限 → `PAYLOAD_TOO_LARGE`。
2. 魔数白名单：PNG / JPEG / GIF / WebP。其余 → `VALIDATION_INVALID_PARAM`。
3. `DecodeConfig` 卡 `Width*Height <= MaxPixels` 与双边的 `MaxEdge`。超限 → `VALIDATION_INVALID_PARAM`。
4. 完整解码。WebP 显式调 `golang.org/x/image/webp` 的 `DecodeConfig` / `Decode`。不用 `image.Decode` 走 WebP，因为 `RegisterFormat` 的 mask 是 `RIFF????WEBPVP8`，只覆盖 VP8 有损。
5. 重编码。PNG → `png.Encode`；JPEG / WebP / GIF → `jpeg.Encode`（质量 85，取首帧）。
6. 填 `Meta`。`Size` 取 `len(Clean)`。

下划线导入只需 `_ "image/png"`、`_ "image/jpeg"`、`_ "image/gif"`。`golang.org/x/image` v0.47.0 已在 `go.mod:86`（indirect），import 后 `go mod tidy` 转 direct。纯 Go，守住 `CGO_ENABLED=0` 门禁。

产物只有 png 与 jpeg。GIF 动图丢帧，WebP 转 JPEG，这是产品裁决。重编码剥离 EXIF、GPS 与 polyglot 尾部。

`Ext` 不带前导点。落盘时显式拼 `"." + ext`。现有 `sniffImage`（`docs_assets.go:58-80`）返回 `.png` 带点，且 WebP 只嗅头。**不复用**，新链路只调 `Verify`。

不新增 errcode。错误全部映射到 `VALIDATION_INVALID_PARAM` / `PAYLOAD_TOO_LARGE` / `INTERNAL_ERROR`。`errcode_test.go:158-162` 的 92 断言与 `codes.go:29-30` 计数注释不动。

### 5.2 存量附件分流

`comments.go:69-85,121-140` 与 `defects.go:340-347` 只查扩展名与声明 MIME。本版按扩展名分流：

- `png/jpg/jpeg/gif/webp` → 走 `Verify`，存重编码产物。
- `pdf/txt/md/csv/xlsx/docx/zip` → 保留原有独立校验。**不得把全部附件收口到 `Verify`**。

`comments_test.go:82-91` 的假字节 `"\x89PNG fake"` 会失败。换成真实可解码的最小 PNG / JPEG，或把该用例列入预期变更。

### 5.3 renderMarkdown 图片规则

`web/src/ui/markdown.ts` 当前不产 `<img>`。新增规则，顺序固定：

1. 图片规则**排在**链接规则（`:39-42`）之前。
2. 先 park 整个图片 token，再跑链接规则。
3. 目标用锚定 allowlist：仅 `/api/image-assets/<id>/file` 与 `draft:<uuid>`（仅编辑态）。
4. 命中 → 产出 `<a data-pswp data-pswp-src="…"><img src="…" alt="…"></a>`。
5. 未命中 → **整段丢弃**。不保留字面文本。

第 5 条是安全要求。若保留字面文本，`![x](http://evil/x.png)` 会被链接规则二次匹配成 `!<a href="http://evil/x.png">x</a>`，allowlist 被架空。

`web/src/views/Chat.vue:521` 的 parking 正则加 `<img[^>]*>`，避免 alt 含 `[1]` 时把 `<button>` 插进属性值。Chat 本版不接内联图，但共用 `renderMarkdown`，需防串味。

## 6. 前端

### 6.1 草稿池

粘贴或选图时：

```ts
const id = crypto.randomUUID()
const url = URL.createObjectURL(file)
pool.set(id, { file, url })
insertMd(`![截图](draft:${id})\n`)
```

`blob:` 与 `data:` 都不写进 Markdown 源。源里只放 `draft:<uuid>`。

revoke 时机：移除图片、提交成功、`onBeforeUnmount`。**提交失败不 revoke**，用户要能重试。

不需要 `createImageBitmap`。宽高由服务端响应给出，Lightbox 用 `img.naturalWidth/naturalHeight`。不需要 jsdom mock。

### 6.2 编辑器

`web/src/ui/MarkdownEditor.vue` 逐函数改：

| 函数 | 改动 |
| --- | --- |
| `uploadDocAssets`（`:133-152`） | 不再立即 POST。改为本地入池 |
| `insertAssetRows`（`:123-127`） | 插入 `draft:<uuid>`，不插 `assets/<file>` |
| `ingestOnlineImage`（`:177-187`） | **关闭**。本版不支持在线 URL 图片 |
| `DocAssetRow`（`:75-79`） | 形状改为 `{ id, file, url }` |
| `assetApiPath` / `hydrateAssetImgs` / `loadAsset`（`:223-277`） | 见 §4.1 |
| MutationObserver（`:234`、`:282`） | 选择器加 `img[src^="draft:"]`，把 src 换成 blob URL |
| `defineExpose`（`:372-375`） | 加 `commit(ctx)`，由各保存点调用 |

Vditor 的 Lute 在 `SetSanitize(true)` 下保留 `draft:` scheme，不改写。渲染出 `<img src="draft:…">`，靠 MutationObserver 换 src。

`renderMarkdown`（§5.3）只服务 `v-html` 读面。Vditor 预览不走它，allowlist 管不到编辑态。编辑态安全靠 blob URL 池与不序列化进源。

### 6.3 保存点

全库 `<MarkdownEditor>` 挂载 9 处。按 `hasUpload()` 过滤后，需接一次 multipart 的 6 处：

- `web/src/views/Defects.vue:161`
- `web/src/views/FeaturesNew.vue:47`
- `web/src/views/DefectDetail.vue:339`
- `web/src/views/PlanTab.vue:107`
- `web/src/views/SpecTab.vue:149`
- `web/src/views/docs/DocsView.vue:407`（`saveEdit()` 的 JSON PUT 改 multipart，见 §1.4）

`Templates.vue:190`、`ReleaseModal.vue:43,44` 的 `hasUpload()` 为 false，不产图，不改。

`DocsView.vue:404-412` 读态是 `<pre>{{ … }}</pre>`，不渲染图，不改。

### 6.4 只读面 hydration

三处不走 `MarkdownView`，需各自接 authed blob fetch + 注入：

- `web/src/ui/CommentThread.vue:49,178`：`renderMarkdown(c.body)` + `v-html`，补 assetUrl/hydrate。
- `web/src/views/DefectDetail.vue:141`：评论正文是 `{{ c.body }}` 纯文本，改 `v-html` + hydrate。
- `web/src/views/Chat.vue`：本版不接内联图，保持文本。

CommentThread 的 `attachmentURLs`（`:175`）是 `/comment-files/` 附件缩略图，另一套，不改。

`postComment`（`web/src/api/comments.ts:38-43`）加 `draftIds[i]` 与 `files[i]`。`editComment`（`:46-47`）是纯 JSON，编辑态 textarea 无 paste。本版编辑态不支持加图，只保留已有 URL。

### 6.5 Lightbox

PhotoSwipe 5.4.4。MIT，零运行时依赖。

```ts
import PhotoSwipeLightbox from 'photoswipe/lightbox'
import 'photoswipe/style.css'
// pswpModule: () => import('photoswipe')
```

`children: 'a[data-pswp]'`。`<a>` 带 `data-pswp-src`、`data-pswp-width`、`data-pswp-height`。宽高在 hydrate 的 `img.onload` 后按 `naturalWidth/naturalHeight` 写入，不加额外端点。

实施前核 5.4.4 `_domElementToItemData` 的 dataset 读取行为。若 `<a>` 方案不成立，改用 `domItemData` filter 从 `element.dataset` 直读。

替换 `web/src/ui/preview/ImagePreview.vue:21-23` 的 `AppModal + img`。`web/package.json` 加 `photoswipe ^5.4.4`。

## 7. 测试

### Go

- `Verify`：魔数白名单、40MP / 12000 边拒绝、完整解码拒绝 PNG 头加垃圾尾、WebP VP8L 与 VP8X 显式解码、GIF 首帧、重编码剥离 EXIF 与 polyglot 尾部、产物只有 png/jpg、`Ext` 无前导点。
- `§1.2` 三方集合：`D == I`、缺 draftId、重复 draftId、files 与 draftIds 数量不等。
- `§1.5` 补偿：写盘中途失败删已写文件、DB 失败删全部已写文件、事务提交后正文无残留 `draft:`。
- 权限：跨实体 URL 引用拒绝、越权读 `GET /:id/file` 拒绝、各 ctx 的 action 映射。
- 存量：`comments.go` / `defects.go` 按扩展名分流，非图片附件仍通过，`comments_test.go` fixture 换可解码字节。
- `errcode_test.go` 92 断言保持不变。

### vitest

- `renderMarkdown`：图片规则先于链接规则、被拒外链图片不产 `<a>`、`draft:<uuid>` 产出、锚定 allowlist 拒 `data:` / `javascript:` / 外链 / `//`。
- 草稿池：revoke 时机、提交失败不 revoke、`blob:` 不进源。
- hydration：`/api/image-assets/<id>/file` 选择器命中、跨实体拒、破图占位。
- 12 处 `MarkdownEditor.spec.ts` 的 `assets/` 期望值同步。

### Playwright

- 粘贴 → 编辑器内可见 → 不刷新不发请求（拦截网络）。
- 点发送 → 一个 multipart → 正文存稳定 URL → 重载可见。
- 点开放大 → PhotoSwipe 打开、缩放、Esc 关闭。
- 提交失败 → 草稿保留、可重试。
- 魔数伪造文件被拒、超尺寸被拒。

## 8. 实施顺序

1. 加 `photoswipe ^5.4.4`，`go mod tidy` 把 `golang.org/x/image` 转 direct。
2. 建 `internal/imageasset.Verify` + Go 用例。
3. 建 `model.ImageAsset`、TableName 常量、`migrateBase` 注册、`storageMigrateItems` 补 `image-files`。
4. 加 `POST` 上传解析与 `GET /api/image-assets/:id/file`（含 gate 与 `nosniff`）。
5. 改四个保存端点为一次 multipart（§1.4）+ 补偿式事务（§1.5）+ Go 用例。
6. 改 `renderMarkdown` 图片规则（§5.3）+ `renderInline` parking + Chat parking 正则。
7. 改 `MarkdownEditor` 草稿池与 MutationObserver（§6.1–§6.2），逐个接 6 个保存点（§6.3）。
8. 改 `assetUrl` 三处硬解析、两处注入、两处 hydrate 选择器与回写（§4.1），同步 12 处测试期望。
9. 改 `CommentThread` / `DefectDetail` 评论面 hydration 与 `postComment` 字段（§6.4）。
10. 接 PhotoSwipe，替换 `ImagePreview.vue`（§6.5）。
11. `comments.go` / `defects.go` 按扩展名分流 `Verify`（§5.2），换测试 fixture。
12. 主应用域 CSP 加 `img-src 'self' blob:`。
13. 跑全量门禁：`go build ./...`、`go test ./... -count=1`、web typecheck、vitest、Vite build、Playwright。

第 11 步不能后置。存量附件无魔数检测是存储型 XSS 面。

## 9. 非目标

本版全部不做：

- 清理策略、`image_asset_refs` 引用表、三态、`unused_at`、`410 Gone`、dry-run、清扫 job。
- 每用户配额、缩略图、原图/缩略图双路径。
- AI 转录、Vision provider、`llm.FeatureImageVision`、转录状态、向量索引、`RemoveIndex`。
- `POST /claim`、`pending`/`bound`、`expires_at`、24h 清扫、SHA256 去重。
- 在线 URL 即时下载例外（本版关闭 `ingestOnlineImage`）。
- Chat 内联图片、编辑态加图、跨实体图片共享。
- 新增 errcode、改 `ProviderFeatures`、改设置页枚举。
- 四套存量图片存储迁移；`prd-files` / `doc-files` / `md-files` / `comment-files` / `defect-files` / `chat-files` 的迁移补项。
- pptx 预览。

`image-files/` 只增不减。文件夹变大后如何安全清理，另开一轮 spec。届时先建引用表并跑满一个 dry-run 周期，再考虑删盘。

**警告**：删文件不可逆。无引用表时不要自动删。
