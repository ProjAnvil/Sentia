<template>
  <div class="card bg-base-100 shadow-sm" data-testid="kb-embedding-card">
    <div class="card-body p-4">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('settings.general.embeddingLegend') }}</legend>
        <p class="text-xs text-base-content/50 mb-3">{{ t('settings.general.embeddingHint') }}</p>
        <div class="flex flex-col gap-3">
          <div>
            <label for="embed-provider" class="label py-1">
              <span class="label-text">{{ t('setting.llm.embed_provider') }}</span>
            </label>
            <select
              id="embed-provider"
              v-model="embedProvider"
              data-testid="embed-provider"
              class="select select-bordered w-full"
            >
              <option value="local">{{ t('settings.general.providerLocal') }}</option>
              <option value="rembed">{{ t('settings.general.providerRembed') }}</option>
            </select>
          </div>
          <!-- rembed only: first start downloads model files (~470MB), so warn while it is selected -->
          <div
            v-if="embedProvider === 'rembed'"
            data-testid="rembed-net-hint"
            class="alert alert-info text-sm"
            role="status"
          >
            {{ t('settings.general.embeddingRembedNetHint') }}
          </div>
          <div>
            <label for="embed-model" class="label py-1">
              <span class="label-text">{{ t('setting.llm.embed_model') }}</span>
            </label>
            <input
              id="embed-model"
              v-model="embedModel"
              data-testid="embed-model"
              class="input input-bordered w-full"
              :placeholder="t('settings.general.modelPlaceholder')"
            />
          </div>
          <!-- M3: restart requirement is a permanent hint below the fields, not a post-save badge -->
          <p data-testid="embedding-restart-hint" class="text-xs text-base-content/50">
            {{ t('settings.general.embeddingRestartHint') }}
          </p>
          <div>
            <button
              data-testid="embedding-save"
              class="btn btn-primary btn-sm"
              :class="{ loading: saving }"
              :disabled="saving"
              :aria-busy="saving ? 'true' : 'false'"
              @click="saveEmbedding"
            >
              <span v-if="saving" class="loading loading-spinner loading-sm" aria-hidden="true"></span>
              {{ t('settings.general.embeddingSave') }}
            </button>
          </div>
          <!-- D9 embed model download slot (modeldownload.go): live state of the background
               rembed fetch. Determinate bar while the server reports a total, indeterminate +
               bytes-so-far otherwise; the text carries the info, the bar is decorative -->
          <div
            v-if="embedDl.state === 'downloading'"
            data-testid="embed-model-progress"
            class="flex flex-col gap-2"
            role="status"
            aria-live="polite"
          >
            <p class="text-sm">{{ t('settings.embedModel.downloading', { model: embedDl.model }) }}</p>
            <p class="text-xs text-base-content/60">
              {{
                embedDlPercent !== null
                  ? t('settings.embedModel.determinate', {
                      percent: embedDlPercent,
                      bytes: fmtBytes(embedDl.bytes ?? 0),
                      total: fmtBytes(embedDl.total ?? 0),
                    })
                  : t('settings.embedModel.indeterminate', { bytes: fmtBytes(embedDl.bytes ?? 0) })
              }}
            </p>
            <progress
              class="progress progress-info w-full h-1"
              :value="embedDlPercent !== null ? embedDl.bytes ?? 0 : undefined"
              :max="embedDlPercent !== null ? embedDl.total ?? 0 : undefined"
              :aria-hidden="true"
            ></progress>
          </div>
          <!-- done: the swap-in is live (D9 hot reload) — the model answers Embed calls now -->
          <div
            v-else-if="embedDl.state === 'done'"
            data-testid="embed-model-done"
            class="alert alert-success text-sm"
            role="status"
          >
            {{ t('settings.embedModel.done', { model: embedDl.model }) }}
          </div>
          <!-- genuine failure: raw slot error + Retry (re-PUT of the embed keys restarts the
               download: the failed target never became the active embedder) -->
          <div
            v-else-if="embedDl.state === 'failed' && !embedDlDiscarded"
            data-testid="embed-model-failed"
            class="alert alert-error text-sm flex-col items-start text-left"
            role="alert"
          >
            <span>{{ t('settings.embedModel.failedTitle') }}</span>
            <span v-if="embedDl.error?.message" class="text-xs break-all">{{ embedDl.error.message }}</span>
            <button
              data-testid="embed-model-retry"
              class="btn btn-primary btn-sm mt-1 btn-outline min-h-10"
              :disabled="embedRetrying"
              :aria-busy="embedRetrying ? 'true' : 'false'"
              @click="retryEmbedModelDownload"
            >
              {{ t('settings.embedModel.retry') }}
            </button>
          </div>
          <!-- provider-switch-away discard (T8 review): a deliberate outcome, not an error —
               neutral notice, no retry -->
          <div
            v-else-if="embedDl.state === 'failed'"
            data-testid="embed-model-discarded"
            class="alert alert-info text-sm"
            role="status"
          >
            {{ t('settings.embedModel.discarded') }}
          </div>
        </div>
      </fieldset>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../feedback'

