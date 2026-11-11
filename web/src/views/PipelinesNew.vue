<template>
  <div class="max-w-4xl">
    <div class="flex items-center gap-3 flex-wrap">
      <h3 class="text-lg font-bold">新建执行流水线</h3>
      <span class="text-sm text-base-content/50">定稿 spec 派发给 Agent，自动编码、测试并报告</span>
    </div>

    <!-- feature 状态门禁：仅 planned / implementing 可下发（与后端校验同口径） -->
    <div v-if="feature && !canDispatch" role="alert" class="alert alert-warning text-sm mt-4">
      <span>Feature #{{ feature.id }}「{{ feature.title }}」当前状态为 {{ feature.state }}，仅 planned / implementing 可下发执行，请先推进状态。</span>
    </div>

    <ul class="steps w-full mt-4">
      <li v-for="(name, i) in stepNames" :key="name" class="step" :class="{ 'step-primary': i < step }">{{ name }}</li>
    </ul>

    <!-- ① Feature + spec 版本 -->
    <div v-if="step === 1" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <!-- E2：features 拉取失败 → 步骤 1 内联 ErrorState（retry 只重拉 features） -->
        <div v-if="featuresError" role="alert" class="alert alert-error text-sm py-2">
          <span>Feature 列表加载失败：{{ featuresError }}</span>
          <button class="btn btn-xs btn-outline" @click="loadFeatures">重试</button>
        </div>
        <fieldset v-else class="fieldset">
          <legend class="fieldset-legend">Feature</legend>
          <select v-model="featureId" class="select select-bordered w-full" :disabled="loadingFeatures">
            <option :value="null" disabled>{{ loadingFeatures ? '加载 Feature 中…' : '选择 Feature…' }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}（{{ featureStateName(f.state) }}）</option>
          </select>
          <p v-if="!features.length && !loadingSpecs && !loadingFeatures" class="text-xs text-base-content/40">暂无 Feature，可先到需求页创建</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">Spec 版本</legend>
          <div v-if="loadingSpecs" class="text-sm text-base-content/50 py-2 flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>加载 spec 版本中…
          </div>
          <p v-else-if="featureId && !wizardSpecGroups.length" class="text-sm text-base-content/50 py-2">
            {{ featureSharded ? '该 Feature 的系统需求分片尚未生成 spec（请先运行 B4 生成分片 spec 并冻结）。' : '该 Feature 暂无 spec 版本，请先在 Feature 详情生成并冻结 spec。' }}
          </p>
          <!-- §9.4：spec 按系统需求分片分组；分片引用可留空 spec_version（下发时
               后端取该分片最新冻结版）；feature 有分片时 legacy 全量组不作为下发基线 -->
          <div v-else-if="wizardSpecGroups.length" class="space-y-2">
            <div v-for="g in wizardSpecGroups" :key="g.srId" class="rounded border border-base-200">
              <div class="text-xs font-semibold px-3 py-1.5 bg-base-200/50 rounded-t" :title="g.srId > 0 ? `SR${g.srId}` : undefined">{{ specGroupLabel(g) }}</div>
              <div class="flex flex-col divide-y divide-base-200">
                <label v-if="g.srId > 0" class="label cursor-pointer justify-start gap-2 px-3 py-1.5" title="分片引用可留空 spec_version，下发时后端取该分片最新冻结版">
                  <input v-model="specPick" type="radio" class="radio radio-xs radio-primary" :value="`${g.srId}:`" />
                  <span class="label-text text-sm">{{ SPEC_AUTO_LATEST_FROZEN }}</span>
                  <span class="text-xs text-base-content/40">下发起效时取该分片最新冻结版</span>
                </label>
                <label v-for="v in g.versions" :key="v.version" class="label cursor-pointer justify-start gap-2 px-3 py-1.5">
                  <input v-model="specPick" type="radio" class="radio radio-xs radio-primary" :value="`${g.srId}:${v.version}`" />
                  <span class="label-text text-sm font-mono">v{{ v.version }}</span>
                  <span class="badge badge-xs" :class="v.frozen ? 'badge-success' : 'badge-warning'">{{ v.frozen ? '已冻结' : '未冻结' }}</span>
                  <span class="text-xs text-base-content/40 truncate">{{ snippet(v.content) }}</span>
                </label>
              </div>
            </div>
          </div>
          <p v-else class="text-xs text-base-content/40">请先选择 Feature</p>
        </fieldset>
      </div>
    </div>

    <!-- ② 代码库 + 基线分支 -->
    <div v-else-if="step === 2" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">目标代码库（单选）</legend>
          <div v-if="loadingRepos" class="text-sm text-base-content/50 py-2 flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>加载代码库中…
          </div>
          <p v-else-if="!repos.length" class="text-sm text-base-content/50 py-2">暂无代码库，请先到 设置 → 服务与代码库 添加。</p>
          <div v-else class="grid sm:grid-cols-2 gap-2">
            <label
              v-for="r in repos" :key="r.id"
              class="cursor-pointer rounded border p-3 flex items-start gap-2"
              :class="repoId === r.id ? 'border-primary bg-primary/5' : 'border-base-200'"
            >
              <input v-model="repoId" type="radio" class="radio radio-xs radio-primary mt-1" :value="r.id" @change="onRepoPick(r)" />
              <div class="min-w-0">
                <div class="text-sm font-medium truncate">{{ r.name }}</div>
                <div class="text-xs text-base-content/50 truncate">默认分支 {{ r.default_branch || '—' }}<template v-if="r.description"> · {{ r.description }}</template></div>
              </div>
            </label>
          </div>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">执行基线分支<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model.trim="baseBranch"
            class="input input-bordered w-full"
            :class="{ 'input-error': branchErrors.baseBranch }"
            :placeholder="selectedRepo?.default_branch || 'main'"
            :aria-invalid="!!branchErrors.baseBranch"
            :aria-describedby="branchErrors.baseBranch ? 'err-baseBranch' : undefined"
          />
          <p v-if="branchErrors.baseBranch" id="err-baseBranch" class="text-xs text-error mt-1" role="alert">{{ branchErrors.baseBranch }}</p>
          <p class="text-xs text-base-content/40">默认取代码库默认分支，可按需修改；agent 将基于该分支创建执行分支。</p>
        </fieldset>
      </div>
    </div>

    <!-- ③ 运行器 -->
    <div v-else-if="step === 3" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-4">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">运行器（agent 执行器）</legend>
          <div v-if="loadingExecutors" class="text-sm text-base-content/50 py-2 flex items-center gap-2">
            <span class="loading loading-spinner loading-xs"></span>探测执行器可用性（CLI 探测最多约 10 秒）…
          </div>
          <p v-else-if="!executors.length" class="text-sm text-base-content/50 py-2">暂无已注册执行器。</p>
          <div v-else class="grid sm:grid-cols-2 gap-2">
            <label
              v-for="ex in executors" :key="ex.name"
              class="rounded border p-3 flex items-start gap-2"
              :class="[
                ex.available ? 'cursor-pointer' : 'opacity-50 cursor-not-allowed',
                executor === ex.name ? 'border-primary bg-primary/5' : 'border-base-200',
              ]"
            >
              <input v-model="executor" type="radio" class="radio radio-xs radio-primary mt-1" :value="ex.name" :disabled="!ex.available" />
              <div class="min-w-0">
                <div class="text-sm font-medium">{{ ex.name }}</div>
                <div v-if="!ex.available" class="text-xs text-error">不可用：{{ ex.reason || '原因未知' }}</div>
                <div v-else class="text-xs text-base-content/50">可用</div>
              </div>
            </label>
          </div>
        </fieldset>
      </div>
    </div>

    <!-- ④ 确认 -->
    <div v-else-if="step === 4" class="card bg-base-100 shadow-sm mt-4">
      <div class="card-body p-5 space-y-3">
        <h4 class="font-semibold">下发配置汇总</h4>
        <table class="table table-zebra table-sm">
          <tbody>
            <tr><td class="w-32 text-base-content/60">Feature</td><td class="text-sm">#{{ featureId }} {{ feature?.title }}</td></tr>
            <tr v-if="selectedShard"><td class="text-base-content/60">系统需求分片</td><td class="text-sm">{{ selectedShard.repo_name }} · {{ selectedShard.title }}<span class="badge badge-xs badge-ghost ml-2 font-mono">SR{{ selectedShard.id }}</span></td></tr>
            <tr><td class="text-base-content/60">Spec 版本</td><td class="text-sm font-mono">{{ selSpecVer ? `v${selSpecVer}` : SPEC_AUTO_LATEST_FROZEN }}<span v-if="selSpecVer && selectedSpec && !selectedSpec.frozen" class="badge badge-xs badge-warning ml-2">未冻结</span></td></tr>
            <tr><td class="text-base-content/60">代码库 × 分支</td><td class="text-sm">{{ selectedRepo?.name }} · {{ baseBranch }}</td></tr>
            <tr><td class="text-base-content/60">运行器</td><td class="text-sm">{{ executor }}</td></tr>
          </tbody>
        </table>
        <p class="text-xs text-base-content/50">下发将在上述代码库创建执行分支并写入 agent 配置。</p>
        <div class="card-actions justify-end">
          <button class="btn btn-primary btn-sm" :disabled="!!dispatchBlock" :title="dispatchBlock" @click="openConfirm">确认下发</button>
        </div>
      </div>
    </div>

    <!-- 底部导航 -->
    <div class="flex items-center gap-2 mt-4">
      <button class="btn btn-sm btn-ghost" @click="router.back()">取消</button>
      <div class="ml-auto flex gap-2">
        <button v-if="step > 1" class="btn btn-sm" @click="step--">上一步</button>
        <button v-if="step < 4" class="btn btn-primary btn-sm" :disabled="!canNext" :title="nextHint" @click="next">下一步</button>
      </div>
    </div>

    <!-- 确认下发 modal（AppModal，E2/P2-1） -->
    <AppModal :open="confirmDlg" title="确认下发执行" @close="confirmDlg = false">
      <table class="table table-zebra table-sm">
        <tbody>
          <tr><td class="w-28 text-base-content/60">Feature</td><td class="text-sm">#{{ featureId }} {{ feature?.title }}</td></tr>
          <tr v-if="selectedShard"><td class="text-base-content/60">系统需求分片</td><td class="text-sm">{{ selectedShard.repo_name }} · {{ selectedShard.title }}<span class="badge badge-xs badge-ghost ml-2 font-mono">SR{{ selectedShard.id }}</span></td></tr>
          <tr><td class="text-base-content/60">Spec 版本</td><td class="text-sm font-mono">{{ selSpecVer ? `v${selSpecVer}` : SPEC_AUTO_LATEST_FROZEN }}<span v-if="selSpecVer && selectedSpec && !selectedSpec.frozen" class="badge badge-xs badge-warning ml-2">未冻结</span></td></tr>
          <tr><td class="text-base-content/60">代码库 × 分支</td><td class="text-sm">{{ selectedRepo?.name }} · {{ baseBranch }}</td></tr>
          <tr><td class="text-base-content/60">运行器</td><td class="text-sm">{{ executor }}</td></tr>
        </tbody>
      </table>
      <p class="text-xs text-base-content/50 mt-3">下发将在上述代码库创建执行分支并写入 agent 配置。</p>
      <!-- 409（如同 repo 已有运行中流水线）内联展示，modal 保持打开 -->
      <div v-if="submitErr" role="alert" class="alert alert-error text-sm mt-3 py-2">
        <span>{{ submitErr }}</span>
      </div>
      <div class="modal-action">
        <button class="btn" :disabled="creating" @click="confirmDlg = false">取消</button>
        <button
          class="btn btn-primary"
          :class="{ 'btn-disabled': !canCreate }"
          :disabled="creating || !!dispatchBlock"
          :title="!canCreate ? deniedText : dispatchBlock"
          @click="submit"
        >
          <span v-if="creating" class="loading loading-spinner loading-sm"></span>确认下发
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { createPipeline, executors as fetchExecutors } from '../api/pipelines'
import { toast, confirmDialog } from '../ui/feedback'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { featureStateName, rbacDeniedText, SPEC_AUTO_LATEST_FROZEN } from '../ui/labels'
import { groupSpecVersions, specGroupLabel, type SpecGroup, type SpecVerRow } from '../ui/specGroups'
import { useAuth } from '../stores/auth'

