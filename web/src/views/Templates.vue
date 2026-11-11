<template>
  <div>
    <div class="flex justify-end mb-3">
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建模板</button>
    </div>

    <DataTable
      v-model:page="page"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="7"
      :searchable="{ placeholder: '搜索名称 / 类型', predicate: matchTemplate }"
      @retry="reload"
    >
      <template #columns>
        <th>名称</th><th>类型</th><th>版本</th><th>默认</th><th>灰度</th><th>创建时间</th><th></th>
      </template>
      <template #row="{ row }">
        <tr>
          <td>{{ row.name }}</td>
          <td><span class="badge badge-xs badge-ghost">{{ tplKindName(row.kind) }}</span></td>
          <td>v{{ row.version }}</td>
          <td><span v-if="row.is_default" class="badge badge-xs badge-success">默认</span></td>
          <td>
            <span v-if="row.rollout === 0" class="badge badge-xs badge-error">停用</span>
            <span v-else-if="row.rollout < 100" class="badge badge-xs badge-warning">{{ row.rollout }}%</span>
            <span v-else class="text-xs text-base-content/50">100%</span>
          </td>
          <td class="text-xs">{{ row.created_at }}</td>
          <td class="text-right whitespace-nowrap">
            <!-- E4: edit entry (GET backfill → PUT; content changes produce a new version) -->
            <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="openEdit(row)">编辑</button>
            <button class="btn btn-xs btn-ghost" @click="preview(row)">预览</button>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有模板——B 链生成依赖默认模板，<button class="btn btn-xs btn-ghost text-primary" @click="openCreate">新建模板</button>
        </template>
        <template v-else>没有匹配的模板</template>
      </template>
    </DataTable>

    <!-- Create / edit (AppModal + useForm; type locked in edit mode + versioning warning) -->
    <AppModal :open="dlg" :title="form.id ? `编辑模板 · ${form.name}` : '新建模板'" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <div class="grid grid-cols-2 gap-3">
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
          <fieldset class="fieldset">
            <legend class="fieldset-legend">类型</legend>
            <!-- Locked in edit mode (a historical version's kind is immutable) -->
            <select v-if="!form.id" v-model="form.kind" class="select select-bordered w-full">
              <option value="spec">spec</option><option value="plan">plan</option>
              <option value="testcase">testcase</option><option value="release">release</option>
            </select>
            <p v-else class="text-sm py-2">{{ tplKindName(form.kind) }}<span class="text-xs text-base-content/40 ml-1">（不可更改）</span></p>
          </fieldset>
        </div>
        <label class="label cursor-pointer justify-start gap-2">
          <input v-model="form.is_default" type="checkbox" class="checkbox checkbox-sm" />
          <span class="label-text">设为默认</span>
        </label>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">灰度比例（0=停用，100=全量）</legend>
          <input
            v-model.number="form.rollout"
            type="number" min="0" max="100"
            class="input input-bordered w-32"
            :class="{ 'input-error': errors.rollout }"
            :aria-invalid="!!errors.rollout"
            :aria-describedby="errors.rollout ? 'err-rollout' : undefined"
          />
          <p v-if="errors.rollout" id="err-rollout" class="text-xs text-error mt-1" role="alert">{{ errors.rollout }}</p>
        </fieldset>
        <!-- E4 versioning warning area (above the content textarea) -->
        <div v-if="form.id" class="rounded-lg bg-warning/10 border border-warning/30 p-2 text-xs text-warning leading-relaxed">
          修改内容保存后将生成新版本 v{{ (form.version || 1) + 1 }}，历史版本不可修改；仅调整默认 / 灰度不会升版本。
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">内容（支持 {'{{变量}}'} 占位符）<span class="text-error" aria-hidden="true">*</span></legend>
          <textarea
            v-model="form.content"
            class="textarea textarea-bordered w-full font-mono text-xs" rows="10"
            :class="{ 'textarea-error': errors.content }"
            :aria-invalid="!!errors.content"
            :aria-describedby="errors.content ? 'err-content' : undefined"
          ></textarea>
          <p v-if="errors.content" id="err-content" class="text-xs text-error mt-1" role="alert">{{ errors.content }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <AppModal :open="pvDlg" title="模板预览" max-w="max-w-2xl" @close="pvDlg = false">
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[60vh] overflow-auto">{{ pv }}</pre>
      <div class="modal-action"><button class="btn" @click="pvDlg = false">关闭</button></div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { tplKindName, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const page = ref(1)
const dlg = ref(false)
const pvDlg = ref(false)
const pv = ref('')
const saving = ref(false)
// Pre-edit snapshot (decides "content changed → new version" vs "metadata only")
const original = ref<any>(null)

const { form, errors, run, reset } = useForm(
  {
    name: [{ type: 'required', msg: '请输入名称' }],
    content: [{ type: 'required', msg: '请输入内容' }],
    rollout: [
      { type: 'min', value: 0, msg: '灰度不能小于 0' },
      { type: 'max', value: 100, msg: '灰度不能大于 100' },
    ],
  },
  { id: null as number | null, version: 0, name: '', kind: 'spec', content: '', is_default: false, rollout: 100 },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/templates', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])

const matchTemplate = (row: any, kw: string) =>
  `${row.name} ${row.kind}`.toLowerCase().includes(kw.toLowerCase())

function openCreate() {
  if (!canWrite.value) return
  original.value = null
  reset({ id: null, version: 0, name: '', kind: 'spec', content: '', is_default: false, rollout: 100 })
  dlg.value = true
}

// E4: GET /templates/:id backfill → PUT /templates/:id (content changes produce a new version)
async function openEdit(row: any) {
  if (!canWrite.value) return
  try {
    const { data } = await api.get(`/templates/${row.id}`)
    original.value = data
    reset({
      id: data.id, version: data.version, name: data.name, kind: data.kind,
      content: data.content, is_default: !!data.is_default, rollout: data.rollout ?? 100,
    })
    dlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}

async function save() {
  await run(async () => {
    saving.value = true
    try {
      if (form.id) {
        const { data } = await api.put(`/templates/${form.id}`, {
          name: form.name,
          content: form.content,
          is_default: !!form.is_default,
          rollout: form.rollout,
        })
        // Save toast distinguishes "new version / metadata only" (E4)
        if (data.version > (original.value?.version || 0)) {
          toast(`模板 ${data.name} 已保存为新版本 v${data.version}`, 'success')
        } else {
          toast(`模板设置已更新（版本不变 v${data.version}）`, 'success')
        }
      } else {
        await api.post('/templates', { ...form })
        toast('模板已创建', 'success')
      }
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
function preview(row: any) { pv.value = row.content; pvDlg.value = true }
</script>
