# Batch 3 Appendix — Task D: DatabaseDesigns/EnumDesigns abstraction (architect proposal, verbatim)

## 1. 同构/差异矩阵

| 维度 | DatabaseDesigns（256 行） | EnumDesigns（259 行） | 同构 |
|---|---|---|---|
| DataTable 用法（分页/搜索/空态双分支） | 同 | 同 | 字节级 |
| 草稿/确认状态徽标单元格 | 同 | 同 | 字节级 |
| 行操作块（draft→确认/拒绝；confirmed→编辑/删除 + rbac 灰化） | 同 | 同 | 字节级 |
| RBAC（entity:write/deniedText） | 同 | 同 | 字节级 |
| script 状态机（page/keyword/dlg/saving/editing/isJSON/openCreate/openEdit） | 同 | 同 | 字节级（reset 默认值差一字段） |
| confirm/reject/del 动作 | 同构，路径+展示键不同 | 同构 | 参数化可消 |
| 列 | database_id 列 | code 列 | 异 |
| 表单 | name 建后不可改；database_id 下拉 | name 可改；code 建后不可改 | 异 |
| PUT 回显体 | repo_id/name/status/source | repo_id/**project_id**/code/status/source | 异（易错点） |
| 加载 | 3 并发请求（含 /databases） | 2 并发请求 | 异 |
| 搜索谓词/i18n 键/空态文案 | 异 | 异 | 异 |

## 2. 决策：不做全泛型列表页组件；抽 composable + 两个共享 cell

**推荐**：`useDesignsCrud` composable 消除 script 层重复；状态徽标 cell + 行操作 cell 提共享组件；两个页面保留薄 SFC（领域差异——列、表单、回显体——留在页面内显式表达）。

**否决泛型组件的理由**：① 差异集中在泛型最难参数化处（表单不可变字段规则、PUT 回显体、加载依赖集），估算 180 行泛型+2×100 配置 ≈ 380 行 vs 现状 515 行仅省 130 行，却把 e2e 选择器/i18n/a11y 埋进配置间接层；② 实例数=2，第三实例出现前是假设性需求抽象税；③ 与仓库分层一致（DataTable/useForm 已有，页面重复的只是草稿 CRUD 编排，正是 composable 粒度）。

## 3. 接口签名

```ts
// src/views/designs/useDesignsCrud.ts
export interface DesignsCrudConfig<T extends { id: number }> {
  apiBase: string                                   // '/database-designs' | '/enum-designs'
  displayName: (row: T) => string                   // confirm/reject/delete copy identity
  i18nKeys: { rejectText: string; rejectTitle: string; deleteText: string; deleteTitle: string }
  load: () => Promise<{ list: T[] } & Record<string, any>>
  buildPutBody: (editing: T, form: Record<string, any>) => Record<string, unknown>
}

export function useDesignsCrud<T extends { id: number }>(cfg: DesignsCrudConfig<T>) {
  return {
    data, loading, error, reload,                    // useAsyncPage passthrough
    list: ComputedRef<T[]>,
    dlg: Ref<boolean>, saving: Ref<boolean>, editing: Ref<T | null>,
    openCreate: () => boolean,                       // rbac-guarded
    openEdit: (row: T) => boolean,
    submit: (run: (fn: () => Promise<void>) => Promise<void>, body: Record<string, any>) => Promise<void>,
    confirmRow: (row: T) => Promise<void>,           // POST :id/confirm + reload
    rejectRow: (row: T) => Promise<void>,            // danger confirm + POST :id/reject
    del: (row: T) => Promise<void>,                  // danger confirm + DELETE :id
  }
}
// rbac: canWrite (entity:write) + deniedText live here too
```

```vue
<!-- src/views/designs/DesignStatusCell.vue -->  props { status: string; source?: string }
<!-- src/views/designs/DraftActionsCell.vue -->  props { status: string; canWrite: boolean; deniedText: string } emits { confirm, reject, edit, delete }
```

页面侧剩：DataTable 列模板、modal 表单（各自 useForm 规则 + isJSON）、`buildPutBody`、`load`、搜索谓词。DatabaseDesigns ≈170 行、EnumDesigns ≈175 行。

## 4. 文件清单

```
src/views/designs/useDesignsCrud.ts            新增 ~120 行
src/views/designs/DesignStatusCell.vue         新增 ~20 行
src/views/designs/DraftActionsCell.vue         新增 ~35 行
src/views/designs/__tests__/useDesignsCrud.spec.ts  新增
src/views/DatabaseDesigns.vue                  256 → ~170
src/views/EnumDesigns.vue                      259 → ~175
```

designs 不在 vitest coverage include 内，无门槛压力；单测按价值补。

## 5. 步骤序列（每步独立提交）

1. **抽两个展示 cell**，两页模板替换，行为零变化。门禁：`npx playwright test e2e/designs.spec.ts`（确认/拒绝按钮组、草稿/AI 徽标断言由共享 cell 承接）。
2. **建 useDesignsCrud + DatabaseDesigns 接入**（EnumDesigns 暂不动作对照）。门禁：designs.spec 第 2 用例（库表 AI 草稿→确认→badge 消失）+ typecheck + 全量 unit。
3. **EnumDesigns 接入**，删两页残留重复。门禁：designs.spec 第 1 用例（枚举中文创建+JSON 校验+EN 切换）。跑全量 e2e。
4. **补 useDesignsCrud 单测**（mock api/http + ui/feedback）：断言 `submit()` PUT payload 回显不可变字段（DB: repo_id/status/source；Enum: 另含 project_id/code）、confirm/reject/del 危险确认取消路径不发请求。补 e2e 未覆盖的"编辑回显 400"盲区。建议与步骤 2/3 同 PR。

## 6. 风险与回退

- **最大风险：PUT 回显体抄错**（后端 400 "repo change not allowed"，如 Enum 少回显 project_id）。步骤 4 单测是专门补偿。
- 视觉/选择器回归：共享 cell DOM 输出与现模板逐字节一致（class 串、按钮顺序）。
- 回退：三步独立 commit，单步 revert。

## 7. 工作量

**1.5-2 人日**（步骤 1:0.25 / 2:0.5 / 3:0.5 / 4:0.5）。
