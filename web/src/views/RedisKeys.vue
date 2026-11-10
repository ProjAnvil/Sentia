<template>
  <div>
    <div class="flex justify-end mb-3">
      <button class="btn btn-primary btn-sm" @click="openCreate">录入 Key 设计</button>
    </div>
    <div class="card bg-base-100 shadow-sm">
      <table class="table table-zebra">
        <thead><tr><th>Key 模式</th><th>TTL</th><th>Value 结构</th><th>序列化</th><th>使用场景</th><th>代码库</th><th>关联功能</th><th></th></tr></thead>
        <tbody>
          <tr v-for="row in list" :key="row.id">
            <td><code class="text-xs">{{ row.key_pattern }}</code></td>
            <td>{{ row.ttl }}</td>
            <td>{{ row.value_struct }}</td>
            <td>{{ row.serialization }}</td>
            <td class="max-w-64 truncate" :title="row.scenario">{{ row.scenario }}</td>
            <td>{{ row.repo_name }}</td>
            <td>{{ features.find(f => f.id === row.feature_id)?.title || '—' }}</td>
            <td class="text-right"><button class="btn btn-xs btn-ghost text-error" @click="del(row)">删除</button></td>
          </tr>
        </tbody>
      </table>
    </div>

    <dialog class="modal" :open="dlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">录入 Redis Key 设计</h3>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">代码库</legend>
            <select v-model="form.repo_id" class="select select-bordered w-full">
              <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">关联功能（可选）</legend>
            <select v-model="form.feature_id" class="select select-bordered w-full">
              <option :value="0">不关联</option>
              <option v-for="f in features" :key="f.id" :value="f.id">{{ f.title }}</option>
            </select>
          </fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">Key 模式</legend><input v-model="form.key_pattern" class="input input-bordered w-full" placeholder="acct:balance:{uid}" /></fieldset>
          <div class="grid grid-cols-3 gap-3">
            <fieldset class="fieldset"><legend class="fieldset-legend">TTL</legend><input v-model="form.ttl" class="input input-bordered w-full" placeholder="300s" /></fieldset>
            <fieldset class="fieldset"><legend class="fieldset-legend">Value 结构</legend><input v-model="form.value_struct" class="input input-bordered w-full" placeholder="string / hash" /></fieldset>
            <fieldset class="fieldset"><legend class="fieldset-legend">序列化</legend><input v-model="form.serialization" class="input input-bordered w-full" placeholder="json / protobuf" /></fieldset>
          </div>
          <fieldset class="fieldset"><legend class="fieldset-legend">使用场景</legend><textarea v-model="form.scenario" class="textarea textarea-bordered w-full"></textarea></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="dlg = false">取消</button>
          <button class="btn btn-primary" @click="save">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="dlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'

const list = ref<any[]>([])
const repos = ref<any[]>([])
const features = ref<any[]>([])
const dlg = ref(false)
const form = ref<any>({ repo_id: null, feature_id: 0, key_pattern: '', ttl: '', value_struct: '', serialization: '', scenario: '' })

async function load() {
  const [{ data }, { data: r }, { data: f }] = await Promise.all([api.get('/redis-keys'), api.get('/repos'), api.get('/features')])
  list.value = data
  repos.value = r
  features.value = f
}
function openCreate() { form.value = { repo_id: repos.value[0]?.id, feature_id: 0, key_pattern: '', ttl: '', value_struct: '', serialization: '', scenario: '' }; dlg.value = true }
async function save() {
  try { await api.post('/redis-keys', form.value); dlg.value = false; load() }
  catch (e) { toast(errMsg(e), 'error') }
}
async function del(row: any) {
  if (!(await confirmDialog(`删除 ${row.key_pattern}？`))) return
  await api.delete(`/redis-keys/${row.id}`)
  load()
}
onMounted(load)
</script>
