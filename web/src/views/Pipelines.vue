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

    <!-- 工具条：状态过滤 + 新建 -->
    <div class="flex gap-2 mb-3 mt-4 items-center flex-wrap">
      <select v-model="filter" class="select select-bordered select-sm w-36">
        <option value="all">全部状态</option>
        <option value="running">运行中</option>
        <option value="review">等审核</option>
        <option value="done">已结束</option>
      </select>
      <span v-if="loading" class="btn btn-sm btn-ghost pointer-events-none"><span class="loading loading-spinner loading-xs"></span></span>
      <div class="flex-1"></div>
      <button class="btn btn-primary btn-sm" @click="router.push('/pipelines/new')">新建流水线</button>
    </div>

    <!-- 空态（APIs.vue 风格引导卡） -->
    <div v-if="!loading && !list.length" class="card bg-base-100 shadow-sm py-16 text-center">
      <h3 class="font-bold text-lg mb-2">还没有执行流水线</h3>
      <p class="text-sm text-base-content/60 mb-4">执行流水线把功能的定稿 spec 派发给 Agent，自动完成编码、测试与报告，再人工审核合入。先从「新建流水线」开始。</p>
      <button class="btn btn-primary btn-sm" @click="router.push('/pipelines/new')">新建流水线</button>
    </div>

    <!-- 流水线表格 -->
    <div v-else-if="!loading" class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead>
          <tr><th>流水线</th><th>Feature</th><th>阶段进度</th><th>Repo</th><th>状态</th></tr>
        </thead>
        <tbody>
          <tr
            v-for="p in filtered"
            :key="p.id"
            class="cursor-pointer hover:bg-base-200"
            :title="`查看流水线 #${p.id}`"
            @click="router.push(`/pipelines/${p.id}`)"
          >
            <td>
              <div class="font-mono text-xs">#{{ p.id }}</div>
              <div class="text-xs text-base-content/60 truncate max-w-48" :title="p.branch_name">{{ p.branch_name }}</div>
            </td>
            <td><span class="badge badge-ghost badge-sm">Feature #{{ p.feature_id }}</span></td>
            <td>
              <!-- 阶段进度：4 圆点（完成=success，当前=primary 呼吸，未到=base-300） -->
              <div class="flex items-center gap-1.5">
                <span
                  v-for="(s, i) in STAGES"
                  :key="s"
                  class="w-2 h-2 rounded-full"
                  :class="dotClass(p, i)"
                  :title="STAGE_NAMES[s]"
                ></span>
              </div>
            </td>
            <td><span class="text-xs">Repo #{{ p.repo_id }}</span></td>
            <td><span class="badge badge-sm" :class="statusClass(p.status)">{{ statusName(p.status) }}</span></td>
          </tr>
          <tr v-if="!filtered.length">
            <td colspan="5" class="text-center text-sm text-base-content/40 py-8">当前过滤条件下没有流水线</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { listPipelines, type Pipeline } from '../api/pipelines'

const router = useRouter()

const list = ref<Pipeline[]>([])
const summary = ref<{ running: number; waiting_review: number; failed_today: number; done_today: number }>({
  running: 0, waiting_review: 0, failed_today: 0, done_today: 0,
})
const loading = ref(false)
const filter = ref('all')

// 阶段顺序与后端 stage 字段口径一致（stage 进入终态后保留，从不清空——
// failed/rejected 停在失败阶段，见 dotClass 终态分支）
const STAGES = ['dispatching', 'coding', 'testing', 'reporting'] as const
const STAGE_NAMES: Record<string, string> = { dispatching: '下发', coding: '编码', testing: '测试', reporting: '报告' }

// 状态 → 徽标（权威映射：运行态四值合并为「运行中」）
const STATUS: Record<string, { cls: string; name: string }> = {
  dispatching: { cls: 'badge-info', name: '运行中' },
  coding: { cls: 'badge-info', name: '运行中' },
  testing: { cls: 'badge-info', name: '运行中' },
  reporting: { cls: 'badge-info', name: '运行中' },
  queued: { cls: 'badge-ghost', name: '排队中' },
  waiting_review: { cls: 'badge-warning', name: '等审核' },
  paused: { cls: 'badge-warning', name: '已暂停' },
  success: { cls: 'badge-success', name: '成功' },
  failed: { cls: 'badge-error', name: '失败' },
  cancelled: { cls: 'badge-error', name: '已取消' },
  rejected: { cls: 'badge-error', name: '已驳回' },
}
const statusClass = (s: string) => STATUS[s]?.cls || 'badge-ghost'
const statusName = (s: string) => STATUS[s]?.name || s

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

async function load() {
  loading.value = true
  try {
    const { data } = await listPipelines()
    list.value = data.pipelines || []
    if (data.summary) summary.value = data.summary
  } catch {
    // 错误提示由 http 拦截器统一 toast
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