const { t } = useI18n()

// Embedding card (rembed spec §8, merge rulings M2/M3): provider is enum-guarded server-side
// (local|rembed), model is free text where the empty string means "back to default". Saving is
// explicit per-key PUTs (M2) in a fixed order — provider first so enum rejection fails fast —
// and takes effect only after a service restart, hence the permanent hint in the template.
// Product IA 2026-12-06: the card belongs to Settings → Feature Settings → Knowledge Base.
const embedProvider = ref<'local' | 'rembed'>('local')
const embedModel = ref('')
const saving = ref(false)

async function loadSettings() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'llm.embed_provider') embedProvider.value = s.value === 'rembed' ? 'rembed' : 'local'
    if (s.key === 'llm.embed_model') embedModel.value = s.value || ''
  }
}

async function saveEmbedding() {
  if (saving.value) return
  saving.value = true
  try {
    await api.put('/settings', { key: 'llm.embed_provider', value: embedProvider.value })
    await api.put('/settings', { key: 'llm.embed_model', value: embedModel.value.trim() })
    toast(t('settings.general.embeddingSavedToast'), 'success')
    // D9: the PUTs may have started (or retargeted) the background model download — adopt
    // the live slot right away, then poll on the 2s cadence while it runs.
    void adoptEmbedSlot(true, true)
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

// ---------- Embed model download slot (D9, modeldownload.go) ----------
// GET /settings/embed-model is ALWAYS 200 with {state: idle|downloading|done|failed, model,
// bytes, total?, percent?, error?} — idle is synthesized server-side, and percent is omitted
// both while the total is unknown AND at 0%, so determinateness keys off the total, never off
// percent. One poller per page: adopted on mount (a download started before this visit keeps
// running server-side and must stay visible here), started by a save/retry of the embed keys,
// 2s cadence until terminal. A settled failed slot gets exactly one verification follow-up
// per distinct model: the server-side runner may chain to a newer target milliseconds after
// settling, and that successor must not be missed by a poller that just observed the
// intermediate failure.
interface EmbedModelSlot {
  state: 'idle' | 'downloading' | 'done' | 'failed' | string
  model?: string
  bytes?: number
  total?: number
  percent?: number
  error?: { code: string; message: string }
}

const embedDl = ref<EmbedModelSlot>({ state: 'idle' })
const embedRetrying = ref(false)
const EMBED_POLL_MS = 2000
let disposed = false
let embedPollTimer: ReturnType<typeof setTimeout> | null = null
let embedFollowupModel: string | null = null

// Determinate only while the server reports a total; the shown percent is derived here
// (bytes*100/total, capped at 100) instead of trusting the optional served field.
const embedDlPercent = computed((): number | null => {
  const total = embedDl.value.total ?? 0
  if (embedDl.value.state !== 'downloading' || total <= 0) return null
  return Math.min(100, Math.floor(((embedDl.value.bytes ?? 0) * 100) / total))
})

// T8 review carry-forward: a deliberate provider switch-away mid-download settles failed with
// a "loaded but discarded" message (modeldownload.go) — a benign outcome, not an error here.
const embedDlDiscarded = computed(
  () => embedDl.value.state === 'failed' && (embedDl.value.error?.message || '').includes('loaded but discarded'),
)

function scheduleEmbedPoll() {
  if (disposed) return
  if (embedPollTimer) clearTimeout(embedPollTimer)
  embedPollTimer = setTimeout(pollEmbedModel, EMBED_POLL_MS)
}

function stopEmbedPoll() {
  if (embedPollTimer) clearTimeout(embedPollTimer)
  embedPollTimer = null
}

// Defensive normalization: unexpected payload shapes land as idle (the slot UI simply hides).
function normalizeEmbedSlot(data: unknown): EmbedModelSlot {
  const d = (data || {}) as Record<string, any>
  const state = ['idle', 'downloading', 'done', 'failed'].includes(d.state) ? d.state : 'idle'
  return {
    state,
    model: typeof d.model === 'string' ? d.model : '',
    bytes: typeof d.bytes === 'number' ? d.bytes : 0,
    total: typeof d.total === 'number' ? d.total : undefined,
    percent: typeof d.percent === 'number' ? d.percent : undefined,
    error:
      d.error && typeof d.error === 'object'
        ? { code: String(d.error.code ?? ''), message: String(d.error.message ?? '') }
        : undefined,
  }
}

// Apply one served slot; returns true while polling must continue (downloading, or the one
// failed follow-up), false at rest. announceDone gates the completion toast: a done slot
// adopted at mount describes an earlier download, not something this page view awaited.
function applyEmbedSlot(data: unknown, announceDone: boolean): boolean {
  const s = normalizeEmbedSlot(data)
  embedDl.value = s
  if (s.state === 'downloading') {
    embedFollowupModel = null // a live runner re-arms the failed follow-up for its settle
    return true
  }
  if (s.state === 'done') {
    if (announceDone) toast(t('settings.embedModel.doneToast'), 'success')
    return false
  }
  if (s.state === 'failed') {
    if (s.model !== embedFollowupModel) {
      embedFollowupModel = s.model
      return true
    }
    return false
  }
  return false // idle: nothing to observe (a save that started no download, or slot vanished)
}

// Cadence driver (scheduled path, 2s convention): transient GET failures keep
// the cadence — the slot remains the source of truth (_silent, no interceptor toast).
async function pollEmbedModel() {
  if (disposed) return
  try {
    const { data } = await api.get<EmbedModelSlot>('/settings/embed-model', { _silent: true })
    if (disposed) return
    if (applyEmbedSlot(data, true)) scheduleEmbedPoll()
  } catch {
    if (!disposed) scheduleEmbedPoll()
  }
}

// Immediate adopt (mount / after save / after retry): retryOnFailure=false on mount keeps a
// flaky first GET from spinning a poller for a slot that may be idle.
async function adoptEmbedSlot(announceDone: boolean, retryOnFailure: boolean) {
  try {
    const { data } = await api.get<EmbedModelSlot>('/settings/embed-model', { _silent: true })
    if (disposed) return
    if (applyEmbedSlot(data, announceDone)) scheduleEmbedPoll()
  } catch {
    if (retryOnFailure && !disposed) scheduleEmbedPoll()
  }
}

// Retry = re-PUT the same embed keys: the settings path restarts the download because the
// failed target is never the active embedder (maybeStartEmbedModelDownload skips only an
// already-active model), so no dedicated retry endpoint is needed.
async function retryEmbedModelDownload() {
  if (embedRetrying.value) return
  embedRetrying.value = true
  try {
    await api.put('/settings', { key: 'llm.embed_provider', value: embedProvider.value })
    await api.put('/settings', { key: 'llm.embed_model', value: embedModel.value.trim() })
    void adoptEmbedSlot(true, true)
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    embedRetrying.value = false
  }
}

// Human-readable byte total for the progress line (binary units, one decimal; plain bytes stay integer)
function fmtBytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`
}

onMounted(() => {
  void loadSettings()
  // D9 mount adopt: a download that started before this visit keeps running server-side —
  // read the slot once and keep polling it while it downloads.
  void adoptEmbedSlot(false, false)
})

onUnmounted(() => {
  disposed = true
  stopEmbedPoll()
})
</script>
