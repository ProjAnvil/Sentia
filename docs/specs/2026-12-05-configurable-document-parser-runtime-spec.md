# 可配置文档解析与隔离运行时规格

| 项 | 值 |
| --- | --- |
| 日期 | 2026-12-05 |
| 状态 | 调研完成，设计稿 v1 |
| 关联 | 2026-11-17 多格式上传规格、plugin_async 异步作业、settings 存储 |
| 范围 | PDF / DOCX / XLSX / PPTX 解析；管理员配置；`~/.sentia/runtime` 隔离环境 |

## 0. 结论（先给答案）

1. **语言选 Python。** Python 生态是唯一有版面模型、阅读顺序、表格模型和 OCR 的方案。
2. **质量优先用 Docling。** MIT 许可，LF AI & Data 毕业项目，表格与扫描件最强。
3. **同步链路用 MarkItDown。** 182 MB 环境，60 页 4.5 秒。结构弱，无 OCR。
4. **Node 只做轻量兜底。** `pdf-parse` v2 + `mammoth` 无版面模型，无 OCR。
5. **Go 继续做编排和纯 Go 兜底。** 现有 `go-builtin` 零依赖，保留为降级路径。
6. **全部运行时装进 `~/.sentia/runtime`。** 不动系统 site-packages，不用 sudo。

## 1. 调研证据

数据来自 2026 年 10–12 月公开基准。样本量 5–27 份文档，不能直接当自家文档排名。

| 引擎 | 语言 | 许可 | 安装体积 | 冷启动 | 60 页耗时 | 表格 | OCR |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Docling 2.156 | Python | MIT | 1.4 GB + 0.5 GB 模型 | 8–11 s | 229–244 s | TEDS 0.887 | 内置 |
| MarkItDown 0.1.9 | Python | MIT | 182 MB（all 约 450 MB） | 0.5 s | 4.5 s | 无 | 无 |
| PyMuPDF4LLM 2.0 | Python | **AGPL-3.0** | 262 MB | 0.6 s | 13.1 s | TEDS 0.61–0.69 | 需装 |
| Unstructured | Python | Apache-2.0 | 1.8 GB + Tesseract | 2.5–10 s | 225–237 s | 10/22 行 | 需装 |
| pdfplumber | Python | MIT | 约 55 MB | 0.5 s | — | 有边框表强 | 无 |
| pdf-parse v2 | Node | Apache-2.0 | 21 MB | — | — | 启发式 | 无 |
| mammoth | Node | BSD-2 | 约 10 MB | — | — | DOCX 表格 | N/A |
| pdfcpu | Go | Apache-2.0 | 约 8 MB | 0 | — | 无 | 无 |

关键事实：

1. Docling 从 LF AI & Data 毕业，OpenSSF Gold，109 个组织贡献。治理成熟度最高。
2. Docling 统一文档模型可导出 Markdown / JSON / HTML，自带 HybridChunker。
3. Docling 周更发版。输出格式会漂移。必须锁版本。
4. MarkItDown 和 PyMuPDF4LLM 在扫描页返回空字符串。必须加字符数审计。
5. PyMuPDF 是 AGPL-3.0。闭源商用需买 Artifex 许可。默认禁用。
6. `pdf-parse` 有两个同名包。v2 是 Apache-2.0，API 与 1.x 不兼容。
7. Node / Go 没有对标 Docling 的解析器。复杂版面只能外挂 Python。

## 2. 为什么不是 Node 或 Go

Node 侧能力边界：

1. `pdf-parse` v2 基于 pdf.js 文本层。中文嵌入字体偶发乱码。
2. `getTable()` 是启发式。无公开精度基准。
3. `mammoth` 只处理 DOCX，且不做消毒。
4. 无版面模型，无阅读顺序，无 OCR。

Go 侧能力边界：

1. `pdfcpu` 是 PDF 页操作工具，不是 RAG 解析器。
2. `api.ExtractText` 默认无中文字体映射。需 `fontmap.yml`，嵌入子集仍失效。
3. 现有纯 Go 路径（`ledongthuc/pdf` + 自研 docx XML）结构信息有限。
4. 任何生产级 Go OCR 都要 cgo，破坏现有 `CGO_ENABLED=0` 门禁。