interface FeatureRow { id: number; title: string; state: string }
interface SysReqRow { id: number; repo_id: number; repo_name: string; title: string; requirement_id?: number }
interface RepoRow { id: number; name: string; default_branch: string; description?: string }
interface ExecutorRow { name: string; available: boolean; reason: string }

const auth = useAuth()
// 后端创建流水线要求 entity:write
const canCreate = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const route = useRoute()
const router = useRouter()

const stepNames = ['选 Spec 版本', '代码库与分支', '选运行器', '确认下发']
const step = ref(1)

// 选中态
const featureId = ref<number | null>(null)
// §9.4 g：spec 选择编码为 `${srId}:${version|''}`——srId>0 = 分片引用，version
// 空 = 自动取最新冻结版（spec_version 可缺省）；srId=0 = legacy 全量（版本必选）。
const specPick = ref('')
const repoId = ref<number | null>(null)
const executor = ref('')

// 数据
const features = ref<FeatureRow[]>([])
const feature = ref<FeatureRow | null>(null)
const specVersions = ref<SpecVerRow[]>([])
const sysreqs = ref<SysReqRow[]>([])
const artifacts = ref<any>({})
const repos = ref<RepoRow[]>([])
const executors = ref<ExecutorRow[]>([])

// E2：features 拉取失败 → 步骤 1 内联 ErrorState（retry 只重拉 features）
const loadingFeatures = ref(false)
const featuresError = ref('')

