<script setup lang="ts">
// Executions tab (sidebar IA §4, batch3 task E step 3): this feature's agent pipelines —
// self-contained props-style component (ArchiveTab pattern). Fetches on mount via the
// existing GET /pipelines list, filtered client-side by feature_id (zero backend change;
// _skipProject keeps the filter independent of the global project switcher) and polls
// every 5s while mounted (usePolling's onUnmounted stop rides the shell's tab v-if
// unmount; the shell's :key="fid" remount covers the feature-switch reset). The
// create-pipeline entry emits openCreate upward — the shell keeps routing to
// /implementation/new?feature=<feature key> (ImplementationNew consumes the query on mount).
// Human-key cutover: rows display/navigate by the pipeline key under the page's :pkey.
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { usePolling } from '../../../ui/usePolling'
import { listPipelines } from '../../../api/pipelines'
import { PIPELINE_STAGES, pipelineStageName, stageDotClass } from '../../../ui/pipelineStage'
import StatusBadge from '../../../ui/StatusBadge.vue'
import { pipelineStatusName, pipelineStatusBadgeClass } from '../../../ui/labels'
import { fmtDate } from '../../../ui/format'

const props = defineProps<{ featureId: number | string }>()
const emit = defineEmits<{ openCreate: [] }>()
const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const pkey = computed(() => String(route.params.pkey || ''))
const goPipeline = (p: any) => router.push(`/projects/${pkey.value}/pipelines/${p.key}`)

const execPipelines = ref<any[]>([])
const execLoading = ref(false)
const execError = ref<any>(null)
const execPolling = usePolling(async () => {
  await fetchExecPipelines(true)
})
async function fetchExecPipelines(silent = false) {
  if (!silent) {
    execLoading.value = true
    execError.value = null
  }
  try {
    const { data } = await listPipelines({ _silent: true, _skipProject: true })
    execPipelines.value = (data.pipelines || []).filter((p: any) => p.feature_id === Number(props.featureId))
  } catch (e: any) {
    if (!silent) execError.value = e
  } finally {
    if (!silent) execLoading.value = false
  }
}

onMounted(() => {
  fetchExecPipelines()
  execPolling.start()
})
</script>

<template>
  <!-- Executions tab (sidebar IA §4): this feature's agent pipelines — #id/branch,
       stage dots (daisyUI status), status badge, time; row click → PipelineDetail;
       5s polling while the tab is active (same contract as PipelineDetail) -->
  <div>
    <div v-if="execLoading && !execPipelines.length" class="py-10 text-center">
      <span class="loading loading-spinner loading-md"></span>
    </div>
    <p v-else-if="execError" class="text-sm text-error py-6 text-center">
      {{ t('sysreq.execLoadFailed') }}
      <button class="btn btn-xs btn-ghost text-primary" @click="fetchExecPipelines()">{{ t('sysreq.retry') }}</button>
    </p>
    <template v-else>
      <table class="table table-zebra table-sm">
        <thead>
          <tr>
            <th>{{ t('sysreq.execColPipeline') }}</th>
            <th>{{ t('sysreq.execColStage') }}</th>
            <th>{{ t('sysreq.execColStatus') }}</th>
            <th>{{ t('sysreq.execColTime') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="p in execPipelines"
            :key="p.id"
            class="cursor-pointer hover:bg-base-200"
            tabindex="0"
            :aria-label="t('fd.viewPipeline', { key: p.key })"
            :title="t('fd.viewPipeline', { key: p.key })"
            @click="goPipeline(p)"
            @keydown.enter="goPipeline(p)"
          >
            <td>
              <div class="font-mono text-xs">{{ p.key }}</div>
              <div class="text-xs text-base-content/60 truncate max-w-48" :title="p.branch_name">{{ p.branch_name }}</div>
            </td>
            <td>
              <div class="flex items-center gap-1.5">
                <span
                  v-for="(st, i) in PIPELINE_STAGES"
                  :key="st"
                  class="status"
                  :class="stageDotClass(p, i)"
                  :title="pipelineStageName(st)"
                ></span>
              </div>
            </td>
            <td><StatusBadge size="sm" :name="pipelineStatusName(p.status)" :cls="pipelineStatusBadgeClass(p.status)" /></td>
            <td class="text-xs">{{ fmtDate(p.created_at) }}</td>
          </tr>
        </tbody>
      </table>
      <p v-if="!execPipelines.length" class="text-sm text-base-content/40 py-6 text-center">
        {{ t('sysreq.execEmpty') }}
        <button class="btn btn-xs btn-ghost text-primary" @click="emit('openCreate')">{{ t('sysreq.execNew') }}</button>
      </p>
    </template>
  </div>
</template>
