# 上传 PRD 开工·多格式+原件存储+图片转录向量化规格(PRD Multiformat Upload Spec)

| 项 | 值 |
| --- | --- |
| 日期 | 2026-11-17 |
| 状态 | v1(用户三轮裁决已齐:①支持 docx/xlsx/PDF 图片;②原件存本地+前端预览+图片文字向量化;③B1 分批砍全局截断) |
| 关联 | 错误码体系 spec(信封/77 码)、scale-readiness(GOOS=windows 门禁)、platform-hardening(storageRoot/DataDir)、design-auto-perception(NewChatModel 复用) |

## 0. 裁决记录

1. **格式**:pdf/txt/md 现状之外新增 docx、xlsx;PDF 内嵌图片必须提取。
2. **存储**:原件存本地 `<storageRoot>/prd-files/`,不做分布式、**不搞 StorageProvider 抽象层**(未来需要再换文件服务)。
3. **预览**:前端可预览 pdf/docx/xlsx/图片;后端只负责出原件二进制。
4. **核心目标**:文件文字 + **图片中的文字**(转录语义,非泛语义描述)→ 向量化 → 本地向量库(rembed 管线)。
5. **B1 输入无全局截断**:按文档分批(map-reduce)喂 LLM,单文档超限按 h2 分片;100k rune 全局截断废除。
6. **Description 解耦**:上传**不再写** feature.Description——Description 回归纯手写字段;PRD 全文活在 prd_documents 产物里(覆盖丢档问题连根消除)。

## 1. 选型(已在线查证 license/维护,2026-11-17)

后端(全纯 Go,过 `CGO_ENABLED=0 GOOS=windows` 门禁):