结论：Go 做调度，Python 做解析，Node 做轻量备选。

## 3. 目标与约束

1. 管理员可按格式选择解析方法。
2. 环境缺失时自动在 `~/.sentia/runtime` 建立 venv 或 npm 环境。
3. 不修改系统 Python / Node 包。不使用 sudo。
4. 首次安装后可离线运行。
5. 上传 API 保持不变。解析引擎字段进入文档记录。
6. 所有安装与执行可审计、可回滚。

## 4. Provider 注册表

| ID | 类型 | 格式 | 定位 | 默认 |
| --- | --- | --- | --- | --- |
| `go-builtin` | 内置 | pdf/docx/xlsx/txt/md | 零依赖兜底 | 启用 |
| `py-markitdown` | Python venv | pdf/docx/pptx/xlsx | 同步快速默认 | 启用 |
| `py-pdfplumber` | Python venv | pdf | 有边框表格 | 关闭 |
| `py-docling` | Python venv | pdf/docx/pptx/xlsx | 质量与 OCR | 启用，异步 |
| `py-pymupdf` | Python venv | pdf | 高速 | 关闭，需许可确认 |
| `node-pdfmammoth` | Node npm | pdf/docx | 轻量备选 | 关闭 |
| `http-docling` | 外部服务 | 同 Docling | 共享 service | 关闭 |

每个 provider 声明固定元数据：

```json
{
  "id": "py-docling",
  "formats": ["pdf", "docx", "pptx", "xlsx"],
  "tier": "quality",
  "ocr": true,
  "tables": true,
  "async_only": true,
  "max_pages": 500,
  "timeout_sec": 900,
  "concurrency": 1,
  "install": {"kind": "python-venv", "lock": "docling-2.156.0.lock"}
}
```

## 5. 管理配置模型

配置写进现有 settings 表，key 为 `parser.config`。只有超级管理员可改。

```json
{
  "version": 1,
  "default": {
    "pdf": "py-markitdown",
    "docx": "py-markitdown",
    "xlsx": "py-markitdown",
    "txt": "go-builtin",
    "md": "go-builtin"
  },
  "fallback": ["go-builtin"],
  "providers": {
    "go-builtin": {"enabled": true, "timeout_sec": 30, "concurrency": 8},
    "py-markitdown": {"enabled": true, "timeout_sec": 60, "concurrency": 4},
    "py-docling": {"enabled": true, "timeout_sec": 900, "concurrency": 1, "ocr": true},
    "py-pymupdf": {"enabled": false, "license_ack": false}
  },
  "scan_policy": {
    "min_chars_per_page": 10,
    "route_to": "py-docling"
  },
  "runtime": {
    "root": "~/.sentia/runtime",
    "auto_install": true,
    "allow_network": true,
    "python": "python3",
    "node": "node"
  }
}
```

字段说明：

1. `default`：按扩展名选主引擎。
2. `fallback`：主引擎失败后的顺序链。
3. `scan_policy`：低字符页改走 OCR 引擎。
4. `auto_install=false`：只报缺失，不自动安装。
5. `allow_network=false`：只用本地 wheel / tarball，无网络安装。

审计事件：`settings.parser.config.update`。记录旧值、新值、操作者。

## 6. 运行时目录布局

```
~/.sentia/runtime/
  manifest.json
  python/
    venvs/
      py-markitdown/{bin,lib,pyvenv.cfg,manifest.json}
      py-docling/{bin,lib,pyvenv.cfg,manifest.json}
    cache/{pip,hf}
    scripts/{parse_markitdown.py,parse_docling.py,parse_pdfplumber.py,parse_pymupdf.py}
  node/
    envs/node-pdfmammoth/{package.json,package-lock.json,node_modules,manifest.json}
    scripts/parse.mjs
    cache/npm
  jobs/<job-id>/
  logs/parser/
```

规则：

