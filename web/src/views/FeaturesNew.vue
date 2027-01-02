<template>
  <div class="max-w-4xl">
    <div class="flex items-center gap-3 flex-wrap">
      <button class="btn btn-ghost btn-sm" :aria-label="t('feat.back')" @click="leave">{{ t('feat.back') }}</button>
      <h3 class="text-lg font-bold">{{ t('feat.newPageTitle') }}</h3>
      <span class="text-sm text-base-content/50">{{ t('feat.newPageSubtitle') }}</span>
    </div>

    <!-- Mode tabs (2026-11-21 ruling): the list page's two entries (manual create + PRD
         kickoff) merged into ONE button landing here — a full page, not a small modal. -->
    <div role="tablist" class="tabs tabs-boxed mt-4" :aria-label="t('feat.newPageTitle')">
      <button role="tab" class="tab" :class="{ 'tab-active': mode === 'manual' }" :aria-selected="mode === 'manual'" @click="mode = 'manual'">{{ t('feat.tabManual') }}</button>
      <button role="tab" class="tab" :class="{ 'tab-active': mode === 'upload' }" :aria-selected="mode === 'upload'" @click="mode = 'upload'">{{ t('feat.kickoff') }}</button>
    </div>

    <!-- (1) Manual entry: same fields as the former create modal -->
    <div v-if="mode === 'manual'" class="card bg-base-100 shadow-sm mt-4">
      <div class="flex flex-col card-body p-4 gap-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('feat.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colProject') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.project_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.project_id }"
            :aria-invalid="!!errors.project_id"
            :aria-describedby="errors.project_id ? 'err-project_id' : undefined"
          >
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
          <p v-if="errors.project_id" id="err-project_id" class="text-xs text-error mt-1" role="alert">{{ t('feat.errProject') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colTitle') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-title' : undefined"
          />
          <p v-if="errors.title" id="err-title" class="text-xs text-error mt-1" role="alert">{{ t('feat.errTitle') }}</p>
        </fieldset>
        <!-- Description rides the unified markdown editor (2026-11-21): WYSIWYG default,
             image upload through POST /md-assets (ctx=feature, feature:write). The card's
             v-if keeps Vditor unmounted until the manual tab is actually shown. -->
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('feat.description') }}</legend><MarkdownEditor v-model="form.description" asset-ctx="feature" min-height="240px" testid="feature-description-editor" /></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colSprint') }}</legend>
          <select v-model="form.iteration_id" class="select select-bordered w-full">
            <option :value="null">{{ t('feat.noSprint') }}</option>
            <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
          </select>
        </fieldset>
      </div>
      <div class="card-actions justify-end p-4 pt-0">
        <button class="btn" @click="leave">{{ t('common.cancel') }}</button>
        <DeniedButton
          class="btn btn-primary"
          :denied="!canWrite"
          :denied-reason="deniedText"
          :disabled="creating"
          @click="create"
        >
          <span v-if="creating" class="loading loading-spinner loading-sm"></span>{{ t('feat.createBtn') }}
        </DeniedButton>
      </div>
    </div>

    <!-- (2) PRD upload: the former kickoff modal's three-step flow, ported verbatim -->
    <div v-else class="card bg-base-100 shadow-sm mt-4">
      <div class="flex flex-col card-body p-4 gap-3">
        <p class="text-xs text-base-content/50 -mt-2">{{ t('feat.kickoffDesc') }}</p>

        <!-- Three-step stepper: failures stop at the failed step; retries resume from it (reusing the feature created this session) -->
        <ul class="steps steps-horizontal w-full mb-1">
          <li
            v-for="(name, i) in kickSteps"
            :key="i"
            class="step text-xs"
            :class="stepClass(i + 1)"
            :data-content="stepContent(i + 1)"
          >{{ name }}</li>
        </ul>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('feat.colProject') }}</legend>
          <select v-model="kickoff.project_id" class="select select-bordered w-full" :disabled="kickBusy || !!createdId">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('feat.colTitle') }}</legend><input v-model="kickoff.title" class="input input-bordered w-full" :placeholder="t('feat.titlePh')" :disabled="kickBusy || !!createdId" /></fieldset>
        <input ref="kickoffFile" type="file" accept=".pdf,.docx,.xlsx,.txt,.md" class="file-input file-input-bordered w-full" :disabled="kickBusy" />
        <div class="divider text-xs">{{ t('feat.or') }}</div>
        <input v-model="kickoff.url" class="input input-bordered w-full" :placeholder="t('feat.urlPh')" :disabled="kickBusy || !!createdId" />

        <!-- In-place failure notice: same view as the stepper; retry doesn't repeat succeeded steps -->
        <div v-if="kickFailed" role="alert" class="alert alert-error text-sm mt-1">
          <span>{{ kickErrorText }}</span>
        </div>
      </div>
      <div class="card-actions justify-end p-4 pt-0">
        <button class="btn" @click="leave">{{ t('common.cancel') }}</button>
        <DeniedButton v-if="kickFailed" class="btn btn-outline" :denied="!canWrite" :denied-reason="deniedText" @click="kickoffStart">{{ retryText }}</DeniedButton>
        <button v-if="kickFailed && createdId" class="btn btn-ghost" @click="goFeaturePage">{{ t('feat.goFeatureUpload') }}</button>
        <DeniedButton
          v-if="!kickFailed"
          class="btn btn-secondary"
          :denied="!canWrite"
          :denied-reason="deniedText"
          :disabled="kickBusy"
          @click="kickoffStart"
        >
          <span v-if="kickBusy" class="loading loading-spinner loading-sm"></span>{{ kickBusyText }}
        </DeniedButton>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { projectKeyOf } from '../ui/entityKeys'