| 用途 | 选择 | 说明 |
| --- | --- | --- |
| PDF 文字 | ledongthuc/pdf(现状不动) | GetTextByRow 行序质量好 |
| PDF 图片 | **pdfcpu v0.16.4**(Apache-2.0) | `api.ExtractImagesRaw` 内存返回;DCT/Flate/CCITTFax/JPX/JBIG2 |
| docx | **自研** archive/zip + encoding/xml(~200 行) | word/document.xml 正文+表格;word/media/* 图片;零新依赖 |
| xlsx | **excelize/v2 v2.11.1**(BSD-3) | `Rows()` 迭代+`GetPictures`;`Options{RawCellValue:true}` 关公式求值 |
| 图片理解 | **视觉 LLM 非 OCR** | 纯 Go 无生产级 OCR(全 cgo 破门禁);fork projanvil/langchain-golang v0.14.0 `messages.ImageBlock{Base64,MimeType}`+openai partner data-URI 转换,零新依赖 |

拒绝:unipdf/unioffice(商业 EULA)、fumiama/go-docx(**AGPL-3.0**)、一切 cgo、老 .doc(报错引导另存 .docx)。

前端(见 §8):vue-pdf-embed 2.1.7 / docx-preview 0.4.1 / SheetJS 官方 CDN 0.20.x / 自研 daisyUI lightbox。@vue-office 全家桶出局(停更+内嵌 pdfjs 3.38.1 未修 CVE-2026-16633)。

## 2. 数据模型与存储

表 `prd_documents`(model/types.go 新增,注册进 store.go migrateBase AutoMigrate):

```go
type PRDDocument struct {
    ID             int64     `gorm:"primaryKey;autoIncrement"`
    FeatureID      int64     `gorm:"index;not null"`
    OriginalName   string    `gorm:"size:255;not null"` // 展示/Content-Disposition 用
    Ext            string    `gorm:"size:16;not null"`  // pdf/docx/xlsx/md/txt
    MimeType       string    `gorm:"size:128;not null"` // 白名单映射,不信上传头
    Size           int64
    SHA256         string    `gorm:"size:64;index;not null"` // 同 feature 去重
    Source         string    `gorm:"size:16;not null"`       // upload | url
    Status         string    `gorm:"size:16;not null;default:'parsing'"` // parsing|failed|ready
    ParsedMarkdown string    `gorm:"type:text"`              // 正文+表格md+图片转录(转录增量更新)
    Chars          int       // 产物 rune 数
    Tables         int
    Images         int       // 提取图片总数
    ImagesDone     int       // 已处理(含降级)数 = 重启续跑游标
    Degraded       string    `gorm:"type:text"` // JSON [{image,reason}]
    CreatedBy      string    `gorm:"size:255"`
    CreatedAt      time.Time
    UpdatedAt      time.Time
}
func (PRDDocument) TableName() string { return "prd_documents" }
```

状态机收敛为三态 `parsing → ready` / `parsing → failed`(转录是 ready 前的内部阶段,由 `ImagesDone < Images` 表达,不单设 transcribing 态——列表轮询即看 images_done/images)。

- 目录:`<storageRoot()>/prd-files/<featureID>/<docID>.<ext>`;落盘名=docID,原名进 DB;目录随 DataDir 迁移(D7 storagemigrate 子树清单加 `prd-files`)。
- 去重:同 feature sha256 相同 → 返回已有 doc,响应带 `duplicated:true`,不重复入库/入向量。
- 删除:`DELETE` 删行+`RemoveIndex("prd", docID)`+删盘上单文件;feature 删除级联(handleDeleteFeature:遍历删 prd 索引+删 `prd-files/<id>/` 目录)。
- 多文件共存,按 created_at 序聚合;无「主文档」概念。

store 层新函数(internal/store,engine 与 server 共用):`CreatePRDDocument / GetPRDDocument / FindPRDDocByHash / ListPRDDocuments / UpdatePRDDocument / DeletePRDDocument / AggregatePRDText(featureID) string`(拼接全部非 failed 文档 ParsedMarkdown,**无截断**;空手写场景回退素材)。

## 3. 解析管道(internal/prddoc)

```go
type ExtractedImage struct { Data []byte; MimeType string }
type ExtractResult struct {
    Markdown string // 正文+表格 markdown(图片位置已留 [图N] 占位)
    Tables   int
    Images   []ExtractedImage
}
func ExtractFile(filename string, data []byte) (ExtractResult, error)
```

- pdf:ledongthuc 文字 + pdfcpu 图片(≤10 张×≤5MB,MIME 白名单 png/jpeg;超出丢弃计 degraded);文字空但有页图 → 扫描件分支:页图进 Images,产物头标注「扫描件:N 页」,**不再报错**;两者皆空才报 PRD_EXTRACT_FAILED。
- docx:自研 zip+XML。白名单 entry:word/document.xml(段落/标题 w:pStyle→#,w:tbl→markdown 表格)、word/media/*(图片);其余 entry 一律不解。标题层级→`#`(ruleParsePRD 降级路径因此可用)。
- xlsx:excelize `RawCellValue`,`Rows()` 迭代;每 sheet 一个 `## <sheet名>` 区块,首行为表头,TSV→markdown 管道表;≤2000 行超出截断标注;`GetPictures` 图片并入 Images(浮层图)。
- txt/md:现状直读;url 上传(source=url)走同一管道落 doc。
- zip 安全(自研与 excelize 共用防护):打开前遍历 central directory,逐 entry 校验 `UncompressedSize64`、解压累计 ≤100MB、entry 名路径穿越拒绝;读取套 `io.LimitReader`。
- 限额:上传 20MB(现状)/PDF ≤500 页/图片 ≤10×5MB/表≤2000 行。stdlib encoding/xml Strict 默认,无 XXE 面。

## 4. 视觉转录(异步,上传永不失败)

装配层 `internal/server/prdtranscribe.go`;prddoc 只声明 `type Transcriber interface { Transcribe(ctx, img) (string, error) }` 保持可单测。

- 实现:复用 `perception.NewChatModel(s.St)`(llm.base/model/key,120s 超时);`messages.Human`+`ImageBlock{Base64,MimeType}`;`enableScripting` 无关(后端)。
- prompt(转录语义):「转录图中出现的全部文字,按阅读顺序输出 markdown:标题 #、流程/框图列表、数据表 markdown 表格,图例脚注一并保留;只转录实际存在的内容;无文字则一句话客观描述图示。」
- 时机:上传 handler 同步完成 存盘+解析+入库(parsing)+首程索引(文字部分)→ status=ready 后返回;有图时起 goroutine 逐图串行转录,每图完成即 UPDATE ParsedMarkdown/ImagesDone(小事务);全部完成重跑 `IndexEntity("prd")` 把转录并入向量。
- 降级:单图失败/超时/LLM 未配置 → 该图占位 `[图N:未转录(<原因>)]` 记 Degraded;不报错不上传失败。
- 续跑:server Run 启动扫描 `ImagesDone < Images` 的 doc,从游标续跑。

## 5. 索引与分块

- 新实体类型 `"prd"`:per-doc `IndexEntity(ChunkSource{EntityType:"prd", EntityID:docID, Title:"PRD: "+OriginalName, Text:ParsedMarkdown})`;AllowedRoles 空(全员,与 feature 索引同)。删文档只删自己的向量。
- **splitChunks 改 markdown 结构感知**(store/index.go:54,全实体类型受益):①`#{1,4} ` 标题行为块边界,标题块与后首段合并;②块内空行段落聚合 ≤600 rune(上限不动,嵌入输入契约不变);③markdown 表格 ≤600 rune 整表一块,超长按行分组每组重复表头;④无结构纯文本回退现状段落聚合。单测覆盖四种路径。

## 6. B1 分批+B4 素材(workflow/engine.go)

- `b1ParsePRD`:显式 `prd_text` 优先(现状);否则 `ListPRDDocuments(featureID)` 非空 → **逐文档**喂 `llmParsePRD`(LLM 路径)或 `ruleParsePRD`(降级),条目合并;单文档 Markdown >60000 rune 时按 h2 边界分片逐片调用;都空才回退 `Title+"\n"+Description`。**无全局 rune 截断**。requirement 索引照旧。
- `renderSpec` 素材(engine.go:646):`feat.Description` 为空时用 `AggregatePRDText` 前 200 rune 回退(它只是引言,主输入是 requirements)。
- handleUploadPRD 删除「写 Description+截断 100k」段;`feature` 实体索引不再随上传重建。

## 7. API 与 errcode

| 方法/路径 | 权限 | 说明 |
| --- | --- | --- |
| POST /api/features/:id/prd | prd:write | multipart file/url;返回 `{id,original_name,mime_type,size,sha256,chars,tables,images,images_done,status,duplicated}` |
| GET /api/features/:id/prd | feature:read | 列表(轮询端点:status/images_done/degraded) |
| GET /api/features/:id/prd/:docId | feature:read | 详情含 parsed_markdown |
| GET /api/features/:id/prd/:docId/file | feature:read | 原件二进制(`?download=1` 切附件);ETag=sha256;mime 白名单;envelope 只包 JSON **二进制天然直通** |
| DELETE /api/features/:id/prd/:docId | prd:write | §2 删除语义;Audit `feature.prd.delete` |

errcode +4(注释标 landing points;i18n `err.<CODE>` 双语):`PRD_FILE_NOT_FOUND` 404 / `PRD_FILE_UNSUPPORTED` 415(白名单外与老 .doc,文案引导另存 .docx)/ `PRD_FILE_TOO_LARGE` 413 / `PRD_EXTRACT_FAILED` 422。审计 `feature.prd.upload` 增 format/images 维度。

## 8. 前端(web/)

- 预览组件 `src/ui/preview/`:PrdFilePreview.vue 分发器(按 mime)+ async 子组件 PdfPreview(vue-pdf-embed,`enableScripting:false`,cmaps 自托管 public/cmaps 中文红线)/DocxPreview(docx-preview renderAsync)/XlsxPreview(SheetJS mini+现有 DataTable,tabs 切 sheet)/ImagePreview(AppModal+img 自研 lightbox)。取流统一 `http.get(src,{responseType:'blob'})`+`URL.createObjectURL`,unmount revoke;失败态 ErrorState+常驻「下载原件」。
- 依赖:vue-pdf-embed@^2.1.7、docx-preview@^0.4.1;**SheetJS 只从 cdn.sheetjs.com 装 0.20.x**(npm 0.18.5 冻结带 CVE-2023-30533/CVE-2024-22363,PR 显式声明供应链例外)。懒加载分包,主包增量 <3KB。
- http.ts:blob 模式 4xx 错误体加 `blob.text()`+JSON.parse 提 code 分支。
- PrdModal:accept 扩 `.docx,.xlsx`;toast 报「N 字/M 表/K 图」;FeatureDetail 增 PRD 文档列表(状态/图片进度/预览/删除/下载),转录中状态轮询。
- i18n `fd.prdPreview.*` 双语;e2e 无 data-testid 红线照旧。

## 9. 测试与验收

- unit:prddoc 四格式+zip 炸弹+扫描件分支+限额;splitChunks 四路径;store CRUD/去重/聚合;转录降级(mock Transcriber);B1 分批合并。
- e2e:上传 docx(带图)/xlsx→列表→预览容器出现→删除;信封断言;feature 删除级联。
- 门禁:`build-windows`、vitest、既有 e2e 套件全绿;dist 刷新。

## 10. 分期

- P0(本批,T2-T9):表+解析+转录+索引+分块+B1 分批+API+前端预览+文档列表。
- P1:reparse 端点(从盘上原件重跑)、提取图片落盘逐图核对、parsed_markdown 人工修订、检索 chunk→文档溯源、boostTypes 纳入 prd 评估。
- P2:单图直传入口、飞书/Notion 连接器(替换 URL 拉登录页的现状)。

## 11. 风险

1. fiber SendFile Range/206 需 e2e 实测(pdf.js;失败退路=全量加载,20MB 内可接受)。
2. 视觉模型能力不可知(自配端点可能纯文本):全量降级占位,degraded 列表展示。
3. 转录时长:最坏 10 图×120s 串行;状态机不阻塞上传,前端「转录中」长态展示。
4. SheetJS 非 npm 源:锁 URL+版本,PR 声明。
5. 存量 Description 全文不迁移(无原件可取,违背原件+产物分离;用户重传自然入新管线)。
6. goroutine 写 sqlite:WAL+busy_timeout 已配,逐图小事务短持锁。