// E2/A3：基线分支字段级校验（nextHint 保留为流程闸）
const { form: branchForm, errors: branchErrors, run: runBranch } = useForm(
  { baseBranch: [{ type: 'required', msg: '请填写执行基线分支' }] },
  { baseBranch: '' },
)
const baseBranch = computed({
  get: () => branchForm.baseBranch,
  set: (v: string) => (branchForm.baseBranch = v),
})

// 加载/流程态
const loadingSpecs = ref(false)
const loadingRepos = ref(false)
const loadingExecutors = ref(false)
const executorsLoaded = ref(false)
const confirmDlg = ref(false)
const creating = ref(false)
// 提交冲突（409，如「该代码库已有运行中流水线」）：modal 内联展示，不关闭。
const submitErr = ref('')

// feature 状态门禁：仅 planned（首次）/ implementing（重跑）可下发。
const canDispatch = computed(() => !!feature.value && ['planned', 'implementing'].includes(feature.value.state))
// §9.4：spec 平铺版本按系统需求分片分组；feature 有分片时 legacy 全量组不作为
// 下发基线（srID=0 会被后端按 repo 自动解析成分片，legacy 版本选择无意义）。
const specGroups = computed<SpecGroup[]>(() => groupSpecVersions(specVersions.value))
const featureSharded = computed(() => sysreqs.value.length > 0)
const wizardSpecGroups = computed(() =>
  featureSharded.value ? specGroups.value.filter((g) => g.srId > 0) : specGroups.value,
)
const selSpecSR = computed(() => Number(specPick.value.split(':')[0]) || 0)
const selSpecVer = computed(() => {
  const p = specPick.value.split(':')
  return p.length > 1 && p[1] !== '' ? Number(p[1]) : null
})
const selectedGroup = computed(() => wizardSpecGroups.value.find((g) => g.srId === selSpecSR.value) || null)
const selectedSpec = computed(() =>
  selSpecVer.value == null
    ? null
    : (selectedGroup.value?.versions || []).find((v) => v.version === selSpecVer.value) || null,
)
const selectedShard = computed(() => sysreqs.value.find((s) => s.id === selSpecSR.value) || null)
const selectedRepo = computed(() => repos.value.find((r) => r.id === repoId.value) || null)
// plan 预检：后端 LatestPlan 缺失会直接 400，前端提前闸掉（字段同 FeatureDetail plan tab）。
const hasPlan = computed(() => !!artifacts.value?.plan)
// 所选 repo 下的系统需求分片（§9.4 g：repo 一致性校验与唯一分片自动解析）
const repoShards = computed(() => (repoId.value ? sysreqs.value.filter((s) => s.repo_id === repoId.value) : []))
// 终提闸门：feature 状态 / spec 冻结 / plan 存在（三项均为后端强校验），
// 任一不满足则 step4 与确认 modal 的「确认下发」禁用 + title 说明原因。
// 分片自动版本（spec_version 缺省）→ 后端取最新冻结版：该分片须至少存在一个冻结版。
const dispatchBlock = computed(() => {
  if (!canDispatch.value) return `feature 状态为 ${feature.value?.state}，不可下发`
  if (!selSpecSR.value && !selSpecVer.value) return '请选择 spec 版本'
  if (selSpecSR.value > 0 && selSpecVer.value == null) {
    if (!selectedGroup.value?.versions.some((v) => v.frozen)) return '该分片暂无冻结 spec（需先通过 B4 gate 冻结）'
  } else if (!selectedSpec.value?.frozen) {
    return 'spec 未冻结，请先在 Feature 详情冻结后再下发'
  }
  if (!hasPlan.value) return '尚未生成 plan，请先完成 B5 生成 plan'
  return undefined
})

