<template>
  <div>
    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :searchable="{ placeholder: '搜索标题 / 关联功能 / 代码库', predicate: matchDefect }"
      @retry="reload"
    >
      <template #toolbar>
        <!-- Feature filter (S10 review gap): same /features option list the create modal uses,
             wired to the server-side ?feature_id= param; 0 = no filter -->
        <select v-model="featureId" class="select select-bordered select-sm w-40" aria-label="功能筛选">
          <option :value="0">全部功能</option>
          <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
        </select>
        <select v-model="severity" class="select select-bordered select-sm w-28" aria-label="严重度筛选">
          <option value="">全部严重度</option>
          <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
        </select>
        <select v-model="status" class="select select-bordered select-sm w-28" aria-label="状态筛选">
          <option value="">全部状态</option>
          <option v-for="s in DEFECT_STATUSES" :key="s" :value="s">{{ defectStatusName(s) }}</option>
        </select>
        <button
          class="btn btn-primary btn-sm"
          :class="{ 'btn-disabled': !canWrite }"
          :title="canWrite ? undefined : deniedText"
          @click="openCreate"
        >新建缺陷</button>
      </template>
      <template #columns>
        <th>标题</th><th>严重度</th><th>状态</th><th>来源</th><th>关联功能</th><th>代码库</th>
      </template>
      <template #row="{ row }">
        <tr>
          <td class="max-w-64 truncate">
            <!-- Title is the row's single navigation entry into the detail page -->
            <button
              class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
              :aria-label="`查看缺陷 #${row.id} ${row.title}`"
              :title="`查看缺陷 #${row.id} ${row.title}`"
              @click="router.push(`/defects/${row.id}`)"
            >{{ row.title }}</button>
          </td>
          <td><span class="badge badge-sm" :class="defectSeverityBadgeClass(row.severity)">{{ defectSeverityName(row.severity) }}</span></td>
          <td><span class="badge badge-sm" :class="defectStatusBadgeClass(row.status)">{{ defectStatusName(row.status) }}</span></td>
          <td class="text-xs">{{ sourceName(row.source) }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.feature_title">{{ row.feature_title || '—' }}</td>
          <td class="max-w-44 truncate text-xs" :title="row.repo_name">{{ row.repo_name || '—' }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          还没有缺陷记录——测试或评审中发现问题可在右上角「新建缺陷」登记跟踪。
        </template>
        <template v-else>
          没有匹配的缺陷，可能已被删除 <button class="btn btn-xs" @click="keyword = ''">清除搜索</button>
        </template>
      </template>
    </DataTable>

    <!-- Create dialog (spec §11 MVP): title + severity + feature required; status/source are server-set (open/manual) -->
    <AppModal :open="dlg" title="新建缺陷" max-w="max-w-2xl" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-1">* 为必填</p>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">标题<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.title"
            class="input input-bordered w-full"
            :class="{ 'input-error': errors.title }"
            :aria-invalid="!!errors.title"
            :aria-describedby="errors.title ? 'err-d-title' : undefined"
            placeholder="如：余额查询接口偶发超时"
          />
          <p v-if="errors.title" id="err-d-title" class="text-xs text-error mt-1" role="alert">{{ errors.title }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">严重度<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.severity"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.severity }"
            :aria-invalid="!!errors.severity"
            :aria-describedby="errors.severity ? 'err-d-severity' : undefined"
          >
            <option value="" disabled>选择严重度…</option>
            <option v-for="s in DEFECT_SEVERITIES" :key="s" :value="s">{{ defectSeverityName(s) }}</option>
          </select>
          <p v-if="errors.severity" id="err-d-severity" class="text-xs text-error mt-1" role="alert">{{ errors.severity }}</p>
        </fieldset>

        <!-- Feature is required (§14.5: backend rejects feature_id<=0 with 400 VALIDATION_INVALID_PARAM);
             the disabled placeholder mirrors the severity pattern — no "unlinked" option exists anymore -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">关联功能<span class="text-error" aria-hidden="true">*</span></legend>
          <select
            v-model="form.feature_id"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.feature_id }"
            :aria-invalid="!!errors.feature_id"
            :aria-describedby="errors.feature_id ? 'err-d-feature' : undefined"
          >
            <option :value="0" disabled>选择关联功能…</option>
            <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
          </select>
          <p v-if="errors.feature_id" id="err-d-feature" class="text-xs text-error mt-1" role="alert">{{ errors.feature_id }}</p>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">代码库</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option :value="0">（不关联代码库）</option>
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>

        <fieldset class="fieldset">
          <legend class="fieldset-legend">问题描述</legend>
          <textarea v-model="form.description" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <!-- Reproduction trio aligned with the TestCase model (spec §11 MVP field set) -->
        <fieldset class="fieldset">
          <legend class="fieldset-legend">前置条件</legend>
          <textarea v-model="form.preconditions" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">复现步骤</legend>
          <textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">预期结果</legend>
          <textarea v-model="form.expected" class="textarea textarea-bordered w-full" rows="2"></textarea>
        </fieldset>
      </div>

      <div class="modal-action">
        <button class="btn" @click="dlg = false">取消</button>
        <button class="btn btn-primary" :disabled="submitting" @click="save">
          <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
          创建
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { createDefect, listDefects, type Defect } from '../api/defects'
import { toast } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import { useForm } from '../ui/useForm'
import {
  DEFECT_SEVERITIES, DEFECT_STATUSES,
  defectSeverityName, defectSeverityBadgeClass, defectStatusName, defectStatusBadgeClass, rbacDeniedText,
} from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
// Source display rides the pre-landed defect.source.* i18n keys (sidebar IA S4); raw value as fallback
const sourceName = (s: string) => {
  const key = `defect.source.${s}`
  const v = t(key)
  return v === key ? s : v
}
const auth = useAuth()
const router = useRouter()
const canWrite = computed(() => auth.can('defect:write'))
const deniedText = rbacDeniedText(['defect:write'])

const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
// Server-side filters (?status=/?severity=/?feature_id=); empty string / 0 = no filter
const status = ref('')
const severity = ref('')
const featureId = ref(0)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await listDefects({
    status: status.value || undefined,
    severity: severity.value || undefined,
    feature_id: featureId.value || undefined,
  })
  return (data || []) as Defect[]
})
const list = computed(() => data.value || [])

