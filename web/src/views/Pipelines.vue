<template>
  <div>
    <!-- Summary stats (same stats cards as Dashboard.vue) -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
      <div class="stat bg-base-100 shadow-sm place-items-center">
        <div class="stat-title text-xs">{{ t('stats.running') }}</div>
        <div class="stat-value text-2xl text-primary">{{ summary.running }}</div>
      </div>
      <div class="stat bg-base-100 shadow-sm place-items-center">
        <div class="stat-title text-xs">{{ t('stats.waitingReview') }}</div>
        <div class="stat-value text-2xl text-warning">{{ summary.waiting_review }}</div>
      </div>
      <div class="stat bg-base-100 shadow-sm place-items-center">
        <div class="stat-title text-xs">{{ t('stats.failedToday') }}</div>
        <div class="stat-value text-2xl text-error">{{ summary.failed_today }}</div>
      </div>
      <div class="stat bg-base-100 shadow-sm place-items-center">
        <div class="stat-title text-xs">{{ t('stats.doneToday') }}</div>
        <div class="stat-value text-2xl text-primary">{{ summary.done_today }}</div>
      </div>
    </div>

    <!-- E2: useAsyncPage + DataTable (search/pagination/empty state in one go); status filtering via the toolbar -->
    <DataTable
      v-model:page="page"
      class="mt-4"
      :rows="filtered"
      :loading="loading"
      :error="error"
      :columns="5"
      :searchable="{ placeholder: '搜索分支 / Feature / 状态', predicate: matchPipe }"
      @retry="reload"
    >
      <template #toolbar>
        <div class="flex gap-2">
          <select v-model="filter" class="select select-bordered select-sm w-36" aria-label="状态过滤">
            <option value="all">全部状态</option>
            <option value="running">运行中</option>
            <option value="review">等审核</option>
            <option value="done">已结束</option>
          </select>
          <button class="btn btn-primary btn-sm" @click="router.push('/pipelines/new')">新建流水线</button>
        </div>
      </template>
      <template #columns>
        <th>流水线</th><th>Feature</th><th>阶段进度</th><th>Repo</th><th>状态</th>
      </template>
      <template #row="{ row }">
        <!-- B1: keyboard path for clickable rows -->
        <tr
          class="cursor-pointer hover:bg-base-200"
          tabindex="0"
          :aria-label="`查看流水线 #${row.id}`"
          :title="`查看流水线 #${row.id}`"
          @click="router.push(`/pipelines/${row.id}`)"
          @keydown.enter="router.push(`/pipelines/${row.id}`)"
        >
          <td>
            <div class="font-mono text-xs">#{{ row.id }}</div>
            <div class="text-xs text-base-content/60 truncate max-w-48" :title="row.branch_name">{{ row.branch_name }}</div>
          </td>
          <td><span class="badge badge-ghost badge-sm">Feature #{{ row.feature_id }}</span></td>
          <td>
            <!-- Stage progress: 4-dot status components (completed=success, current=primary pulsing, unreached=default base color) -->
            <div class="flex items-center gap-1.5">
              <span
                v-for="(s, i) in STAGES"
                :key="s"
                class="status"
                :class="dotClass(row, i)"
                :title="STAGE_NAMES[s]"
              ></span>
            </div>
          </td>
          <td><span class="text-xs">{{ row.repo_name || `Repo #${row.repo_id}` }}</span></td>
          <td><span class="badge badge-sm" :class="pipelineStatusBadgeClass(row.status)">{{ pipelineStatusName(row.status) }}</span></td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有执行流水线——执行流水线把功能的定稿 spec 派发给 Agent，自动完成编码、测试与报告，再人工审核合入。
          <button class="btn btn-xs btn-ghost text-primary" @click="router.push('/pipelines/new')">新建流水线</button>
        </template>
        <template v-else>当前过滤条件下没有流水线</template>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { listPipelines, type Pipeline } from '../api/pipelines'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import { pipelineStatusName, pipelineStatusBadgeClass } from '../ui/labels'

const router = useRouter()
const { t } = useI18n()
const page = ref(1)
const filter = ref('all')

// E2: four states on the base (_silent; failures render via ErrorState)
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listPipelines()
  return { list: data.pipelines || [], summary: data.summary }
})
const list = computed<Pipeline[]>(() => data.value?.list || [])
const summary = computed(() => data.value?.summary || { running: 0, waiting_review: 0, failed_today: 0, done_today: 0 })

// Stage order matches the backend stage field semantics (stage is kept after entering a terminal state, never cleared —
// failed/rejected stops at the failed stage; see dotClass's terminal branches)
const STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const
const STAGE_NAMES: Record<string, string> = { dispatching: '下发', coding: '编码', testing: '测试', reporting: '报告' }

// Frontend filter groups: queued goes under running (not finished); paused under awaiting review (awaiting manual resume)
const RUNNING_STATUSES = ['queued', 'dispatching', 'coding', 'testing', 'reporting']
const REVIEW_STATUSES = ['waiting_review', 'paused']
const DONE_STATUSES = ['success', 'failed', 'cancelled', 'rejected']

const filtered = computed(() => {
  if (filter.value === 'running') return list.value.filter((p) => RUNNING_STATUSES.includes(p.status))
  if (filter.value === 'review') return list.value.filter((p) => REVIEW_STATUSES.includes(p.status))
  if (filter.value === 'done') return list.value.filter((p) => DONE_STATUSES.includes(p.status))
  return list.value
})

const matchPipe = (row: any, kw: string) =>
  `${row.branch_name || ''} Feature #${row.feature_id} ${pipelineStatusName(row.status)}`.toLowerCase().includes(kw.toLowerCase())

// Stage dot coloring: check terminal states first (stage kept, not cleared; same basis as PipelineDetail.stageClass) —
// success all green; failed/rejected by last stage: completed segments green + failed segment error;
// cancelled lights only passed segments and grays the rest; non-terminal by current stage: completed segments green, current segment pulsing.
// daisyUI status component modifier classes: empty string = default base color (unreached/grayed segments)
function dotClass(p: Pipeline, i: number): string {
  const cur = STAGES.indexOf(p.stage as (typeof STAGES)[number])
  if (p.status === 'success') return 'status-success'
  if (p.status === 'failed' || p.status === 'rejected') {
    if (cur < 0) return ''
    if (i < cur) return 'status-success'
    return i === cur ? 'status-error' : ''
  }
  if (p.status === 'cancelled') return cur >= 0 && i < cur ? 'status-success' : ''
  if (p.stage && cur >= 0) {
    if (i < cur) return 'status-success'
    if (i === cur) return 'status-primary animate-pulse'
  }
  return ''
}
</script>
