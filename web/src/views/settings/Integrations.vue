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

    <!-- Per-task agent configuration (2026-11-19): five generation slots override the default
         provider above; an "inherit" slot simply leaves its endpoint empty (runtime falls back
         to llm.*) — follow-style inheritance, no value snapshot. -->
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <div class="flex items-center gap-2 flex-wrap mb-1">
          <h3 class="font-bold text-lg">{{ t('integ.taskAgentsTitle') }}</h3>
          <button class="btn btn-sm btn-outline ml-auto" data-testid="agent-inherit-all" @click="inheritAll">
            <Icon name="lock" :size="14" />{{ t('integ.taskInheritAll') }}
          </button>
        </div>
        <p class="text-xs text-base-content/50 mb-3">{{ t('integ.taskAgentsDesc') }}</p>
        <div class="grid gap-3 md:grid-cols-2">
          <div
            v-for="s in TASK_SLOTS"
            :key="s"
            class="card bg-base-200/40 border border-base-200 shadow-none"
            :data-testid="`agent-slot-${s}`"
          >
            <div class="card-body p-4 gap-2">
              <div class="flex items-center gap-2">
                <span class="font-medium text-sm">{{ t(`integ.task_${s}`) }}</span>
                <label class="label cursor-pointer gap-1.5 ml-auto py-0">
                  <span class="label-text text-xs">{{ t('integ.taskInherit') }}</span>
                  <input
                    type="checkbox"
                    class="toggle toggle-xs toggle-primary"
                    :checked="inheritOn(s)"
                    :data-testid="`agent-inherit-${s}`"
                    @change="toggleInherit(s, ($event.target as HTMLInputElement).checked)"
                  >
                </label>
              </div>
              <div class="space-y-2" :class="inheritOn(s) ? 'opacity-60 pointer-events-none' : ''">
                <input
                  v-model="tasks[s].base"
                  class="input input-bordered input-sm w-full font-mono text-xs"
                  :placeholder="t('integ.baseLegend')"
                  :aria-label="t(`integ.task_${s}`) + ' · ' + t('integ.baseLegend')"
                  :disabled="inheritOn(s)"
                  :data-testid="`agent-field-${s}-base`"
                >
                <div class="flex gap-1.5 items-center">
                  <input
                    v-model="tasks[s].key"
                    type="password"
                    class="input input-bordered input-sm flex-1"
                    :placeholder="taskKeySet[s] ? t('integ.keySetPh') : 'sk-...'"
                    :aria-label="t(`integ.task_${s}`) + ' · ' + t('integ.keyLegend')"
                    :disabled="inheritOn(s)"
                  >
                  <span v-if="taskKeySet[s]" class="badge badge-xs badge-ghost shrink-0">{{ t('integ.taskKeySet') }}</span>
                </div>
                <input
                  v-model="tasks[s].model"
                  class="input input-bordered input-sm w-full font-mono text-xs"
                  placeholder="gpt-4o-mini"
                  :aria-label="t(`integ.task_${s}`) + ' · ' + t('integ.modelLegend')"
                  :disabled="inheritOn(s)"
                  :data-testid="`agent-field-${s}-model`"
                >
              </div>
              <div class="flex justify-end">
                <button class="btn btn-primary btn-xs" :disabled="inheritOn(s) || saving" @click="saveTask(s)">
                  <span v-if="saving && savingSlot === s" class="loading loading-spinner loading-xs"></span>{{ t('integ.save') }}
                </button>
              </div>
            </div>
          </div>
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
import Icon from '../../ui/Icon.vue'

const { t } = useI18n()
const auth = useAuth()
const llm = ref<any>({ base: '', key: '', model: '' })
const llmKeySet = ref(false)
const webhook = ref('')
const testing = ref(false)
const testResult = ref('')
const testOk = ref(false)

// ---------- per-task agent slots (2026-11-19): follow-style inherit = empty endpoint ----------
const TASK_SLOTS = ['requirement', 'spec', 'plan', 'testcase', 'release'] as const
type Slot = (typeof TASK_SLOTS)[number]
const tasks = ref<Record<string, { base: string; key: string; model: string }>>(
  Object.fromEntries(TASK_SLOTS.map((s) => [s, { base: '', key: '', model: '' }])),
)
const taskKeySet = ref<Record<string, boolean>>({})
// overrideOn: local editability flag per slot (review fix — the derived-from-base form was
// one-way: an inherited slot could never be edited). Seeded from base presence on load.
const overrideOn = ref<Record<string, boolean>>({})
const saving = ref(false)
const savingSlot = ref('')

const inheritOn = (s: string) => !tasks.value[s].base && !overrideOn.value[s]

async function load() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'llm.base') llm.value.base = s.value
    if (s.key === 'llm.model') llm.value.model = s.value
    if (s.key === 'llm.key') llmKeySet.value = s.set
    if (s.key === 'ci.webhook' && s.set) webhook.value = t('integ.configuredMarker')
    const m = s.key.match(/^llm\.task\.(\w+)\.(base|key|model)$/)
    // Unknown slot keys (server ever returns one outside TASK_SLOTS) must not crash the page.
    if (m && tasks.value[m[1]]) {
      if (m[2] === 'key') taskKeySet.value[m[1]] = s.set
      else (tasks.value[m[1]] as any)[m[2]] = s.value || ''
    }
  }
  for (const s of TASK_SLOTS) overrideOn.value[s] = !!tasks.value[s].base
}

async function saveTask(s: Slot) {
  saving.value = true
  savingSlot.value = s
  try {
    const slot = tasks.value[s]
    await api.put('/settings', { key: `llm.task.${s}.base`, value: slot.base })
    await api.put('/settings', { key: `llm.task.${s}.model`, value: slot.model })
    if (slot.key) {
      await api.put('/settings', { key: `llm.task.${s}.key`, value: slot.key })
      taskKeySet.value[s] = true
      slot.key = ''
    }
    toast(t('integ.taskSavedToast', { task: t(`integ.task_${s}`) }), 'success')
  } catch (e) { toast(errMsg(e), 'error') }
  finally { saving.value = false; savingSlot.value = '' }
}

// Toggling ON clears the three rows (the runtime fallback IS the default config — follow-style);
// toggling OFF only enables local editing, nothing persists until Save.
async function toggleInherit(s: Slot, on: boolean) {
  if (on) {
    try {
      for (const f of ['base', 'key', 'model']) {
        await api.put('/settings', { key: `llm.task.${s}.${f}`, value: '' })
      }
      tasks.value[s] = { base: '', key: '', model: '' }
      taskKeySet.value[s] = false
      overrideOn.value[s] = false
      toast(t('integ.taskInheritToast', { task: t(`integ.task_${s}`) }), 'success')
    } catch (e) { toast(errMsg(e), 'error') }
  } else {
    overrideOn.value[s] = true
  }
}

async function inheritAll() {
  let failed = false
  for (const s of TASK_SLOTS) {
    if (!inheritOn(s)) {
      try { await toggleInherit(s, true) } catch { failed = true }
      if (tasks.value[s].base) { failed = true; break } // toggleInherit swallowed an error
    }
  }
  if (!failed) toast(t('integ.taskInheritAllToast'), 'success')
  else toast(t('common.requestFailed'), 'error')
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
