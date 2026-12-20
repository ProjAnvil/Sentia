# 设计版本化规格（Design Versioning Spec）

| 项 | 值 |
| --- | --- |
| 日期 | 2026-12-21 |
| 状态 | 已确认（用户拍板三项建模决策） |
| 关联 | `docs/specs/2026-11-11-ai-perception-and-design-materials-spec.md`、`docs/specs/2026-11-15-design-auto-perception-spec.md`、`internal/store/design_registry.go` |

## 1. 诉求与裁决

用户原话要点：

1. 状态里不要「AI 生成」。只有草稿、待确认、已确认，不要「人工已确认」这类措辞。
2. 确认一定是人触发的按钮。
3. 废弃和退回草稿没必要。
4. 设计本身是版本更新页面：一个设计可以有多个版本。跨到新版本时，上一个版本自然过时，不需要人手动废弃或退回草稿。
5. 设计详情里要有版本迭代功能：在已人工确认的版本之上可增加新版本；允许 AI 通过数据库感知、或 AI 发现已有设计后增加新版本草稿。

三项建模决策（用户选定）：

- **D1 新增版本表**：新增 `app_design_versions`。设计主体沿用 `app_design_registry` 的 DS#### 身份，版本行指向内容行 `ref_id`。
- **D2 改造 upsert + 新增工具**：`sentia_design_upsert_draft` 命中已确认设计时不再 `skipped_confirmed`，自动建新版本草稿；另加 `sentia_design_list_versions` 与 `sentia_design_create_version`。
- **D3 严格三态**：枚举只有 `draft` / `in_review` / `confirmed`。旧版本用 `is_current` 布尔标记，不引入 `deprecated` 状态。

## 2. 现状与目标差异

| 项 | 现状 | 目标 |
| --- | --- | --- |
| 状态枚举 | `draft` / `in_review` / `human_confirmed` / `rejected` / `deprecated` | `draft` / `in_review` / `confirmed` |
| 状态标签 | 「人工已确认」「已驳回」「已废弃」 | 「草稿」「待确认」「已确认」 |
| 来源徽标 | `source === 'ai'` 显示「AI 生成」 | 不显示，来源只作内部字段 |
| 手动动作 | 提交评审 / 人工确认 / 驳回 / 废弃 / 退回草稿 | 提交待确认 / 确认（人点按钮）；无废弃、无退回草稿 |
| 设计身份 | 一行内容 = 一个 DS####，自然键唯一 | 一个设计（DS####）+ 多条版本链，每版本一行内容 |
| AI 命中已确认设计 | `skipped_confirmed`，跳过不覆盖 | 自动创建该设计的新版本草稿 |
| 旧版本 | 手动置 `deprecated` | 新版本产生时自动 `is_current=false` |

## 3. 数据模型

### 3.1 设计主体 `app_design_registry`（不改表结构）

保持一行对应一个内容行的语义与 `(kind, ref_id)` 唯一索引。新增列：

- `is_current INTEGER NOT NULL DEFAULT 0`：该内容行是否为所属设计的当前版本。
- `version INTEGER NOT NULL DEFAULT 0`：该内容行在版本链中的序号（0 = 尚未纳入链，兼容存量）。
- `design_id` 语义扩展：链的**首个**版本的 `design_id` 作为「设计主体 ID」，其余版本行保留各自 DS key 但通过 `app_design_versions.design_id` 归属同一主体。

> 不删除、不重排存量 registry 行。`EnsureDesignRegistry` 继续为新增内容行惰性发 DS key。

### 3.2 版本链 `app_design_versions`（新表）

| 列 | 类型 | 说明 |
| --- | --- | --- |
| `id` | INTEGER PK | 自增 |
| `design_id` | TEXT | 设计主体 ID（DS####，链首 registry 行的 design_id） |
| `kind` | TEXT | `api` / `cache` / `enum` / `db` |
| `version` | INTEGER | 从 1 递增，`uniqueIndex(design_id, version)` |
| `ref_id` | INTEGER | 内容行 id |
| `status` | TEXT | `draft` / `in_review` / `confirmed` |
| `source` | TEXT | `manual` / `ai` |
| `is_current` | INTEGER | 当前版本标记，同一 design_id 至多一行为 1 |
| `created_at` / `updated_at` | DATETIME | 时间戳 |

`EnsureDesignVersions` 在每次 registry 读前运行，按 `(kind, 自然键)` 聚合内容行、按 id 升序分配 version 号，为每个未入链的内容行补一行；同一自然键的链首 DS#### 作为主体 ID。`is_current` 取链中「最后一个 confirmed，否则最后一个版本」。

自然键：`enum=(repo_id, code)`、`database=(repo_id, name)`、`redis_key=(repo_id, key_pattern)`、`api=knot API id`。

### 3.3 状态投影（不动图谱/感知链路）

`app_design_registry.status` 是产品真相；三张本地设计表继续保留投影字面量，保证 `internal/graph`（`status='confirmed'` 才建 DEFINES 边）与感知归因（`status='draft'`）不变：

| registry status | 内容行字面量 |
| --- | --- |
| `draft` / `in_review` | `draft` |
| `confirmed` | `confirmed` |

`NormalizeDesignStatus`：旧的 `human_confirmed` / `confirmed` / `deprecated` / `rejected` 一律归一到 `confirmed`；`draft`、`in_review` 原样保留。

