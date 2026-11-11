<template>
  <div>
    <div class="flex justify-between mb-3">
      <button
        class="btn btn-secondary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openKickoff"
      >上传 PRD 开工</button>
      <button
        class="btn btn-primary btn-sm"
        :class="{ 'btn-disabled': !canWrite }"
        :title="canWrite ? undefined : deniedText"
        @click="openCreate"
      >新建功能</button>
    </div>

    <DataTable
      v-model:page="page"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :searchable="{ placeholder: '搜索标题 / 项目', predicate: matchFeature }"
      @retry="reload"
    >
      <template #columns>
        <th>ID</th><th>标题</th><th>项目</th><th>状态</th><th>迭代</th><th>创建人</th>
      </template>
      <template #row="{ row }">
        <!-- B1: keyboard path for clickable rows (tabindex + enter + aria-label) -->
        <tr
          class="hover cursor-pointer"
          tabindex="0"
          :aria-label="`查看功能 #${row.id} ${row.title}`"
          @click="$router.push(`/features/${row.id}`)"
          @keydown.enter="$router.push(`/features/${row.id}`)"
        >
          <td>{{ row.id }}</td>
          <td>{{ row.title }}</td>
          <td>{{ row.project_name }}</td>
          <td><span class="badge badge-sm" :class="featureStateBadgeClass(row.state)">{{ featureStateName(row.state) }}</span></td>
          <td>{{ row.sprint_name }}</td>
          <td>{{ row.created_by }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有功能——<button class="btn btn-xs btn-ghost text-secondary" @click="openKickoff">上传 PRD 开工</button> 或 <button class="btn btn-xs btn-ghost text-primary" @click="openCreate">新建功能</button>
        </template>
        <template v-else>没有匹配的功能</template>
      </template>
    </DataTable>

    <!-- Upload PRD to start (AppModal) -->
    <AppModal :open="kickoffDlg" title="上传 PRD 开工" @close="closeKickoff">
      <p class="text-xs text-base-content/50 mb-3">解析 PRD → 创建 feature → 自动执行 B1 解析需求条目</p>

      <!-- Three-step stepper: failures stop at the failed step; retries resume from it (reusing the feature created this session) -->
      <ul class="steps steps-horizontal w-full mb-4">
        <li
          v-for="(name, i) in kickSteps"
          :key="i"
          class="step text-xs"
          :class="stepClass(i + 1)"
          :data-content="stepContent(i + 1)"
        >{{ name }}</li>
      </ul>

      <div class="space-y-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">项目</legend>
          <select v-model="kickoff.project_id" class="select select-bordered w-full" :disabled="kickBusy || !!createdId">
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">标题</legend><input v-model="kickoff.title" class="input input-bordered w-full" placeholder="留空取文件名" :disabled="kickBusy || !!createdId" /></fieldset>
        <input ref="kickoffFile" type="file" accept=".pdf,.txt,.md" class="file-input file-input-bordered w-full" :disabled="kickBusy" />
        <div class="divider text-xs">或</div>
        <input v-model="kickoff.url" class="input input-bordered w-full" placeholder="PRD 链接（http/https）" :disabled="kickBusy || !!createdId" />
      </div>

      <!-- In-place failure notice: same view as the stepper; retry doesn't repeat succeeded steps -->
      <div v-if="kickFailed" class="alert alert-error text-sm mt-3">
        <span>{{ kickErrorText }}</span>
      </div>

      <div class="modal-action">
        <button class="btn" @click="closeKickoff">取消</button>
        <button v-if="kickFailed" class="btn btn-sm btn-outline" @click="kickoffStart">{{ retryText }}</button>
        <button v-if="kickFailed && createdId" class="btn btn-sm btn-ghost" @click="goFeaturePage">去功能页补传</button>
        <button v-if="!kickFailed" class="btn btn-secondary" :disabled="kickBusy" @click="kickoffStart">
          <span v-if="kickBusy" class="loading loading-spinner loading-sm"></span>{{ kickBusyText }}
        </button>
      </div>
    </AppModal>

    <!-- Create feature (AppModal + useForm: project, title required) -->
    <AppModal :open="dlg" title="新建功能" max-w="max-w-xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">* 为必填</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">项目<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.project_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.project_id }"
            :aria-invalid="!!errors.project_id"
            :aria-describedby="errors.project_id ? 'err-project_id' : undefined"
          >
            <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
          </select>
          <p v-if="errors.project_id" id="err-project_id" class="text-xs text-error mt-1" role="alert">{{ errors.project_id }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">标题<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-title' : undefined"
          />
          <p v-if="errors.title" id="err-title" class="text-xs text-error mt-1" role="alert">{{ errors.title }}</p>
        </fieldset>
        <fieldset class="fieldset"><legend class="fieldset-legend">PRD 描述</legend><textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="6"></textarea></fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">迭代</legend>
          <select v-model="form.iteration_id" class="select select-bordered w-full">
            <option :value="null">（不挂迭代）</option>
            <option v-for="sp in sprints" :key="sp.id" :value="sp.id">{{ sp.name }}</option>
          </select>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="creating" @click="create">
          <span v-if="creating" class="loading loading-spinner loading-sm"></span>创建
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import { featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const page = ref(1)
const sprints = ref<any[]>([])
const dlg = ref(false)
const creating = ref(false)
const router = useRouter()

const { form, errors, run, reset } = useForm(
  {
    project_id: [{ type: 'required', msg: '请选择项目' }],
    title: [{ type: 'required', msg: '请输入标题' }],
  },
  { project_id: null as number | null, title: '', description: '', iteration_id: null as number | null },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: f }, { data: p }] = await Promise.all([
    api.get('/features', { _silent: true }),
    api.get('/projects', { _silent: true }),
  ])
  return { list: f || [], projects: p }
})
const list = computed(() => data.value?.list || [])
const projects_ = computed(() => data.value?.projects || [])