// 各步「下一步」就绪条件；未就绪按钮禁用 + title 提示原因。
const canNext = computed(() => !nextHint.value)
const nextHint = computed(() => {
  if (step.value === 1) {
    if (!featureId.value) return '请选择 Feature'
    if (!specPick.value) return '请选择 spec 版本'
    if (!canDispatch.value) return `feature 状态为 ${feature.value?.state}，不可下发`
  } else if (step.value === 2) {
    if (!repoId.value) return '请选择代码库'
    if (!baseBranch.value) return '请填写执行基线分支'
    // §9.4 g：repo × 分片一致性（后端 resolvePipelineSystemRequirement 同口径）
    if (featureSharded.value) {
      const shards = repoShards.value
      if (!shards.length) return '该代码库在本 feature 下无系统需求分片（请先补系统需求或重跑 B4）'
      if (!shards.some((s) => s.id === selSpecSR.value)) {
        return shards.length > 1
          ? '该代码库下有多条系统需求分片，请返回第一步选择对应分片'
          : '所选分片与该代码库不符（repo 一致性校验）'
      }
    }
  } else if (step.value === 3 && !executor.value) {
    return '请选择运行器'
  }
  return undefined
})

// 选 repo 自动解析唯一分片：spec 选择切到该分片（版本留空 = 自动取最新冻结版；
// 用户已显式选了该分片的具体版本则不覆盖）。多条分片需用户回第一步手选。
watch(repoShards, (list) => {
  if (!featureSharded.value || !repoId.value || list.length !== 1) return
  const only = list[0]
  if (selSpecSR.value === only.id) return
  const frozen = specGroups.value.find((g) => g.srId === only.id)?.versions.find((v) => v.frozen)
  specPick.value = `${only.id}:${frozen ? frozen.version : ''}`
})

