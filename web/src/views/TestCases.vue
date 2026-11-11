<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建用例</button>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :highlight-id="highlightId"
      :searchable="{ placeholder: '搜索标题 / 关联功能', predicate: matchCase }"
      @retry="reload"
    >
      <template #columns>
        <th>标题</th><th>关联需求</th><th>结果</th><th>执行环境</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td>{{ row.title }}</td>
          <td class="max-w-44 truncate">{{ row.requirement_title }}</td>
          <td><span class="badge badge-sm" :class="testResultBadgeClass(row.result)">{{ testResultName(row.result) }}</span></td>
          <td class="max-w-56 truncate text-xs" :title="row.env_runtime">{{ row.env_runtime }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openEdit(row)">编辑</button>
            <button class="btn btn-xs btn-ghost text-success" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="setResult(row, 'pass')">通过</button>
            <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="setResult(row, 'fail')">失败</button>
            <!-- Inline actions "always 2 + more▾" (P2-8): delete goes into the dropdown -->
            <div v-if="canWrite" class="dropdown dropdown-end inline-block">
              <button class="btn btn-xs btn-ghost" tabindex="0" aria-label="更多操作">更多 ▾</button>
              <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-10 p-1 shadow border border-base-200 min-w-28">
                <li class="menu-title text-xs">操作</li>
                <li><button class="text-error" style="min-height: 36px" @click="del(row)">删除</button></li>
              </ul>
            </div>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有测试用例——workflow B6 会自动生成，也可 <button class="btn btn-xs btn-ghost text-primary" @click="openCreate">新建用例</button>
        </template>
        <template v-else>
          没有匹配的用例，可能已被删除 <button class="btn btn-xs" @click="keyword = ''">清除搜索</button>
        </template>
      </template>
    </DataTable>

    <!-- C2: create/edit share TestCaseDialog (required feature dropdown, kills the feature_id:1 hardcode) -->
    <TestCaseDialog :open="dlg" :case-id="editId" @close="dlg = false" @saved="onSaved" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import TestCaseDialog from '../ui/TestCaseDialog.vue'
import { testResultName, testResultBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const canWrite = computed(() => auth.can('testcase:write'))
const deniedText = rbacDeniedText(['testcase:write'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const editId = ref<number | null>(null)

// P1-7 jump context: ?focus={id}&keyword={title} locates the row (replace drops the query after consumption)
const highlightId = ref<number | null>(null)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
})

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/test-cases', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])

const matchCase = (row: any, kw: string) =>
  `${row.title} ${row.requirement_title || ''}`.toLowerCase().includes(kw.toLowerCase())

function openCreate() {
  if (!canWrite.value) return
  editId.value = null
  dlg.value = true
}
function openEdit(row: any) {
  if (!canWrite.value) return
  editId.value = row.id
  dlg.value = true
}
function onSaved() {
  dlg.value = false
  reload()
}
async function setResult(row: any, result: string) {
  if (!canWrite.value) return
  try {
    await api.put(`/test-cases/${row.id}`, { ...row, result })
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  if (!(await confirmDialog(`删除用例 ${row.title}？`))) return
  try {
    await api.delete(`/test-cases/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>