const matchFeature = (row: any, kw: string) =>
  `${row.title} ${row.project_name || ''}`.toLowerCase().includes(kw.toLowerCase())

function openCreate() {
  if (!canWrite.value) return
  reset({ project_id: projects_.value[0]?.id ?? null })
  api.get('/sprints', { _skipProject: true }).then(({ data }) => (sprints.value = data))
  dlg.value = true
}

async function create() {
  await run(async () => {
    creating.value = true
    try {
      const { data } = await api.post('/features', form)
      dlg.value = false
      toast('已创建', 'success')
      router.push(`/features/${data.id}`)
    } catch (e) {
      toast(errMsg(e), 'error')
    } finally {
      creating.value = false
    }
  })
}

// ---------- Upload PRD to start (P0-4: failure recovery, no rollback) ----------
// Three requests in a row: create feature → parse PRD → start run. Any step failing: stay on the failed step and retry in place,
// reusing the already-created feat.id in-session to resume from the failed step (never re-creating); closing the dialog in a failed state toasts
// that the feature is kept, eliminating silent orphans.
const kickoffDlg = ref(false)
const kickoffFile = ref<HTMLInputElement>()
const kickoff = ref<any>({ project_id: null, title: '', url: '' })
const kickBusy = ref(false)
// kickStep: 0=not started, 1..3=current step; kickFailed: 0=no failure, 1..3=the failed step
const kickStep = ref(0)
const kickFailed = ref(0)
const kickErr = ref('')
const createdId = ref<number | null>(null)
const createdTitle = ref('')
const prdChars = ref(0)
const kickSteps = ['创建功能', '解析 PRD', '启动 Workflow']