import MarkdownEditor from '../ui/MarkdownEditor.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const router = useRouter()
const mode = ref<'manual' | 'upload'>('manual')

// Option lists for both tabs (registry small table, legacy bare array). Rows also feed
// the project_id → project key lookup the detail navigation below needs.
const projects = ref<any[]>([])
const sprints = ref<any[]>([])
async function pkeyOf(projectId: number): Promise<string | undefined> {
  return projects.value.find((p) => p.id === projectId)?.key || projectKeyOf(projectId)
}
async function goDetail(id: number, key: string | undefined, projectId: number | null) {
  if (!key || !projectId) return
  const pkey = await pkeyOf(projectId)
  if (pkey) router.push(`/projects/${pkey}/features/${key}`)
}

// No permission guards on the fields: submit actions are DeniedButtons, which intercept
// a denied click with an explaining toast before the handlers can run (disabled-semantics matrix).
const creating = ref(false)
const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('feat.err*') in the template (locale-safe)
    project_id: [{ type: 'required', msg: 'project' }],
    title: [{ type: 'required', msg: 'title' }],
  },
  { project_id: null as number | null, title: '', description: '', iteration_id: null as number | null },
)

async function create() {
  await run(async () => {
    creating.value = true
    try {
      const { data } = await api.post('/features', form)
      await goDetail(data.id, data.key, data.project_id)
    } catch (e) {
      toast(errMsg(e), 'error')
    } finally {
      creating.value = false
    }
  })
}

// ---------- Upload PRD to start (P0-4: failure recovery, no rollback) ----------
// Three requests in a row: create feature → parse PRD → start run. Any step failing: stay on the failed step and retry in place,
// reusing the already-created feat.id in-session to resume from the failed step (never re-creating); leaving the page in a failed
// state toasts that the feature is kept, eliminating silent orphans.
const kickoffFile = ref<HTMLInputElement>()
const kickoff = ref<any>({ project_id: null, title: '', url: '' })
const kickBusy = ref(false)
// kickStep: 0=not started, 1..3=current step; kickFailed: 0=no failure, 1..3=the failed step
const kickStep = ref(0)
const kickFailed = ref(0)
const kickErr = ref('')
const createdId = ref<number | null>(null)
// created feature's key + project id — the deep-link navigation target after the run starts
const createdKey = ref('')
const createdProjectId = ref<number | null>(null)
const createdTitle = ref('')
const prdChars = ref(0)
const kickSteps = computed(() => [t('feat.stepCreate'), t('feat.stepParse'), t('feat.stepRun')])

