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
          <td><DesignStatusCell :status="row.status" :source="row.source" /></td>
          <td class="text-right whitespace-nowrap">
            <DraftActionsCell
              :status="row.status"
              :can-write="canWrite"
              :denied-text="deniedText"
              @confirm="confirmRow(row)"
              @reject="rejectRow(row)"
              @edit="openEdit(row)"
              @delete="del(row)"
            />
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
import { api } from '../api/http'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { useDesignsCrud } from './designs/useDesignsCrud'
import DesignStatusCell from './designs/DesignStatusCell.vue'
import DraftActionsCell from './designs/DraftActionsCell.vue'

const { t } = useI18n()

const page = ref(1)
const keyword = ref('')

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

// List projection of GET /enum-designs (project_id must ride along: the PUT echo below needs it)
interface EnumDesignRow {
  id: number
  repo_id: number
  project_id: number
  name: string
  code: string
  description: string
  values_json: string
  status: string
  source: string
}

// Domain differences stay explicit in this config: the 2-way load, the code column/search
// predicate below, and the PUT echo body (code immutable after create, name editable).
// Everything else — dialog state machine, draft confirm/reject, delete, RBAC — is shared
// in useDesignsCrud.
const crud = useDesignsCrud<EnumDesignRow>({
  apiBase: '/enum-designs',
  displayName: (row) => row.code,
  i18nKeys: {
    rejectText: 'designs.rejectText', rejectTitle: 'designs.rejectTitle',
    deleteText: 'designs.deleteTextEnum', deleteTitle: 'designs.deleteTitle',
  },
  load: async (): Promise<{ list: EnumDesignRow[]; repos: any[] }> => {
    const [{ data: l }, { data: r }] = await Promise.all([
      api.get('/enum-designs', { _silent: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    return { list: l || [], repos: r || [] }
  },
  // PUT full replacement: repo_id/project_id/code/status/source echo the current row (the
  // server rejects repo_id changes; code is the natural key (repo, code), immutable after
  // create — unlike the DB page, enum name stays editable and comes from the form)
  buildPutBody: (editing, form) => ({
    id: editing.id,
    repo_id: editing.repo_id,
    project_id: editing.project_id,
    code: editing.code,
    name: form.name,
    description: form.description,
    values_json: form.values_json,
    status: editing.status,
    source: editing.source,
  }),
  reset,
  createForm: () => ({ repo_id: repos.value[0]?.id ?? null }),
  editForm: (row) => ({ repo_id: row.repo_id, name: row.name, code: row.code, description: row.description, values_json: row.values_json || '' }),
})
const { data, loading, error, reload, list, canWrite, deniedText, dlg, saving, editing, openCreate, openEdit, submit, confirmRow, rejectRow, del } = crud
const save = () => submit(run, form)

const repos = computed(() => data.value?.repos || [])

const repoName = (id: number) => repos.value.find((r) => r.id === id)?.name || '—'
const matchRow = (row: any, kw: string) =>
  `${row.name} ${row.code} ${row.description || ''} ${repoName(row.repo_id)}`.toLowerCase().includes(kw.toLowerCase())
</script>