// Filter change reloads server-side and resets pagination (a shrunk list may leave the page out of range)
watch([status, severity, featureId], () => {
  page.value = 1
  reload()
})

const matchDefect = (row: Defect, kw: string) =>
  `${row.title} ${row.feature_title || ''} ${row.repo_name || ''}`.toLowerCase().includes(kw.toLowerCase())

// ---------- shared option lists (toolbar feature filter + create dialog) ----------
// Full lists (_skipProject bypasses the project injection) loaded once on mount; both the
// toolbar feature filter and the create-dialog selects consume this single cache.
const features = ref<any[]>([])
const repos = ref<any[]>([])
const optionsLoaded = ref(false)
async function loadOptions() {
  if (optionsLoaded.value) return
  try {
    const [f, r] = await Promise.all([
      api.get('/features', { _silent: true, _skipProject: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    features.value = f.data || []
    repos.value = r.data || []
    optionsLoaded.value = true
  } catch {
    // Failures toast via the interceptor; selects simply stay empty and can be retried on reopen
  }
}
onMounted(loadOptions)

// ---------- create dialog ----------

const { form, errors, submitting, run, reset } = useForm(
  {
    title: [{ type: 'required', msg: '请输入标题' }],
    severity: [{ type: 'required', msg: '请选择严重度' }],
    // min 1: 0 is the disabled placeholder (backend §14.5 requires feature_id > 0 on create)
    feature_id: [{ type: 'min', value: 1, msg: '请选择关联功能' }],
  },
  { title: '', severity: '', feature_id: 0, repo_id: 0, description: '', preconditions: '', steps: '', expected: '' },
)

function openCreate() {
  if (!canWrite.value) return
  reset()
  dlg.value = true
  loadOptions()
}

async function save() {
  await run(async () => {
    try {
      await createDefect({
        title: form.title,
        severity: form.severity,
        feature_id: form.feature_id,
        repo_id: form.repo_id || 0,
        description: form.description,
        preconditions: form.preconditions,
        steps: form.steps,
        expected: form.expected,
      })
      toast('缺陷已创建', 'success')
      dlg.value = false
      reload()
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}
</script>
