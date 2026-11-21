<script setup lang="ts">
// Implementation page (/implementation, dev module, 2026-11-19): the system requirements
// assigned to me — spec/plan units ready for agent dispatch. Row = system requirement
// (feature · repo · title · latest spec vN status · assignee · latest pipeline status);
// one-click start-implementation opens the dispatch confirm modal (branch + executor) and posts the
// existing /pipelines endpoint. Visibility is server-enforced (ordinary roles only see
// their own assignments; architect/admin see all).
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import { usePolling } from '../ui/usePolling'
import { toast } from '../ui/feedback'
import { fmtDate } from '../ui/format'
import { runStatusBadgeClass } from '../ui/labels'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import AppModal from '../ui/AppModal.vue'
import UserAvatar from '../ui/UserAvatar.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import { executors as fetchExecutors } from '../api/pipelines'
import { pipelineUrl } from '../ui/entityKeys'

const { t } = useI18n()
const router = useRouter()
async function goPipeline(id: number) {
  const url = await pipelineUrl(id)
  if (url) router.push(url)
}
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/implementation', { _silent: true })
  return (data || []) as any[]
})
const rows = computed(() => data.value || [])

// 10s silent poll ONLY while something is in flight (idle pages stop polling entirely)
const hasActive = computed(() => rows.value.some((r) => ['queued', 'dispatching', 'coding', 'testing', 'reporting'].includes(r.latest_pipeline_status)))
const polling = usePolling(() => reload(), { interval: 10000 })
watch(hasActive, (v) => (v ? polling.start() : polling.stop()), { immediate: true })

// ---------- dispatch modal ----------
const target = ref<any>(null)
const branch = ref('')
const executor = ref('')
const executors = ref<any[]>([])
const busy = ref(false)

async function openStart(row: any) {
  target.value = row
  branch.value = `feat/${row.feature_key}-sr${row.id}`
  busy.value = false
  if (!executors.value.length) {
    try {
      const { data } = await fetchExecutors()
      executors.value = (data || []).filter((e: any) => e.available)
      if (executors.value.length && !executor.value) executor.value = executors.value[0].name
    } catch { /* modal shows the no-executor copy */ }
  }
}

async function confirmStart() {
  const row = target.value
  if (!row || !executor.value) return
  busy.value = true
  try {
    await api.post('/pipelines', {
      feature_id: row.feature_id,
      repo_id: row.repo_id,
      system_requirement_id: row.id,
      base_branch: branch.value,
      executor: executor.value,
    })
    toast(t('impl.dispatchedToast', { shard: row.title }), 'success')
    target.value = null
    await reload()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busy.value = false }
}

const pipelineBadge = (st: string) => {
  if (!st) return { cls: 'badge-ghost', text: t('impl.noPipeline') }
  if (['queued', 'dispatching', 'coding', 'testing', 'reporting'].includes(st)) return { cls: 'badge-warning', text: t('impl.pipelineRunning') }
  if (st === 'waiting_review') return { cls: 'badge-info', text: t('impl.pipelineReview') }
  if (st === 'success') return { cls: 'badge-success', text: t('impl.pipelineSuccess') }
  if (st === 'paused') return { cls: 'badge-info', text: t('impl.pipelinePaused') }
  return { cls: 'badge-error', text: t('impl.pipelineFailed') }
}
const rowBusy = (r: any) => ['queued', 'dispatching', 'coding', 'testing', 'reporting'].includes(r.latest_pipeline_status)
</script>

<template>
  <div>
    <!-- Role hint: ordinary roles see only their own shards (architect/admin see all) -->
    <div v-if="rows.length" class="alert alert-info alert-soft text-sm py-2 px-3 mb-3" data-testid="vis-filtered-hint">
      {{ t('impl.scopeHint') }}
    </div>

    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <template v-else-if="rows.length">
      <div v-for="r in rows" :key="r.id" class="card bg-base-100 shadow-sm mb-3" :data-testid="`impl-row-${r.id}`">
        <div class="card-body p-4">
          <div class="flex items-center gap-2 flex-wrap text-sm">
            <span class="font-medium">{{ r.title }}</span>
            <KeyBadge size="xs">{{ r.feature_key }}</KeyBadge>
            <span class="text-xs text-base-content/50 truncate max-w-48">{{ r.feature_title }}</span>
            <span class="badge badge-xs badge-outline">{{ r.repo_name }}</span>
            <!-- Latest spec version + doc status (docs-unification 2026-11-20 row shape):
                 latest_version (0 = none) / latest_status ('' | reviewing | final) -->
            <KeyBadge v-if="r.latest_version > 0" size="xs">v{{ r.latest_version }}</KeyBadge>
            <span
              v-if="r.latest_status"
              class="badge badge-xs"
              :class="r.latest_status === 'final' ? 'badge-success' : 'badge-warning'"
            >{{ r.latest_status === 'final' ? t('docs.statusFinal') : t('docs.statusReviewing') }}</span>
            <span v-else class="badge badge-xs badge-ghost" :title="t('docs.statusNone')">{{ t('docs.statusNone') }}</span>
            <span v-if="r.assignee" class="inline-flex items-center gap-1">
              <UserAvatar :name="r.assignee" size="xs" anonymous />
              <span class="text-xs">{{ r.assignee }}</span>
            </span>
            <span class="badge badge-xs" :class="pipelineBadge(r.latest_pipeline_status).cls">
              <span v-if="rowBusy(r)" class="loading loading-spinner loading-xs mr-1"></span>{{ pipelineBadge(r.latest_pipeline_status).text }}
            </span>
            <span class="text-xs text-base-content/50 ms-auto">{{ fmtDate(r.updated_at || r.key) }}</span>
            <button
              v-if="rowBusy(r) && r.latest_pipeline_id"
              class="btn btn-primary btn-sm"
              :data-testid="`impl-start-${r.id}`"
              @click="void goPipeline(r.latest_pipeline_id)"
            >{{ t('impl.viewPipeline') }}</button>
            <button v-else class="btn btn-primary btn-sm" :data-testid="`impl-start-${r.id}`" @click="openStart(r)">
              {{ t('impl.start') }}
            </button>
          </div>
        </div>
      </div>
    </template>

    <div v-else class="card bg-base-100 shadow-sm">
      <div class="card-body p-6 text-sm text-base-content/50 text-center">
        {{ t('impl.emptyGuide') }}
        <router-link class="btn btn-xs btn-ghost text-primary" to="/workflows">{{ t('impl.goWorkflows') }}</router-link>
      </div>
    </div>

    <!-- Dispatch confirm: branch + executor (the existing /pipelines contract) -->
    <AppModal :open="!!target" :title="t('impl.startTitle', { shard: target?.title || '' })" @close="target = null">
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('impl.branchLegend') }}</legend>
        <input v-model="branch" class="input input-bordered w-full font-mono text-xs" data-testid="impl-branch">
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('impl.executorLegend') }}</legend>
        <div v-if="executors.length">
          <select v-model="executor" class="select select-bordered w-full" data-testid="impl-executor">
            <option v-for="e in executors" :key="e.name" :value="e.name">{{ e.name }}</option>
          </select>
        </div>
        <p v-else class="text-xs text-warning">{{ t('impl.noExecutor') }}</p>
      </fieldset>
      <div class="modal-action">
        <button class="btn" @click="target = null">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="!executor || busy" data-testid="impl-confirm" @click="confirmStart">
          <span v-if="busy" class="loading loading-spinner loading-sm"></span>{{ t('impl.start') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>
