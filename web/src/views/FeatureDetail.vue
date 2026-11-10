<template>
  <div>
    <div v-if="feature" class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <div class="flex items-center gap-3 flex-wrap">
          <h3 class="text-lg font-bold">#{{ feature.id }} {{ feature.title }}</h3>
          <span class="badge" :class="stateClass(feature.state)">{{ feature.state }}</span>
          <span class="text-sm text-base-content/50">{{ feature.project_name }}<template v-if="feature.sprint_name"> / {{ feature.sprint_name }}</template></span>
          <button class="btn btn-xs btn-ghost ml-auto" @click="showImpact('feature', feature.id)">影响面</button>
        </div>
        <pre class="whitespace-pre-wrap text-sm bg-base-200 rounded p-3 mt-2 max-h-64 overflow-auto">{{ feature.description }}</pre>
        <div class="flex items-center gap-2 mt-3 flex-wrap">
          <button class="btn btn-primary btn-sm" @click="startRun" :disabled="runs.some((r: any) => r.status === 'running' || r.status === 'waiting_gate')">启动 Workflow</button>
          <button class="btn btn-primary btn-sm" :disabled="!artifacts.spec_frozen" :title="!artifacts.spec_frozen ? 'spec 未冻结' : undefined" @click="router.push('/pipelines/new?feature=' + fid)">下发执行</button>
          <button class="btn btn-sm" @click="prdDlg = true">上传 PRD</button>
          <select v-model="advanceTo" class="select select-bordered select-sm w-40">
            <option value="">手动推进状态…</option>
            <option v-for="s in nextStates" :key="s" :value="s">{{ s }}</option>
          </select>
          <button class="btn btn-sm" @click="advance" :disabled="!advanceTo">推进</button>
        </div>
      </div>
    </div>

    <div class="grid xl:grid-cols-5 gap-4 mt-4">
      <!-- Workflow -->
      <div class="xl:col-span-3 card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <h4 class="font-semibold mb-2">Workflow 运行</h4>
          <div v-if="!runs.length" class="text-sm text-base-content/40 py-6 text-center">尚未启动 workflow</div>
          <div v-else class="flex gap-4">
            <ul class="menu w-40 shrink-0">
              <li v-for="r in runs" :key="r.id">
                <a :class="{ active: activeRun === r.id }" @click="activeRun = r.id">Run #{{ r.id }}</a>
              </li>
            </ul>
            <div class="flex-1 max-h-[560px] overflow-y-auto pr-2">
              <ul class="steps steps-vertical w-full">
                <li v-for="n in nodes[activeRun] || []" :key="n.node_id" class="step" :class="stepClass(n)" data-content="">
                  <div class="w-full text-left">
                    <div class="flex items-center gap-2 flex-wrap">
                      <span class="font-medium">{{ n.node_id }} {{ n.title }}</span>
                      <span class="badge badge-ghost badge-xs">{{ n.gate_role }}</span>
                      <span class="badge badge-xs" :class="statusClass(n.status)">{{ n.status }}</span>
                    </div>
                    <div v-if="n.gate_comment" class="text-xs text-warning mt-1">意见：{{ n.gate_comment }}</div>
                    <div v-if="n.error" class="text-xs text-error mt-1">{{ n.error }}</div>
                    <div v-if="n.status === 'waiting_gate'" class="flex gap-2 mt-2 flex-wrap items-center">
                      <button class="btn btn-success btn-xs" @click="decide(activeRun!, n.node_id, true)">通过</button>
                      <select v-model="rejectTargets[n.node_id]" class="select select-bordered select-xs w-32">
                        <option value="">重跑本节点</option>
                        <option v-for="t in nodesBefore(n)" :key="t.node_id" :value="t.node_id">驳回至 {{ t.node_id }}</option>
                      </select>
                      <button class="btn btn-error btn-xs" @click="decide(activeRun!, n.node_id, false)">驳回</button>
                      <button class="btn btn-xs" @click="branch(activeRun!, n.node_id)">分叉</button>
                    </div>
                    <div v-if="n.status === 'failed' || n.status === 'rejected'" class="mt-2">
                      <button class="btn btn-xs" @click="rerun(activeRun!, n.node_id)">重跑此步</button>
                    </div>
                    <pre v-if="n.output_json && n.output_json !== '{}'" class="text-xs bg-base-200 rounded p-2 mt-1 max-h-28 overflow-auto">{{ pretty(n.output_json) }}</pre>
                  </div>
                </li>
              </ul>
            </div>
          </div>
        </div>
      </div>

      <!-- 需求 + 产物 -->
      <div class="xl:col-span-2 space-y-4">
        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <h4 class="font-semibold mb-2">需求条目（B1 产出）</h4>
            <table class="table table-zebra table-sm">
              <thead><tr><th>标题</th><th>歧义</th><th>挂靠服务</th><th class="w-20">用例</th><th class="w-24"></th></tr></thead>
              <tbody>
                <tr v-for="r in requirements" :key="r.id">
                  <td class="text-xs">{{ r.title }}</td>
                  <td class="text-warning text-xs max-w-20 truncate" :title="r.ambiguity">{{ r.ambiguity }}</td>
                  <td>
                    <span v-for="rr in r.repos || []" :key="rr.repo_id" class="badge badge-xs badge-outline mr-1">{{ rr.repo_name }}</span>
                  </td>
                  <td>{{ r.case_count }}</td>
                  <td class="whitespace-nowrap text-right">
                    <button class="btn btn-xs btn-ghost" title="调整挂靠（B2 确认）" @click="editRepos(r)">挂靠</button>
                    <button class="btn btn-xs btn-ghost" @click="editReq(r)">编辑</button>
                    <button class="btn btn-xs btn-ghost text-error" @click="delReq(r)">删</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <div class="card bg-base-100 shadow-sm">
          <div class="card-body p-5">
            <div class="flex items-center gap-2 mb-2 flex-wrap">
              <div class="tabs tabs-bordered">
                <button v-for="t in tabs" :key="t.key" class="tab" :class="{ 'tab-active': tab === t.key }" @click="tab = t.key">{{ t.name }}</button>
              </div>
              <div class="ml-auto flex items-center gap-1">
                <select v-if="tab === 'spec' && specVersions.length > 1" v-model="specViewVer" class="select select-bordered select-xs w-28" @change="viewSpecVersion">
                  <option v-for="v in specVersions" :key="v.version" :value="v.version">v{{ v.version }}{{ v.frozen ? '（冻结）' : '' }}</option>
                </select>
                <button v-if="tab === 'spec'" class="btn btn-xs" @click="editSpec">{{ editingSpec ? '取消' : '编辑' }}</button>
                <button v-if="tab === 'spec' && editingSpec" class="btn btn-xs btn-primary" @click="saveSpec">保存新版本</button>
                <button v-if="tab === 'plan'" class="btn btn-xs" @click="editPlan">{{ editingPlan ? '取消' : '编辑' }}</button>
                <button v-if="tab === 'plan' && editingPlan" class="btn btn-xs btn-primary" @click="savePlan">保存新版本</button>
              </div>
            </div>

            <textarea v-if="tab === 'spec' && editingSpec" v-model="specDraft" class="textarea textarea-bordered w-full font-mono text-xs" rows="14"></textarea>
            <textarea v-else-if="tab === 'plan' && editingPlan" v-model="planDraft" class="textarea textarea-bordered w-full font-mono text-xs" rows="14"></textarea>
            <pre v-else-if="tab === 'spec'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ specView }}</pre>
            <pre v-else-if="tab === 'plan'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.plan || '（暂无）' }}</pre>
            <pre v-else-if="tab === 'exploration'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.exploration || '（暂无）' }}</pre>
            <pre v-else-if="tab === 'acceptance'" class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ artifacts.acceptance || '（暂无）' }}</pre>
            <span v-if="tab === 'spec' && artifacts.spec_frozen" class="badge badge-sm badge-info ml-2">spec 已冻结</span>

            <div v-if="tab === 'cases'">
              <table class="table table-zebra table-sm">
                <thead><tr><th>用例</th><th class="w-28">结果</th></tr></thead>
                <tbody>
                  <tr v-for="c in artifacts.test_cases || []" :key="c.id">
                    <td class="text-xs">{{ c.title }}</td>
                    <td>
                      <select v-model="c.result" class="select select-bordered select-xs w-full" @change="saveCaseResult(c)">
                        <option value="">未执行</option><option value="pass">通过</option><option value="fail">失败</option>
                      </select>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-if="tab === 'releases'">
              <div v-for="rel in artifacts.releases || []" :key="rel.id" class="mb-3">
                <div class="flex items-center gap-2">
                  <b>{{ rel.version }}</b>
                  <span class="badge badge-xs">{{ rel.status }}</span>
                  <button class="btn btn-xs btn-ghost" @click="editRelease(rel)">编辑</button>
                  <button v-if="rel.status === 'draft'" class="btn btn-xs btn-ghost text-primary" @click="archiveRelease(rel.id)">归档</button>
                </div>
                <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-2 mt-1 max-h-40 overflow-auto">{{ rel.release_note }}</pre>
              </div>
              <p v-if="!(artifacts.releases || []).length" class="text-xs text-base-content/40">（暂无）</p>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 上传 PRD -->
    <dialog class="modal" :open="prdDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">上传 PRD</h3>
        <div class="space-y-3">
          <input ref="prdFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" />
          <div class="divider text-xs">或</div>
          <input v-model="prdUrl" class="input input-bordered w-full" placeholder="PRD 链接（http/https）" />
        </div>
        <div class="modal-action">
          <button class="btn" @click="prdDlg = false">取消</button>
          <button class="btn btn-primary" :class="{ loading: uploading }" @click="uploadPRD">解析并写入</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="prdDlg = false"><button>close</button></form>
    </dialog>

    <!-- 需求编辑 -->
    <dialog class="modal" :open="reqDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">编辑需求条目</h3>
        <div class="space-y-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">标题</legend><input v-model="reqForm.title" class="input input-bordered w-full" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">描述</legend><textarea v-model="reqForm.description" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">歧义标注</legend><input v-model="reqForm.ambiguity" class="input input-bordered w-full" /></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="reqDlg = false">取消</button>
          <button class="btn btn-primary" @click="saveReq">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="reqDlg = false"><button>close</button></form>
    </dialog>

    <!-- B2 挂靠调整 -->
    <dialog class="modal" :open="repoDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-1">调整服务挂靠</h3>
        <p class="text-xs text-base-content/50 mb-3">B2 确认：推荐可修改或拒绝（全部取消 = 拒绝挂靠）</p>
        <div class="space-y-2 max-h-64 overflow-y-auto">
          <label v-for="r in allRepos" :key="r.id" class="flex items-center gap-2">
            <input v-model="repoPick" type="checkbox" class="checkbox checkbox-sm" :value="r.id" />
            <span class="text-sm">{{ r.name }}</span>
            <span class="text-xs text-base-content/50 truncate">{{ r.description }}</span>
          </label>
        </div>
        <fieldset class="fieldset mt-3"><legend class="fieldset-legend">推荐理由</legend><input v-model="repoReason" class="input input-bordered w-full" placeholder="选填" /></fieldset>
        <div class="modal-action">
          <button class="btn" @click="repoDlg = false">取消</button>
          <button class="btn btn-primary" @click="saveRepos">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="repoDlg = false"><button>close</button></form>
    </dialog>

    <!-- 发布单编辑 -->
    <dialog class="modal" :open="relDlg">
      <div class="modal-box">
        <h3 class="font-bold text-lg mb-3">编辑发布单 {{ relForm.version }}</h3>
        <div class="space-y-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">Release Note</legend><textarea v-model="relForm.release_note" class="textarea textarea-bordered w-full" rows="6"></textarea></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">回滚说明</legend><textarea v-model="relForm.rollback_note" class="textarea textarea-bordered w-full" rows="4"></textarea></fieldset>
        </div>
        <div class="modal-action">
          <button class="btn" @click="relDlg = false">取消</button>
          <button class="btn btn-primary" @click="saveRelease">保存</button>
        </div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="relDlg = false"><button>close</button></form>
    </dialog>

    <!-- 影响面 -->
    <dialog class="modal" :open="impactDlg">
      <div class="modal-box max-w-2xl">
        <h3 class="font-bold text-lg mb-3">影响面 · {{ impactTitle }}</h3>
        <div class="max-h-[60vh] overflow-y-auto">
          <table class="table table-zebra table-sm">
            <thead><tr><th>物料</th><th>名称</th><th>跳数</th><th>方向</th></tr></thead>
            <tbody>
              <tr v-for="(it, i) in impacts" :key="i" class="hover cursor-pointer" @click="jumpItem(it)">
                <td><span class="badge badge-xs badge-outline">{{ it.type }}</span></td>
                <td class="text-xs">{{ it.name }}</td>
                <td>{{ it.depth }}</td>
                <td class="text-xs">{{ it.via === 'out' ? '→ 下游' : '→ 上游' }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="!impacts.length" class="text-sm text-base-content/40 text-center py-6">无关联物料</p>
        </div>
        <div class="modal-action"><button class="btn" @click="impactDlg = false">关闭</button></div>
      </div>
      <form method="dialog" class="modal-backdrop" @click="impactDlg = false"><button>close</button></form>
    </dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast, promptDialog, confirmDialog } from '../ui/feedback'