const kickBusyText = computed(() =>
  ({ 1: t('feat.busyCreate'), 2: t('feat.busyParse'), 3: t('feat.busyRun') } as any)[kickStep.value] || t('feat.kickoffBtn'),
)
const retryText = computed(() =>
  ({ 1: t('feat.retry'), 2: t('feat.retryParse'), 3: t('feat.retryRun') } as any)[kickFailed.value] || t('feat.retry'),
)
const kickErrorText = computed(() => {
  const msg = kickErr.value
  if (kickFailed.value === 1) return t('feat.errStep1', { msg })
  if (kickFailed.value === 2) return t('feat.errStep2', { title: createdTitle.value, key: createdKey.value, msg })
  if (kickFailed.value === 3) return t('feat.errStep3', { chars: prdChars.value, msg })
  return ''
})

function stepClass(n: number) {
  if (kickFailed.value === n) return 'step-error'
  if (n < kickStep.value || kickStep.value === 4) return 'step-primary'
  if (n === kickStep.value) return 'step-primary'
  return ''
}
function stepContent(n: number) {
  if (kickFailed.value === n) return '✕'
  if (n < kickStep.value || kickStep.value === 4) return '✓'
  return String(n)
}

// Leaving the page in a failed state: feature kept → toast (with a "go upload" action, P2-3 action slot);
// silent when step 1 failed (no entity)
function leave() {
  if (kickFailed.value && createdId.value) {
    toast(t('feat.keptToast', { title: createdTitle.value, key: createdKey.value }), 'info', {
      action: { label: t('feat.goUpload'), onClick: goFeaturePage },
    })
  }
  router.push('/features')
}

function goFeaturePage() {
  void goDetail(createdId.value!, createdKey.value || undefined, createdProjectId.value)
}

async function kickoffStart() {
  if (kickBusy.value) return
  // Validate input on first start or when retrying a failed step 1 (no entity to reuse yet); step 2/3 retries skip it (resuming)
  if (!createdId.value) {
    const file = kickoffFile.value?.files?.[0]
    if (!file && !kickoff.value.url) {
      toast(t('feat.errNoFile'), 'warning')
      return
    }
  }
  kickBusy.value = true
  kickErr.value = ''
  try {
    // Step 1: create the feature (only if not yet created this session — retries never re-create)
    if (!createdId.value) {
      kickStep.value = 1
      kickFailed.value = 0
      const file = kickoffFile.value?.files?.[0]
      const { data: feat } = await api.post('/features', {
        project_id: kickoff.value.project_id,
        title: kickoff.value.title || file?.name?.replace(/\.(pdf|docx|xlsx|txt|md)$/i, '') || t('feat.untitledPrd'),
        description: '',
      })
      createdId.value = feat.id
      createdKey.value = feat.key || ''
      createdProjectId.value = feat.project_id ?? kickoff.value.project_id ?? null
      createdTitle.value = feat.title || kickoff.value.title
    }

    // Step 2: parse the PRD (the file input keeps the chosen file; retries resume directly)
    kickStep.value = 2
    kickFailed.value = 0
    const formData = new FormData()
    const file = kickoffFile.value?.files?.[0]
    if (file) formData.append('file', file)
    else formData.append('url', kickoff.value.url)
    const { data: prd } = await api.post(`/features/${createdId.value}/prd`, formData)
    prdChars.value = prd.chars

    // Step 3: start the workflow
    kickStep.value = 3
    kickFailed.value = 0
    await api.post(`/features/${createdId.value}/runs`, {})

    kickStep.value = 4
    toast(t('feat.kickoffDoneToast', { chars: prd.chars }), 'success')
    await goFeaturePage()
  } catch (e) {
    kickFailed.value = kickStep.value
    kickErr.value = errMsg(e)
    // Operation-failure toasts come from the http.ts interceptor; the stepper + inline alert carry the details
  } finally {
    kickBusy.value = false
  }
}

onMounted(() => {
  reset({ project_id: null })
  api.get('/projects', { _silent: true }).then(({ data }: any) => {
    projects.value = data || []
    if (form.project_id === null) form.project_id = projects.value[0]?.id ?? null
    kickoff.value.project_id = projects.value[0]?.id ?? null
  }).catch(() => { /* both tabs degrade to an empty project select */ })
  api.get('/sprints', { _skipProject: true }).then(({ data }) => (sprints.value = data)).catch(() => { /* manual tab degrades to no-sprint only */ })
})
</script>
