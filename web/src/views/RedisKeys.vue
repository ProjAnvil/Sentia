<template>
  <div>
    <div class="flex justify-end mb-3">
      <DeniedButton
        class="btn btn-primary btn-sm"
        :denied="!canWrite"
        :denied-reason="deniedText"
        @click="openCreate"
      >{{ t('rk.create') }}</DeniedButton>
    </div>

    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="8"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('rk.searchPh'), predicate: matchKey }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('rk.colKey') }}</th><th>TTL</th><th>{{ t('rk.colValueStruct') }}</th><th>{{ t('rk.colSerialization') }}</th><th>{{ t('rk.colScenario') }}</th><th>{{ t('rk.colRepo') }}</th><th>{{ t('rk.colFeature') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td><code class="text-xs">{{ row.key_pattern }}</code></td>
          <td>{{ row.ttl }}</td>
          <td>{{ row.value_struct }}</td>
          <td>{{ row.serialization }}</td>
          <td class="max-w-64 truncate" :title="row.scenario">{{ row.scenario }}</td>
          <td>{{ row.repo_name }}</td>
          <td>{{ features.find(f => f.id === row.feature_id)?.title || '—' }}</td>
          <td class="text-right">
            <DeniedButton class="btn btn-xs btn-ghost text-error" :denied="!canWrite" :denied-reason="deniedText" @click="del(row)">{{ t('rk.del') }}</DeniedButton>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">
          {{ t('rk.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="openCreate">{{ t('rk.register') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('rk.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('rk.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <!-- Entry (AppModal + useForm: key, purpose required) -->
    <AppModal :open="dlg" :title="t('rk.entryTitle')" @close="dlg = false">
      <div class="space-y-3">
        <p class="text-xs text-base-content/40 -mt-2">{{ t('rk.requiredHint') }}</p>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colRepo') }}</legend>
          <select v-model="form.repo_id" class="select select-bordered w-full">
            <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.featureOptional') }}</legend>
          <select v-model="form.feature_id" class="select select-bordered w-full">
            <option :value="0">{{ t('rk.noFeature') }}</option>
            <option v-for="f in features" :key="f.id" :value="f.id">{{ f.title }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colKey') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.key_pattern"
            class="input input-bordered w-full"
            placeholder="acct:balance:{uid}"
            :class="{ 'input-error': errors.key_pattern }"
            :aria-invalid="!!errors.key_pattern"
            :aria-describedby="errors.key_pattern ? 'err-key_pattern' : undefined"
          />
          <p v-if="errors.key_pattern" id="err-key_pattern" class="text-xs text-error mt-1" role="alert">{{ t('rk.errKey') }}</p>
        </fieldset>
        <div class="grid grid-cols-3 gap-3">
          <fieldset class="fieldset"><legend class="fieldset-legend">TTL</legend><input v-model="form.ttl" class="input input-bordered w-full" placeholder="300s" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('rk.colValueStruct') }}</legend><input v-model="form.value_struct" class="input input-bordered w-full" placeholder="string / hash" /></fieldset>
          <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('rk.colSerialization') }}</legend><input v-model="form.serialization" class="input input-bordered w-full" placeholder="json / protobuf" /></fieldset>
        </div>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('rk.colScenario') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <textarea
            v-model="form.scenario"
            class="textarea textarea-bordered w-full"
            :class="{ 'textarea-error': errors.scenario }"
            :aria-invalid="!!errors.scenario"
            :aria-describedby="errors.scenario ? 'err-scenario' : undefined"
          ></textarea>
          <p v-if="errors.scenario" id="err-scenario" class="text-xs text-error mt-1" role="alert">{{ t('rk.errScenario') }}</p>
        </fieldset>
      </div>
      <div class="modal-action">
        <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">
          <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('rk.save') }}
        </button>
      </div>
    </AppModal>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { useForm } from '../ui/useForm'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('entity:write'))
const deniedText = rbacDeniedText(['entity:write'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const dlg = ref(false)
const saving = ref(false)

// P1-7 jump context (redis_key entity target page)
const highlightId = ref<number | null>(null)
onMounted(() => {
  const focus = Number(route.query.focus)
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  if (focus > 0) highlightId.value = focus
  if (focus > 0 || kw) router.replace({ query: {} })
})

const { form, errors, run, reset } = useForm(
  {
    // msgs are truthy markers; display copy comes from t('rk.err*') in the template (locale-safe)
    key_pattern: [{ type: 'required', msg: 'key_pattern' }],
    scenario: [{ type: 'required', msg: 'scenario' }],
  },
  { repo_id: null as number | null, feature_id: 0, key_pattern: '', ttl: '', value_struct: '', serialization: '', scenario: '' },
)

const { data, loading, error, reload } = useAsyncPage(async () => {
  const [{ data: l }, { data: r }, { data: f }] = await Promise.all([
    api.get('/redis-keys', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
    api.get('/features', { _silent: true, _skipProject: true }),
  ])
  return { list: l || [], repos: r || [], features: f || [] }
})
const list = computed(() => data.value?.list || [])
const repos = computed(() => data.value?.repos || [])
const features = computed(() => data.value?.features || [])

const matchKey = (row: any, kw: string) =>
  `${row.key_pattern} ${row.scenario || ''} ${row.repo_name || ''}`.toLowerCase().includes(kw.toLowerCase())

// No permission guards: every write entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
function openCreate() {
  reset({ repo_id: repos.value[0]?.id ?? null })
  dlg.value = true
}
async function save() {
  await run(async () => {
    saving.value = true
    try {
      await api.post('/redis-keys', form)
      dlg.value = false
      reload()
    } catch (e) { toast(errMsg(e), 'error') }
    finally { saving.value = false }
  })
}
async function del(row: any) {
  if (!(await confirmDialog(t('rk.deleteConfirm', { key: row.key_pattern }), undefined, { tone: 'danger' }))) return
  try {
    await api.delete(`/redis-keys/${row.id}`)
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
}
</script>