const route = useRoute()
const router = useRouter()
const fid = route.params.id as string
const feature = ref<any>(null)
const runs = ref<any[]>([])
const nodes = ref<Record<number, any[]>>({})
const requirements = ref<any[]>([])
const artifacts = ref<any>({})
const advanceTo = ref('')
const activeRun = ref<number | null>(null)
const rejectTargets = ref<Record<string, string>>({})
const tab = ref('spec')
const tabs = [
  { key: 'spec', name: 'Spec' }, { key: 'plan', name: 'Plan' },
  { key: 'exploration', name: '探索报告' }, { key: 'acceptance', name: '验收报告' },
  { key: 'cases', name: '用例' }, { key: 'releases', name: '发布单' },
]
const allStates = ['draft', 'specified', 'planned', 'in_test', 'accepted', 'released', 'archived']
const allRepos = ref<any[]>([])

// 编辑状态
const editingSpec = ref(false)
const editingPlan = ref(false)
const specDraft = ref('')
const planDraft = ref('')
const specVersions = ref<any[]>([])
const specViewVer = ref<number | null>(null)
const specView = ref('')

const prdDlg = ref(false)
const prdFile = ref<HTMLInputElement>()
const prdUrl = ref('')
const uploading = ref(false)
const reqDlg = ref(false)
const reqForm = ref<any>({})
const repoDlg = ref(false)
const repoPick = ref<number[]>([])
const repoReason = ref('')
const currentReq = ref<any>(null)
const relDlg = ref(false)
const relForm = ref<any>({})
const impactDlg = ref(false)
const impacts = ref<any[]>([])
const impactTitle = ref('')

