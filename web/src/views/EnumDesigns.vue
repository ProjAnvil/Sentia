<template>
  <div>
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('designs.createEnum') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="7"
      :searchable="{ placeholder: t('designs.searchEnum'), predicate: matchRow }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('designs.name') }}</th><th>{{ t('designs.code') }}</th><th>{{ t('designs.description') }}</th><th>{{ t('designs.values') }}</th><th>{{ t('designs.repo') }}</th><th>{{ t('designs.status') }}</th><th></th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>{{ row.name }}</td>
          <td><code class="text-xs">{{ row.code }}</code></td>
          <td class="max-w-48 truncate" :title="row.description">{{ row.description || '—' }}</td>
          <td class="max-w-48 truncate" :title="row.values_json"><code class="text-xs">{{ row.values_json || '—' }}</code></td>
          <td>{{ repoName(row.repo_id) }}</td>
          <td>
            <span v-if="row.status === 'draft'" class="badge badge-warning badge-sm">{{ t('designs.draft') }}</span>
            <span v-else class="badge badge-success badge-sm">{{ t('designs.confirmed') }}</span>
            <span v-if="row.source === 'ai'" class="badge badge-outline badge-sm ml-1">{{ t('designs.aiGenerated') }}</span>
          </td>
          <td class="text-right whitespace-nowrap">
            <!-- Draft row: confirm/reject (visible to writers only — readers get no draft disposal actions) -->
            <template v-if="row.status === 'draft'">
              <template v-if="canWrite">
                <button class="btn btn-xs btn-outline btn-primary" @click="confirmRow(row)">{{ t('designs.confirmBtn') }}</button>
                <button class="btn btn-xs btn-ghost text-error" @click="rejectRow(row)">{{ t('designs.rejectBtn') }}</button>
              </template>
            </template>
            <!-- Confirmed row: edit/delete (same denied expression as RedisKeys) -->
            <template v-else>
              <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="openEdit(row)">{{ t('designs.edit') }}</DeniedButton>
              <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="del(row)">{{ t('designs.del') }}</DeniedButton>
            </template>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('designs.emptyEnum') }}——<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('designs.register') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('designs.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('designs.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create/edit (AppModal + useForm: name/code required, ValuesJSON validated via JSON.parse) -->
    <AppModal :open="dlg" :title="editing ? t('designs.editEnum') : t('designs.createEnum')" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('designs.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.repo') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <!-- repo ownership is immutable after create (PUT rejects repo_id changes), locked when editing -->
          <select
            v-model="form.repo_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.repo_id }"
            :disabled="!!editing"
          >
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
          <p v-if="errors.repo_id" class="text-xs text-error mt-1" role="alert">{{ t('designs.errRepo') }}</p>
        </fieldset>
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('designs.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="form.name"
              class="input input-bordered w-full"
              :placeholder="t('designs.namePh')"
              :class="{ 'input-error': errors.name }"
              :aria-invalid="!!errors.name"
            />
            <p v-if="errors.name" class="text-xs text-error mt-1" role="alert">{{ t('designs.errName') }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('designs.code') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <!-- code is the natural key (repo, code), immutable after create -->
            <input
              v-model="form.code"
              class="input input-bordered w-full"
              :placeholder="t('designs.codePh')"
              :class="{ 'input-error': errors.code }"
              :aria-invalid="!!errors.code"
              :disabled="!!editing"
            />
            <p v-if="errors.code" class="text-xs text-error mt-1" role="alert">{{ t('designs.errCode') }}</p>
          </fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.description') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('designs.valuesJson') }}</legend>
          <textarea
            v-model="form.values_json"
            class="textarea textarea-bordered w-full font-mono text-xs"
            :class="{ 'textarea-error': errors.values_json }"
            :aria-invalid="!!errors.values_json"
            placeholder='{"ACTIVE": 1, "FROZEN": 2}'
          ></textarea>
          <p v-if="errors.values_json" class="text-xs text-error mt-1" role="alert">{{ t('designs.errJson') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('designs.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('designs.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const saving = ref(false)
// Row being edited (PUT full replacement must echo back immutable fields like repo_id, preventing the 400 "repo change not allowed")
const editing = ref<any | null>(null)

// Only empty/valid JSON passes (a structured editor is out of scope this phase; textarea + JSON.parse validation)
const isJSON = (v: string) => {
  if (!v.trim()) return true
  try { JSON.parse(v); return true } catch { return false }
}

const { form, errors, run, reset } = useForm(
  {
    repo_id: [{ type: 'custom', msg: 'repo', check: (v) => !!v }],
    name: [{ type: 'required', msg: 'name' }],
    code: [{ type: 'required', msg: 'code' }],
    values_json: [{ type: 'custom', msg: 'json', check: (v) => isJSON(String(v ?? '')) }],
  },
  { repo_id: null as number | null, name: '', code: '', description: '', values_json: '' },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: r }] = await Promise.all([
    api.get('/enum-designs', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { list: l || [], repos: r || [] }
})
const list = computed(() => data.value?.list || [])
const repos = computed(() => data.value?.repos || [])

const repoName = (id: number) => repos.value.find((r) => r.id === id)?.name || '—'
const matchRow = (row: any, kw: string) =>
  `${row.name} ${row.code} ${row.description || ''} ${repoName(row.repo_id)}`.toLowerCase().includes(kw.toLowerCase())

// No permission guards on openCreate/openEdit/del: their entries are DeniedButtons, which
// intercept a denied click with an explaining toast first (disabled-semantics matrix). The
// draft confirm/reject handlers keep theirs — those buttons are v-if-hidden for readers.
function openCreate() {
  editing.value = null
  reset({ repo_id: repos.value[0]?.id ?? null })
  dlg.value = true
}
function openEdit(row: any) {
  editing.value = row
  reset({ repo_id: row.repo_id, name: row.name, code: row.code, description: row.description, values_json: row.values_json || '' })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      if (editing.value) {
        // PUT full replacement: repo_id/code/status/source echo the current row (the server rejects repo_id changes)
        await api.put(`/enum-designs/${editing.value.id}`, {
          id: editing.value.id,
          repo_id: editing.value.repo_id,
          project_id: editing.value.project_id,
          code: editing.value.code,
          name: form.name,
          description: form.description,
          values_json: form.values_json,
          status: editing.value.status,
          source: editing.value.source,
        })
      } else {
        await api.post('/enum-designs', form)
      }
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
// Draft finalization: draft → confirmed (DEFINES graph edges land via rebuild, idempotent)
async function confirmRow(row: any) {
  if (!canWrite.value) return
  try {
    await api.post(`/enum-designs/${row.id}/confirm`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
// Reject = delete the row (draft discarded)
async function rejectRow(row: any) {
  if (!canWrite.value) return
  const ok = await confirmDialog(
    t('designs.rejectText', { name: row.code }),
    t('designs.rejectTitle'),
    { tone: 'danger', confirmText: t('designs.rejectBtn'), cancelText: t('designs.cancel') },
  )
  if (!ok) return
  try {
    await api.post(`/enum-designs/${row.id}/reject`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  const ok = await confirmDialog(
    t('designs.deleteTextEnum', { name: row.code }),
    t('designs.deleteTitle'),
    { tone: 'danger', confirmText: t('designs.del'), cancelText: t('designs.cancel') },
  )
  if (!ok) return
  try {
    await api.delete(`/enum-designs/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>
