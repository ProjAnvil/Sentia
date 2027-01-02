<template>
  <div class="flex flex-col max-w-4xl gap-4">
    <template v-if="isAdmin">
      <ProviderManager @changed="loadProviders" />
      <FeatureProviderBindings
        :providers="providers"
        :global-id="globalId"
        :bindings="bindings"
        @changed="loadProviders"
      />
    </template>
    <p v-else class="alert alert-warning text-sm">{{ t('integ.adminOnly') }}</p>

    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-4">
        <h3 class="font-bold text-lg">{{ t('integ.webhookTitle') }}</h3>
        <p class="text-xs text-base-content/50 mb-3">{{ t('integ.webhookDesc') }}</p>
        <div class="flex gap-2">
          <input
            v-model="webhook"
            class="input input-bordered flex-1"
            :aria-label="t('integ.webhookTitle')"
            placeholder="https://ci.example.com/sentia-release"
          />
          <button class="btn btn-primary btn-sm" data-testid="webhook-save" @click="saveWebhook">{{ t('integ.save') }}</button>
        </div>
      </div>
    </div>

    <p class="text-xs text-base-content/40">{{ t('integ.storageNote') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'
import {
  listLLMProviders,
  type LLMProvider,
  type LLMProviderList,
} from '../../api/llmProviders'
import ProviderManager from './ProviderManager.vue'
import FeatureProviderBindings from './FeatureProviderBindings.vue'

const { t } = useI18n()
const auth = useAuth()
const isAdmin = computed(() => !!auth.user?.is_admin)
const providers = ref<LLMProvider[]>([])
const globalId = ref('')
const bindings = ref<Record<string, string>>({})
const webhook = ref('')

async function loadProviders() {
  if (!isAdmin.value) return
  try {
    const data: LLMProviderList = await listLLMProviders()
    providers.value = data.providers
    globalId.value = data.global_id
    bindings.value = data.bindings
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function loadWebhook() {
  try {
    const { data } = await api.get('/settings')
    for (const row of data) {
      if (row.key === 'ci.webhook' && row.set) webhook.value = t('integ.configuredMarker')
    }
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function saveWebhook() {
  // The input holds the localized "(configured)" marker when a webhook is stored.
  if (webhook.value === t('integ.configuredMarker')) {
    toast(t('integ.webhookNoopToast'), 'info')
    return
  }
  try {
    await api.put('/settings', { key: 'ci.webhook', value: webhook.value })
    toast(t('integ.webhookSavedToast'), 'success')
    webhook.value = webhook.value ? t('integ.configuredMarker') : ''
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

watch(isAdmin, (admin) => { if (admin) void loadProviders() }, { immediate: true })
void loadWebhook()
</script>