const stateClass = (s: string) =>
  ({ draft: 'badge-ghost', specified: 'badge-info', planned: 'badge-warning', in_test: 'badge-warning', accepted: 'badge-success', released: 'badge-success', archived: 'badge-ghost' } as any)[s] || 'badge-ghost'
const statusClass = (s: string) =>
  ({ done: 'badge-success', waiting_gate: 'badge-warning', rejected: 'badge-error', failed: 'badge-error', running: 'badge-info' } as any)[s] || 'badge-ghost'
const stepClass = (n: any) => {
  if (n.status === 'done') return 'step-success'
  if (n.status === 'rejected' || n.status === 'failed') return 'step-error'
  if (n.status === 'waiting_gate') return 'step-warning'
  return ''
}
const nextStates = computed(() => {
  if (!feature.value) return []
  return allStates.slice(allStates.indexOf(feature.value.state) + 1)
})
const pretty = (s: string) => { try { return JSON.stringify(JSON.parse(s), null, 2) } catch { return s } }

async function load() {
  const [{ data: f }, { data: rs }, { data: reqs }, { data: art }, { data: sv }] = await Promise.all([
    api.get(`/features/${fid}`),
    api.get(`/features/${fid}/runs`),
    api.get(`/features/${fid}/requirements`),
    api.get(`/features/${fid}/artifacts`),
    api.get(`/features/${fid}/specs`),
  ])
  feature.value = f
  runs.value = rs || []
  requirements.value = reqs || []
  artifacts.value = art
  specVersions.value = sv || []
  if (sv && sv.length) {
    specViewVer.value = sv[0].version
    specView.value = sv[0].content
  }
  for (const r of runs.value) {
    const { data } = await api.get(`/runs/${r.id}/nodes`)
    nodes.value[r.id] = data
  }
  if (runs.value.length && !activeRun.value) activeRun.value = runs.value[0].id
}