1. 一个 provider 一个 venv。禁止共享 site-packages。
2. 禁止 `--system-site-packages`。
3. 脚本由 Go 二进制 `go:embed` 内置。启动时写入 runtime 目录，校验 sha256。
4. 依赖锁文件同样内置。安装只用锁文件。
5. 模型缓存指向 `python/cache/hf`。卸载 provider 可单独清理。
6. `manifest.json` 记录每个环境的版本、状态、创建时间和探针结果。

## 7. 环境建立流程

### 7.1 Python venv

1. 依次探测 `python3`、`python3.12`、`python3.11`、`python3.10`。
2. 校验版本在 `[3.10, 3.14)`。
3. 建暂存目录 `<id>.tmp-<random>`。
4. 执行 `python3 -m venv <staging>`。
5. 设置 `PIP_CACHE_DIR=<runtime>/python/cache/pip`、`PYTHONNOUSERSITE=1`、`HF_HOME=<runtime>/python/cache/hf`。
6. 执行 `<staging>/bin/python -m pip install --no-input --require-hashes -r requirements.lock`。
7. 用样例文件跑一次探针脚本，记录引擎版本。
8. 原子改名为正式目录。写 manifest，状态 `ready`。
9. 任一步失败：保留日志，状态 `failed`，删除暂存目录。正式目录不动。

Windows 下入口为 `Scripts/python.exe`。路径由探测函数统一返回。

### 7.2 Node npm

1. 探测 `node` 与 `npm`。校验 Node 版本满足 provider 要求。
2. `pdf-parse` v2 要求 `>=20.16.0 <21 || >=22.3.0`。
3. 写入固定版本 `package.json` 与内置 `package-lock.json`。
4. 设置 `npm_config_userconfig=<runtime>/node/empty-npmrc`、`npm_config_cache=<runtime>/node/cache/npm`。
5. 执行 `npm ci --prefix <staging> --ignore-scripts --no-audit --no-fund`。
6. 跑探针脚本，写 manifest。
7. 失败处理同 Python。

`--ignore-scripts` 必须保留。禁止执行第三方安装脚本。

### 7.3 状态机

`absent → installing → ready`。失败进 `failed`，可重试。
重启时扫描 `installing` 状态，转为 `failed` 并提示重试。

## 8. 解析执行协议

Go 用 `exec.CommandContext` 启动脚本。禁用 shell，参数固定。

请求（stdin）：

```json
{
  "file": "/home/u/.sentia/runtime/jobs/abc/input.pdf",
  "format": "pdf",
  "options": {"ocr": true, "max_pages": 500}
}
```

响应（stdout）：

```json
{
  "markdown": "# 标题\n正文",
  "chars": 128,
  "tables": 1,
  "images": 2,
  "warnings": [],
  "engine": "docling",
  "version": "2.156.0",
  "elapsed_ms": 4210
}
```

执行约束：

1. stdout 用 `io.LimitReader` 限 32 MB。stderr 限 64 KB。
2. 输入文件由 Go 复制进 job 目录。脚本只拿到该路径。
3. 子进程工作目录为 job 目录。
4. 环境变量白名单：PATH、`HOME`、缓存目录、语言、编码。其余剔除。
5. 脚本禁止联网，禁止调用 shell，禁止写 job 目录之外。
6. 每个 provider 独立信号量。Docling 并发 1，其他 4。
7. job 目录在解析完成后删除。失败也删除。
8. 超时后先 `Kill`，再回收进程组。

## 9. 扫描件与降级

1. 解析后计算每页字符数。
2. 低于 `min_chars_per_page` 视为疑似扫描页。
3. 若 `scan_policy.route_to` 引擎可用，重新解析。
4. 主引擎失败按 `fallback` 顺序重试。
5. 全部失败才写 `failed`。
6. 文档记录新增四列：`parser_engine`、`parser_version`、`parser_warnings`、`route_reason`。
7. 现有 `degraded` JSON 保留图片转录降级信息。两者不混用。

Docling 冷启动 8–11 秒。必须走异步作业。
同步链路只跑 MarkItDown、pdfplumber、Node、Go 内置。

