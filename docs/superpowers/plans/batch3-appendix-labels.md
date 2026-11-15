# Batch 3 Appendix — Task C: labels.ts → i18n dictionary (architect proposal, verbatim)

## 1. 符号清单

`src/ui/labels.ts`（313 行）：`pick(zh, en, key, fallback)` 双语表 + badge-class 纯样式映射 + 4 个中文硬编码常量。

**A. 名称函数（13 个 + 2 复合）——签名不变，内部改走 `label.*` 词典**：
`featureStateName / runStatusName / nodeStatusName / pipelineStatusName / testResultName / defectSeverityName / defectStatusName / tplKindName / releaseStatusName / recordTypeName / requirementLayerName / repoSourceName / scanRowStatusName`，以及 `indexedBadge`（name 部分）、`rbacDeniedText`（isEN 三元手工拼串 → 带 `{names}` 命名参数的词条）。

**B. 保持不动（非语言数据）**：`featureStateClass/BadgeClass`、`nodeStatusClass/BadgeClass`、`pipelineStatusClass/BadgeClass`、`testResultClass/BadgeClass`、`defectSeverityClass/BadgeClass`、`defectStatusClass/BadgeClass`、`releaseStatusClass/BadgeClass`、`recordTypeClass/BadgeClass`、`DEFECT_STATUSES`、`DEFECT_SEVERITIES`、以及已经是词典转发的 `actionName / groupName / menuLabel / settingLabel`。

**C. 中文硬编码常量（4 个）——逐一处置**：

| 符号 | 消费方 | 处置 |
|---|---|---|
| `SPEC_LEGACY_GROUP_LABEL`（'未分片（legacy）'） | `ui/specGroups.ts:53`、`FeatureDetail.vue:288`、`specGroups.spec.ts:72` | 改为函数 `specLegacyGroupLabel(): string`（specGroups 非 Vue 上下文；改函数后 EN 切换实时生效——现状 EN 下显示中文，属顺手修复的行为改进，commit message 声明） |
| `REJECT_SHARD_NONE`（'整节点（不分片）'） | 仅 `FeatureDetail.vue:182` 模板 | 删常量，模板直接 `t('label.shard.rejectNone')` |
| `unlinkedProjectLabel`（'未关联项目'） | 仅 `Repos.vue:46` 模板 | 删常量，模板 `t('label.unlinkedProject')` |
| `SPEC_AUTO_LATEST_FROZEN` | 无任何消费方（死导出） | 直接删除 |

**D. 附带（同批修）**：`ui/ScanImportDialog.vue:86-100` 直接引用 `scanRowStatusNames`（zh 常量表）——EN locale 下显示中文。改调既有的 `scanRowStatusName(key)` 函数，删除 `scanRowStatusNames` / `scanRowStatusNamesEn` 两个常量表导出（内化）。

## 2. 迁移形态

`zh-CN.ts` / `en-US.ts` 新增 `label` 命名空间（值从现表逐字节搬运，zh 基线字节不变是硬约束）：

```ts
label: {
  featureState: { draft: '草稿', specified: '已出 spec', /* …7 键 */ },
  runStatus: { running: '运行中', /* …6 键 */ },
  nodeStatus: { pending: '待执行', /* …6 键 */ },
  pipelineStatus: { queued: '排队中', /* …10 键 */ },
  testResult: { pass: '通过', fail: '失败', none: '未执行' },
  defectSeverity: { blocker: '阻塞', major: '严重', minor: '一般' },
  defectStatus: { open: '待处理', /* …5 键 */ },
  tplKind: { spec: 'spec 模板', /* …4 键 */ },
  releaseStatus: { draft: '草稿', archived: '已归档' },
  recordType: { frozen_spec: 'spec 冻结', release_pkg: '发布包' },
  indexed: { done: '已入索引', pending: '待索引' },
  requirementLayer: { business: '业务需求', system: '系统需求' },
  repoSource: { declared: 'PRD 声明', derived: '条目挂靠' },
  scanRowStatus: { registered: '已注册', /* …6 键 */ },
  shard: { legacyGroup: '未分片（legacy）', rejectNone: '整节点（不分片）' },
  unlinkedProject: '未关联项目',
  rbacDenied: '需要「{names}」权限，可联系管理员',
}
```

`labels.ts` 内部"缺键回退"模式（不依赖 vue-i18n 抛错）：

```ts
// Resolve a label.* key with raw-key fallback (unknown status codes render as-is).
function labelT(key: string, fallback: string): string {
  const v = i18n.global.t(`label.${key}`)
  return v === `label.${key}` ? fallback : v
}
export function featureStateName(s: string): string { return labelT(`featureState.${s}`, s) }
export function testResultName(r: string | null | undefined): string {
  return labelT(`testResult.${r || 'none'}`, r || '未执行')
}
export function specLegacyGroupLabel(): string { return labelT('shard.legacyGroup', '未分片（legacy）') }
export function rbacDeniedText(actions: string[]): string {
  return i18n.global.t('label.rbacDenied', { names: actions.map(actionName).join(' / ') })
}
```

`pick`/`isEN` 迁移完成后删除。i18n `tKey` 的 ns 联合类型不需要扩（labels.ts 用自身 labelT）。

## 3. specGroups.ts / knotSchema.ts

- `specGroups.ts`：**同批**。仅一处消费变更（`SPEC_LEGACY_GROUP_LABEL` → `specLegacyGroupLabel()`）+ `specGroups.spec.ts:72` 断言改函数调用。
- `knotSchema.ts`：**不迁**。全文纯函数、零中文、零 i18n 依赖。

## 4. 步骤序列（每步独立提交）

1. **词典先行**：zh/en 双语加 `label.*` 全量词条。门禁：`parity.spec.ts`、全量 vitest。死键暂时无害。
2. **名称函数切内构**：13 个 `xxxName` + `indexedBadge` 切 `labelT`，删对应 zh/en 内表。**`labels.spec.ts` 一行不改必须全绿**（精确 zh/en 字节断言）。门禁：vitest + coverage（labels.ts 行数缩小，覆盖率只升不降）。
3. **`rbacDeniedText` 切参数化词条**（labels.spec 两语言精确断言兜底）。
4. **常量收尾**：`specLegacyGroupLabel()` + specGroups.ts/specGroups.spec.ts；FeatureDetail/Repos 模板改 `t()`；ScanImportDialog 改函数调用；删 3 常量 + 2 常量表导出。门禁：vitest + e2e `feature-archive.spec.ts`（E2 zh 徽标"发布包/spec 冻结"、E5"待索引/已入索引"——recordTypeName/indexedBadge 的字节级 e2e 回归网）+ `i18n.spec.ts`（EN 切换抽查）。
5. **清理**：删 `pick`/`isEN`、更新 labels.ts 头注释（去掉"常量暂留中文"欠账声明）。全量 e2e。

## 5. 风险与回退

- **zh 字节漂移**：labels.spec（单元）+ feature-archive E2/E5（e2e）双重锁定；任何值改动立刻被抓。
- **vue-i18n message 特殊字符**：`@` 与 `|` 有含义——已核查全部待迁字符串不含；`{names}` 命名参数是唯一插值。
- **函数化常量的行为改进**（EN 下从"恒中文"变"随 locale"）：预期改进，commit message 声明。
- 回退：每步单 commit revert；步骤 1 死键 revert 无副作用。

## 6. 工作量

**1.5-2 人日**（~75 键 ×2 locale 从现表搬运；测试改造量极小）。