async function startRun() {
  try {
    await api.post(`/features/${fid}/runs`, {})
    toast('workflow 已启动（B1 完成，等待 gate）', 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

async function decide(runId: number, node: string, approve: boolean) {
  try {
    if (approve) {
      await api.post(`/runs/${runId}/nodes/${node}/approve`, { comment: '确认' })
    } else {
      const value = await promptDialog('驳回意见（必填）', `驳回 ${node}`, '', true)
      if (value === null) return
      const reject_target = rejectTargets.value[node] || ''
      await api.post(`/runs/${runId}/nodes/${node}/reject`, { comment: value, reject_target })
    }
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// 可驳回的目标步：步序早于当前节点的节点。
function nodesBefore(node: any) {
  return (nodes.value[activeRun.value!] || []).filter((x: any) => x.step < node.step && x.node_id !== node.node_id)
}

async function rerun(runId: number, node: string) {
  try { await api.post(`/runs/${runId}/nodes/${node}/rerun`); load() }
  catch (e) { toast(errMsg(e), 'error') }
}

async function branch(runId: number, node: string) {
  try {
    const { data } = await api.post(`/runs/${runId}/nodes/${node}/branch`)
    toast(`已分叉为 Run #${data.run_id}`, 'success')
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

async function advance() {
  try {
    await api.post(`/features/${fid}/advance`, { to: advanceTo.value })
    advanceTo.value = ''
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

async function saveCaseResult(row: any) {
  await api.put(`/test-cases/${row.id}`, row)
  toast('已保存', 'success')
}

async function archiveRelease(id: number) {
  await api.post(`/releases/${id}/archive`)
  load()
}

// ---------- PRD 上传 ----------
async function uploadPRD() {
  uploading.value = true
  try {
    const form = new FormData()
    const file = prdFile.value?.files?.[0]
    if (file) form.append('file', file)
    else if (prdUrl.value) form.append('url', prdUrl.value)
    else { toast('请选择文件或填写链接', 'warning'); return }
    const { data } = await api.post(`/features/${fid}/prd`, form)
    toast(`PRD 已解析（${data.chars} 字）`, 'success')
    prdDlg.value = false
    prdUrl.value = ''
    load()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { uploading.value = false }
}

// ---------- 需求条目 ----------
function editReq(r: any) {
  reqForm.value = { id: r.id, title: r.title, description: r.description, ambiguity: r.ambiguity }
  reqDlg.value = true
}
async function saveReq() {
  try {
    await api.put(`/requirements/${reqForm.value.id}`, reqForm.value)
    reqDlg.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
async function delReq(r: any) {
  if (!(await confirmDialog(`删除需求条目 ${r.title}？`))) return
  await api.delete(`/requirements/${r.id}`)
  load()
}
async function editRepos(r: any) {
  currentReq.value = r
  if (!allRepos.value.length) {
    const { data } = await api.get('/repos')
    allRepos.value = data
  }
  repoPick.value = (r.repos || []).map((x: any) => x.repo_id)
  repoReason.value = (r.repos || [])[0]?.reason || ''
  repoDlg.value = true
}
async function saveRepos() {
  const repos = repoPick.value.map((id) => {
    const r = allRepos.value.find((x) => x.id === id)
    return { repo_id: id, repo_name: r?.name || '', reason: repoReason.value || '人工确认' }
  })
  await api.put(`/requirements/${currentReq.value.id}/repos`, repos)
  repoDlg.value = false
  toast('挂靠已保存', 'success')
  load()
}

// ---------- spec / plan 编辑 ----------
function editSpec() {
  if (!editingSpec.value) specDraft.value = artifacts.value.spec || ''
  editingSpec.value = !editingSpec.value
}
async function saveSpec() {
  try {
    const { data } = await api.put(`/features/${fid}/spec`, { content: specDraft.value })
    toast(`Spec v${data.version} 已保存`, 'success')
    editingSpec.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}
function viewSpecVersion() {
  const v = specVersions.value.find((x) => x.version === specViewVer.value)
  if (v) specView.value = v.content
}
function editPlan() {
  if (!editingPlan.value) planDraft.value = artifacts.value.plan || ''
  editingPlan.value = !editingPlan.value
}
async function savePlan() {
  try {
    const { data } = await api.put(`/features/${fid}/plan`, { content: planDraft.value })
    toast(`Plan v${data.version} 已保存`, 'success')
    editingPlan.value = false
    load()
  } catch (e) { toast(errMsg(e), 'error') }
}

// ---------- 发布单 ----------
function editRelease(rel: any) {
  relForm.value = { ...rel }
  relDlg.value = true
}
async function saveRelease() {
  await api.put(`/releases/${relForm.value.id}`, relForm.value)
  relDlg.value = false
  toast('发布单已保存', 'success')
  load()
}

// ---------- 影响面 ----------
async function showImpact(type: string, id: number) {
  try {
    const { data } = await api.get('/graph/impact', { params: { entity_type: type, entity_id: id, depth: 2 } })
    impacts.value = data
    impactTitle.value = `${type}#${id}`
    impactDlg.value = true
  } catch (e) { toast(errMsg(e), 'error') }
}
function jumpItem(it: any) {
  if (['feature', 'requirement'].includes(it.type)) router.push(`/features/${it.id}`)
  else if (it.type === 'repo') router.push('/repos')
  else if (it.type === 'api') router.push('/apis')
  else if (it.type === 'release') router.push('/releases')
  else if (it.type === 'testcase') router.push('/test-cases')
  else if (it.type === 'redis_key') router.push('/redis-keys')
  else if (it.type === 'database') router.push('/databases')
}

onMounted(load)
</script>