## 10. 管理 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/admin/parsers` | provider 列表、状态、版本、能力 |
| POST | `/api/admin/parsers/:id/install` | 异步安装，返回 job id |
| POST | `/api/admin/parsers/:id/uninstall` | 删除环境与缓存 |
| POST | `/api/admin/parsers/:id/probe` | 用样例文件验证 |
| GET | `/api/admin/parser-jobs/:id` | 安装进度 |
| GET | `/api/admin/parser-config` | 当前配置 |
| PUT | `/api/admin/parser-config` | 校验并保存 |

异步作业复用 `internal/server/plugin_async.go` 的 worker 模式。
前端在设置页新增「文档解析」分组：格式到引擎的下拉、安装按钮、进度、探针结果。

## 11. 安全与隔离

1. 依赖锁文件内置，版本与 sha256 双固定。
2. npm 用 `npm ci --ignore-scripts`。
3. pip 用 `--require-hashes`，禁止从用户级配置读源。
4. 不写系统目录，不用 sudo，不改 `PATH`。
5. 子进程环境白名单。模型缓存只指向 runtime 内。
6. 上传文件先复制到 job 目录，拒绝路径穿越。
7. stdout 与 stderr 限长，防止内存打满。
8. MarkItDown 按进程权限读写文件。禁用插件，只调用窄接口。
9. mammoth 输出只存 Markdown。前端渲染必须转义。
10. Docling 模型首次下载需网络。离线场景预置模型缓存。
11. PyMuPDF 需管理员显式确认许可后才允许启用。

## 12. 分期

P0：配置模型、manager API、Go 内置 + MarkItDown、venv 自动安装、前端配置页、降级链。
P1：Docling 异步、扫描件路由、Node provider、文档记录新字段。
P2：pdfplumber、http-docling、离线 wheel 包、按页分级路由。

## 13. 验收

1. 新机器上系统 Python 包列表不变。
2. `~/.sentia/runtime` 自动建立，manifest 状态 `ready`。
3. 管理员把 PDF 切到 MarkItDown，上传后产物含正文。
4. 删除 venv 后重新上传，自动重建。
5. 扫描 PDF 走 Docling，产物非空。
6. 主引擎超时后按 fallback 成功解析。
7. 门禁：`go test ./...`、`vitest`、`typecheck`、`lint-error-codes`、`build-windows`。

## 14. 风险

1. Docling 体积大、CPU 慢。只做异步，不做同步。
2. 模型下载依赖网络。提供离线预置缓存。
3. MarkItDown 扫描页静默返回空。必须做字符数审计。
4. PyMuPDF 的 AGPL 有合规风险。默认关闭。
5. 引擎周更导致输出漂移。锁版本并保留回归样张。
6. Windows 入口路径不同。探测函数统一处理。
7. 管理员可启用任意 provider。需审计与权限控制。

## 15. DOCX 与 Excel 专项调研

### 15.1 结论

1. DOCX 语义转换首选 Mammoth。官方弃用 `convertToMarkdown`，必须走 HTML→Markdown。
2. Excel 读大表用 python-calamine。要公式与合并区域，另开 openpyxl 只读一次。
3. Go 侧 Excel 只有 excelize 可选，BSD-3 许可。
4. Docling 对 DOCX / XLSX 直接解析 OOXML，不加载视觉模型。可用于同步链路。
5. 合并单元格与公式无库可完整还原。必须自写 OOXML 适配层。

### 15.2 DOCX 库对比

| 库 | 语言 / 许可 | 输出 | 表格保真 | 图片 | 维护 |
| --- | --- | --- | --- | --- | --- |
| python-docx 1.2.0 | Python / MIT | 对象模型，无 Markdown | `gridSpan`/`vMerge` 全保留 | 按 rId 去重 | 稳定但慢 |
| Mammoth 1.13 | JS / BSD-2 | 语义化 HTML | 正确 `colspan`/`rowspan` | 原生提取 | 活跃 |
| docx2txt | Python / MIT | 纯文本 | 结构全丢 | 不提取 | 停滞 |
| Apache POI 5.5 | Java / Apache-2.0 | 对象模型 | 需手读底层属性 | 支持 EMF/WMF | 活跃 |