const snippet = (s: string) => (s || '').slice(0, 100).replace(/\s+/g, ' ')

async function next() {
  if (!canNext.value) return
  // 未冻结版本可选中，但离开 step1 前需二次确认（终提被闸，仅供预览后续步骤）。
  if (step.value === 1) {
    const cur = selectedSpec.value
    if (cur && !cur.frozen) {
      const go = await confirmDialog(
        `Spec v${cur.version} 未冻结。未冻结版本可继续预览后续步骤，但最终无法提交下发；请先在 Feature 详情冻结 spec。`,
        '未冻结版本警告'
      )
      if (!go) return
    }
  }
  // step2：分支字段级校验（nextHint 仍是流程闸，此处补可见错误）
  if (step.value === 2) {
    const ok = await runBranch(async () => {})
    if (!ok) return
  }
  step.value++
  if (step.value === 3) loadExecutors()
}

function onRepoPick(r: RepoRow) {
  // 分支默认跟随所选代码库的默认分支（输入触发已出错字段的重校验，错消即清）。
  baseBranch.value = r.default_branch || 'main'
}

async function loadExecutors() {
  if (executorsLoaded.value || loadingExecutors.value) return
  loadingExecutors.value = true
  try {
    const { data } = await fetchExecutors()
    executors.value = data || []
    executorsLoaded.value = true
  } catch { /* 拦截器已 toast */ }
  finally { loadingExecutors.value = false }
}

// 打开确认 modal：清掉上次的提交冲突提示。
function openConfirm() {
  submitErr.value = ''
  confirmDlg.value = true
}

