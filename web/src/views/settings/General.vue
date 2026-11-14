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
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { setLocale } from '../../i18n'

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

// Unset provider renders as local (downstream default); an empty model keeps the placeholder only.
async function loadEmbedding() {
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
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

onMounted(loadEmbedding)
</script>