格式上限由 OOXML 决定。Word 表格无 `rowspan` 字段。纵向合并靠 `w:vMerge` 数续行。
真实列数看 `w:tblGrid`，不能数每行 `w:tc`。

python-docx 的 `row.cells` 按网格位置返回。合并格重复出现，按位置写会静默写错。
必须遍历 `body` 子元素保正文与表格交错顺序。`doc.paragraphs` 与 `doc.tables` 分开取会丢序。

Mammoth 不净化输出 HTML。处理不可信上传必须加 XSS 过滤。
`docx-preview` 与浏览器转换器会在纵向合并续行插 `display:none` 空 `<td>`。按 `<td>` 计数会多一列。

### 15.3 Excel 库对比

| 库 | 语言 / 许可 | 公式 | 合并区域 | 流式 | 大表速度 |
| --- | --- | --- | --- | --- | --- |
| openpyxl 3.1.5 | Python / MIT | 文本与缓存值二选一 | 完整暴露 | `read_only=True` | 最慢 |
| python-calamine | Python / MIT | 只给缓存值 | 支持有限 | 天然低内存 | 最快 |
| pandas 3.x | Python / BSD-3 | 结果值 | 只留左上角 | `usecols` 限列 | 取决于引擎 |
| excelize v2.11 | Go / BSD-3 | 可写不计算 | `GetMergeCells()` | `Rows()` 迭代器 | 快 |
| SheetJS CE 0.20.3 | JS / Apache-2.0 | `.f` 可取 | `!merges` 自行广播 | 无真流式 | 快 |

SheetJS 必须从 `cdn.sheetjs.com` 装。npm 的 0.18.5 带 CVE-2023-30533 与 CVE-2024-22363。
openpyxl 默认不防 XML 炸弹。需装 `defusedxml`，并设解压比上限。

### 15.4 性能基准

Excel 读取实测：

| 场景 | openpyxl | calamine | 倍数 |
| --- | --- | --- | --- |
| 50 万行 | 约 120 s | 3.58 s | 约 33× |
| 20 万行 × 20 列 | 88.90 s | 7.27 s | 12.2× |
| 5 万行 × 20 列 | 21.08 s | 1.04 s | 20.3× |
| 100 行 × 4 列 | 0.016 s | 0.001 s | 13.8×，绝对差仅 15 ms |

40 万行 / 31.7 MB 文件：`pd.read_excel` 默认 18.65 s，`engine="calamine"` 3.74 s。
openpyxl 默认读取 28.70 s，峰值内存 1,530 MB。

RAG 解析实测（73 份真实文件）：

| 指标 | python-docx / openpyxl | Unstructured | Docling |
| --- | --- | --- | --- |
| Word 文本召回 | 99.969% | 99.979% | 100% |
| Word 表格结构 | 99.969% | 100% | 99.875% |
| Excel 文本值 | 100% | 99.007% | 100% |
| DOCX 中位耗时 | 0.040 s | 0.266 s | 0.407 s |
| XLSX 中位耗时 | 0.021 s | 0.390 s | 0.015 s |

### 15.5 致命坑清单

1. `data_only=True` 后保存会永久销毁公式。要公式与值就加载两次。
2. openpyxl 自写的文件无缓存值。`data_only=True` 读回全是 `None`。
3. `insert_rows` 不重写公式与图表引用范围。
4. Excel 合并区只有左上角有值。不广播填充会缺列。
5. Markdown 表格无法表达合并。通行做法是按网格位置重复值。
6. Docling 不保留未缓存公式的原式。
7. `pd.ExcelFile.sheet_names` 触发完整解析。只读 sheet 名应解析 `xl/workbook.xml`。
8. `= + - @` 开头的单元格是公式注入向量。
9. excelize v2.9.0 起默认返回显示值。`RawCellValue` 必须在 `OpenReader` 与 `GetRows` 两处设置。
10. mammoth 输出不转义，不净化。

### 15.6 对现有设计的修正

