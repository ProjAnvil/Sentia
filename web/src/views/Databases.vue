<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >注册数据库</button>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: '搜索名称 / 代码库 / 类型', predicate: matchDb }"
      @retry="reload"
    >
      <template #columns>
        <th>名称</th><th>代码库</th><th>类型</th><th>最新快照</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td>{{ row.name }}</td>
          <td>{{ row.repo_name }}</td>
          <td><span class="badge badge-xs badge-ghost">{{ row.db_type }}</span></td>
          <td>v{{ row.latest_snapshot }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="snapshot(row)">生成快照</button>
            <button class="btn btn-xs btn-ghost" @click="showDiffs(row)">Diff 历史</button>
            <button class="btn btn-xs btn-ghost" @click="showSnaps(row)">快照历史</button>
            <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">删除</button>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有数据源——<button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" @click="openCreate">注册</button>
        </template>
        <template v-else>
          没有匹配的数据源，可能已被删除 <button class="btn btn-xs" @click="keyword = ''">清除搜索</button>
        </template>
      </template>
    </DataTable>

    <!-- Register (AppModal + useForm: name/DSN required) -->
    <AppModal :open="dlg" title="注册数据库" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">代码库</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">名称<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ errors.name }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">类型</legend>
          <select v-model="form.db_type" class="select select-bordered w-full">
            <option value="sqlite">SQLite</option><option value="mysql">MySQL</option><option value="postgres">PostgreSQL</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">DSN<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.dsn"
            class="input input-bordered w-full"
            placeholder="SQLite 填文件路径；MySQL/PG 填 DSN（落库前加密）"
            :class="{ 'input-error': errors.dsn }"
            :aria-invalid="!!errors.dsn"
            :aria-describedby="errors.dsn ? 'err-dsn' : undefined"
          />
          <p v-if="errors.dsn" id="err-dsn" class="text-xs text-error mt-1" role="alert">{{ errors.dsn }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>注册
        </button>
      </div>
    </AppModal>

    <!-- Diff history (A2: structured added/removed/changed sections; DiffView line-level fallback when the shape doesn't fit) -->
    <AppModal :open="diffDlg" title="Diff 历史" max-w="max-w-2xl" @close="diffDlg = false">
      <div class="max-h-[60vh] overflow-y-auto space-y-3">
        <div v-for="d in diffViews" :key="d.id" class="bg-base-200 rounded p-3">
          <div class="text-sm font-medium mb-1">v{{ d.from_version }} → v{{ d.to_version }}</div>
          <template v-if="d.structured">
            <!-- + added -->
            <div v-if="d.added.length" class="mb-1">
              <div class="text-xs font-semibold text-success">+ 新增</div>
              <div v-for="(it, i) in d.added" :key="i" class="text-xs font-mono text-success whitespace-pre-wrap break-all">+ {{ it }}</div>
            </div>
            <!-- - removed -->
            <div v-if="d.removed.length" class="mb-1">
              <div class="text-xs font-semibold text-error">- 删除</div>
              <div v-for="(it, i) in d.removed" :key="i" class="text-xs font-mono text-error whitespace-pre-wrap break-all">- {{ it }}</div>
            </div>
            <!-- ~ changed -->
            <div v-if="d.changed.length">
              <div class="text-xs font-semibold text-warning">~ 变更</div>
              <div v-for="(it, i) in d.changed" :key="i" class="text-xs font-mono text-warning whitespace-pre-wrap break-all">~ {{ it }}</div>
            </div>
            <p v-if="!d.added.length && !d.removed.length && !d.changed.length" class="text-xs text-base-content/40">无差异</p>
          </template>
          <!-- Fallback: line-level diff of the pretty-printed from/to snapshots -->
          <DiffView v-else :lines="d.lines" empty-text="两个快照结构相同" />
        </div>
        <p v-if="!diffViews.length" class="text-sm text-base-content/40 text-center py-6">无 diff 记录</p>
      </div>
      <div class="modal-action"><button class="btn" @click="diffDlg = false">关闭</button></div>
    </AppModal>

    <AppModal :open="snapDlg" title="快照历史" max-w="max-w-2xl" @close="snapDlg = false">
      <div class="max-h-[60vh] overflow-y-auto space-y-3">
        <details v-for="s in snaps" :key="s.id" class="collapse collapse-arrow bg-base-200">
          <summary class="collapse-title text-sm font-medium">v{{ s.version }} · {{ s.created_at }}</summary>
          <div class="collapse-content"><pre class="text-xs whitespace-pre-wrap">{{ pretty(s.schema_json) }}</pre></div>
        </details>
        <p v-if="!snaps.length" class="text-sm text-base-content/40 text-center py-6">无快照</p>
      </div>
      <div class="modal-action"><button class="btn" @click="snapDlg = false">关闭</button></div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DiffView from '../ui/DiffView.vue'
import { lineDiff } from '../ui/diff'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import type { DiffLine } from '../ui/diff'

const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const saving = ref(false)
const diffDlg = ref(false)
const snapDlg = ref(false)
const snaps = ref<any[]>([])

// P1-7 jump context (database entity target page)
const highlightId = ref<number | null>(null)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
})

