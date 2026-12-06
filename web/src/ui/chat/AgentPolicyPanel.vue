<script setup lang="ts">
// AgentPolicyPanel: the chat page's agent permission config (agent-tools spec §12),
// rendered inside the chat's single right-hand panel slot — an inline sub-page,
// never a modal. One row per manifest tool with a three-way segmented control —
// ask (default for writes: ConfirmCard), allow (execute inline, audited), deny
// (hidden from the agent). Changes PUT immediately and take effect on the next turn.
// The panel shell (title, focus trap, close) is owned by ChatRightPanel.vue.
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../feedback'

const props = defineProps<{ open: boolean }>()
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
  <div v-if="props.open" class="chat-policy-content">
    <p class="chat-fs-12 chat-muted mb-3">{{ t('chat.policyHint') }}</p>
    <p class="chat-fs-12 chat-policy-hint" data-testid="chat-policy-round-hint">{{ t('chat.panelCurrentRoundHint') }}</p>

    <div v-if="loading" class="chat-fs-13 chat-muted py-8 text-center">
      <span class="loading loading-dots loading-sm" aria-hidden="true"></span>
    </div>
    <div v-else-if="loadError" role="alert" class="chat-fs-13 chat-policy-error">{{ loadError }}</div>
    <template v-else>
      <h4 class="chat-fs-12 chat-muted font-semibold mb-2">{{ t('chat.policyWrites') }}</h4>
      <div
        v-for="row in writes()"
        :key="row.name"
        class="chat-policy-row"
        data-testid="policy-row"
      >
        <div class="flex items-center gap-2 flex-wrap">
          <span class="font-mono chat-fs-12">{{ row.name }}</span>
          <span v-if="row.override" class="badge badge-xs badge-warning" data-testid="policy-override">{{ t('chat.policyCustom') }}</span>
          <span v-if="savingTool === row.name" class="loading loading-spinner loading-xs ml-auto" aria-hidden="true"></span>
        </div>
        <p class="chat-fs-12 chat-muted line-clamp-2" :title="row.description">{{ row.description }}</p>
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

      <h4 class="chat-fs-12 chat-muted font-semibold mt-4 mb-2">{{ t('chat.policyReads') }}</h4>
      <div
        v-for="row in reads()"
        :key="row.name"
        class="chat-policy-row"
        data-testid="policy-row"
      >
        <div class="flex items-center gap-2 flex-wrap">
          <span class="font-mono chat-fs-12">{{ row.name }}</span>
          <span v-if="row.override" class="badge badge-xs badge-warning" data-testid="policy-override">{{ t('chat.policyCustom') }}</span>
          <span v-if="savingTool === row.name" class="loading loading-spinner loading-xs ml-auto" aria-hidden="true"></span>
        </div>
        <p class="chat-fs-12 chat-muted line-clamp-2" :title="row.description">{{ row.description }}</p>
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
    </template>
  </div>
</template>

<style scoped>
.chat-policy-content { display: flex; flex-direction: column; }
.chat-policy-hint {
  border: 1px solid var(--chat-border);
  border-radius: 8px;
  padding: 8px 12px;
  background: var(--chat-accent-soft);
  color: var(--chat-accent);
}
.chat-policy-error {
  border: 1px solid var(--chat-danger);
  border-radius: 8px;
  padding: 8px 12px;
  background: var(--chat-danger-soft);
  color: var(--chat-danger);
}
.chat-policy-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 8px;
  padding: 12px;
  border: 1px solid var(--chat-border);
  border-radius: 12px;
  background: var(--chat-surface-sunken);
}
</style>
