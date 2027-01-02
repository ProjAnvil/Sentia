<template>
  <section class="card bg-base-100 shadow-sm">
    <div class="card-body p-4 gap-4">
      <div>
        <h1 class="text-base font-semibold">{{ t('execgov.title') }}</h1>
        <p class="text-xs text-base-content/50">{{ t('execgov.description') }}</p>
      </div>

      <div v-if="loading" class="skeleton h-48 w-full"></div>
      <div v-else-if="error" class="alert alert-error text-sm">{{ error }}</div>
      <template v-else>
        <div v-if="!canWrite" class="alert alert-warning text-sm">{{ t('common.readonlyBanner') }}</div>
        <form class="flex flex-col gap-4" @submit.prevent="save">
          <div class="overflow-x-auto table-card-rows">
            <table class="table table-sm">
              <thead>
                <tr>
                  <th>{{ t('execgov.kind') }}</th>
                  <th>{{ t('execgov.wallClock') }}</th>
                  <th>{{ t('execgov.idleTimeout') }}</th>
                  <th>{{ t('execgov.gracePeriod') }}</th>
                  <th>{{ t('execgov.defaults') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="kind in KINDS" :key="kind">
                  <td class="font-mono text-xs">{{ kind }}</td>
                  <td>
                    <input
                      v-model.number="draft.config.policies[kind].wall_clock_seconds"
                      type="number"
                      min="1"
                      max="172800"
                      class="input input-bordered input-xs w-28"
                      :data-kind="kind"
                      data-field="wall_clock_seconds"
                      :aria-label="`${kind} ${t('execgov.wallClock')}`"
                      :disabled="!canWrite || saving"
                    />
                  </td>
                  <td>
                    <input
                      v-model.number="draft.config.policies[kind].idle_timeout_seconds"
                      type="number"
                      min="0"
                      max="86400"
                      class="input input-bordered input-xs w-28"
                      :data-kind="kind"
                      data-field="idle_timeout_seconds"
                      :aria-label="`${kind} ${t('execgov.idleTimeout')}`"
                      :disabled="!canWrite || saving"
                    />
                  </td>
                  <td>
                    <input
                      v-model.number="draft.config.policies[kind].grace_period_seconds"
                      type="number"
                      min="0"
                      max="300"
                      class="input input-bordered input-xs w-24"
                      :data-kind="kind"
                      data-field="grace_period_seconds"
                      :aria-label="`${kind} ${t('execgov.gracePeriod')}`"
                      :disabled="!canWrite || saving"
                    />
                  </td>
                  <td class="text-xs text-base-content/50 font-mono">
                    {{ defaultLine(kind) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <div class="flex items-center gap-2">
            <button v-if="canWrite" type="submit" class="btn btn-primary btn-sm" :disabled="saving">
              {{ saving ? t('execgov.saving') : t('execgov.save') }}
            </button>
          </div>
        </form>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  getExecGovConfig,
  putExecGovConfig,
  type ExecGovConfig,
  type ExecGovPayload,
  type ExecGovPolicyDTO,
} from '../../api/execgov'
import { errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('matrix:write'))
const loading = ref(true)
const saving = ref(false)
const error = ref('')

const KINDS = [
  'agent.run',
  'perception.run',
  'scv.subprocess',
  'scv.embed',
  'kbcli.query',
  'kbcli.index',
  'kbcli.rebuild',
  'tool.command',
  'tool.test',
] as const

const emptyPolicy = (): ExecGovPolicyDTO => ({
  wall_clock_seconds: 0,
  idle_timeout_seconds: 0,
  grace_period_seconds: 0,
})

const draft = reactive<ExecGovPayload>({
  config: { version: 1, policies: {} },
  defaults: { version: 1, policies: {} },
})

function normalize(payload: ExecGovPayload): ExecGovPayload {
  const policies: Record<string, ExecGovPolicyDTO> = {}
  for (const kind of KINDS) {
    const fallback = payload.defaults.policies[kind] ?? emptyPolicy()
    const current = payload.config.policies[kind]
    policies[kind] = current ? { ...current } : { ...fallback }
  }
  return {
    config: { version: payload.config.version || 1, policies },
    defaults: payload.defaults,
  }
}

function defaultLine(kind: string): string {
  const p = draft.defaults.policies[kind] ?? emptyPolicy()
  return `${p.wall_clock_seconds} / ${p.idle_timeout_seconds} / ${p.grace_period_seconds}`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const payload = normalize(await getExecGovConfig())
    draft.config = payload.config
    draft.defaults = payload.defaults
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canWrite.value || saving.value) return
  saving.value = true
  const config: ExecGovConfig = {
    version: draft.config.version,
    policies: Object.fromEntries(
      KINDS.map((kind) => [kind, { ...draft.config.policies[kind] }]),
    ) as Record<string, ExecGovPolicyDTO>,
  }
  try {
    await putExecGovConfig(config)
    toast(t('execgov.saved'), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