const kickBusyText = computed(() =>
  ({ 1: '创建功能中…', 2: '解析 PRD 中…', 3: '启动 Workflow 中…' } as any)[kickStep.value] || '开工',
)
const retryText = computed(() => ({ 1: '重试', 2: '重试解析', 3: '重试启动' } as any)[kickFailed.value] || '重试')
const kickErrorText = computed(() => {
  const msg = kickErr.value
  if (kickFailed.value === 1) return `创建功能失败：${msg}。请检查网络后重试。`
  if (kickFailed.value === 2) return `功能「${createdTitle.value}」（#${createdId.value}）已创建。PRD 解析失败：${msg}。`
  if (kickFailed.value === 3) return `PRD 已解析（${prdChars.value} 字）。启动 Workflow 失败：${msg}。`
  return ''
})

function stepClass(n: number) {
  if (kickFailed.value === n) return 'step-error'
  if (n < kickStep.value || kickStep.value === 4) return 'step-primary'
  if (n === kickStep.value) return 'step-primary'
  return ''
}
function stepContent(n: number) {
  if (kickFailed.value === n) return '✕'
  if (n < kickStep.value || kickStep.value === 4) return '✓'
  return String(n)
}

function openKickoff() {
  if (!canWrite.value) return
  kickoff.value = { project_id: projects_.value[0]?.id, title: '', url: '' }
  kickStep.value = 0
  kickFailed.value = 0
  kickErr.value = ''
  createdId.value = null
  createdTitle.value = ''
  prdChars.value = 0
  kickoffDlg.value = true
}

// Closing the dialog in a failed state: feature kept → toast (with a "go upload" action, P2-3 action slot); silent when step 1 failed (no entity)
function closeKickoff() {
  if (kickFailed.value && createdId.value) {
    toast(`功能「${createdTitle.value}」（#${createdId.value}）已保留在功能列表，可随时补传 PRD`, 'info', {
      action: { label: '去补传', onClick: goFeaturePage },
    })
  }
  kickoffDlg.value = false
}

function goFeaturePage() {
  kickoffDlg.value = false
  if (createdId.value) router.push(`/features/${createdId.value}`)
}

async function kickoffStart() {
  if (kickBusy.value) return
  // Validate input on first start or when retrying a failed step 1 (no entity to reuse yet); step 2/3 retries skip it (resuming)
  if (!createdId.value) {
    const file = kickoffFile.value?.files?.[0]
    if (!file && !kickoff.value.url) {
      toast('请选择文件或填写链接', 'warning')
      return
    }
  }
  kickBusy.value = true
  kickErr.value = ''
  try {
    // Step 1: create the feature (only if not yet created this session — retries never re-create)
    if (!createdId.value) {
      kickStep.value = 1
      kickFailed.value = 0
      const file = kickoffFile.value?.files?.[0]
      const { data: feat } = await api.post('/features', {
        project_id: kickoff.value.project_id,
        title: kickoff.value.title || file?.name?.replace(/\.(pdf|txt|md)$/i, '') || '新 PRD',
        description: '',
      })
      createdId.value = feat.id
      createdTitle.value = feat.title || kickoff.value.title
    }

    // Step 2: parse the PRD (the file input keeps the chosen file; retries resume directly)
    kickStep.value = 2
    kickFailed.value = 0
    const formData = new FormData()
    const file = kickoffFile.value?.files?.[0]
    if (file) formData.append('file', file)
    else formData.append('url', kickoff.value.url)
    const { data: prd } = await api.post(`/features/${createdId.value}/prd`, formData)
    prdChars.value = prd.chars

    // Step 3: start the workflow
    kickStep.value = 3
    kickFailed.value = 0
    await api.post(`/features/${createdId.value}/runs`, {})

    kickStep.value = 4
    toast(`已解析 PRD（${prd.chars} 字），Workflow 已启动`, 'success')
    kickoffDlg.value = false
    router.push(`/features/${createdId.value}`)
  } catch (e) {
    kickFailed.value = kickStep.value
    kickErr.value = errMsg(e)
    // Operation-failure toasts come from the http.ts interceptor; the stepper + inline alert carry the details
  } finally {
    kickBusy.value = false
  }
}
</script>
