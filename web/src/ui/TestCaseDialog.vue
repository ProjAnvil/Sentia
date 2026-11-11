<template>
  <!-- Test-case create/edit dialog (C2): shared by the TestCases list and the FeatureDetail cases tab.
       Required feature dropdown + optional requirement dropdown; eliminates the feature_id:1 hardcode. -->
  <AppModal :open="open" :title="caseId ? '编辑用例' : '新建用例'" max-w="max-w-2xl" @close="$emit('close')">
    <div class="space-y-3">
      <p class="text-xs text-base-content/40 -mt-1">* 为必填</p>

      <!-- Feature: locked to read-only text in edit mode -->
      <fieldset v-if="editing" class="fieldset">
        <legend class="fieldset-legend">所属功能</legend>
        <p class="text-sm py-1">#{{ caseRow?.feature_id }} {{ featureTitle }}</p>
      </fieldset>
      <fieldset v-else class="fieldset">
        <legend class="fieldset-legend">Feature<span class="text-error" aria-hidden="true">*</span></legend>
        <select
          v-model="form.feature_id"
          class="select select-bordered w-full"
          :class="{ 'select-error': errors.feature_id }"
          :aria-invalid="!!errors.feature_id"
          :aria-describedby="errors.feature_id ? 'err-feature_id' : undefined"
        >
          <option :value="null" disabled>选择 Feature…</option>
          <option v-for="f in features" :key="f.id" :value="f.id">#{{ f.id }} {{ f.title }}</option>
        </select>
        <p v-if="errors.feature_id" :id="'err-feature_id'" class="text-xs text-error mt-1" role="alert">{{ errors.feature_id }}</p>
      </fieldset>

      <fieldset class="fieldset">
        <legend class="fieldset-legend">需求条目</legend>
        <select
          v-model="form.requirement_id"
          class="select select-bordered w-full"
          :disabled="!form.feature_id"
        >
          <option :value="0">（不挂需求条目）</option>
          <option v-for="r in requirements" :key="r.id" :value="r.id" :title="r.ambiguity">
            {{ r.title }}{{ r.ambiguity ? ' ⚠' : '' }}
          </option>
        </select>
        <p class="text-xs text-base-content/40">不挂需求条目的用例不计入 B7 覆盖矩阵</p>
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

      <fieldset class="fieldset"><legend class="fieldset-legend">前置条件</legend><textarea v-model="form.preconditions" class="textarea textarea-bordered w-full" rows="2"></textarea></fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">步骤</legend><textarea v-model="form.steps" class="textarea textarea-bordered w-full" rows="3"></textarea></fieldset>
      <fieldset class="fieldset"><legend class="fieldset-legend">预期结果</legend><textarea v-model="form.expected" class="textarea textarea-bordered w-full" rows="2"></textarea></fieldset>

      <!-- Execution environment: annotated at B6 generation, shown only in edit mode -->
      <fieldset v-if="editing && caseRow?.env_runtime" class="fieldset">
        <legend class="fieldset-legend">执行环境（B6 生成时标注）</legend>
        <p class="text-xs text-base-content/60 py-1 whitespace-pre-wrap">{{ caseRow.env_runtime }}</p>
      </fieldset>
    </div>

    <div class="modal-action">
      <button class="btn" @click="$emit('close')">取消</button>
      <button class="btn btn-primary" :disabled="submitting" @click="save">
        <span v-if="submitting" class="loading loading-spinner loading-sm"></span>
        {{ caseId ? '保存' : '创建' }}
      </button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../api/http'
import { toast } from './feedback'
import AppModal from './AppModal.vue'
import { useForm } from './useForm'

const props = withDefaults(
  defineProps<{
    open: boolean
    caseId?: number | null // present = edit mode (backfilled by id from the list endpoint)
    presetFeatureId?: number // preselected feature (FeatureDetail cases tab)
  }>(),
  { caseId: null, presetFeatureId: undefined },
)

const emit = defineEmits<{ close: []; saved: [] }>()

const features = ref<any[]>([])
const requirements = ref<any[]>([])
const caseRow = ref<any>(null)
const loadingRow = ref(false)

const editing = computed(() => !!props.caseId)
const featureTitle = computed(
  () => features.value.find((f) => f.id === (caseRow.value?.feature_id ?? props.presetFeatureId))?.title || '',
)

const { form, errors, submitting, run, reset } = useForm(
  {
    feature_id: [{ type: 'required', msg: '请选择 Feature' }],
    title: [{ type: 'required', msg: '请输入标题' }],
  },
  { feature_id: null as number | null, requirement_id: 0, title: '', preconditions: '', steps: '', expected: '' },
)

// Clear the requirement selection when feature changes (the entry list varies by feature)
watch(
  () => form.feature_id,
  (fid) => {
    form.requirement_id = 0
    loadRequirements(fid)
  },
)

async function loadRequirements(fid: number | null) {
  if (!fid) {
    requirements.value = []
    return
  }
  try {
    const { data } = await api.get(`/features/${fid}/requirements`, { _silent: true })
    requirements.value = data || []
  } catch {
    requirements.value = []
  }
}

watch(
  () => props.open,
  async (open) => {
    if (!open) return
    reset()
    caseRow.value = null
    try {
      if (!features.value.length) {
        const { data } = await api.get('/features', { _silent: true, _skipProject: true })
        features.value = data || []
      }
      if (props.caseId) {
        // No single-item GET endpoint: the list endpoint returns all fields, backfill from the row matched by id
        loadingRow.value = true
        const { data } = await api.get('/test-cases', { _silent: true, _skipProject: true })
        caseRow.value = (data || []).find((c: any) => c.id === props.caseId) || null
        if (caseRow.value) {
          Object.assign(form, {
            feature_id: caseRow.value.feature_id,
            requirement_id: caseRow.value.requirement_id || 0,
            title: caseRow.value.title,
            preconditions: caseRow.value.preconditions || '',
            steps: caseRow.value.steps || '',
            expected: caseRow.value.expected || '',
          })
        }
      } else if (props.presetFeatureId) {
        form.feature_id = props.presetFeatureId
      }
    } finally {
      loadingRow.value = false
    }
  },
)

async function save() {
  await run(async () => {
    const fid = form.feature_id!
    const rid = form.requirement_id || 0
    try {
      if (props.caseId) {
        // PUT with full-field semantics (backend Updates map covers feature_id/requirement_id/result/env_runtime)
        await api.put(`/test-cases/${props.caseId}`, {
          ...caseRow.value,
          feature_id: fid,
          requirement_id: rid,
          title: form.title,
          preconditions: form.preconditions,
          steps: form.steps,
          expected: form.expected,
        })
        toast('用例已保存', 'success')
      } else {
        await api.post('/test-cases', {
          feature_id: fid,
          requirement_id: rid,
          title: form.title,
          preconditions: form.preconditions,
          steps: form.steps,
          expected: form.expected,
        })
        toast('用例已创建', 'success')
      }
      emit('saved')
    } catch {
      // Failure toasts come from the http.ts interceptor; the modal stays open for retry
    }
  })
}
</script>