async function submit() {
  if (creating.value || dispatchBlock.value || !canCreate.value) return
  creating.value = true
  try {
    // §9.4 g：分片引用带 system_requirement_id，spec_version 可缺省（后端取该
    // 分片最新冻结版）；legacy 全量路径 spec_version 必填。
    const body: { feature_id: number; repo_id: number; base_branch: string; executor: string; spec_version?: number; system_requirement_id?: number } = {
      feature_id: featureId.value!,
      repo_id: repoId.value!,
      base_branch: baseBranch.value,
      executor: executor.value,
    }
    if (selSpecSR.value > 0) {
      body.system_requirement_id = selSpecSR.value
      if (selSpecVer.value) body.spec_version = selSpecVer.value
    } else {
      body.spec_version = selSpecVer.value!
    }
    const { data } = await createPipeline(body)
    toast(`流水线 #${data.id} 已创建并进入队列`, 'success')
    submitErr.value = ''
    confirmDlg.value = false
    router.push(`/pipelines/${data.id}`)
  } catch (e) {
    // 409 冲突（同 repo 已有运行中流水线等）在 modal 内联展示，modal 保持
    // 打开可改选/重试；其余错误由 http 拦截器统一 toast。
    if (e?.response?.status === 409) submitErr.value = errMsg(e)
  } finally {
    creating.value = false
  }
}

// 切换 feature：重拉详情 + spec 版本 + 系统需求 + artifacts（plan 预检；并预取
// repo 列表），清空下游选择。系统需求拉取失败按空处理（降级为 legacy 全量选择）。
watch(featureId, async (id) => {
  feature.value = null
  specVersions.value = []
  sysreqs.value = []
  specPick.value = ''
  repoId.value = null
  baseBranch.value = ''
  artifacts.value = {}
  if (!id) return
  loadingSpecs.value = true
  const needRepos = !repos.value.length
  if (needRepos) loadingRepos.value = true
  try {
    const [f, sp, rs, art, srq] = await Promise.all([
      api.get(`/features/${id}`),
      api.get(`/features/${id}/specs`),
      needRepos ? api.get('/repos', { _skipProject: true }) : Promise.resolve({ data: repos.value }),
      api.get(`/features/${id}/artifacts`),
      api.get(`/features/${id}/system-requirements`, { _silent: true }).catch(() => ({ data: [] as SysReqRow[] })),
    ])
    feature.value = f.data
    specVersions.value = sp.data || []
    sysreqs.value = srq.data || []
    if (needRepos) repos.value = rs.data || []
    artifacts.value = art.data || {}
    // 默认选择：分片 feature → 首个分片组（有冻结版选冻结版，否则留空=自动）；
    // legacy feature → 最新冻结版本，无冻结版落最新版本（badge 警告 + 二次确认）。
    specPick.value = defaultSpecPick()
  } catch { /* 拦截器已 toast */ }
  finally {
    loadingSpecs.value = false
    loadingRepos.value = false
  }
})

// 默认 spec 选择（编码 `${srId}:${version|''}`，见 specPick 注释）
function defaultSpecPick(): string {
  const groups = wizardSpecGroups.value
  if (!groups.length) return ''
  const target = groups.find((g) => g.srId > 0) || groups[0]
  const frozen = target.versions.find((v) => v.frozen)
  if (target.srId > 0) return `${target.srId}:${frozen ? frozen.version : ''}`
  return `${target.srId}:${frozen?.version ?? target.versions[0]?.version ?? ''}`
}

onMounted(async () => {
  const q = route.query.feature
  const qid = Number(Array.isArray(q) ? q[0] : q)
  await loadFeatures()
  // 入口 query：/pipelines/new?feature=<id>，预选后仍可在 step1 改选。
  if (qid > 0) featureId.value = qid
})

// E2：features 独立拉取（失败呈现步骤 1 内联 ErrorState，可单独重试）
async function loadFeatures() {
  loadingFeatures.value = true
  featuresError.value = ''
  try {
    const { data } = await api.get('/features', { _silent: true, _skipProject: true })
    features.value = data || []
  } catch (e) {
    featuresError.value = errMsg(e)
  } finally {
    loadingFeatures.value = false
  }
}
</script>
