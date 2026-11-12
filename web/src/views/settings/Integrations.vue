<template>
  <div class="max-w-3xl space-y-4">
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <div class="flex items-center gap-2 flex-wrap">
          <h3 class="font-bold text-lg">{{ t('integ.llmTitle') }}</h3>
          <span
            class="badge badge-sm"
            :class="auth.llmAvailable ? 'badge-success' : 'badge-warning'"
          >{{ auth.llmAvailable ? t('integ.llmOk') : t('integ.llmMissing') }}</span>
        </div>
        <p class="text-xs text-base-content/50 mb-3">
          {{ t('integ.llmDesc') }}
        </p>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('integ.baseLegend') }}</legend>
            <input v-model="llm.base" class="input input-bordered w-full" placeholder="https://api.openai.com/v1" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('integ.keyLegend') }}</legend>
            <div class="flex gap-2">
              <input
                v-model="llm.key"
                type="password"
                class="input input-bordered flex-1"
                :placeholder="llmKeySet ? t('integ.keySetPh') : 'sk-...'"
              />
              <button v-if="llmKeySet" class="btn btn-ghost btn-sm" @click="clearKey">{{ t('integ.clearKey') }}</button>
            </div>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('integ.modelLegend') }}</legend>
            <input v-model="llm.model" class="input input-bordered w-full" placeholder="gpt-4o-mini" />
          </fieldset>
          <div class="flex gap-2">
            <button class="btn btn-primary btn-sm" @click="saveLLM">{{ t('integ.save') }}</button>
            <button class="btn btn-sm" :disabled="testing || !llm.base" @click="testLLM">
              <span v-if="testing" class="loading loading-spinner loading-sm"></span>{{ t('integ.testBtn') }}
            </button>
            <span v-if="testResult" class="text-sm self-center" :class="testOk ? 'text-success' : 'text-error'">{{ testResult }}</span>
          </div>
        </div>
      </div>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <h3 class="font-bold text-lg">{{ t('integ.webhookTitle') }}</h3>
        <p class="text-xs text-base-content/50 mb-3">{{ t('integ.webhookDesc') }}</p>
        <div class="flex gap-2">
          <input v-model="webhook" class="input input-bordered flex-1" placeholder="https://ci.example.com/sentia-release" />
          <button class="btn btn-primary btn-sm" @click="saveWebhook">{{ t('integ.save') }}</button>
        </div>
      </div>
    </div>

    <p class="text-xs text-base-content/40">{{ t('integ.storageNote') }}</p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const llm = ref<any>({ base: '', key: '', model: '' })
const llmKeySet = ref(false)
const webhook = ref('')
const testing = ref(false)
const testResult = ref('')
const testOk = ref(false)

async function load() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'llm.base') llm.value.base = s.value
    if (s.key === 'llm.model') llm.value.model = s.value
    if (s.key === 'llm.key') llmKeySet.value = s.set
    if (s.key === 'ci.webhook' && s.set) webhook.value = t('integ.configuredMarker')
  }
}

async function put(key: string, value: string, okMsg: string) {
  await api.put('/settings', { key, value })
  toast(okMsg, 'success')
}

async function saveLLM() {
  try {
    await put('llm.base', llm.value.base, t('integ.baseSavedToast'))
    if (llm.value.model) await put('llm.model', llm.value.model, '')
    if (llm.value.key) {
      await put('llm.key', llm.value.key, '')
      llmKeySet.value = true
      llm.value.key = ''
    }
    await auth.fetchMe()
    toast(t('integ.llmSavedToast'), 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}

async function clearKey() {
  await put('llm.key', '', t('integ.keyClearedToast'))
  llmKeySet.value = false
  await auth.fetchMe()
}

async function saveWebhook() {
  // The input holds the localized "(configured)" marker when a webhook is stored; no-op save in that case
  if (webhook.value === t('integ.configuredMarker')) {
    toast(t('integ.webhookNoopToast'), 'info')
    return
  }
  try {
    await put('ci.webhook', webhook.value, t('integ.webhookSavedToast'))
    webhook.value = webhook.value ? t('integ.configuredMarker') : ''
  } catch (e) { toast(errMsg(e), 'error') }
}

async function testLLM() {
  testing.value = true
  testResult.value = ''
  try {
    const { data } = await api.post('/settings/test-llm', {})
    testOk.value = true
    testResult.value = t('integ.testOkToast', { reply: data.response?.slice(0, 40) })
  } catch (e: any) {
    testOk.value = false
    testResult.value = errMsg(e)
  } finally {
    testing.value = false
  }
}

onMounted(load)
</script>
