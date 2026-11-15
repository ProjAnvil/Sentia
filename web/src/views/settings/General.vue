<template>
  <div class="max-w-3xl space-y-4">
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.general.languageLegend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.general.languageHint') }}</p>
          <div class="space-y-2">
            <!-- Whole label row is the click target; language names stay endonyms in every locale -->
            <label class="label cursor-pointer justify-start gap-3 rounded-lg px-3 py-2.5 hover:bg-base-200/60">
              <input
                type="radio"
                name="ui-locale"
                value="zh-CN"
                class="radio radio-primary radio-sm"
                :checked="locale === 'zh-CN'"
                @change="pick('zh-CN')"
              />
              <span class="text-sm">中文</span>
            </label>
            <label class="label cursor-pointer justify-start gap-3 rounded-lg px-3 py-2.5 hover:bg-base-200/60">
              <input
                type="radio"
                name="ui-locale"
                value="en-US"
                class="radio radio-primary radio-sm"
                :checked="locale === 'en-US'"
                @change="pick('en-US')"
              />
              <span class="text-sm">English</span>
            </label>
          </div>
        </fieldset>
      </div>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.general.embeddingLegend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.general.embeddingHint') }}</p>
          <div class="space-y-3">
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
          </div>
        </fieldset>
      </div>
    </div>

    <!-- Periodic perception (design-auto-perception D9): repo.senseIntervalMinutes drives the
         server-side sense loop — minutes between unattended re-scans of every repo, 0 = off.
         Hot key: the loop re-reads it every round, changes apply without a restart -->
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.general.senseLegend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.general.senseHint') }}</p>
          <div class="space-y-3">
            <div>
              <label for="sense-interval" class="label py-1">
                <span class="label-text">{{ t('setting.repo.senseIntervalMinutes') }}</span>
              </label>
              <input
                id="sense-interval"
                v-model.number="senseIntervalMinutes"
                data-testid="sense-interval"
                type="number"
                min="0"
                step="1"
                class="input input-bordered w-full"
              />
            </div>
            <p class="text-xs text-base-content/50">{{ t('settings.general.senseHotHint') }}</p>
            <div>
              <button
                data-testid="sense-save"
                class="btn btn-primary btn-sm"
                :class="{ loading: senseSaving }"
                :disabled="senseSaving"
                :aria-busy="senseSaving ? 'true' : 'false'"
                @click="saveSenseInterval"
              >
                <span v-if="senseSaving" class="loading loading-spinner loading-sm" aria-hidden="true"></span>
                {{ t('settings.general.senseSave') }}
              </button>
            </div>
          </div>
        </fieldset>
      </div>
    </div>

    <!-- Data directory (D7): the current path is read-only; modification goes only through the
         migration wizard, which moves the subtree before repointing the setting -->
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.storage.legend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.storage.hint') }}</p>
          <div class="flex items-center gap-3 flex-wrap">
            <span class="label py-1 shrink-0">
              <span class="label-text">{{ t('settings.storage.current') }}</span>
            </span>
            <code data-testid="datadir-path" class="text-sm bg-base-200 rounded px-2 py-1 break-all">
              {{ dataDir || t('settings.storage.followStartup') }}
            </code>
            <button
              v-if="!dataDirLocked"
              data-testid="datadir-modify"
              class="btn btn-primary btn-sm"
              @click="openWizard"
            >{{ t('settings.storage.modify') }}</button>
          </div>
          <!-- Locked: the startup DataDir was explicitly overridden (--data / SENTIA_DATA), so the
               relocation decision belongs to the startup configuration, not this UI -->
          <p v-if="dataDirLocked" data-testid="datadir-locked-note" class="text-xs text-base-content/50 mt-2">
            {{ t('settings.storage.lockedNote') }}
          </p>
        </fieldset>
      </div>
    </div>

    <!-- Migration wizard (D7): input → confirm POST (precheck/409 failures inline) → poll the
         background migration slot until terminal; done auto-closes, failed explains + retries -->
    <AppModal :open="wizardOpen" :title="t('settings.storage.wizardTitle')" @close="onWizardClose">
      <!-- input phase: new absolute path; 400 STORAGE_DATADIR_INVALID / 409 CONFLICT land inline -->
      <div v-if="wizardPhase === 'input'" class="space-y-3">
        <p class="text-xs text-base-content/50">{{ t('settings.storage.wizardHint') }}</p>
        <div>
          <label for="datadir-new-path" class="label py-1">
            <span class="label-text">{{ t('settings.storage.pathLabel') }}</span>
          </label>
          <input
            id="datadir-new-path"
            v-model="newPath"
            data-testid="datadir-new-path"
            class="input input-bordered w-full"
            :placeholder="t('settings.storage.pathPlaceholder')"
          />
        </div>
        <div v-if="wizardError" data-testid="datadir-wizard-error" class="alert alert-error text-sm" role="alert">
          {{ wizardError }}
        </div>
        <div class="modal-action">
          <button class="btn btn-sm" @click="closeWizard">{{ t('settings.storage.cancel') }}</button>
          <button
            data-testid="datadir-confirm"
            class="btn btn-primary btn-sm"
            :disabled="posting || !newPath.trim()"
            :aria-busy="posting ? 'true' : 'false'"
            @click="startMigration"
          >
            <span v-if="posting" class="loading loading-spinner loading-sm" aria-hidden="true"></span>
            {{ t('settings.storage.confirm') }}
          </button>
        </div>
      </div>
      <!-- progress phase: determinate moved/total + human bytes; the bar is decorative (text carries the info) -->
      <div
        v-else-if="wizardPhase === 'progress'"
        data-testid="datadir-progress"
        class="space-y-2"
        role="status"
        aria-live="polite"
      >
        <p class="text-sm">{{ t('settings.storage.progressTitle') }}</p>
        <p class="text-xs text-base-content/60">
          {{ t('settings.storage.progressCount', { moved, total, bytes: fmtBytes(bytes) }) }}
        </p>
        <progress
          class="progress progress-info w-full h-1"
          :value="total > 0 ? moved : undefined"
          :max="total > 0 ? total : undefined"
          :aria-hidden="true"
        ></progress>
      </div>
      <!-- failed phase: raw slot error + the fresh-target hint (partially moved content is never
           auto-rolled back, D7); retry returns to the input phase with the path kept -->
      <div v-else data-testid="datadir-failed" role="alert" class="space-y-2">
        <div class="alert alert-error text-sm flex-col items-start text-left">
          <span>{{ migrationLost ? t('settings.storage.lostCopy') : t('settings.storage.failedTitle') }}</span>
          <span v-if="migrationError" class="text-xs">{{ migrationError }}</span>
        </div>
        <p class="text-xs text-base-content/50">{{ t('settings.storage.failedHint') }}</p>
        <div class="modal-action">
          <button class="btn btn-sm" @click="closeWizard">{{ t('settings.storage.close') }}</button>
          <button class="btn btn-primary btn-sm" @click="retryWizard">{{ t('settings.storage.retry') }}</button>
        </div>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { setLocale } from '../../i18n'
