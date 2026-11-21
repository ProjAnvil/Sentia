<script setup lang="ts">
// AgentPolicyPanel: the chat page's agent permission config (agent-tools spec §12),
// rendered as a right-side DetailPanel sub-page (the no-modal ruling). One row per
// manifest tool with a three-way segmented control — ask (default for writes:
// ConfirmCard), allow (execute inline, audited), deny (hidden from the agent).
// Changes PUT immediately and take effect on the next turn.
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../feedback'
import DetailPanel from '../DetailPanel.vue'

defineProps<{ open: boolean }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const { t } = useI18n()
interface PolicyRow {
  name: string
  description: string
  risk: 'readonly' | 'write'
  default: string
  override: string
  effective: string
}
const rows = ref<PolicyRow[]>([])
const loading = ref(false)
const loadError = ref('')
const savingTool = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const { data } = await api.get('/chat/tool-policies', { _silent: true })
    rows.value = data.policies || []
  } catch (e) {
    loadError.value = errMsg(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function setPolicy(row: PolicyRow, policy: string) {
  if (row.effective === policy) return // clicking the active option is a no-op
  savingTool.value = row.name
  try {
    await api.put('/chat/tool-policies', { tool: row.name, policy: policy === row.default ? '' : policy }, { _silent: true })
    toast(t('chat.policySaved', { tool: row.name }), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    savingTool.value = ''
  }
}

const writes = () => rows.value.filter((r) => r.risk === 'write')
const reads = () => rows.value.filter((r) => r.risk !== 'write')
const options = () => (['ask', 'allow', 'deny'] as const)
function isOn(row: PolicyRow, p: string): boolean {
  return row.effective === p
}
</script>

<template>
  <DetailPanel :open="open" :title="t('chat.policyTitle')" @close="emit('close')">
    <p class="text-xs text-base-content/60 mb-4">{{ t('chat.policyHint') }}</p>

    <div v-if="loading" class="text-sm text-base-content/60 py-8 text-center">
      <span class="loading loading-dots loading-sm"></span>
    </div>
    <div v-else-if="loadError" role="alert" class="alert alert-error text-sm py-2">{{ loadError }}</div>
    <template v-else>
      <h4 class="text-xs font-semibold text-base-content/60 mb-2">{{ t('chat.policyWrites') }}</h4>
      <div
        v-for="row in writes()"
        :key="row.name"
        class="card bg-base-200/40 border border-base-300 mb-2"
        data-testid="policy-row"
      >
        <div class="card-body p-3 gap-2">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="font-mono text-xs">{{ row.name }}</span>
            <span v-if="row.override" class="badge badge-xs badge-warning" data-testid="policy-override">{{ t('chat.policyCustom') }}</span>
            <span v-if="savingTool === row.name" class="loading loading-spinner loading-xs ml-auto"></span>
          </div>
          <p class="text-xs text-base-content/70 line-clamp-2" :title="row.description">{{ row.description }}</p>
          <div class="join self-end" role="group" :aria-label="t('chat.policyLabel')">
            <button
              v-for="p in options()"
              :key="p"
              class="join-item btn btn-xs"
              :class="isOn(row, p) ? 'btn-primary' : 'btn-ghost'"
              :data-testid="`policy-${p}`"
              :aria-pressed="isOn(row, p)"
              @click="setPolicy(row, p)"
            >{{ t('chat.policy_' + p) }}</button>
          </div>
        </div>
      </div>

      <h4 class="text-xs font-semibold text-base-content/60 mt-4 mb-2">{{ t('chat.policyReads') }}</h4>
      <div
        v-for="row in reads()"
        :key="row.name"
        class="card bg-base-200/40 border border-base-300 mb-2"
        data-testid="policy-row"
      >
        <div class="card-body p-3 gap-2">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="font-mono text-xs">{{ row.name }}</span>
            <span v-if="row.override" class="badge badge-xs badge-warning" data-testid="policy-override">{{ t('chat.policyCustom') }}</span>
            <span v-if="savingTool === row.name" class="loading loading-spinner loading-xs ml-auto"></span>
          </div>
          <p class="text-xs text-base-content/70 line-clamp-2" :title="row.description">{{ row.description }}</p>
          <div class="join self-end" role="group" :aria-label="t('chat.policyLabel')">
            <button
              v-for="p in options()"
              :key="p"
              class="join-item btn btn-xs"
              :class="isOn(row, p) ? 'btn-primary' : 'btn-ghost'"
              :data-testid="`policy-${p}`"
              :aria-pressed="isOn(row, p)"
              @click="setPolicy(row, p)"
            >{{ t('chat.policy_' + p) }}</button>
          </div>
        </div>
      </div>
    </template>
  </DetailPanel>
</template>
