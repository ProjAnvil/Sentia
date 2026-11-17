<template>
  <!-- Dispatch failure (phase='failed'): the coded error was already toasted by the api
       interceptor; this inline alert keeps the state visible until dismissed. -->
  <div v-if="phase === 'failed'" class="alert alert-error mb-3" role="alert">
    <span class="text-sm break-all">{{ error }}</span>
    <button type="button" class="btn btn-ghost btn-xs ml-auto" :aria-label="t('designs.perceive.dismiss')" @click="emit('dismiss')">✕</button>
  </div>

  <!-- Running (spec §5.2): role=status announces once; the progress bar is aria-hidden
       because the runningCount text carries the same numbers. -->
  <div
    v-else-if="phase === 'running'"
    class="rounded-box border border-base-200 bg-base-100 p-3 mb-3"
    role="status"
    aria-live="polite"
    :aria-label="t('designs.perceive.statusAria')"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span class="loading loading-spinner loading-xs text-primary"></span>
      <span class="text-sm font-medium">{{ t('designs.perceive.running') }}</span>
      <span class="text-sm text-base-content/70">{{ t('designs.perceive.runningCount', { i: doneCount, n: total, drafts: draftCount }) }}</span>
      <!-- dismiss = hide only: polling, adoptability and the terminal reload keep running -->
      <button type="button" class="btn btn-ghost btn-xs ml-auto" :aria-label="t('designs.perceive.dismiss')" @click="emit('dismiss')">✕</button>
    </div>
    <div class="flex flex-wrap gap-1 mt-1.5">
      <span
        v-for="r in perRepo"
        :key="r.repo_id"
        class="badge badge-sm whitespace-nowrap"
        :class="{
          'badge-success badge-soft': r.status === 'done',
          'badge-info': r.status === 'running',
          'badge-ghost opacity-50': r.status === 'queued',
          'badge-error': r.status === 'failed',
        }"
        :role="r.status === 'failed' ? 'alert' : undefined"
        :title="r.status === 'failed' ? (r.error || r.name) : undefined"
      >
        <span v-if="r.status === 'running'" class="loading loading-spinner loading-xs mr-0.5"></span>
        <template v-if="r.status === 'done'">✓</template>
        <template v-else-if="r.status === 'failed'">✕</template>
        <template v-else-if="r.status === 'queued'">·</template>{{ r.name }}
      </span>
    </div>
    <!-- 2h time budget elapsed: the heartbeat copy (the poll never stops before terminal) -->
    <p v-if="pollSlowdown" class="text-xs text-base-content/50 mt-1">{{ t('designs.perceive.pollSlowdown') }}</p>
    <!-- max floors at 1: perRepo is empty until the first poll lands, and max=0 is invalid HTML -->
    <progress class="progress progress-info w-full h-1 mt-1.5" aria-hidden="true" :value="doneCount" :max="total || 1"></progress>
  </div>

  <!-- Terminal summary (spec 5.3): success / partial-warning / all-failed-error, clickable
       drafts badge + drafts-only chip + confirm-all when drafts remain, retry for failures. -->
  <div
    v-else-if="phase === 'done' || phase === 'partial_failed'"
    class="alert mb-3"
    :class="phase === 'done' ? 'alert-success' : allFailed ? 'alert-error' : 'alert-warning'"
    role="status"
    aria-live="polite"
    :aria-label="t('designs.perceive.statusAria')"
  >
    <div class="w-full">
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-medium">{{ phase === 'done' ? t('designs.perceive.doneSummary') : allFailed ? t('designs.perceive.allFailed') : t('designs.perceive.failedPartial', { n: failedCount }) }}</span>
        <!-- Clickable drafts badge = the same draft filter as the chip (title explains it) -->
        <button
          v-if="draftCount > 0"
          type="button"
          class="badge badge-warning badge-sm"
          :title="t('designs.perceive.viewDrafts')"
          :aria-label="t('designs.perceive.viewDrafts')"
          @click="draftFilterOn = !draftFilterOn"
        >{{ t('designs.perceive.draftsBadge', { n: draftCount }) }}</button>
        <span
          v-if="skippedCount > 0"
          class="badge badge-ghost badge-sm"
          :title="skippedTip"
        >{{ t('designs.perceive.skippedBadge', { n: skippedCount }) }}</span>
        <span
          v-if="failedCount > 0"
          class="badge badge-error badge-sm"
          :title="failedTip"
        >{{ t('designs.perceive.failedBadge', { n: failedCount }) }}</span>
        <button type="button" class="btn btn-ghost btn-xs ml-auto" :aria-label="t('designs.perceive.dismiss')" @click="emit('dismiss')">✕</button>
      </div>

      <!-- Failure detail (role=alert): the failed repos with the backend copy as tooltips,
           plus the retry entry — it re-dispatches the failed subset only, appended into the
           same batch via the composable's retryFailed (spec §5.3). -->
      <div v-if="failedCount > 0" class="flex flex-wrap items-center gap-1.5 mt-1.5" role="alert">
        <span
          v-for="r in failedRepos"
          :key="r.repo_id"
          class="badge badge-error badge-sm whitespace-nowrap"
          :title="r.error || r.name"
        >✕ {{ r.name }}</span>
        <button type="button" class="btn btn-xs" @click="emit('retryFailed')">
          {{ allFailed ? t('designs.perceive.retryAll') : t('designs.perceive.retryFailed') }}
        </button>
      </div>

      <!-- Draft finalization row: hidden when no drafts remain (fresh 0-draft terminal or
           already confirmAll-ed — the composable drains the ids). -->
      <div v-if="draftCount > 0" class="flex flex-wrap items-center gap-2 mt-1.5">
        <button
          type="button"
          class="btn btn-xs"
          :class="draftFilterOn ? 'btn-primary' : 'btn-ghost'"
          :aria-pressed="draftFilterOn ? 'true' : 'false'"
          @click="draftFilterOn = !draftFilterOn"
        >▤ {{ t('designs.perceive.filterDraft') }}</button>
        <!-- e2e note: the accessible name carries a DYNAMIC count — tests must match by
             regex (e.g. /Confirm all \(\d+\)/ or the zh equivalent), never exact text. -->
        <button
          type="button"
          class="btn btn-xs btn-primary"
          :disabled="confirming"
          :aria-label="t('designs.perceive.confirmAll', { n: draftCount })"
          @click="emit('confirmAll')"
        >{{ t('designs.perceive.confirmAll', { n: draftCount }) }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// PerceiveStatusStrip — the batch AI-perception status strip rendered above the design
// table (design-auto-perception spec §5.2/§5.3, Task 15). Presentational only: every
// transition (polling, retry, confirmAll, dismiss-vs-idle) lives in useDesignPerceive
// (T14); the page feeds phase/perRepo/summary (+ the repos list for skipped-name
// resolution) and receives dismiss / confirmAll / retryFailed plus the draftFilterOn
// model that binds the page's client-side status filter.
// a11y contract (spec §5.5): container role=status aria-live=polite (announce once),
// failure surfaces role=alert, the progress bar aria-hidden (the text carries i/n).
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PerceivePhase, PerceiveSummary, RepoOption, RepoStatus } from './useDesignPerceive'

