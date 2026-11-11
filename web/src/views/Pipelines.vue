<template>
  <div>
    <!-- 汇总统计（Dashboard.vue 风格 4 卡） -->
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-primary">{{ summary.running }}</div>
          <div class="text-xs text-base-content/60">运行中</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-warning">{{ summary.waiting_review }}</div>
          <div class="text-xs text-base-content/60">等审核</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-error">{{ summary.failed_today }}</div>
          <div class="text-xs text-base-content/60">今日失败</div>
        </div>
      </div>
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-4 text-center">
          <div class="text-2xl font-bold text-primary">{{ summary.done_today }}</div>
          <div class="text-xs text-base-content/60">今日完成</div>
        </div>
      </div>
    </div>

    <!-- E2：useAsyncPage + DataTable（搜索/分页/空态一次到位）；状态过滤走 toolbar -->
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
        <!-- B1：可点行键盘路径 -->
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
            <!-- 阶段进度：4 圆点（完成=success，当前=primary 呼吸，未到=base-300） -->
            <div class="flex items-center gap-1.5">
              <span
                v-for="(s, i) in STAGES"
                :key="s"
                class="w-2 h-2 rounded-full"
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
import { listPipelines, type Pipeline } from '../api/pipelines'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import { pipelineStatusName, pipelineStatusBadgeClass } from '../ui/labels'

const router = useRouter()
const page = ref(1)
const filter = ref('all')

// E2：四态接基座（_silent，失败由 ErrorState 呈现）
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listPipelines()
  return { list: data.pipelines || [], summary: data.summary }
})
const list = computed<Pipeline[]>(() => data.value?.list || [])
const summary = computed(() => data.value?.summary || { running: 0, waiting_review: 0, failed_today: 0, done_today: 0 })

// 阶段顺序与后端 stage 字段口径一致（stage 进入终态后保留，从不清空——
// failed/rejected 停在失败阶段，见 dotClass 终态分支）
const STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const
const STAGE_NAMES: Record<string, string> = { dispatching: '下发', coding: '编码', testing: '测试', reporting: '报告' }

// 前端过滤分组：queued 归入运行中（未结束），paused 归入等审核（等人工恢复）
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

// 阶段圆点着色：先判终态（stage 保留不清空，口径同 PipelineDetail.stageClass）——
// success 全绿；failed/rejected 按最后 stage：完成段绿 + 失败段 error；
// cancelled 只点亮已过段灰置其余；非终态按当前 stage：完成段绿、当前段呼吸。
function dotClass(p: Pipeline, i: number): string {
  const cur = STAGES.indexOf(p.stage as (typeof STAGES)[number])
  if (p.status === 'success') return 'bg-success'
  if (p.status === 'failed' || p.status === 'rejected') {
    if (cur < 0) return 'bg-base-300'
    if (i < cur) return 'bg-success'
    return i === cur ? 'bg-error' : 'bg-base-300'
  }
  if (p.status === 'cancelled') return cur >= 0 && i < cur ? 'bg-success' : 'bg-base-300'
  if (p.stage && cur >= 0) {
    if (i < cur) return 'bg-success'
    if (i === cur) return 'bg-primary animate-pulse'
  }
  return 'bg-base-300'
}
</script>
