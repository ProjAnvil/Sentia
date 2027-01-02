<template>
  <div class="card bg-base-100 shadow-sm" data-testid="agent-executor-card">
    <div class="card-body p-4">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('settings.agentExecutor.legend') }}</legend>
        <p class="text-xs text-base-content/50 mb-3">{{ t('settings.agentExecutor.hint') }}</p>

        <div
          v-if="loadError"
          data-testid="agent-executor-load-error"
          class="alert alert-error text-sm mb-3"
          role="alert"
        >{{ loadError }}</div>

        <div class="flex flex-col gap-3">
          <!-- Project scope: show the system default and the resolved effective engine. -->
          <div v-if="scope === 'project'" class="flex flex-col text-sm gap-2">
            <p>
              <span class="opacity-60">{{ t('settings.agentExecutor.systemDefault') }}：</span>
              <span data-testid="agent-executor-system-value">{{ engineLabel(systemValue) }}</span>
            </p>
            <p>
              <span class="opacity-60">{{ t('settings.agentExecutor.effective') }}：</span>
              <span data-testid="agent-executor-effective">{{ engineLabel(effective) }}</span>
              <span
                class="badge badge-sm badge-ghost ml-2"
                data-testid="agent-executor-source"
              >{{ sourceLabel(source) }}</span>
            </p>
          </div>

          <div>
            <label :for="selectId" class="label py-1">
              <span class="label-text">{{ t('settings.agentExecutor.selectLabel') }}</span>
            </label>
            <select
              :id="selectId"
              v-model="selected"
              data-testid="agent-executor-select"
              class="select select-bordered w-full"
              :disabled="!canEdit || loading || saving"
            >
              <option v-if="scope === 'project'" value="">{{ t('settings.agentExecutor.followSystem') }}</option>
              <option v-for="opt in options" :key="opt" :value="opt">{{ engineLabel(opt) }}</option>
            </select>
          </div>

          <p
            v-if="!canEdit"
            data-testid="agent-executor-readonly"
            class="text-xs text-base-content/50"
          >{{ t('settings.agentExecutor.readonlyHint') }}</p>

          <div v-if="canEdit">
            <button
              data-testid="agent-executor-save"
              class="btn btn-primary btn-sm"
              :class="{ loading: saving }"
              :disabled="saving || loading || !dirty"
              :aria-busy="saving ? 'true' : 'false'"
              @click="save"
            >
              <span v-if="saving" class="loading loading-spinner loading-sm" aria-hidden="true"></span>
              {{ t('settings.agentExecutor.save') }}
            </button>
          </div>
        </div>
      </fieldset>
    </div>
  </div>
</template>

<script setup lang="ts">
// AgentExecutorCard: one settings card for the coding executor. System scope
// edits the org-wide default; project scope edits one project's override. The
// server reports can_edit, so the UI never reimplements the RBAC decision.
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import {
  getAgentExecutor,
  putAgentExecutor,
  getProjectAgentExecutor,
  putProjectAgentExecutor,
  type AgentExecutorView,
} from '../../api/agentExecutor'
import { toast } from '../feedback'

const props = defineProps<{
  scope: 'system' | 'project'
  projectId?: number
}>()

const { t } = useI18n()

const selectId = computed(() =>
  props.scope === 'project' ? `agent-executor-project-${props.projectId ?? 0}` : 'agent-executor-system',
)

const options = ref<string[]>(['woca', 'claude'])
const selected = ref('woca')
const baseline = ref('woca')
const systemValue = ref('woca')
const effective = ref('woca')
const source = ref('system')
const canEdit = ref(false)
const loading = ref(false)
const saving = ref(false)
const loadError = ref('')

const dirty = computed(() => selected.value !== baseline.value)

function engineLabel(v: string): string {
  if (v === 'woca') return t('settings.agentExecutor.engineWoca')
  if (v === 'claude') return t('settings.agentExecutor.engineClaude')
  return v || t('settings.agentExecutor.followSystem')
}

function sourceLabel(s: string): string {
  return s === 'project'
    ? t('settings.agentExecutor.sourceProject')
    : t('settings.agentExecutor.sourceSystem')
}

async function load() {
  if (props.scope === 'project' && !(props.projectId && props.projectId > 0)) {
    loadError.value = t('settings.agentExecutor.needProject')
    return
  }
  loading.value = true
  loadError.value = ''
  try {
    const view: AgentExecutorView = props.scope === 'system'
      ? await getAgentExecutor()
      : await getProjectAgentExecutor(props.projectId as number)
    options.value = Array.isArray(view.options) && view.options.length
      ? view.options
      : ['woca', 'claude']
    canEdit.value = view.can_edit === true
    if (props.scope === 'system') {
      selected.value = view.value || 'woca'
      baseline.value = selected.value
      systemValue.value = selected.value
      effective.value = selected.value
      source.value = 'system'
    } else {
      systemValue.value = view.system || 'woca'
      selected.value = view.value || '' // empty = follow the system default
      baseline.value = selected.value
      effective.value = view.effective || systemValue.value
      source.value = view.source || 'system'
    }
  } catch (e) {
    loadError.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canEdit.value || saving.value || loading.value || !dirty.value) return
  if (props.scope === 'project' && !(props.projectId && props.projectId > 0)) return
  saving.value = true
  try {
    if (props.scope === 'system') {
      await putAgentExecutor(selected.value)
    } else {
      await putProjectAgentExecutor(props.projectId as number, selected.value)
    }
    // Re-read so the effective value, source badge and dirty state all come
    // from the server rather than a locally guessed projection.
    await load()
    toast(t('settings.agentExecutor.savedToast'), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

watch(
  () => props.projectId,
  () => { if (props.scope === 'project') void load() },
)
onMounted(() => { void load() })
</script>