1. 现有 `go-builtin` 的 docx 自研解析器必须遍历 `body` 子元素，不能分开取段落与表格。
2. 合并格按 `(row, col)` 地址加 `id(cell._tc)` 去重，再按网格重复填充。
3. excelize 的 `RawCellValue` 双处设置，防止 `00123` 丢前导零。
4. `node-pdfmammoth` 增加 DOCX 能力，走 HTML→Markdown，禁止启用插件。
5. Docling 的 `async_only` 仅对 PDF 成立。DOCX / XLSX 可走同步链路。
6. 新增 `py-calamine` provider，专用于大表；同时保存 Markdown 与 JSON 两种产物。
7. 上传限额：Word 50 MB，Excel 100 MB。解压比超过 100:1 判为 zip bomb。

### 15.7 参考（专项）

1. pandas Excel 引擎基准：<https://medium.com/data-science-collective/one-argument-makes-pandas-read-excel-5x-faster-i-benchmarked-8-excel-readers-on-400-000-rows-d5e4af86b495>
2. python-docx 表格文档：<https://python-docx.readthedocs.io/en/latest/user/tables.html>
3. Mammoth 隐藏单元格实测：<https://dev.to/yue_shu_c621a4a637f22396f/two-docx-to-html-converters-add-a-hidden-td-on-every-merged-row-k3k>
4. DOCX 转 HTML 选型：<https://transformpipe.com/blog/mammoth-js-and-docx-parsers>

## 16. 真实使用反馈与选型裁决

### 16.1 裁决

PDF 走 MarkItDown 快通道，Docling 兜底。DOCX 用 python-docx 保结构，Mammoth 只做语义 HTML。XLSX 用 calamine 读，openpyxl 补公式与合并区。Go 路径用 excelize 流式读。Unstructured 与 PyMuPDF 排除。

理由有三点。第一，Sentia 服务无 GPU，Docling CPU 单份 20–40 秒，只能异步。第二，torch 冲突由独立 venv 解决。第三，静默空输出由字符数闸门拦截。

### 16.2 一手反馈

| 库 | 生产反馈 | 对我们的影响 |
| --- | --- | --- |
| Docling | issue #2021：有文字层却输出空。pypdfium2 后端缺陷。换 `PyPdfiumDocumentBackend` 可解。 | 固定后端参数。 |
| Docling | issue #2047：扫描件只输出 `<!-- image -->`。默认跳过小于页面积 5% 的图。需 `force_full_page_ocr=True`，两个面积阈值置 0。 | 固定 OCR 参数。 |
| Docling | 扫描图多时内存峰值约 2 GB。并发直接打爆。医疗 RAG 强制 `num_threads=1` 后稳定。 | 并发 1，单线程。 |
| Docling | 首次模型下载约 224 秒，vend 约 1.3–2.4 GB。torch、numpy、opencv 常与既有项目冲突。 | 预置缓存，独立 venv。 |
| Docling | IBM AskIBM 接 Kafka 与 LlamaIndex，服务 28 万员工，用 H100 加速。 | 大规模生产证据充分。 |
| MarkItDown | issue #1268：扫描 PDF 返回空串，15 ms 结束，无告警。 | 必须做字符数闸门。 |
| MarkItDown | PDF 标题命中 0/20，表格保真 0.27。DOCX 0.4 秒，PPTX 1.1 秒。 | 只做 Office 快通道。 |
| Unstructured | issue #3217：700 页 hi_res 跑超 1 小时。issue #2129：23 MB PDF 吃超 10 GB。 | 排除。 |
| Unstructured | 损坏扫描件不抛异常，返回「一个标题加一行乱码」两元素结果。 | 排除。 |
| PyMuPDF | AGPL 网络条款覆盖 SaaS 与 Docker。Artifex 不公开报价。 | 排除。 |
| PyMuPDF | 非线程安全。需多进程，每进程独立句柄，逐页 `doc.close()`。 | 排除。 |
| Mammoth | 不规范文档上合并单元格静默写错，被改 restart 的单元格文字整段丢失。 | 表格另走 python-docx。 |
| Mammoth | 转 Markdown 后表格散成无 `|` 的行，质量脚本仍报 98.4%。 | 不用于 Markdown 表格。 |
| python-docx | 慢但稳，MIT。大文件避免逐 cell 循环。 | DOCX 结构保真首选。 |
| openpyxl | 默认全量加载，10 MB 文件吃 500 MB。`read_only` 下降到约 200 MB。 | 强制 `read_only`。 |
| calamine | 比 openpyxl 快 12–33 倍。只读，无样式与公式文本。 | XLSX 读取首选。 |
| excelize | issue #1581：180 MB 文件内存从 2 GB 涨到 6 GB。 | 禁全量读。 |
| excelize | 某金融 SaaS 默认写 50 万行，内存超 1.2 GB，日均重启 17 次。改 `NewStreamWriter` 后低于 16 MB。 | 强制流式写。 |