import AppModal from '../../ui/AppModal.vue'

const { t, locale } = useI18n()

// Instant apply, no save button and no toast (spec 2026-11-13 §C.2): setLocale is the exact logic the
// old sidebar select used — i18n locale + localStorage('sentia_lang') + <html lang> — only the control
// moved; the radio checked state itself plus the site-wide copy switch is the feedback.
function pick(l: 'zh-CN' | 'en-US') {
  setLocale(l)
}

// Embedding card (rembed spec §8, merge rulings M2/M3): provider is enum-guarded server-side
// (local|rembed), model is free text where the empty string means "back to default". Saving is
// explicit per-key PUTs (M2) in a fixed order — provider first so enum rejection fails fast —
// and takes effect only after a service restart, hence the permanent hint in the template.
const embedProvider = ref<'local' | 'rembed'>('local')
const embedModel = ref('')
const saving = ref(false)

// Data directory card (D7): storage.dataDir is the storage-root override (empty = follow the
// startup root). The current path renders read-only; changes go ONLY through the migration
// wizard — a bare settings PUT would repoint the root without moving the data subtree.
// dataDirLocked is the derived GET /settings flag for "startup DataDir was explicitly
// overridden (--data / SENTIA_DATA)": the card turns read-only with an explanation then.
const dataDir = ref('')
const dataDirLocked = ref(false)

// Periodic perception card (D9): repo.senseIntervalMinutes is the sense-loop cadence
// in minutes, 0 = disabled. Numeric ref bound with v-model.number (Templates.vue
// rollout precedent); unset rows and older payloads without the key render as 0.
const senseIntervalMinutes = ref(0)
const senseSaving = ref(false)

// Unset provider renders as local (downstream default); an empty model keeps the placeholder only.
// One GET /settings drives both cards; rows may lack the newer storage keys (older payloads) —
// absence keeps the editable defaults.
async function loadSettings() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'llm.embed_provider') embedProvider.value = s.value === 'rembed' ? 'rembed' : 'local'
    if (s.key === 'llm.embed_model') embedModel.value = s.value || ''
    if (s.key === 'storage.dataDir') dataDir.value = s.value || ''
    if (s.key === 'storage.dataDirLocked') dataDirLocked.value = s.value === 'true'
    if (s.key === 'repo.senseIntervalMinutes') {
      // .number ref: non-numeric or empty rows fall back to 0 (disabled)
      const n = Math.floor(Number(s.value))
      senseIntervalMinutes.value = Number.isFinite(n) && n > 0 ? n : 0
    }
  }
}

// Normalize to a clean non-negative integer before storing: empty/invalid input
// collapses to 0 = disabled — the server-side parser owns the same guard, but the
// stored row should never hold garbage the resolver would silently ignore.
function normalizeSenseInterval(v: number | string): number {
  const n = Math.floor(Number(v))
  return Number.isFinite(n) && n > 0 ? n : 0
}

