<template>
  <div class="flex flex-col gap-3">
    <!-- Scope picker: settings are per-project. Without a project the schema is empty. -->
    <div class="flex flex-wrap items-end gap-2">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('kb.projectScope') }}</legend>
        <select
          class="select select-bordered select-sm"
          :value="project.projectId"
          :aria-label="t('kb.projectScope')"
          @change="onProjectChange"
        >
          <option :value="0">{{ t('common.allProjects') }}</option>
          <option v-for="p in project.projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </fieldset>
    </div>

    <div class="flex flex-col gap-4">
    <div class="flex flex-col sm:flex-row gap-2" :aria-label="t('kb.config.taskTabs')">
      <button
        v-for="task in TASKS"
        :key="task.key"
        class="btn btn-outline btn-sm h-auto flex-1 min-w-0 flex-col items-start gap-2 py-2"
        :class="{ 'btn-active': activeTask === task.key }"
        @click="activeTask = task.key"
      >
        <span class="font-medium">{{ t(task.label) }}</span>
        <span class="text-xs text-base-content/50">{{ t(task.hint) }}</span>
      </button>
    </div>

    <section class="card bg-base-100 shadow-sm min-w-0">
      <div class="card-body p-4 gap-3">
        <div>
          <h1 class="text-base font-semibold">{{ t('kb.config.title') }}</h1>
          <p class="text-xs text-base-content/50">{{ t('kb.config.subtitle') }}</p>
        </div>

        <!-- kbcli v0.6 provisions embedders and rerankers through one API.
             The cache is process-wide; reranker settings are per project. -->
        <section v-if="activeTask === 'models'" class="flex flex-col gap-2" data-testid="kb-model-panel">
          <h2 class="text-sm font-semibold">
            {{ t('kb.config.modelsTitle') }}
            <span class="badge badge-ghost badge-xs ms-1">{{ t('kb.config.globalScope') }}</span>
          </h2>
          <p class="text-xs text-base-content/50">{{ t('kb.config.modelsHint') }}</p>
          <p class="text-xs text-base-content/60">{{ t('kb.config.modelsScope') }}</p>
          <div class="grid gap-3 md:grid-cols-12 md:cols-2">
            <div class="rounded-box border border-base-200 p-3 flex flex-col gap-2">
              <h3 class="text-sm font-semibold">{{ t('kb.config.modelsEmbedderTitle') }}</h3>
              <div class="flex flex-wrap items-end gap-2">
                <fieldset class="fieldset flex-1 min-w-48">
                  <legend class="fieldset-legend">{{ t('kb.config.modelsLabel') }}</legend>
                  <input
                    v-model.trim="modelRefs.embedder"
                    class="input input-bordered input-sm w-full"
                    :aria-label="t('kb.config.modelsLabel')"
                    data-testid="kb-model-ref"
                    :disabled="modelSlots.embedder?.state === 'downloading'"
                  />
                </fieldset>
                <DeniedButton
                  class="btn btn-outline btn-primary btn-sm"
                  data-testid="kb-model-download"
                  :denied="!canSave"
                  :denied-reason="saveDeniedText"
                  :disabled="canSave && (modelBusy.embedder || modelAnyDownloading)"
                  @click="downloadModel('embedder')"
                >{{ t('kb.config.modelsButton') }}</DeniedButton>
              </div>
              <p v-if="modelSlots.embedder?.state === 'downloading'" class="text-sm" data-testid="kb-model-progress">
                {{ t('kb.config.modelsDownloading', { model: modelSlots.embedder.model }) }}
                <span v-if="modelSlots.embedder.percent !== undefined">{{ t('kb.config.modelsPercent', { percent: modelSlots.embedder.percent }) }}</span>
                <span v-else>{{ t('kb.config.modelsUnknownTotal', { bytes: fmtBytes(modelSlots.embedder.bytes) }) }}</span>
                <span v-if="modelSlots.embedder.phase" class="block text-xs">· {{ modelSlots.embedder.phase }}</span>
                <span v-if="modelSlots.embedder.file" class="block text-xs">{{ modelSlots.embedder.file }}</span>
                <span v-if="modelSlots.embedder.files_total" class="block text-xs">{{ t('kb.config.modelsFiles', { done: modelSlots.embedder.files_done || 0, total: modelSlots.embedder.files_total }) }}</span>
              </p>
              <p v-else-if="modelSlots.embedder?.state === 'done'" class="text-sm text-success" data-testid="kb-model-done">
                {{ t('kb.config.modelsDone', { model: modelSlots.embedder.model }) }}
              </p>
              <div v-else-if="modelSlots.embedder?.state === 'failed'" class="alert alert-error text-sm py-2" data-testid="kb-model-failed">
                <span>{{ t('kb.config.modelsFailed', { msg: modelSlots.embedder.error?.message || '' }) }}</span>
                <button class="btn btn-xs" data-testid="kb-model-retry" @click="downloadModel('embedder')">{{ t('kb.config.modelsRetry') }}</button>
              </div>
              <p v-else class="text-sm text-base-content/50" data-testid="kb-model-idle">{{ t('kb.config.modelsIdle') }}</p>
            </div>

            <div class="rounded-box border border-base-200 p-3 flex flex-col gap-2">
              <h3 class="text-sm font-semibold">{{ t('kb.config.modelsRerankTitle') }}</h3>
              <p class="text-xs text-base-content/60">{{ t('kb.config.modelsRerankScope') }}</p>
              <div class="flex flex-wrap items-end gap-2">
                <fieldset class="fieldset flex-1 min-w-48">
                  <legend class="fieldset-legend">{{ t('kb.config.modelsRerankLabel') }}</legend>
                  <input
                    v-model.trim="modelRefs.reranker"
                    class="input input-bordered input-sm w-full"
                    :aria-label="t('kb.config.modelsRerankLabel')"
                    data-testid="kb-rerank-ref"
                    :disabled="modelSlots.reranker?.state === 'downloading'"
                  />
                </fieldset>
                <DeniedButton
                  class="btn btn-outline btn-primary btn-sm"
                  data-testid="kb-rerank-download"
                  :denied="!canSave || !project.projectId"
                  :denied-reason="!project.projectId ? t('kb.config.modelsRerankNeedProject') : saveDeniedText"
                  :disabled="canSave && (modelBusy.reranker || modelAnyDownloading)"
                  @click="downloadModel('reranker')"
                >{{ t('kb.config.modelsButton') }}</DeniedButton>
              </div>
              <p v-if="modelSlots.reranker?.state === 'downloading'" class="text-sm" data-testid="kb-rerank-progress">
                {{ t('kb.config.modelsDownloading', { model: modelSlots.reranker.model }) }}
                <span v-if="modelSlots.reranker.percent !== undefined">{{ t('kb.config.modelsPercent', { percent: modelSlots.reranker.percent }) }}</span>
                <span v-else>{{ t('kb.config.modelsUnknownTotal', { bytes: fmtBytes(modelSlots.reranker.bytes) }) }}</span>
                <span v-if="modelSlots.reranker.phase" class="block text-xs">· {{ modelSlots.reranker.phase }}</span>
                <span v-if="modelSlots.reranker.file" class="block text-xs">{{ modelSlots.reranker.file }}</span>
                <span v-if="modelSlots.reranker.files_total" class="block text-xs">{{ t('kb.config.modelsFiles', { done: modelSlots.reranker.files_done || 0, total: modelSlots.reranker.files_total }) }}</span>
              </p>
              <p v-else-if="modelSlots.reranker?.state === 'done'" class="text-sm text-success" data-testid="kb-rerank-done">
                {{ t('kb.config.modelsDone', { model: modelSlots.reranker.model }) }}
              </p>
              <div v-else-if="modelSlots.reranker?.state === 'failed'" class="alert alert-error text-sm py-2" data-testid="kb-rerank-failed">
                <span>{{ t('kb.config.modelsFailed', { msg: modelSlots.reranker.error?.message || '' }) }}</span>
                <button class="btn btn-xs" data-testid="kb-rerank-retry" @click="downloadModel('reranker')">{{ t('kb.config.modelsRetry') }}</button>
              </div>
              <p v-else class="text-sm text-base-content/50" data-testid="kb-rerank-idle">{{ t('kb.config.modelsIdle') }}</p>
            </div>
          </div>

          <!-- kbcli v0.7.0 remote models: endpoints and keys live outside the
               settings catalog, so the host owns this card and injects them
               into engine.Options / QueryOptions. -->
          <KBRemoteModelsCard />
          <!-- Product IA 2026-12-06: the legacy Sentia embedder runtime moved here from
               Settings → General because it is a knowledge-base setting, not a user preference. -->
          <EmbeddingCard />
        </section>

        <template v-if="!project.projectId">
          <div class="alert alert-info">{{ t('kb.config.noProject') }}</div>
        </template>
        <PageSkeleton v-else-if="loading" variant="table" />
        <ErrorState v-else-if="error" :error="error" @retry="reload" />
        <template v-else>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs text-base-content/50">{{ t(currentTaskHint) }}</p>
            <input
              v-model.trim="settingQuery"
              class="input input-bordered input-xs w-48"
              :placeholder="t('kb.config.searchSettings')"
              :aria-label="t('kb.config.searchSettings')"
              type="search"
            />
          </div>
          <div class="sticky top-0 z-10 flex items-center gap-2 border-b border-base-200 bg-base-100 py-2">
            <span class="text-xs text-base-content/50">
              {{ dirty ? t('kb.config.unsaved') : t('kb.config.savedState') }}
            </span>
            <span v-if="hiddenErrorCount" class="text-xs text-error">
              {{ t('kb.config.hiddenErrors', { n: hiddenErrorCount }) }}
            </span>
            <DeniedButton
              class="btn btn-primary btn-sm"
              :denied="!canSave"
              :denied-reason="saveDeniedText"
              :disabled="canSave && (!dirty || saving || Object.keys(errors).length > 0)"
              @click="save"
            >
              <span v-if="saving" class="loading loading-spinner loading-xs"></span>{{ saving ? t('kb.config.saving') : t('kb.config.save') }}
            </DeniedButton>
            <button v-if="dirty" class="btn btn-ghost btn-sm" :disabled="saving" @click="resetDraft">{{ t('kb.config.discard') }}</button>
          </div>
          <div class="overflow-x-auto">
            <table class="table table-sm">
              <thead>
                <tr>
                  <th>{{ t('kb.config.colSetting') }}</th>
                  <th>{{ t('kb.config.colDefault') }}</th>
                  <th>{{ t('kb.config.colOverride') }}</th>
                  <th>{{ t('kb.config.colEffective') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in visibleSettings" :key="row.key">
                  <td class="max-w-56">
                    <span class="font-medium">{{ labelFor(row.key) }}</span>
                    <span v-if="activeTask === 'advanced'" class="block font-mono text-xs text-base-content/40">{{ row.key }}</span>
                    <span v-if="row.index_affecting" class="badge badge-ghost badge-xs mt-1">{{ t('kb.config.indexAffecting') }}</span>
                    <div v-if="row.locked_reason" class="flex items-center gap-2 mt-1">
                      <span class="badge badge-ghost badge-xs">{{ t('kb.config.locked') }}</span>
                      <span class="text-xs text-base-content/60">{{ reasonText(row.locked_reason) }}</span>
                    </div>
                  </td>
                  <td>{{ row.system_default || '—' }}</td>
                  <td>
                    <span class="font-mono text-xs">{{ row.project_override || t('kb.config.noOverride') }}</span>
                    <select
                      v-if="!row.locked_reason && ((row.options || []).length || row.kind === 'bool')"
                      v-model="draft[row.key]"
                      class="select select-bordered select-xs w-full mt-1"
                      :aria-label="t('kb.config.overrideAria', { key: labelFor(row.key) })"
                      :disabled="!canSave || saving"
                    >
                      <option value="">{{ t('kb.config.noOverride') }}</option>
                      <option
                        v-for="opt in (row.options || []).length ? row.options : ['on', 'off']"
                        :key="opt"
                        :value="opt"
                      >{{ opt }}</option>
                    </select>
                    <input
                      v-else-if="!row.locked_reason"
                      :value="draft[row.key]"
                      @input="draft[row.key] = ($event.target as HTMLInputElement).value"
                      class="input input-bordered input-xs w-full mt-1"
                      :type="row.kind === 'int' || row.kind === 'float' ? 'number' : 'text'"
                      :min="row.min"
                      :max="row.max"
                      :step="row.step || undefined"
                      :aria-label="t('kb.config.overrideAria', { key: labelFor(row.key) })"
                      :disabled="!canSave || saving"
                    />
                    <p
                      v-if="!row.locked_reason && (row.kind === 'int' || row.kind === 'float')"
                      class="text-xs text-base-content/40 mt-1"
                    >{{ t('kb.config.rangeHint', { min: row.min, max: row.max }) }}</p>
                    <p v-if="errors[row.key]" class="text-xs text-error mt-1">{{ errors[row.key] }}</p>
                  </td>
                  <td>{{ row.effective || '—' }}</td>
                </tr>
                <!-- Host-owned capabilities with no engine field are still visible as
                     locked rows, driven by the API's lock descriptors. -->
                <tr v-for="lock in hostOnlyLocks" :key="lock.reason">
                  <td>
                    <span class="font-medium">{{ reasonText(lock.reason) }}</span>
                    <div class="flex items-center gap-2 mt-1">
                      <span class="badge badge-ghost badge-xs">{{ t('kb.config.locked') }}</span>
                      <span class="text-xs text-base-content/60">{{ reasonText(lock.reason) }}</span>
                    </div>
                  </td>
                  <td>—</td>
                  <td>{{ t('kb.config.noOverride') }}</td>
                  <td>—</td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </div>
    </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getKBConfigSchema, getKBModelSlot, ensureKBModel, setKBConfigOverrides, type KBModelKind, type KBModelSlot, type KBSettingView } from '../../api/kb'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { useProject } from '../../stores/project'
import { useAuth } from '../../stores/auth'
import { rbacDeniedText } from '../../ui/labels'
import { toast } from '../../ui/feedback'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import EmbeddingCard from '../../ui/settings/EmbeddingCard.vue'
import KBRemoteModelsCard from '../../ui/settings/KBRemoteModelsCard.vue'

const { t } = useI18n()
const project = useProject()
const auth = useAuth()

type TaskKey = 'index' | 'retrieval' | 'query' | 'models' | 'advanced'
interface TaskView {
  key: TaskKey
  label: string
  hint: string
  keys: readonly string[]
}
const TASKS: TaskView[] = [
  { key: 'index', label: 'kb.task.index', hint: 'kb.task.indexHint', keys: [
    'chunk_size', 'chunk_overlap', 'section_size', 'chunk_strategy', 'exclude_hidden',
  ] },
  { key: 'retrieval', label: 'kb.task.retrieval', hint: 'kb.task.retrievalHint', keys: [
    'retrieval_method', 'top_k', 'candidate_k', 'bm25_top_k', 'hybrid_vector_weight',
    'rrf_k', 'bm25_k1', 'bm25_b', 'min_score', 'context_expand',
    'context_char_budget', 'context_max_chunk_chars',
  ] },
  { key: 'query', label: 'kb.task.query', hint: 'kb.task.queryHint', keys: [
    'agent', 'timeout_seconds', 'max_iterations', 'language', 'kb_language',
    'query_translation', 'query_transform', 'multi_query_count', 'condense_enabled',
  ] },
  { key: 'models', label: 'kb.task.models', hint: 'kb.task.modelsHint', keys: [
    'profile', 'embedder', 'embed_model', 'rerank_enabled', 'rerank_type',
    'rerank_top_n', 'rerank_model', 'rerank_model_dir',
  ] },
  { key: 'advanced', label: 'kb.task.advanced', hint: 'kb.task.advancedHint', keys: [] },
]
const activeTask = ref<TaskKey>('index')
const settingQuery = ref('')
const currentTask = computed(() => TASKS.find((task) => task.key === activeTask.value) || TASKS[TASKS.length - 1])
const currentTaskHint = computed(() => currentTask.value.hint)

// ---------- kbcli v0.6 model provisioning ----------
// One slot per kind. The cache is process-wide; a reranker download also
// writes rerank_model and rerank_model_dir into the selected project so aikit
// actually uses the downloaded tree. Terminal states survive a remount and
// the engine state file keeps cross-process downloads visible.
const MODEL_KINDS: KBModelKind[] = ['embedder', 'reranker']
const modelSlots = reactive<Partial<Record<KBModelKind, KBModelSlot>>>({})
const modelRefs = reactive<Record<KBModelKind, string>>({ embedder: '', reranker: '' })
const modelBusy = reactive<Record<KBModelKind, boolean>>({ embedder: false, reranker: false })
const modelAnyDownloading = computed(() => MODEL_KINDS.some((kind) => modelSlots[kind]?.state === 'downloading'))
let modelPoll: ReturnType<typeof setInterval> | null = null

function fmtBytes(n: number): string {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return `${v.toFixed(i ? 1 : 0)} ${units[i]}`
}

async function pollModelSlots() {
  let downloading = false
  for (const kind of MODEL_KINDS) {
    try {
      const { data } = await getKBModelSlot({
        kind,
        projectId: kind === 'reranker' ? project.projectId : undefined,
      })
      modelSlots[kind] = data
      if (!modelRefs[kind] && data.model) modelRefs[kind] = data.model
      if (data.state === 'downloading') downloading = true
    } catch {
      // silent poll: the slot endpoint is always 200, a network miss is transient
    }
  }
  if (downloading && !modelPoll) {
    modelPoll = setInterval(pollModelSlots, 1000)
  } else if (!downloading && modelPoll) {
    clearInterval(modelPoll)
    modelPoll = null
  }
}

async function downloadModel(kind: KBModelKind) {
  if (MODEL_KINDS.some((k) => modelBusy[k]) || modelAnyDownloading.value) return
  const ref = modelRefs[kind].trim()
  if (!ref) return
  if (kind === 'reranker' && !project.projectId) return
  modelBusy[kind] = true
  try {
    await ensureKBModel({
      kind,
      model: ref,
      projectId: kind === 'reranker' ? project.projectId : undefined,
    })
    await pollModelSlots()
  } catch {
    // interceptor already toasted
  } finally {
    modelBusy[kind] = false
  }
}

onMounted(pollModelSlots)
onUnmounted(() => { if (modelPoll) clearInterval(modelPoll) })
watch(() => project.projectId, () => { void pollModelSlots() })

function onProjectChange(e: Event) {
  project.setProject(Number((e.target as HTMLSelectElement).value))
}

const { data, loading, error, reload } = useAsyncPage(async () => {
  const projectId = project.projectId || 0
  if (!projectId) return { project_id: 0, settings: [] as KBSettingView[], locks: [] as { reason: string; setting: string; managed_by: string }[] }
  const { data: schema } = await getKBConfigSchema(projectId)
  return schema
}, { watchDeps: () => project.projectId })

const visibleSettings = computed(() => {
  let rows = data.value?.settings || []
  if (activeTask.value !== 'advanced') {
    const keys = currentTask.value.keys
    rows = rows.filter((row) => keys.includes(row.key))
  }
  const query = settingQuery.value.toLowerCase()
  if (!query) return rows
  return rows.filter((row) =>
    labelFor(row.key).toLowerCase().includes(query) || row.key.toLowerCase().includes(query),
  )
})
const hostOnlyLocks = computed(() => (data.value?.locks || []).filter((lock) => !lock.setting))
const reasonText = (reason: string) =>
  t(reason === 'intent_deep_rag' ? 'kb.config.lockedIntent' : 'kb.config.lockedMemory')

function labelFor(key: string): string {
  const path = `kb.config.settingLabel.${key.replace(/_([a-z])/g, (_m, c: string) => c.toUpperCase())}`
  const value = String(t(path as any))
  if (value !== path) return value
  return key.replace(/[._]/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase())
}

function validateValue(row: KBSettingView, raw: string): string {
  if (!raw) return ''
  if (row.kind === 'int' || row.kind === 'float') {
    const num = Number(raw)
    if (!Number.isFinite(num)) return String(t('kb.config.errInvalid'))
    if (row.kind === 'int' && !Number.isInteger(num)) return String(t('kb.config.errInteger'))
    if ((row.min !== 0 || row.max !== 0) && (num < row.min || num > row.max)) {
      return String(t('kb.config.rangeHint', { min: row.min, max: row.max }))
    }
  }
  if (row.kind === 'bool' && raw !== 'on' && raw !== 'off') return String(t('kb.config.errInvalid'))
  if ((row.options || []).length && !row.options.includes(raw)) return String(t('kb.config.errInvalid'))
  return ''
}

const errors = computed<Record<string, string>>(() => {
  const out: Record<string, string> = {}
  for (const row of data.value?.settings || []) {
    if (row.locked_reason) continue
    const msg = validateValue(row, draft.value[row.key] ?? row.project_override ?? '')
    if (msg) out[row.key] = msg
  }
  return out
})
const visibleSettingKeys = computed(() => new Set(visibleSettings.value.map((row) => row.key)))
const hiddenErrorCount = computed(() =>
  Object.keys(errors.value).filter((key) => !visibleSettingKeys.value.has(key)).length,
)

// ---------- Project override editors (PUT /kb/config/overrides) ----------
// The catalog stays server-owned: only the override column is editable, and a
// host-lock row keeps its typed reason without an editor. auth.can passes
// admins through; non-admin writes need kb:write in the selected project.
const canSave = computed(() => auth.can('kb:write'))
const saveDeniedText = rbacDeniedText(['kb:write'])
const saving = ref(false)
const draft = ref<Record<string, string>>({})

function resetDraft() {
  const next: Record<string, string> = {}
  for (const row of data.value?.settings || []) next[row.key] = row.project_override || ''
  draft.value = next
}
watch(data, resetDraft, { immediate: true })
const dirty = computed(() =>
  (data.value?.settings || []).some((row) =>
    (draft.value[row.key] ?? row.project_override ?? '') !== (row.project_override || ''),
  ),
)

async function save() {
  const projectId = project.projectId
  if (!projectId || !canSave.value || !dirty.value || saving.value || Object.keys(errors.value).length) return
  const values: Record<string, string> = {}
  for (const row of data.value?.settings || []) {
    if (row.locked_reason) continue
    const next = draft.value[row.key] ?? row.project_override ?? ''
    if (next !== (row.project_override || '')) values[row.key] = next
  }
  if (!Object.keys(values).length) return
  saving.value = true
  try {
    await setKBConfigOverrides(projectId, values)
    toast(t('kb.config.saved'), 'success')
    await reload()
  } catch {
    // Interceptor already toasted; keep the draft so the user can retry.
  } finally {
    saving.value = false
  }
}
</script>
