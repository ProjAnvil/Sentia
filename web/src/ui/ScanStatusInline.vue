<template>
  <!-- Inline scan status slot (extracted from Repos.vue; props repoId/state per scan-frontend spec §5).
       a11y (spec §6): container role=status aria-live=polite announces stage/summary changes once;
       failure lines carry role=alert; the progress bar itself is aria-hidden (text carries the info). -->
  <div
    v-if="state"
    class="w-full"
    :data-testid="`repo-scan-status-${repoId}`"
    :data-state="state.phase"
    role="status"
    aria-live="polite"
  >
    <!-- running / locked(adopted): hint ladder (useLongTask elapsed from the parent) + StagePills once progress data exists -->
    <template v-if="state.phase === 'running' || state.phase === 'locked'">
      <p class="text-xs text-base-content/50 mt-0.5">
        {{ state.phase === 'locked' ? t('scv.lockedWait') : (hint || t('repo.perceptionRunning')) }}
      </p>
      <div v-if="pills" class="flex flex-wrap gap-1 mt-0.5">
        <span
          v-for="p in pills.list"
          :key="p.key"
          :data-testid="`repo-scan-stage-${repoId}-${p.key}`"
          class="badge badge-xs"
          :class="{
            'badge-success badge-soft': p.status === 'done',
            'badge-info': p.status === 'current',
            'badge-ghost opacity-40': p.status === 'pending',
          }"
        >
          <span v-if="p.status === 'current'" class="loading loading-spinner loading-xs mr-0.5"></span>
          {{ labelOf(p.key) }}
        </span>
      </div>
      <!-- determinate (i/n) once progress data exists; indeterminate bar otherwise -->
      <p v-if="pills" class="text-xs text-base-content/40 mt-0.5">{{ t('scv.stageCount', { i: pills.index + 1, n: pills.total }) }}</p>
      <p v-if="slowStage" class="text-xs text-base-content/40">{{ t('scv.slowStage', { stage: labelOf(state.stage) }) }}</p>
      <p v-else-if="slowHint" class="text-xs text-base-content/40">{{ t('scv.slowHint') }}</p>
      <p v-if="state.gaveUpPoll" class="text-xs text-base-content/40">{{ t('scv.pollGiveup') }}</p>
      <!-- 25min sync-await budget (spec §4): deliberately neutral — the await and polling continue -->
      <p v-if="state.waitCap" class="text-xs text-base-content/50">{{ t('scv.syncWaitCap') }}</p>
      <progress
        class="progress progress-info w-full h-1"
        :aria-hidden="true"
        :value="pills ? pills.index + 1 : undefined"
        :max="pills ? pills.total : undefined"
      ></progress>
    </template>

    <!-- skipped: success family — ghost badge + force-rebuild ghost link, never alert styling -->
    <p v-else-if="state.phase === 'skipped'" class="text-xs text-base-content/60 mt-0.5">
      <span class="badge badge-ghost badge-xs mr-1">{{ t('scv.badgeSkipped') }}</span>{{ t('scv.resultSkipped') }}
      <button
        v-if="actions"
        class="btn btn-xs btn-ghost text-primary px-1 h-auto min-h-0"
        :data-testid="`repo-scan-retry-force-${repoId}`"
        @click="emit('retry', true)"
      >{{ t('scv.retryForce') }}</button>
    </p>

    <!-- done: desaturated summary (§6); engine-absent and no-graph notes stay muted, degraded folds into a badge -->
    <template v-else-if="state.phase === 'done'">
      <p class="text-xs text-base-content/60 mt-0.5">{{ doneSummary }}</p>
      <p v-if="engineNote" class="text-xs text-base-content/40">{{ t('scv.degradedEngineNote') }}</p>
      <p v-else-if="noGraphNote" class="text-xs text-base-content/40">{{ t('scv.resultDoneNoGraph') }}</p>
      <div v-if="state.degraded.length" class="tooltip tooltip-left mt-0.5 inline-block" :data-tip="state.degraded.join('；')">
        <span class="badge badge-warning badge-xs">{{ t('scv.badgeDegraded') }}</span>
      </div>
      <!-- scv.error = partial success (spec §2): text-error summary + code-specific retry matrix + partialNote -->
      <div
        v-if="state.errorCode"
        :data-testid="`repo-scan-error-${repoId}`"
        :data-code="state.errorCode"
        class="mt-0.5"
        role="alert"
      >
        <p class="text-xs" :class="isCancelled ? 'text-base-content/60' : 'text-error'">
          {{ codeLabel(state.errorCode) }}<span v-if="state.errorMessage" :title="state.errorMessage">：{{ state.errorMessage }}</span>
        </p>
        <p class="text-xs text-base-content/50">{{ t('scv.partialNote') }}</p>
        <div v-if="actions" class="flex flex-wrap gap-2 mt-1">
          <button
            v-if="m.env"
            class="btn btn-xs btn-primary"
            :data-testid="`repo-scan-retry-env-${repoId}`"
            @click="emit('goEnv')"
          >{{ t('scv.goEnv') }}</button>
          <button
            v-if="m.retry"
            class="btn btn-xs"
            :class="m.retryGhost ? 'btn-ghost' : 'btn-primary'"
            :data-testid="`repo-scan-retry-${repoId}`"
            @click="emit('retry', false)"
          >{{ isCancelled ? t('scv.cancelRerun') : t('scv.retry') }}</button>
          <button
            v-if="m.force"
            class="btn btn-xs btn-ghost"
            :data-testid="`repo-scan-retry-force-${repoId}`"
            @click="emit('retry', true)"
          >{{ t('scv.retryForce') }}</button>
        </div>
      </div>
    </template>

    <!-- failed (native chain / network): the interceptor already toasted; inline alert + plain retry -->
    <template v-else>
      <p
        class="text-xs text-error mt-0.5"
        role="alert"
        :data-testid="`repo-scan-error-${repoId}`"
        :data-code="state.errorCode || 'NET_UNKNOWN'"
      >
        {{ state.errorCode ? codeLabel(state.errorCode) : t('scv.netUnknown') }}<span v-if="state.errorMessage">：{{ state.errorMessage }}</span>
      </p>
      <button
        v-if="actions"
        class="btn btn-xs btn-ghost text-primary mt-0.5"
        :data-testid="`repo-scan-retry-${repoId}`"
        @click="emit('retry', false)"
      >{{ t('scv.retry') }}</button>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { canonicalStage, stagePills, type RepoScanState } from './useRepoScan'