跨库实测：73 份真实文件，独立库组合失败率 31.5%，Unstructured 17.8%，Docling 28.8%。失败含旧格式、缺 LibreOffice、损坏文件与超时。没有任何库能一把梭。

### 16.3 设计增量

1. Docling provider 固定 `PyPdfiumDocumentBackend`、`num_threads=1`、`force_full_page_ocr`、两个面积阈值 0。
2. Docling 并发 1。任务结束后释放结果对象。
3. 模型缓存预置到 `runtime/python/cache/hf`。禁止运行时下载。
4. 质量闸门升级：每页字符数小于 100、未分类文本占比超 30%、页数不符，一律拒收并转人工。
5. 表格独立存 JSON，不塞进 embedding 分块。
6. 从 provider 注册表删除 unstructured。
7. PyMuPDF 保持关闭。启用需法务书面确认。
8. calamine 失败自动降级 openpyxl。
9. 上传限额：PDF 20 MB，Word 50 MB，Excel 100 MB。

### 16.4 参考（反馈）

1. Docling #2021：<https://github.com/docling-project/docling/issues/2021>
2. Docling #2047：<https://github.com/docling-project/docling/issues/2047>
3. Unstructured #2129：<https://github.com/Unstructured-IO/unstructured/issues/2129>
4. 73 文件实测：<https://github.com/harveywong98/fermata/blob/main/docs/research/document-parser-benchmark/PARSER-SELECTION.md>
5. 200 PDF 基准：<https://kblip.com/social/opendockit-author-benchmarks-5-pdf-to-markdown-converters-Ee6rygk>
6. EnablerMinds 基准：<https://enablerminds.ai/a-real-benchmark-of-document-parsing-libraries-and-their-capabilities-for-rag-based-ai-applications>

## 17. 主流 AI 应用做法

### 17.1 三条路线

| 路线 | 代表 | 扫描 PDF | 表格 |
| --- | --- | --- | --- |
| 文本层抽取 + 切块向量化 | OpenAI File Search、Dify、Notion AI | 需先 OCR，否则该页等于不存在 | 拍平成文本行 |
| 原生视觉理解 | Gemini、Claude PDF | 页面渲染成图直接看 | 能读版面，数字需核 |
| 代码解释器 | ChatGPT 数据分析、Claude 沙箱、Coze NL2SQL | 不适用 | pandas 重算公式 |

第一条不理解版面。第二条不索引全文。第三条才真正计算表格。

### 17.2 各家实现

| 产品 | 做法 | 关键限制 |
| --- | --- | --- |
| ChatGPT | 服务端抽取文字进上下文；开数据分析后用 Python 读 XLSX | 单文件 512 MB，表格约 50 MB，2M token |
| OpenAI File Search | 解析→切块→嵌入→向量库。块 800 token，重叠 400 | 嵌入固定 256 维；Assistants API 已日落 |
| Claude | PDF 走视觉能力，同时读文本层。表格在私有沙箱跑 Python | 单请求 128 MB，600 页，不可加密 |
| Gemini | 原生读 PDF/Office。能读单元格值、公式、渲染图表 | API 50 MB/1000 页，默认不用 OCR |
| M365 Copilot | 实时抽取 + 租户级 Semantic Index 两层。OCR 独立配置 | XLSX 嵌入仅 30 MB |
| Notion AI | 轻量解析，不做 OCR | Drive 连接器明确不能分析表格数据 |
| Dify | Extractor 节点可换。Marketplace 可装 Unstructured | 单文件 15 MB，内置不保证 OCR |
| Coze | 快速解析 / 精准解析可选，后者含 OCR 与表格元素 | 表格按行切片 + NL2SQL，50 列×1 万行 |
| LlamaParse | 自有 VLM/OCR，输出 Markdown 与版面 JSON | 按页计费；每页超 64 KB 文本静默丢弃 |

