<template>
  <div>
    <!-- E5：keyset 渐进加载——「加载更早的记录」（追加批次 unshift，筛选心智不变） -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <button
        class="btn btn-outline btn-sm"
        :disabled="loadingOlder || reachedEnd || loading"
        @click="loadOlder"
      >
        <span v-if="loadingOlder" class="loading loading-spinner loading-sm"></span>
        {{ reachedEnd ? '已加载全部记录' : loadingOlder ? '加载中…' : '加载更早的记录' }}
      </button>
      <span class="text-xs text-base-content/40">筛选作用于已加载的 {{ combined.length }} 条</span>
    </div>

    <!-- 客户端筛选栏（作用于已加载记录；无网络请求，无需防抖） -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">操作人</span>
        <select v-model="fUser" class="select select-bordered select-sm w-36">
          <option value="">全部</option>
          <option v-for="u in userOptions" :key="u" :value="u">{{ u }}</option>
        </select>
      </label>
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">动作类型</span>
        <select v-model="fAction" class="select select-bordered select-sm w-40">
          <option value="">全部</option>
          <option v-for="a in actionOptions" :key="a" :value="a">{{ a }}</option>
        </select>
      </label>
      <label class="flex items-center gap-1">
        <span class="text-xs text-base-content/60">时间范围</span>
        <select v-model="fRange" class="select select-bordered select-sm w-32">
          <option value="all">全部</option>
          <option value="today">今天</option>
          <option value="7d">近 7 天</option>
          <option value="30d">近 30 天</option>
        </select>
      </label>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="filtered"
      :loading="loading"
      :error="error"
      :columns="7"
      size="sm"
      :page-size="50"
      :searchable="{ placeholder: '搜索动作 / 详情 / 物料', predicate: matchAudit }"
      @retry="reloadAll"
    >
      <template #columns>
        <th>ID</th><th>时间</th><th>操作人</th><th>动作</th><th>物料类型</th><th>物料 ID</th><th>详情</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>{{ row.id }}</td>
          <td class="text-xs whitespace-nowrap">{{ row.ts }}</td>
          <td>{{ row.user_name }}</td>
          <td><code class="text-xs">{{ row.action }}</code></td>
          <td>{{ row.entity_type }}</td>
          <td>{{ row.entity_id }}</td>
          <td class="max-w-md truncate text-xs" :title="row.detail">{{ row.detail }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">暂无审计记录</template>
        <span v-else class="inline-flex items-center gap-2">
          没有符合当前筛选条件的记录
          <button class="btn btn-xs" @click="clearFilters">清除筛选</button>
        </span>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'

// E5：data 保持首拉 300 条；older 为 keyset 追加批次（unshift 到展示列表头部）。
// before_id 始终取「当前列表最小 id」（含 older）。
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/audit', { _silent: true })
  return data || []
})
const older = ref<any[]>([])
const loadingOlder = ref(false)
const reachedEnd = ref(false)

const combined = computed<any[]>(() => [...older.value, ...(data.value || [])])

async function reloadAll() {
  older.value = []
  reachedEnd.value = false
  await reload()
}

async function loadOlder() {
  if (loadingOlder.value || reachedEnd.value || loading.value) return
  const before = combined.value.reduce((min, r) => (r.id < min ? r.id : min), Infinity)
  if (!Number.isFinite(before)) return
  loadingOlder.value = true
  try {
    const { data: batch } = await api.get('/audit', { params: { before_id: before }, _silent: true })
    const rows: any[] = batch || []
    if (!rows.length) {
      reachedEnd.value = true
      return
    }
    // id 去重断言：同屏连点不产生重复行
    const seen = new Set(combined.value.map((r) => r.id))
    older.value = [...rows.filter((r) => !seen.has(r.id)), ...older.value]
    if (rows.length < 300) reachedEnd.value = true
  } catch (e) {
    // errMsg（错误码规格 §5.1）：_silent 请求拦截器不 toast，此处走 errText
    // 回退链（err.<CODE> 词条 → 后端英文原文 → axios message → 通用文案）。
    toast(errMsg(e), 'error')
  } finally {
    loadingOlder.value = false
  }
}

const page = ref(1)
const keyword = ref('')
const fUser = ref('')
const fAction = ref('')
const fRange = ref('all')

const userOptions = computed(() => [...new Set(combined.value.map((r) => r.user_name).filter(Boolean))].sort())
const actionOptions = computed(() => [...new Set(combined.value.map((r) => r.action).filter(Boolean))].sort())

function inRange(ts: string): boolean {
  if (fRange.value === 'all') return true
  const t = new Date(ts).getTime()
  if (Number.isNaN(t)) return true // 解析失败保守放行，避免整表消失
  const now = new Date()
  if (fRange.value === 'today') {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
    return t >= d
  }
  const days = fRange.value === '7d' ? 7 : 30
  return t >= now.getTime() - days * 86400000
}

const filtered = computed(() =>
  combined.value.filter(
    (r) =>
      (!fUser.value || r.user_name === fUser.value) &&
      (!fAction.value || r.action === fAction.value) &&
      inRange(r.ts),
  ),
)

// 任一筛选变化 → 立即回到第 1 页（清除筛选不重置已加载数据）
watch([fUser, fAction, fRange], () => (page.value = 1))

// 清除筛选：一键重置筛选与搜索，回到第 1 页全量
function clearFilters() {
  fUser.value = ''
  fAction.value = ''
  fRange.value = 'all'
  keyword.value = ''
  page.value = 1
}

const matchAudit = (row: any, kw: string) =>
  `${row.action} ${row.detail || ''} ${row.entity_type} ${row.entity_id}`.toLowerCase().includes(kw.toLowerCase())
</script>
