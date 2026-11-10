<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">新建模板</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>名称</th><th>类型</th><th>版本</th><th>默认</th><th>灰度</th><th>创建时间</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td>{{ row.name }}</td>
            <td><span class="badge badge-xs badge-ghost">{{ row.kind }}</span></td>
            <td>v{{ row.version }}</td>
            <td><span v-if="row.is_default" class="badge badge-xs badge-success">默认</span></td>
            <td>
              <span v-if="row.rollout === 0" class="badge badge-xs badge-error">停用</span>
              <span v-else-if="row.rollout < 100" class="badge badge-xs badge-warning">{{ row.rollout }}%</span>
              <span v-else class="text-xs text-base-content/50">100%</span>
            </td>
            <td class="text-xs">{{ row.created_at }}</td>
            <td class="text-right"><button class="btn btn-xs btn-ghost" @click="preview(row)">预览</button></td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">新建模板</h3>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <fieldset class="fieldset"><legend class="fieldset-legend">名称</legend><input v-model="form.name" class="input input-bordered w-full" /></fieldset>
            <fieldset class="fieldset">
              <legend class="fieldset-legend">类型</legend>
              <select v-model="form.kind" class="select select-bordered w-full">
                <option value="spec">spec</option><option value="plan">plan</option>
                <option value="testcase">testcase</option><option value="release">release</option>
              </select>
            </fieldset>
          </div>
          <label class="label cursor-pointer justify-start gap-2">
            <input v-model="form.is_default" type="checkbox" class="checkbox checkbox-sm" />
            <span class="label-text">设为默认</span>
          </label>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">灰度比例（0=停用，100=全量）</legend>
            <input v-model.number="form.rollout" type="number" min="0" max="100" class="input input-bordered w-32" />
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">内容（支持 {'{{变量}}'} 占位符）</legend><textarea v-model="form.content" class="textarea textarea-bordered w-full font-mono text-xs" rows="10"></textarea></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>

    <dialog class="modal" :open="pvDlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">模板预览</h3>
        <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[60vh] overflow-auto">{{ pv }}</pre>
        <div class="modal-action"><button class="btn" @click="pvDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="pvDlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'

const list = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({ name: '', kind: 'spec', content: '', is_default: false })
const pvDlg = ref(false)
const pv = ref('')

async function load() {
  const { data } = await api.get('/templates')
  list.value = data
}
function openCreate() { form.value = { name: '', kind: 'spec', content: '', is_default: false, rollout: 100 }; dlg.value = true }
async function save() {
  try { await api.post('/templates', form.value); dlg.value = false; load() }
  catch (e) { toast(errMsg(e), 'error') }
}
function preview(row: any) { pv.value = row.content; pvDlg.value = true }
onMounted(load)
</script>