### 17.3 对 Sentia 的映射

1. 走第一条路线。Go 服务已有本地向量库与切块管线，改动最小。
2. 补第二条路线作为兜底。扫描件走视觉模型，复用现有 `transcriber` 路径，不新增 OCR 服务。
3. 表格走第三条路线。XLSX 解析后附 JSON 产物，供后续计算节点使用。
4. 管理员可选解析方法，对应 Dify 的 Extractor 节点与 Coze 的解析策略。
5. 质量闸门必须做。LlamaParse 也会静默丢文本，行业普遍如此。
6. 大小上限按 M365 口径设：PDF 20 MB，Word 50 MB，Excel 100 MB。
7. 切块沿用 800 token / 400 重叠默认值。嵌入维度保持现有配置，不学 OpenAI 固定值。

## 18. 前端设计：文档解析设置页

### 18.1 页面位置

路径 `/settings/document-parsing`。设置 → AI 分组 → 「文档解析」。菜单键 `document-parsing`。可见权限 `llm:write`。保存接口管理员专用。

### 18.2 页面结构

1. 格式表：pdf、docx、xlsx、pptx、txt、md 各一行。
2. 每行三列：解析器下拉、图片阅读勾选、视觉模型下拉。
3. 解析器下拉只包含支持该格式的引擎。`go-builtin` 显示名为 `builtin`，中文显示「内置引擎」。
4. 图片阅读关闭时，视觉模型下拉禁用。
5. 视觉模型下拉只包含已配置且具备视觉能力的模型。空值表示用 `llm.model`。
6. 模型能力区列出全部已配置模型。自动识别的显示「已识别」标记。管理员可勾选覆盖检测结果。
7. 保存按钮仅在有改动时出现。非管理员不渲染保存按钮。

### 18.3 交互规则

1. `GET /api/parser-config` 返回配置、模型能力、引擎目录。
2. 模型能力由模型名启发式识别。勾选覆盖写入 `vision_models`。
3. 勾选模型会同步更新模型能力状态，并标为「手动」。
4. `PUT /api/parser-config` 提交完整配置。后端校验后写入 `parser.config`。
5. 保存成功 toast 后重新加载，改动状态清空。
6. 上传解析热读取配置。图片阅读关闭时写降级占位，不调用视觉模型。
7. 视觉模型选择传给图片转录，覆盖全局 `llm.model`。
8. 解析器选择当前持久化但不参与调度。隔离运行时分发器属于下一阶段。界面必须显示此提示，避免误导管理员。

### 18.4 测试契约

- 单测：API 路径与载荷、组件渲染、视觉模型过滤、覆盖持久化、非管理员隐藏保存。
- Go 单测：默认值、模型识别、校验拒绝、配置持久化与审计、图片阅读开关。
- e2e：管理员配置 PDF 后回读并刷新保持；设置页可见。
- 语言：菜单与页面文案双语 parity 通过。

## 19. 参考

1. Parsebridge PDF Parser Benchmark 2026：<https://parsebridge.com/pdf-parsing-benchmark>
2. PyMuPDF ParseBench：<https://pymupdf.io/benchmark/parsebench>
3. Docling 毕业公告：<https://docling.ai/blog/20260930_00_docling-graduates-lf-ai-data>
4. Docling 官网：<https://docling.ai/>
5. MarkItDown 仓库：<https://github.com/microsoft/markitdown>
6. pdf-parse v2：<https://github.com/mehmet-kozan/pdf-parse>
