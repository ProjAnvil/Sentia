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

    <!-- S8: edit-with-live-preview editor — wide modal, left md source / right preview | diff vs previous version -->
    <AppModal :open="dlg" :title="form.id ? `编辑模板 · ${form.name}` : '新建模板'" max-w="max-w-5xl" @close="dlg = false">
      <div class="space-y-3">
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
        <div class="grid grid-cols-2 gap-3">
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
        </div>
        <!-- E4 versioning warning area (above the editor) -->
        <div v-if="form.id" class="rounded-lg bg-warning/10 border border-warning/30 p-2 text-xs text-warning leading-relaxed">
          修改内容保存后将生成新版本 v{{ (form.version || 1) + 1 }}，历史版本不可修改；仅调整默认 / 灰度不会升版本。
        </div>
        <!-- S8: variable placeholder chips, extracted live from the content being edited -->
        <div v-if="variables.length" class="flex flex-wrap items-center gap-1.5" aria-label="变量占位符">
          <span class="text-xs text-base-content/50">变量占位符</span>
          <span v-for="v in variables" :key="v" class="badge badge-ghost badge-sm font-mono">{{ v }}</span>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">内容（Markdown，支持 {'{{变量}}'} 占位符）<span class="text-error" aria-hidden="true">*</span></legend>
          <div class="grid grid-cols-2 gap-3">
            <div class="flex flex-col min-w-0">
              <p class="text-xs text-base-content/40 mb-1">Markdown 源码</p>
              <textarea
                v-model="form.content"
                class="textarea textarea-bordered w-full font-mono text-xs leading-5 min-h-[24rem]"
                :class="{ 'textarea-error': errors.content }"
                :aria-invalid="!!errors.content"
                :aria-describedby="errors.content ? 'err-content' : undefined"
              ></textarea>
              <p v-if="errors.content" id="err-content" class="text-xs text-error mt-1" role="alert">{{ errors.content }}</p>
            </div>
            <div class="flex flex-col min-w-0">
              <div class="flex items-center justify-between gap-2 mb-1">
                <p class="text-xs text-base-content/40">{{ rightMode === 'diff' ? diffLabel : '实时预览' }}</p>
                <!-- Diff toggle only in edit mode (create has no previous version) -->
                <div v-if="form.id" class="join">
                  <button
                    class="btn btn-xs join-item"
                    :class="rightMode === 'preview' ? 'btn-primary' : 'btn-ghost'"
                    :aria-pressed="rightMode === 'preview'"
                    @click="rightMode = 'preview'"
                  >实时预览</button>
                  <button
                    class="btn btn-xs join-item"
                    :class="rightMode === 'diff' ? 'btn-primary' : 'btn-ghost'"
                    :aria-pressed="rightMode === 'diff'"
                    @click="rightMode = 'diff'"
                  >对比上一版</button>
                </div>
              </div>
              <!-- XSS-safe by construction: markdown.ts escapes everything before wrapping -->
              <div
                v-if="rightMode === 'preview'"
                class="md-body flex-1 overflow-auto rounded border border-base-200 bg-base-100 p-3 max-h-[27rem]"
                v-html="rendered"
              ></div>
              <div v-else class="flex-1 min-h-0">
                <DiffView :lines="diffLines" :empty-text="prevVersion ? '与上一版本内容相同' : '与打开时内容相同'" />
              </div>
            </div>
          </div>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>保存
        </button>
      </div>
    </AppModal>

    <!-- S8: preview modal renders markdown (also the read-only path: !entity:write users get preview only, no textarea) -->
    <AppModal :open="pvDlg" title="模板预览" max-w="max-w-3xl" @close="pvDlg = false">
      <div class="md-body max-h-[65vh] overflow-auto" v-html="pvRendered"></div>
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
import DiffView from '../ui/DiffView.vue'
import { lineDiff } from '../ui/diff'
import { extractVariables, renderMarkdown } from '../ui/markdown'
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
// Previous-version row found in the list (same name+kind, version-1); list rows carry content,
// so no extra request is needed. Null → editing v1 (no previous version exists).
const prevVersion = ref<any>(null)
// Right pane mode: live preview | diff vs previous version
const rightMode = ref<'preview' | 'diff'>('preview')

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

// S8 live preview + variable chips (extracted from the CURRENT content — always accurate)
const rendered = computed(() => renderMarkdown(form.content))
const variables = computed(() => extractVariables(form.content))
// Diff baseline: previous version when it exists; otherwise the content at modal-open time
const diffBase = computed(() => prevVersion.value?.content ?? original.value?.content ?? '')
const diffLines = computed(() => lineDiff(diffBase.value, form.content))
const diffLabel = computed(() =>
  prevVersion.value ? `与上一版本 v${prevVersion.value.version} 对比` : '与打开时内容对比（当前为首个版本）',
)

function openCreate() {
  if (!canWrite.value) return
  original.value = null
  prevVersion.value = null
  rightMode.value = 'preview'
  reset({ id: null, version: 0, name: '', kind: 'spec', content: '', is_default: false, rollout: 100 })
  dlg.value = true
}

// E4: GET /templates/:id backfill → PUT /templates/:id (content changes produce a new version)
async function openEdit(row: any) {
  if (!canWrite.value) return
  try {
    const { data } = await api.get(`/templates/${row.id}`)
    original.value = data
    prevVersion.value =
      (list.value as any[]).find((r) => r.name === data.name && r.kind === data.kind && r.version === data.version - 1) || null
    rightMode.value = 'preview'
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
const pvRendered = computed(() => renderMarkdown(pv.value))
</script>