const props = withDefaults(defineProps<{
  repoId: number
  state: RepoScanState | null
  // useLongTask outlets from the parent (single-flight: only the row the parent is scanning gets them)
  hint?: string
  elapsed?: number
  // Read-only mode: the list page drives retries from the bulk toolbar, not from a row.
  actions?: boolean
}>(), { actions: true })
const emit = defineEmits<{
  (e: 'retry', force: boolean): void
  (e: 'goEnv'): void
}>()

const { t, te } = useI18n()

const isRunningLike = computed(() => props.state?.phase === 'running' || props.state?.phase === 'locked')
const pills = computed(() =>
  isRunningLike.value && props.state?.hasProgress
    ? stagePills(props.state.stages, props.state.stage)
    : null,
)

// Stage label: canonical names localize via scv.stage.*, unknown engine names show raw
function labelOf(raw: string): string {
  const key = canonicalStage(raw)
  const i18nKey = `scv.stage.${key}`
  return te(i18nKey) ? t(i18nKey) : key
}

// Slow-hint ladder (spec §4): >10s generic "may take minutes", >60s adds the current stage
const slowHint = computed(() => props.state?.phase === 'running' && (props.elapsed || 0) > 10)
const slowStage = computed(
  () => props.state?.phase === 'running' && (props.elapsed || 0) > 60 && !!props.state.stage,
)

// err.{code} carries the SCV_/native user copy; unknown codes fall back to the raw code
function codeLabel(code: string): string {
  const key = `err.${code}`
  return te(key) ? t(key) : code
}

const isCancelled = computed(() => props.state?.errorCode === 'SCV_CANCELLED')

// Retry matrix (spec §3) keyed by scv.error.code. SCV_RUN_LOCKED never reaches
// here (phase locked above: lockedWait copy, adopted polling, no button).
const m = computed(() => {
  switch (props.state?.errorCode) {
    case 'SCV_ENV_INCOMPLETE':
      return { env: true, retry: false, retryGhost: false, force: false } // no retry: it cannot succeed before the env is fixed
    case 'SCV_VERSION_INCOMPATIBLE':
      return { env: true, retry: true, retryGhost: true, force: false } // retry downweighted (btn-ghost)
    case 'SCV_TIMED_OUT':
      return { env: false, retry: true, retryGhost: false, force: true } // retry + force rebuild
    case 'SCV_CANCELLED':
      return { env: false, retry: true, retryGhost: true, force: false } // info-level rerun, not an error affordance
    default:
      return { env: false, retry: true, retryGhost: false, force: false } // SCV_RUN_FAILED / unknown
  }
})

const doneSummary = computed(() => {
  const r = props.state?.result
  if (!r) return t('scv.resultDoneAdopted') // terminal adopted from polling: no POST body to summarize
  return r.head
    ? t('scv.resultDoneHead', { n: r.files ?? 0, head: r.head.slice(0, 8) })
    : t('scv.resultDone', { n: r.files ?? 0 })
})

// Engine absent is an install-state normal, never a warning (spec §2)
const engineNote = computed(() => props.state?.result?.scv?.available === false)
// Graph still missing on an otherwise clean engine run → muted line, no alert styling
const noGraphNote = computed(() => {
  const scv = props.state?.result?.scv
  return !!scv && scv.available !== false && !scv.error && scv.graph === false && !scv.skipped
})
</script>
