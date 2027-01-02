<template>
  <div>
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('sprint.create') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('sprint.searchPh'), predicate: matchSprint }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('sprint.colName') }}</th><th>{{ t('sprint.colStart') }}</th><th>{{ t('sprint.colEnd') }}</th><th>{{ t('sprint.colFeatures') }}</th><th></th>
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
          <td class="tabular-nums text-right">{{ row.feature_count }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" @click="exportCSV(row)">{{ t('sprint.exportCsv') }}</button>
            <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="del(row)">{{ t('sprint.del') }}</DeniedButton>
          </td>
        </tr>
        <tr v-if="expanded[row.id]">
          <td colspan="5" class="bg-base-200/40">
            <!-- Ruling #1 (2026-11-20): the expansion shows ONLY its features; rows navigate
                 to the feature page (Features.vue row precedent: tabindex + enter + aria-label) -->
            <table v-if="(sprintFeatures[row.id] || []).length" class="table table-sm">
              <thead><tr><th>{{ t('common.colKey') }}</th><th>{{ t('sprint.colTitle') }}</th><th>{{ t('sprint.colState') }}</th></tr></thead>
              <tbody>
                <tr
                  v-for="f in sprintFeatures[row.id]"
                  :key="f.id"
                  class="hover cursor-pointer"
                  tabindex="0"
                  :aria-label="t('feat.viewFeature', { key: f.key, title: f.title })"
                  @click="goFeature(f)"
                  @keydown.enter="goFeature(f)"
                >
                  <!-- feature key (mono inline — nested mini-table, copy affordance lives on the Features page) -->
                  <td class="font-mono text-xs">{{ f.key || f.id }}</td>
                  <td>{{ f.title }}</td>
                  <td><StatusBadge size="xs" :name="featureStateName(f.state)" :cls="featureStateBadgeClass(f.state)" /></td>
                </tr>
              </tbody>
            </table>
            <p v-else class="text-xs text-base-content/40">{{ t('sprint.emptyFeatures') }}</p>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('sprint.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('sprint.create') }}</DeniedButton>
        </template>
        <template v-else>{{ t('sprint.emptyFiltered') }}</template>
      </template>
    </DataTable>

    <AppModal :open="dlg" :title="t('sprint.create')" @close="dlg = false">
      <div class="flex flex-col gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('sprint.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('sprint.project') }}</legend>
          <select v-model="form.project_id" class="select select-bordered w-full">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('sprint.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('sprint.errName') }}</p>
        </fieldset>
        <!-- P2-5: native date inputs (keyboard and localization for free); end >= start field-level validation -->
        <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('sprint.colStart') }}</legend>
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
            <legend class="fieldset-legend">{{ t('sprint.colEnd') }}</legend>
            <input
              v-model="form.end_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.end_date }"
              :aria-invalid="!!errors.end_date"
              :aria-describedby="errors.end_date ? 'err-end_date' : undefined"
            />
            <p v-if="errors.end_date" id="err-end_date" class="text-xs text-error mt-1" role="alert">{{ t('sprint.errDateOrder') }}</p>
          </fieldset>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('sprint.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import { useForm } from '../ui/useForm'
import { fmtDate } from '../ui/format'
import { projectKeyOf } from '../ui/entityKeys'
import { featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'
import { useProject } from '../stores/project'

const { t } = useI18n()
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

// P1-7 jump targeting (sprint entity target page, from the FeatureDetail iteration chip): highlight + auto-expand
const highlightId = ref<number | null>(null)

// A3: name required; end >= start (custom, attached to the end_date field);
// msgs are truthy markers; display copy comes from t('sprint.err*') in the template (locale-safe)
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: 'name' }],
    end_date: [
      {
        type: 'custom',
        msg: 'date-order',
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

// Expanded-row lazy loading: the feature list (GET /features?sprint_id=) fetched on
// first expand; results cached per row. The derived-microservice table and its
// GET /sprints/:id/services fetch are gone (ruling #1 — endpoint deleted server-side).
async function lazyLoad(id: number) {
  if (sprintFeatures.value[id]) return
  try {
    const { data } = await api.get('/features', { params: { sprint_id: id }, _silent: true })
    sprintFeatures.value[id] = data || []
  } catch (e) { toast(errMsg(e), 'error') }
}

// Feature row navigation (ruling #1): the sprint list rows carry the feature KEY plus
// project_id; the project key resolves through the cached projects bridge (Features.vue
// goFeature precedent) and lands the nested /projects/:pkey/features/:fkey route.
async function goFeature(row: any) {
  const pkey = await projectKeyOf(row.project_id)
  if (pkey && row.key) router.push(`/projects/${pkey}/features/${row.key}`)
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
// No permission guards: the create/delete entries are DeniedButtons, which intercept a
// denied click with an explaining toast before these handlers run (disabled-semantics matrix).
function openCreate() {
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
  if (!(await confirmDialog(t('sprint.deleteConfirm', { name: row.name }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/sprints/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}

// Consume ?focus=<key>&keyword= (jump.ts sprint target): highlight the row and auto-expand (?project= kept).
// Human-key cutover: the focus value is the sprint KEY — expanded/lazyLoad/highlight take the
// numeric id, so resolution waits for the list (immediate covers data-already-landed).
const focusKey = ref('')
onMounted(() => {
  const f = route.query.focus
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  focusKey.value = String(Array.isArray(f) ? f[0] : f || '')
  if (focusKey.value || kw) {
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
  }
})
watch(list, (rows) => {
  if (!focusKey.value || !rows?.length) return
  const row = rows.find((r) => String(r.key || '') === focusKey.value)
  if (!row) return
  focusKey.value = ''
  highlightId.value = row.id
  expanded.value[row.id] = true
  lazyLoad(row.id)
}, { immediate: true })
</script>