async function saveSenseInterval() {
  if (senseSaving.value) return
  senseSaving.value = true
  try {
    const minutes = normalizeSenseInterval(senseIntervalMinutes.value)
    await api.put('/settings', { key: 'repo.senseIntervalMinutes', value: String(minutes) })
    senseIntervalMinutes.value = minutes
    toast(t('settings.general.senseSavedToast'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    senseSaving.value = false
  }
}

async function saveEmbedding() {
  if (saving.value) return
  saving.value = true
  try {
    await api.put('/settings', { key: 'llm.embed_provider', value: embedProvider.value })
    await api.put('/settings', { key: 'llm.embed_model', value: embedModel.value.trim() })
    toast(t('settings.general.embeddingSavedToast'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

// ---------- Migration wizard (D7) ----------
// Phases: input → progress (polling the background slot) → failed (terminal error; done
// auto-closes). 'idle' observed after an accepted POST means the slot vanished (server restart
// mid-move) — folded into the failed phase via migrationLost with its own copy.
type WizardPhase = 'input' | 'progress' | 'failed'

// GET /settings/storage/migration 200 body (storagemigrate.go): always 200, idle synthesized.
interface MigrationSlot {
  state: 'idle' | 'running' | 'done' | 'failed' | string
  moved?: number
  total?: number
  bytes?: number
  error?: { code: string; message: string }
}

const wizardOpen = ref(false)
const wizardPhase = ref<WizardPhase>('input')
const newPath = ref('')
const wizardError = ref('')
const posting = ref(false)
const moved = ref(0)
const total = ref(0)
const bytes = ref(0)
const migrationError = ref('')
const migrationLost = ref(false)

// Fixed 2s poll cadence until a terminal state (D7 backend slot precedent: scanProgress).
const MIGRATION_POLL_MS = 2000
// Unmount race sentinel (useRepoScan precedent): once set, every polling entry after each
// await / before each schedule is a no-op, cutting the revival chain.
let disposed = false
let pollTimer: ReturnType<typeof setTimeout> | null = null

function openWizard() {
  wizardPhase.value = 'input'
  wizardError.value = ''
  wizardOpen.value = true
}

function closeWizard() {
  wizardOpen.value = false
}

// Esc/backdrop close rides AppModal's close event; during the move the wizard stays open —
// the migration is one-way and its outcome must stay observable here.
function onWizardClose() {
  if (wizardPhase.value === 'progress') return
  closeWizard()
}

// Failed → back to the input phase with the path kept (a retry needs a fresh/cleaned target).
function retryWizard() {
  migrationError.value = ''
  migrationLost.value = false
  wizardPhase.value = 'input'
}

async function startMigration() {
  const path = newPath.value.trim()
  if (!path || wizardPhase.value !== 'input' || posting.value) return
  posting.value = true
  wizardError.value = ''
  try {
    // _silent: 400 STORAGE_DATADIR_INVALID (precheck) and 409 CONFLICT (a migration is
    // already running) surface inline below — the interceptor toast would duplicate them.
    await api.post('/settings/storage/migrate', { path }, { _silent: true })
    wizardPhase.value = 'progress'
    moved.value = 0
    total.value = 0
    bytes.value = 0
    schedulePoll()
  } catch (e) {
    wizardError.value = errMsg(e)
  } finally {
    posting.value = false
  }
}

function schedulePoll() {
  if (disposed) return
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = setTimeout(pollMigration, MIGRATION_POLL_MS)
}

async function pollMigration() {
  if (disposed || wizardPhase.value !== 'progress') return
  try {
    // _silent per the polling convention: transient failures never toast here.
    const { data } = await api.get<MigrationSlot>('/settings/storage/migration', { _silent: true })
    if (disposed || wizardPhase.value !== 'progress') return
    if (data.state === 'running') {
      moved.value = data.moved ?? 0
      total.value = data.total ?? 0
      bytes.value = data.bytes ?? 0
      schedulePoll()
      return
    }
    if (data.state === 'done') {
      stopPoll()
      wizardOpen.value = false
      newPath.value = ''
      toast(t('settings.storage.doneToast'), 'success')
      void loadSettings() // card refresh: the new root is the stored setting now
      return
    }
    // failed — or idle, which after an accepted POST means the slot vanished (server restart
    // mid-move); either way polling stops and the failed phase carries the explanation.
    stopPoll()
    migrationError.value = data.error?.message || ''
    migrationLost.value = data.state !== 'failed'
    wizardPhase.value = 'failed'
  } catch {
    // Transient GET failure: keep the cadence, the slot remains the source of truth.
    if (!disposed && wizardPhase.value === 'progress') schedulePoll()
  }
}

function stopPoll() {
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = null
}

onUnmounted(() => {
  disposed = true
  stopPoll()
})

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

onMounted(loadSettings)
</script>