## 4. 状态机

```
draft ──提交待确认──> in_review ──确认──> confirmed
  └──────────────────确认────────────────> confirmed
```

- `confirmed` 为终态，无出边。无「废弃」、无「退回草稿」。
- 同状态写入幂等。
- **确认只能由人点按钮触发**：`PUT /api/design/registry/:designId/status` 与 `PUT /api/design/versions/:id/confirm` 均走 `entity:write` + 项目叠加；AI/MCP 侧只产 `draft`，不写 `in_review` / `confirmed`。
- `rejected` 删除：列表页「驳回」语义改为删除草稿行，registry 行同步删除，不再留 tombstone。

## 5. 版本迭代

### 5.1 创建新版本（人工入口）

`POST /api/design/registry/:designId/versions`

- 前置：该设计存在 `confirmed` 版本；不存在返回 400。
- 事务内：克隆当前 confirmed 版本的内容行（新 `ref_id`，`status=draft`，`source=manual`）→ 发 DS key → 插入版本行 `version=N+1, status=draft, is_current=1` → 同链其余行 `is_current=0`。
- 人工入口原样克隆当前版本内容，之后在详情页编辑。
- 响应：新版本行 + `design_id` + `version`。

### 5.2 确认新版本（人工按钮）

`PUT /api/design/versions/:id/confirm`

- 事务内：`draft`/`in_review` → `confirmed`；同步内容行字面量 `confirmed`；同链其余行 `is_current=0`，本行 `is_current=1`；`touchGraph()`。
- 旧版本状态**不变**（仍是 `confirmed`），只是 `is_current` 变 0 —— 自然过时，无需废弃动作。

### 5.3 版本读取

`GET /api/design/registry/:designId/versions` → 版本列表（升序），含 `version` / `ref_id` / `status` / `is_current` / `source` / `created_at` / `registry_design_id`。

前端详情页展示版本时间线：当前版本高亮，历史版本标「历史版本」灰标（非状态枚举）；草稿版本旁显示「确认」按钮。

## 6. AI 感知入口

### 6.1 改造 `UpsertDesignDraft`

命中顺序：

1. 同自然键已有 `draft` 内容行 → 原位替换（action `replaced`），不新增版本。
2. 同自然键有 `confirmed` 内容行、无 draft → 调 `CreateDesignVersion` 创建新版本草稿（action `version_created`），返回新草稿 id。
3. 都没有 → 新建 draft（action `created`），并由 `EnsureDesignVersions` 纳入 v1 链。

`skipped_confirmed` 动作移除。感知归因链路（`mcpUpsertResult` 的 `{action, kind, id}`、`eventRecorder` 解析）保持兼容：`version_created` 同样带非空 id。

### 6.2 新增 MCP 工具

| 工具 | 类型 | 说明 |
| --- | --- | --- |
| `sentia_design_list_versions` | 只读 | 按 `repo_id`（可选）/ `design_id`（可选）列出版本链，让 AI 通过数据库感知已有设计及其当前版本 |
| `sentia_design_create_version` | 写 | 按 `design_id` 或 `(kind, 自然键)` 显式为新版本建草稿，可带内容覆盖字段，只产 `draft` |

两个写工具复用 `mcpRequireDesignWrite`（principal + repo 存在 + `entity:write` 项目叠加）。

## 7. 前端

- `status.ts`：`DESIGN_STATUSES` 三态；过渡图 `draft:[in_review, confirmed]`、`in_review:[confirmed]`、`confirmed:[]`；`isDraftLike` 保留 draft/in_review。
- i18n 双语：状态标签「草稿 / 待确认 / 已确认」，动作「提交待确认 / 确认」；删除 AI 生成徽标文案与「人工已确认」「已废弃」「已驳回」状态文案；新增版本区文案。
- `DesignStatusCell.vue` / `DesignDetail.vue`：移除 `source === 'ai'` 的「AI 生成」徽标；来源字段保留在基本信息里。
- `DesignDetail.vue`：新增「版本迭代」卡片（版本时间线 + 新增版本按钮 + 草稿版本确认按钮）；状态卡片只保留允许的过渡按钮。
- 列表页 `DraftActionsCell.vue`：保留删除草稿动作，文案对齐。

## 8. 兼容与迁移

- 存量 `human_confirmed` / `rejected` / `deprecated` registry 行在读取时归一到 `confirmed`，并回写归一值。
- 存量 `rejected` tombstone（内容行已删）保留主体身份但状态归一 `confirmed`、`is_current=0`。
- `app_design_versions` 由 `EnsureDesignVersions` 惰性回填，零停机、无手写 SQL 迁移脚本。
- 图谱 `DEFINES` 边、感知批量确认、批量派遣口径不变。

## 9. 验收标准

1. 状态枚举只剩三个值；前端不出现「AI 生成」「人工已确认」「废弃」「退回草稿」。
2. 确认只能经人工按钮 + `entity:write`；AI 工具无法写 `confirmed`。
3. 一个设计可有多版本；新版本产生后旧版本 `is_current=0`、状态不变。
4. AI upsert 命中已确认设计返回 `version_created` 并建出可确认的草稿版本。
5. `sentia_design_list_versions` 可列出已有设计版本。
6. 详情页能新增版本、查看时间线、点按钮确认草稿版本。
7. `go test ./...`、`make test`、`vue-tsc --noEmit`、`npm run build` 全绿。
