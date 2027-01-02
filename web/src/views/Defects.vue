<template>
  <div>
    <!-- Toolbar row (D5, T4 layout precedent): filter bar left in a join, actions right.
         Kept as the page's own row above the DataTable card — the #toolbar slot wraps its
         content in a right-pinned fit-content div, so a left filter group cannot span the
         row from inside it. -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <!-- Keyword → q: 300ms debounce (useDebouncedSearch contract); the server owns
             filtering — q matches the defect TITLE only (the former client predicate also
             matched feature/repo names; documented D5 narrowing) -->
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('defect.searchPh')"
          :aria-label="t('defect.searchAria')"
          type="search"
        />
        <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
          <span class="loading loading-spinner loading-xs"></span>
        </span>
        <!-- Feature filter (S10 review gap): same /features option list the create modal
             uses, wired to the server-side ?feature_id= param; 0 = no filter. Deliberately
             NOT mirrored into the URL (spec D5 param list is ?page&q&status&severity). -->
        <select v-model="featureId" class="select select-bordered select-sm join-item w-40" :aria-label="t('defect.filterFeature')">
          <option :value="0">{{ t('defect.allFeatures') }}</option>
          <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
        </select>
        <select v-model="severity" class="select select-bordered select-sm join-item w-32" :aria-label="t('defect.filterSeverity')">
          <option value="">{{ t('defect.allSeverities') }}</option>
          <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
        </select>
        <select v-model="status" class="select select-bordered select-sm join-item w-32" :aria-label="t('defect.filterStatus')">
          <option value="">{{ t('defect.allStatuses') }}</option>
          <option v-for="s in DEFECT_STATUSES" :key="s" :value="s">{{ defectStatusName(s) }}</option>
        </select>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <button class="btn btn-sm btn-ghost" @click="router.push('/defects/drafts')">
          {{ t('defect.draftsEntry') }}
        </button>
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="openCreate"
        >{{ t('defect.create') }}</DeniedButton>
      </div>
    </div>

    <DataTable
      v-model:page="page"
      mode="server"
      :rows="list"
      :total="total"
      :page-size="pageSize"
      :loading="initialLoading"
      :server-loading="serverLoading"
      :error="error"
      :columns="6"
      @request-change="onRequestChange"
      @retry="load"
    >
      <template #columns>
        <th>{{ t('defect.colTitle') }}</th><th>{{ t('defect.colSeverity') }}</th><th>{{ t('defect.colStatus') }}</th><th>{{ t('defect.colSource') }}</th><th>{{ t('defect.colFeature') }}</th><th>{{ t('defect.colRepo') }}</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td class="max-w-64 truncate">
            <!-- Title is the row's single navigation entry into the detail page -->
            <button
              class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
              :aria-label="t('defect.viewDefect', { key: row.key || `#${row.id}`, title: row.title })"
              :title="t('defect.viewDefect', { key: row.key || `#${row.id}`, title: row.title })"
              @click="goDefect(row)"
            >
              <KeyBadge class="mr-1">{{ row.key || `#${row.id}` }}</KeyBadge>{{ row.title }}
            </button>
          </td>
          <td><StatusBadge size="sm" :name="defectSeverityName(row.severity)" :cls="defectSeverityBadgeClass(row.severity)" /></td>
          <td><StatusBadge size="sm" :name="defectStatusName(row.status)" :cls="defectStatusBadgeClass(row.status)" /></td>
          <td class="text-xs">{{ sourceName(row.source) }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.feature_title">{{ row.feature_title || '—' }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.repo_name">{{ row.repo_name || '—' }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Server mode: sourceTotal is the envelope total — 0 with active filters is a
             filtered-empty (offer to clear), 0 without filters is the true empty guide -->
        <template v-if="sourceTotal === 0 && !q && !status && !severity && !featureId">
          {{ t('defect.emptyGuide') }}
        </template>
        <template v-else>
          {{ t('defect.emptyFiltered') }} <button class="btn btn-xs" @click="clearFilters">{{ t('defect.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Create dialog (spec §11 MVP): title + severity + feature required; status/source are server-set (open/manual) -->
    <AppModal :open="dlg" :title="t('defect.create')" max-w="max-w-2xl" @close="dlg = false">
      <div class="flex flex-col gap-3">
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
            <option v-for="f in features" :key="f.id" :value="f.id">{{ f.key || `#${f.id}` }} {{ f.title }}</option>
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

        <!-- Description rides the unified markdown editor (2026-11-21): WYSIWYG by
             default, image upload through POST /md-assets (ctx=defect, defect:write).
             The reproduction trio stays plain textarea — short structured fields.
             v-if: AppModal renders its slot while closed — mounting Vditor eagerly on
             every page visit would load the whole editor chunk for a shut dialog. -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('defect.description') }}</legend>
          <MarkdownEditor v-if="dlg" v-model="form.description" asset-ctx="defect" min-height="160px" testid="defect-description-editor" />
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
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { toast } from '../ui/feedback'
import { createDefect, listDefects, type DefectFilters } from '../api/defects'
import { useServerPage } from '../ui/useServerPage'
import { defectUrl } from '../ui/entityKeys'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import MarkdownEditor from '../ui/MarkdownEditor.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import KeyBadge from '../ui/KeyBadge.vue'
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

// Human-key cutover: detail navigation goes through the nested key route
// (/projects/:pkey/defects/:key); unresolved keys (no feature/project chain) fall back
// to a toast — the URL surface never carries the numeric id.
async function goDefect(row: { id: number }) {
  const url = await defectUrl(row.id)
  if (url) router.push(url)
  else toast(t('common.requestFailed'), 'error')
}

// ---------- Server pagination (D5): orchestration in useServerPage, page owns vocabulary ----------
const dlg = ref(false)
const keyword = ref('') // filter-bar input; debounced into q by the composable
// Server-side filters; empty string / 0 = no filter (omitted, never sent empty)
const status = ref('')
const severity = ref('')
const featureId = ref(0)

const {
  page, pageSize, q, items: list, total, serverLoading, initialLoading, error, load, onRequestChange, searching,
} = useServerPage({
  // The page owns the param vocabulary: page+size always travel (they flip the envelope
  // shape) and empty q/status/severity + 0 feature_id are OMITTED (the T2 carry ruling —
  // empty-string params are dropped, not sent). project_id is never set here: the global
  // switcher's http interceptor injects it (all-projects = 0 → nothing sent).
  fetch: async (p, size, qv, f) => {
    const filters: DefectFilters = { page: p, size }
    if (qv) filters.q = qv
    if (f.status) filters.status = f.status
    if (f.severity) filters.severity = f.severity
    if (f.featureId) filters.feature_id = f.featureId
    const { data } = await listDefects(filters)
    return data
  },
  keyword,
  filters: { status, severity, featureId },
  // feature_id deliberately has NO mirror declaration (spec D5 param list is
  // ?page&q&status&severity): it is transient — resets the page and refetches, but
  // never lands in the URL. A project switch never reaches a live fetch: Layout's
  // router-view :key remounts the page, which re-reads the URL seeds under the
  // interceptor-injected scope.
  queryKeys: {
    status: { key: 'status', values: DEFECT_STATUSES },
    severity: { key: 'severity', values: DEFECT_SEVERITIES },
  },
})

function clearFilters() {
  keyword.value = ''
  status.value = ''
  severity.value = ''
  featureId.value = 0
}

// ---------- shared option lists (toolbar feature filter + create dialog) ----------
// Full lists (_skipProject bypasses the project injection) loaded once on mount; both the
// toolbar feature filter and the create-dialog selects consume this single cache. These
// ride the legacy bare-array shape (no pagination params → no envelope flip).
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
      dlg.value = false
      load()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}

onMounted(() => {
  // The first page fetch rides useServerPage's own onMounted
  loadOptions()
})
</script>
