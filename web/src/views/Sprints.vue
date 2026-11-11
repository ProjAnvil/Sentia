<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建迭代</button>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: '搜索名称', predicate: matchSprint }"
      @retry="reload"
    >
      <template #columns>
        <th>名称</th><th>开始</th><th>结束</th><th>功能数</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td>
            <button class="link link-hover" :aria-expanded="!!expanded[row.id]" @click="toggle(row)">
              {{ expanded[row.id] ? '▾' : '▸' }} {{ row.name }}
            </button>
          </td>
          <td>{{ fmtDate(row.start_date) }}</td>
          <td>{{ fmtDate(row.end_date) }}</td>
          <td>{{ row.feature_count }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" @click="exportCSV(row)">导出 CSV</button>
            <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">删除</button>
          </td>
        </tr>
        <tr v-if="expanded[row.id]">
          <td colspan="5" class="bg-base-200/40">
            <table v-if="(sprintFeatures[row.id] || []).length" class="table table-sm">
              <thead><tr><th>ID</th><th>标题</th><th>状态</th></tr></thead>
              <tbody>
                <tr v-for="f in sprintFeatures[row.id]" :key="f.id">
                  <td>{{ f.id }}</td>
                  <td>{{ f.title }}</td>
                  <td><span class="badge badge-xs" :class="featureStateBadgeClass(f.state)">{{ featureStateName(f.state) }}</span></td>
                </tr>
              </tbody>
            </table>
            <p v-else class="text-xs text-base-content/40">（该迭代下暂无功能）</p>

            <!-- Microservices section (§4.8/§9.1 inference aggregation, the only official scheme): GET /sprints/:id/services -->
            <h5
              class="text-xs font-semibold text-base-content/60 mt-3 mb-1"
              title="由本迭代 PRD 的需求条目挂靠（B2 requirement_repos）推导；PRD 级声明（feature_repos）并入"
            >微服务（推导）</h5>
            <table v-if="(sprintServices[row.id] || []).length" class="table table-sm">
              <thead><tr><th>微服务</th><th>关联功能</th><th class="w-20">条目数</th><th class="w-20">发布</th></tr></thead>
              <tbody>
                <tr v-for="s in sprintServices[row.id]" :key="s.repo_id">
                  <td>
                    <button class="link link-hover" :title="`查看微服务 ${s.repo_name}`" @click="jumpEntity(router, 'repo', s.repo_id, s.repo_name)">{{ s.repo_name }}</button>
                  </td>
                  <td class="text-xs max-w-64 truncate" :title="(s.feature_titles || []).join('、')">
                    {{ (s.feature_titles || []).join('、') || '—' }}（{{ s.feature_count }}）
                  </td>
                  <td class="text-xs">{{ s.requirement_count }}</td>
                  <td class="text-xs">{{ s.release_count }}</td>
                </tr>
              </tbody>
            </table>
            <!-- Empty-state policy (§8.5/§9.8): empty = unattached; copy guides back to B2, no silent heuristic filling -->
            <p v-else class="text-xs text-base-content/40">（暂无微服务——需先在 B2 确认需求条目的服务挂靠）</p>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有迭代——<button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" @click="openCreate">新建迭代</button>
        </template>
        <template v-else>没有匹配的迭代</template>
      </template>
    </DataTable>

    <AppModal :open="dlg" title="新建迭代" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">项目</legend>
          <select v-model="form.project_id" class="select select-bordered w-full">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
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
        <!-- P2-5: native date inputs (keyboard and localization for free); end ≥ start field-level validation -->
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">开始</legend>
            <input
              v-model="form.start_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.start_date }"
              :aria-invalid="!!errors.start_date"
              :aria-describedby="errors.start_date ? 'err-start_date' : undefined"
            />
            <p v-if="errors.start_date" id="err-start_date" class="text-xs text-error mt-1" role="alert">{{ errors.start_date }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">结束</legend>
            <input
              v-model="form.end_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.end_date }"
              :aria-invalid="!!errors.end_date"
              :aria-describedby="errors.end_date ? 'err-end_date' : undefined"
            />
            <p v-if="errors.end_date" id="err-end_date" class="text-xs text-error mt-1" role="alert">{{ errors.end_date }}</p>
          </fieldset>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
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
import { useForm } from '../ui/useForm'
import { fmtDate } from '../ui/format'
import { jumpEntity } from '../ui/jump'
import { featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'

const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])
const project = useProject()

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const saving = ref(false)
const expanded = ref<Record<number, boolean>>({})
const sprintFeatures = ref<Record<number, any[]>>({})
const sprintServices = ref<Record<number, any[]>>({})

// P1-7 jump targeting (sprint entity target page, from the FeatureDetail iteration chip): highlight + auto-expand
const highlightId = ref<number | null>(null)

// A3: name required; end ≥ start (custom, attached to the end_date field)
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: '请输入名称' }],
    end_date: [
      {
        type: 'custom',
        msg: '结束日期不能早于开始日期',
        check: (_v: string, f: any) => !f.start_date || !f.end_date || f.end_date >= f.start_date,
      },
    ],
  },
  { project_id: null as number | null, name: '', start_date: '', end_date: '' },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: p }] = await Promise.all([
    api.get('/sprints', { _silent: true }),
    api.get('/projects', { _silent: true }),
  ])
  return { list: l || [], projects: p }
})
const list = computed(() => data.value?.list || [])
const projects = computed(() => data.value?.projects || [])

const matchSprint = (row: any, kw: string) => `${row.name}`.toLowerCase().includes(kw.toLowerCase())

// Expanded-row lazy loading: feature list + microservice inference aggregation (§4.8) fetched in parallel; results cached per row.
// services is a new endpoint this round: non-fatal (failure resolves to empty and shows the "no microservices yet" empty state); the feature list is not implicated.
async function lazyLoad(id: number) {
  if (sprintFeatures.value[id]) return
  try {
    const [f, s] = await Promise.all([
      api.get('/features', { params: { sprint_id: id }, _silent: true }),
      api.get(`/sprints/${id}/services`, { _silent: true }).catch(() => ({ data: null as any })),
    ])
    sprintFeatures.value[id] = f.data || []
    sprintServices.value[id] = s.data || []
  } catch (e) { toast(errMsg(e), 'error') }
}

async function toggle(row: any) {
  expanded.value[row.id] = !expanded.value[row.id]
  if (expanded.value[row.id]) await lazyLoad(row.id)
}
async function exportCSV(row: any) {
  const { data } = await api.get('/features', { params: { sprint_id: row.id } })
  const rows = [['id', 'title', 'state', 'project_name']]
  for (const f of data) rows.push([f.id, `"${String(f.title || '').replace(/"/g, '""')}"`, f.state, f.project_name || ''])
  const csv = '﻿' + rows.map(r => r.join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `sprint-${row.id}-${row.name}.csv`
  a.click()
}
function openCreate() {
  if (!canWrite.value) return
  // §4.4: the create form preselects the current project when the switcher is active
  reset({ project_id: project.projectId || (projects.value[0]?.id ?? null) })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/sprints', form)
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
async function del(row: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除迭代 ${row.name}？`))) return
  try {
    await api.delete(`/sprints/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}

// Consume ?focus=&keyword= (jump.ts sprint target): highlight the row and auto-expand (?project= kept)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) {
    highlightId.value = focus
    expanded.value[focus] = true
    lazyLoad(focus)
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
  }
})
</script>