const props = withDefaults(
  defineProps<{
    phase: PerceivePhase
    perRepo: RepoStatus[]
    summary: PerceiveSummary | null
    /** repo id/name list (the composable's) to resolve skipped repo_ids into names */
    repos?: RepoOption[]
    /** 2h budget elapsed — swap to the heartbeat copy (spec §5.2 builder check) */
    pollSlowdown?: boolean
    /** dispatch-failure message for the phase='failed' branch (interceptor already toasted) */
    error?: string
    /** the page's confirmAll in-flight guard disables the button (double-click is the page's) */
    confirming?: boolean
  }>(),
  { repos: () => [], pollSlowdown: false, error: '', confirming: false },
)

const emit = defineEmits<{ dismiss: []; confirmAll: []; retryFailed: [] }>()

/** the page's statusFilter='draft' chip state (two-way bound) */
const draftFilterOn = defineModel<boolean>('draftFilterOn', { default: false })

const { t } = useI18n()

const total = computed(() => props.perRepo.length)
// i of i/n: every settled repo (done or failed) advances the determinate bar
const doneCount = computed(() => props.perRepo.filter((r) => r.status === 'done' || r.status === 'failed').length)
const draftCount = computed(() => props.perRepo.reduce((n, r) => n + r.draft_ids.length, 0))
const failedRepos = computed(() => props.perRepo.filter((r) => r.status === 'failed'))
const failedCount = computed(() => failedRepos.value.length)
const skippedCount = computed(() => props.summary?.skipped.length ?? 0)
const allFailed = computed(() => total.value > 0 && props.perRepo.every((r) => r.status === 'failed'))

// Skipped tooltip: repo name + reason copy (running = locked by another session,
// forbidden = no permission); unresolved ids degrade to #id (repo deleted since dispatch)
const skippedTip = computed(() =>
  (props.summary?.skipped || [])
    .map((s) => {
      const r = props.repos.find((x) => x.id === s.repo_id)
      const name = r?.name || r?.key || `#${s.repo_id}`
      return `${name}: ${s.reason === 'running' ? t('designs.perceive.lockedTip') : t('designs.perceive.deniedHint')}`
    })
    .join('; '),
)
// Failed tooltip: the backend failure copy verbatim (spec §5.3)
const failedTip = computed(() =>
  failedRepos.value.map((r) => (r.error ? `${r.name}: ${r.error}` : r.name)).join('; '),
)
</script>
