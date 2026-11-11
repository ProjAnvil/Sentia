<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建迭代</button>
    </div>

    <DataTable
      v-model:page="page"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="5"
      :searchable="{ placeholder: '搜索名称', predicate: matchSprint }"
      @retry="reload"
    >
      <template #columns>
        <th>名称</th><th>开始</th><th>结束</th><th>功能数</th><th></th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>
            <button class="link link-hover" :aria-expanded="!!expanded[row.id]" @click="toggle(row)">
              {{ expanded[row.id] ? '▾' : '▸' }} {{ row.name }}
            </button>
          </td>
          <td>{{ fmtDate(row.start_date) }}</td>
          <td>{{ fmtDate(row.end_date) }}</td>
          <td>{{ row.feature_count }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" @click="exportCSV(row)">导出 CSV</button>
            <button class="btn btn-xs btn-ghost text-error" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="del(row)">删除</button>
          </td>
        </tr>
        <tr v-if="expanded[row.id]">
          <td colspan="5">
            <table v-if="(sprintFeatures[row.id] || []).length" class="table table-sm">
              <thead><tr><th>ID</th><th>标题</th><th>状态</th></tr></thead>
              <tbody>
                <tr v-for="f in sprintFeatures[row.id]" :key="f.id">
                  <td>{{ f.id }}</td>
                  <td>{{ f.title }}</td>
                  <td><span class="badge badge-xs" :class="featureStateBadgeClass(f.state)">{{ featureStateName(f.state) }}</span></td>
                </tr>
              </tbody>
            </table>
            <p v-else class="text-xs text-base-content/40">（该迭代下暂无功能）</p>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有迭代——<button class="btn btn-xs btn-ghost text-primary" :class="{ 'btn-disabled': !canWrite }" @click="openCreate">新建迭代</button>
        </template>
        <template v-else>没有匹配的迭代</template>
      </template>
    </DataTable>

    <AppModal :open="dlg" title="新建迭代" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">项目</legend>
          <select v-model="form.project_id" class="select select-bordered w-full">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">名称<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ errors.name }}</p>
        </fieldset>
        <!-- P2-5：原生 date 输入（键盘与本地化免费获得）；end ≥ start 字段级校验 -->
        <div class="grid grid-cols-2 gap-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">开始</legend>
            <input
              v-model="form.start_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.start_date }"
              :aria-invalid="!!errors.start_date"
              :aria-describedby="errors.start_date ? 'err-start_date' : undefined"
            />
            <p v-if="errors.start_date" id="err-start_date" class="text-xs text-error mt-1" role="alert">{{ errors.start_date }}</p>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">结束</legend>
            <input
              v-model="form.end_date" type="date"
              class="input input-bordered w-full"
              :class="{ 'input-error': errors.end_date }"
              :aria-invalid="!!errors.end_date"
              :aria-describedby="errors.end_date ? 'err-end_date' : undefined"
            />
            <p v-if="errors.end_date" id="err-end_date" class="text-xs text-error mt-1" role="alert">{{ errors.end_date }}</p>
          </fieldset>
        </div>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { fmtDate } from '../ui/format'
import { featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const page = ref(1)
const dlg = ref(false)
const saving = ref(false)
const expanded = ref<Record<number, boolean>>({})
const sprintFeatures = ref<Record<number, any[]>>({})

// A3：名称必填；end ≥ start（custom，挂在 end_date 字段）
const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: '请输入名称' }],
    end_date: [
      {
        type: 'custom',
        msg: '结束日期不能早于开始日期',
        check: (_v: string, f: any) => !f.start_date || !f.end_date || f.end_date >= f.start_date,
      },
    ],
  },
  { project_id: null as number | null, name: '', start_date: '', end_date: '' },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: p }] = await Promise.all([
    api.get('/sprints', { _silent: true }),
    api.get('/projects', { _silent: true }),
  ])
  return { list: l || [], projects: p }
})
const list = computed(() => data.value?.list || [])
const projects = computed(() => data.value?.projects || [])

const matchSprint = (row: any, kw: string) => `${row.name}`.toLowerCase().includes(kw.toLowerCase())

async function toggle(row: any) {
  expanded.value[row.id] = !expanded.value[row.id]
  if (expanded.value[row.id] && !sprintFeatures.value[row.id]) {
    try {
      const { data } = await api.get('/features', { params: { sprint_id: row.id } })
      sprintFeatures.value[row.id] = data
    } catch (e) { toast(errMsg(e), 'error') }
  }
}
async function exportCSV(row: any) {
  const { data } = await api.get('/features', { params: { sprint_id: row.id } })
  const rows = [['id', 'title', 'state', 'project_name']]
  for (const f of data) rows.push([f.id, `"${String(f.title || '').replace(/"/g, '""')}"`, f.state, f.project_name || ''])
  const csv = '﻿' + rows.map(r => r.join(',')).join('\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `sprint-${row.id}-${row.name}.csv`
  a.click()
}
function openCreate() {
  if (!canWrite.value) return
  reset({ project_id: projects.value[0]?.id ?? null })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/sprints', form)
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
async function del(row: any) {
  if (!canWrite.value) return
  if (!(await confirmDialog(`删除迭代 ${row.name}？`))) return
  try {
    await api.delete(`/sprints/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>
