<template>
  <div class="flex flex-col max-w-3xl gap-4">
    <div>
      <h1 class="text-lg font-semibold">{{ t('settings.indexMaintenance.title') }}</h1>
      <p class="text-xs text-base-content/50">{{ t('settings.indexMaintenance.subtitle') }}</p>
    </div>

    <!-- Index maintenance (formerly "periodic perception", design-auto-perception D9):
         repo.senseIntervalMinutes drives the server-side sense loop — minutes between
         unattended re-scans of every repo, 0 = off. Hot key: the loop re-reads it every
         round, changes apply without a restart. -->
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-4">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.indexMaintenance.legend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.indexMaintenance.hint') }}</p>
          <div class="flex flex-col gap-3">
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
            <p class="text-xs text-base-content/50">{{ t('settings.indexMaintenance.hotHint') }}</p>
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
                {{ t('settings.indexMaintenance.save') }}
              </button>
            </div>
          </div>
        </fieldset>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'

const { t } = useI18n()

// The stored key keeps its historical name; only the product label changes to Index Maintenance.
// Numeric ref bound with v-model.number; unset rows and older payloads without the key render as 0.
const senseIntervalMinutes = ref(0)
const senseSaving = ref(false)

async function loadSettings() {
  const { data } = await api.get('/settings')
  for (const s of data) {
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
    toast(t('settings.indexMaintenance.savedToast'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    senseSaving.value = false
  }
}

onMounted(() => {
  void loadSettings()
})
</script>