const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: '请输入名称' }],
    dsn: [{ type: 'required', msg: '请输入 DSN' }],
  },
  { repo_id: null as number | null, name: '', db_type: 'sqlite', dsn: '' },
)

// Four states + pagination + search (B6: Databases adopts DataTable in one step)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: r }] = await Promise.all([
    api.get('/databases', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { list: l || [], repos: r || [] }
})
const list = computed(() => data.value?.list || [])
const repos = computed(() => data.value?.repos || [])

const matchDb = (row: any, kw: string) =>
  `${row.name} ${row.repo_name || ''} ${row.db_type || ''}`.toLowerCase().includes(kw.toLowerCase())

const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

function openCreate() {
  if (!canWrite.value) return
  reset({ repo_id: repos.value[0]?.id ?? null })
  dlg.value = true
}

async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/databases', form)
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}

async function snapshot(row: any) {
  if (!canWrite.value) return
  try {
    const { data } = await api.post(`/databases/${row.id}/snapshot`)
    toast(`快照 v${data.version} 已生成`, 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- Diff history (A2: structured first, falling back to line-level diff) ----------
interface DiffView {
  id: number
  from_version: number
  to_version: number
  structured: boolean
  added: string[]
  removed: string[]
  changed: string[]
  lines: DiffLine[]
}
const diffViews = ref<DiffView[]>([])

async function showDiffs(row: any) {
  // diffs + snapshots fetched together: snapshots are unneeded when a structured key hits; the fallback path uses snapshots for line-level diff
  const [{ data: ds }, { data: sn }] = await Promise.all([
    api.get(`/databases/${row.id}/diffs`, { _silent: true }),
    api.get(`/databases/${row.id}/snapshots`, { _silent: true }),
  ])
  const snapOf = (v: number) => (sn || []).find((s: any) => s.version === v)
  diffViews.value = (ds || []).map((d: any) => {
    const base = { id: d.id, from_version: d.from_version, to_version: d.to_version }
    const parsed = tryParse(d.diff_json)
    // Structured keys (the six keys of backend schemadiff.go); the spec's envisioned added/removed/changed are all compatible
    if (parsed && (parsed.added_tables || parsed.removed_tables || parsed.added_columns || parsed.removed_columns || parsed.changed_columns || parsed.added || parsed.removed || parsed.changed)) {
      const added = [
        ...(parsed.added_tables || []).map((t: string) => `表 ${t}`),
        ...(parsed.added || []).map((t: string) => `${t}`),
        ...Object.entries(parsed.added_columns || {}).flatMap(([t, cols]: [string, string[]]) => cols.map((c) => `表 ${t} · 列 ${c}`)),
      ]
      const removed = [
        ...(parsed.removed_tables || []).map((t: string) => `表 ${t}`),
        ...(parsed.removed || []).map((t: string) => `${t}`),
        ...Object.entries(parsed.removed_columns || {}).flatMap(([t, cols]: [string, string[]]) => cols.map((c) => `表 ${t} · 列 ${c}`)),
      ]
      // changed_columns maps table → column names (the backend stores no old/new values), presented as "definition changed"
      const changed = [
        ...(parsed.changed || []).map((t: string) => `${t}`),
        ...Object.entries(parsed.changed_columns || {}).flatMap(([t, cols]: [string, string[]]) => cols.map((c) => `表 ${t} · 列 ${c}: 定义已变更`)),
      ]
      return { ...base, structured: true, added, removed, changed, lines: [] }
    }
    // Fallback: pretty-print the from/to snapshot schema_json, then line-level diff
    const fromSnap = snapOf(d.from_version)
    const toSnap = snapOf(d.to_version)
    const lines = fromSnap && toSnap ? lineDiff(pretty(fromSnap.schema_json), pretty(toSnap.schema_json)) : []
    return { ...base, structured: false, added: [], removed: [], changed: [], lines }
  })
  diffDlg.value = true
}

function tryParse(s: string): any | null {
  try {
    const v = JSON.parse(s)
    return v && typeof v === 'object' ? v : null
  } catch {
    return null
  }
}

async function showSnaps(row: any) {
  const { data } = await api.get(`/databases/${row.id}/snapshots`)
  snaps.value = data
  snapDlg.value = true
}
async function del(row: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除数据库 ${row.name}？`))) return
  await api.delete(`/databases/${row.id}`)
  reload()
}
</script>
