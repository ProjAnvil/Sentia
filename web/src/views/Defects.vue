<template>
  <div>
    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :searchable="{ placeholder: t('defect.searchPh'), predicate: matchDefect }"
      @retry="reload"
    >
      <template #toolbar>
        <!-- Feature filter (S10 review gap): same /features option list the create modal uses,
             wired to the server-side ?feature_id= param; 0 = no filter -->
        <select v-model="featureId" class="select select-bordered select-sm w-40" :aria-label="t('defect.filterFeature')">
          <option :value="0">{{ t('defect.allFeatures') }}</option>
          <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
        </select>
        <select v-model="severity" class="select select-bordered select-sm w-28" :aria-label="t('defect.filterSeverity')">
          <option value="">{{ t('defect.allSeverities') }}</option>
          <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
        </select>
        <select v-model="status" class="select select-bordered select-sm w-28" :aria-label="t('defect.filterStatus')">
          <option value="">{{ t('defect.allStatuses') }}</option>
          <option v-for="s in DEFECT_STATUSES" :key="s" :value="s">{{ defectStatusName(s) }}</option>
        </select>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('defect.create') }}</DeniedButton>
      </template>
      <template #columns>
        <th>{{ t('defect.colTitle') }}</th><th>{{ t('defect.colSeverity') }}</th><th>{{ t('defect.colStatus') }}</th><th>{{ t('defect.colSource') }}</th><th>{{ t('defect.colFeature') }}</th><th>{{ t('defect.colRepo') }}</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td class="max-w-64 truncate">
            <!-- Title is the row's single navigation entry into the detail page -->
            <button
              class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
              :aria-label="t('defect.viewDefect', { id: row.id, title: row.title })"
              :title="t('defect.viewDefect', { id: row.id, title: row.title })"
              @click="router.push(`/defects/${row.id}`)"
            >{{ row.title }}</button>
          </td>
          <td><span class="badge badge-sm" :class="defectSeverityBadgeClass(row.severity)">{{ defectSeverityName(row.severity) }}</span></td>
          <td><span class="badge badge-sm" :class="defectStatusBadgeClass(row.status)">{{ defectStatusName(row.status) }}</span></td>
          <td class="text-xs">{{ sourceName(row.source) }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.feature_title">{{ row.feature_title || '—' }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.repo_name">{{ row.repo_name || '—' }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('defect.emptyGuide') }}
        </template>
        <template v-else>
          {{ t('defect.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('defect.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create dialog (spec §11 MVP): title + severity + feature required; status/source are server-set (open/manual) -->
    <AppModal :open="dlg" :title="t('defect.create')" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-1">{{ t('defect.requiredHint') }}</p>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-d-title' : undefined"
            :placeholder="t('defect.titlePh')"
          />
          <p v-if="errors.title" id="err-d-title" class="text-xs text-error mt-1" role="alert">{{ t('defect.errTitle') }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colSeverity') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.severity"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.severity }"
            :aria-invalid="!!errors.severity"
            :aria-describedby="errors.severity ? 'err-d-severity' : undefined"
          >
            <option value="" disabled>{{ t('defect.pickSeverity') }}</option>
            <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
          </select>
          <p v-if="errors.severity" id="err-d-severity" class="text-xs text-error mt-1" role="alert">{{ t('defect.errSeverity') }}</p>
        </fieldset>

        <!-- Feature is required (§14.5: backend rejects feature_id<=0 with 400 VALIDATION_INVALID_PARAM);
             the disabled placeholder mirrors the severity pattern — no "unlinked" option exists anymore -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colFeature') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.feature_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.feature_id }"
            :aria-invalid="!!errors.feature_id"
            :aria-describedby="errors.feature_id ? 'err-d-feature' : undefined"
          >
            <option :value="0" disabled>{{ t('defect.pickFeature') }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
          </select>
          <p v-if="errors.feature_id" id="err-d-feature" class="text-xs text-error mt-1" role="alert">{{ t('defect.errFeature') }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.colRepo') }}</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option :value="0">{{ t('defect.noRepo') }}</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.description') }}</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <!-- Reproduction trio aligned with the TestCase model (spec §11 MVP field set) -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.preconditions') }}</legend>
          <textarea v-model="form.preconditions" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.steps') }}</legend>
          <textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.expected') }}</legend>
          <textarea v-model="form.expected" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
      </div>

      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('defect.cancel') }}</button>
        <button class="btn btn-primary" :disabled="submitting" @click="save">
          <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
          {{ t('defect.createBtn') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { createDefect, listDefects, type Defect } from '../api/defects'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import {
  DEFECT_SEVERITIES, DEFECT_STATUSES,
  defectSeverityName, defectSeverityBadgeClass, defectStatusName, defectStatusBadgeClass, rbacDeniedText,
} from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
// Source display rides the pre-landed defect.source.* i18n keys (sidebar IA S4); raw value as fallback
const sourceName = (s: string) => {
  const key = `defect.source.${s}`
  const v = t(key)
  return v === key ? s : v
}
const auth = useAuth()
const router = useRouter()
const canWrite = computed(() => auth.can('defect:write'))
const deniedText = rbacDeniedText(['defect:write'])

const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
// Server-side filters (?status=/?severity=/?feature_id=); empty string / 0 = no filter
const status = ref('')
const severity = ref('')
const featureId = ref(0)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listDefects({
    status: status.value || undefined,
    severity: severity.value || undefined,
    feature_id: featureId.value || undefined,
  })
  return (data || []) as Defect[]
})
const list = computed(() => data.value || [])

// Filter change reloads server-side and resets pagination (a shrunk list may leave the page out of range)
watch([status, severity, featureId], () => {
  page.value = 1
  reload()
})

const matchDefect = (row: Defect, kw: string) =>
  `${row.title} ${row.feature_title || ''} ${row.repo_name || ''}`.toLowerCase().includes(kw.toLowerCase())

// ---------- shared option lists (toolbar feature filter + create dialog) ----------
// Full lists (_skipProject bypasses the project injection) loaded once on mount; both the
// toolbar feature filter and the create-dialog selects consume this single cache.
const features = ref<any[]>([])
const repos = ref<any[]>([])
const optionsLoaded = ref(false)
async function loadOptions() {
  if (optionsLoaded.value) return
  try {
    const [f, r] = await Promise.all([
      api.get('/features', { _silent: true, _skipProject: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    features.value = f.data || []
    repos.value = r.data || []
    optionsLoaded.value = true
  } catch {
    // Failures toast via the interceptor; selects simply stay empty and can be retried on reopen
  }
}
onMounted(loadOptions)

// ---------- create dialog ----------

const { form, errors, submitting, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('defect.err*') in the template (locale-safe)
    title: [{ type: 'required', msg: 'title' }],
    severity: [{ type: 'required', msg: 'severity' }],
    // min 1: 0 is the disabled placeholder (backend §14.5 requires feature_id > 0 on create)
    feature_id: [{ type: 'min', value: 1, msg: 'feature' }],
  },
  { title: '', severity: '', feature_id: 0, repo_id: 0, description: '', preconditions: '', steps: '', expected: '' },
)

// No permission guard: the create entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before this handler can run (disabled-semantics matrix).
function openCreate() {
  reset()
  dlg.value = true
  loadOptions()
}

async function save() {
  await run(async () => {
    try {
      await createDefect({
        title: form.title,
        severity: form.severity,
        feature_id: form.feature_id,
        repo_id: form.repo_id || 0,
        description: form.description,
        preconditions: form.preconditions,
        steps: form.steps,
        expected: form.expected,
      })
      toast(t('defect.createdToast'), 'success')
      dlg.value = false
      reload()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}
</script>
