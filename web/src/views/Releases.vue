<template>
  <div>
    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :highlight-id="highlightId"
      :searchable="{ placeholder: '搜索版本 / 功能', predicate: matchRelease }"
      @retry="reload"
    >
      <template #columns>
        <th>版本</th><th>功能</th><th>状态</th><th>CI Webhook</th><th>创建时间</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td class="font-mono">{{ row.version }}</td>
          <td>{{ row.feature_title }}</td>
          <td><span class="badge badge-sm" :class="releaseStatusBadgeClass(row.status)">{{ releaseStatusName(row.status) }}</span></td>
          <td class="max-w-48 truncate text-xs" :title="row.webhook_status">{{ row.webhook_status }}</td>
          <td class="text-xs">{{ row.created_at }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" @click="preview(row)">查看</button>
            <button
              v-if="row.status === 'draft'"
              class="btn btn-xs btn-ghost text-primary"
              :class="{ 'btn-disabled': !canConfirm }"
              :title="canConfirm ? undefined : deniedText"
              :disabled="busyId === row.id"
              @click="archive(row)"
            ><span v-if="busyId === row.id" class="loading loading-spinner loading-xs"></span>归档</button>
            <button
              class="btn btn-xs btn-ghost"
              :class="{ 'btn-disabled': !canConfirm }"
              :title="canConfirm ? undefined : deniedText"
              :disabled="busyId === row.id"
              @click="resend(row)"
            >重发 Webhook</button>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">还没有发布单——feature 走完 B8 后自动生成</template>
        <template v-else>
          没有匹配的发布单，可能已被删除 <button class="btn btn-xs" @click="keyword = ''">清除搜索</button>
        </template>
      </template>
    </DataTable>

    <AppModal :open="dlg" :title="current?.version || ''" max-w="max-w-2xl" @close="dlg = false">
      <h4 class="font-medium text-sm mt-1">Release Note</h4>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-56 overflow-auto">{{ current?.release_note }}</pre>
      <h4 class="font-medium text-sm mt-3">回滚说明</h4>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-40 overflow-auto">{{ current?.rollback_note }}</pre>
      <div class="modal-action"><button class="btn" @click="dlg = false">关闭</button></div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import { releaseStatusName, releaseStatusBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const auth = useAuth()
// Archive / resend webhook require gate:confirm on the backend
const canConfirm = computed(() => auth.can('gate:confirm'))
const deniedText = rbacDeniedText(['gate:confirm'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const current = ref<any>(null)
const busyId = ref<number | null>(null)

// P1-7 jump context (release entity target page)
const highlightId = ref<number | null>(null)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
})

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/releases', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])

const matchRelease = (row: any, kw: string) =>
  `${row.version} ${row.feature_title || ''}`.toLowerCase().includes(kw.toLowerCase())

function preview(row: any) { current.value = row; dlg.value = true }

// Archive the release (danger confirm: locked read-only, irreversible)
async function archive(row: any) {
  if (!canConfirm.value) return
  const ok = await confirmDialog(
    '归档后发布单将锁定为只读，不能再编辑或重发 Webhook。此操作不可撤销。',
    `归档发布单 ${row.version}？`,
    { tone: 'danger', confirmText: '确认归档' },
  )
  if (!ok) return
  busyId.value = row.id
  try {
    await api.post(`/releases/${row.id}/archive`)
    toast(`发布单 ${row.version} 已归档`, 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busyId.value = null }
}

// Resend webhook (danger confirm: external systems may re-run deployment actions)
async function resend(row: any) {
  if (!canConfirm.value) return
  const ok = await confirmDialog(
    `将向已配置的 CI Webhook 重新推送 ${row.version} 的部署事件，外部系统可能重复执行部署动作。请确认 CI 侧可安全重入。`,
    '重发部署通知？',
    { tone: 'danger', confirmText: '确认重发' },
  )
  if (!ok) return
  busyId.value = row.id
  try {
    await api.post(`/releases/${row.id}/resend-webhook`)
    toast('已触发重发，CI 回调状态稍后更新', 'success')
    setTimeout(reload, 1500) // keep the existing delayed-refresh semantics (waiting for the CI callback to update status)
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busyId.value = null }
}
</script>
