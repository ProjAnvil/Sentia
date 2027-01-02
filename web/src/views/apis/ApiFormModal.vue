<template>
  <!-- Create / edit API (AppModal + useForm, A3: group/name/path required, Schema JSON field-level validation).
       e2e anchors: the group select is the modal's first select; placeholder option "选择分组…" disabled;
       #err-* role=alert rows; the save button stays enabled (submit-on-demand). -->
  <AppModal :open="dlg" :title="form.id ? t('apis.editTitle') : t('apis.createApi')" max-w="max-w-2xl" @close="dlg = false">
    <div class="flex flex-col gap-3">
      <p class="text-xs text-base-content/40 -mt-2">{{ t('apis.requiredHint') }}</p>
      <div class="grid grid-cols-12 cols-1 sm:cols-2 gap-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.groups') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <!-- Create: explicit group pick (default = currently selected group; the disabled placeholder mirrors the defect-feature pattern) -->
          <select
            v-if="!form.id"
            v-model="form.groupId"
            class="select select-bordered w-full"
            :class="{ 'select-error': errors.groupId }"
            :aria-invalid="!!errors.groupId"
            :aria-describedby="errors.groupId ? 'err-groupId' : undefined"
          >
            <option :value="null" disabled>{{ t('apis.pickGroup') }}</option>
            <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
          </select>
          <!-- Edit: group locked (same readonly copy pattern as the template kind lock); groupId is still submitted as the original value -->
          <p v-else class="text-sm py-2">{{ groupNameOf(form.groupId) }}<span class="text-xs text-base-content/40 ml-1">{{ t('apis.locked') }}</span></p>
          <p v-if="errors.groupId" id="err-groupId" class="text-xs text-error mt-1" role="alert">{{ t('apis.errGroup') }}</p>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.colName') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.name"
            class="input input-bordered w-full"
            :placeholder="t('apis.namePh')"
            :class="{ 'input-error': errors.name }"
            :aria-invalid="!!errors.name"
            :aria-describedby="errors.name ? 'err-name' : undefined"
          />
          <p v-if="errors.name" id="err-name" class="text-xs text-error mt-1" role="alert">{{ t('apis.errName') }}</p>
        </fieldset>
      </div>
      <div class="grid grid-cols-12 cols-1 sm:cols-3 gap-3">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.colType') }}</legend>
          <select v-model="form.type" class="select select-bordered w-full"><option value="HTTP">HTTP</option><option value="RPC">RPC</option></select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.method') }}</legend>
          <select v-model="form.method" class="select select-bordered w-full" :disabled="form.type === 'RPC'">
            <option v-for="m in ['GET', 'POST', 'PUT', 'DELETE', 'PATCH']" :key="m" :value="m">{{ m }}</option>
          </select>
        </fieldset>
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('apis.colPath') }}<span class="text-error" aria-hidden="true">*</span></legend>
          <input
            v-model="form.endpoint"
            class="input input-bordered w-full"
            placeholder="/api/v1/orders"
            :class="{ 'input-error': errors.endpoint }"
            :aria-invalid="!!errors.endpoint"
            :aria-describedby="errors.endpoint ? 'err-endpoint' : undefined"
          />
          <p v-if="errors.endpoint" id="err-endpoint" class="text-xs text-error mt-1" role="alert">{{ t('apis.errEndpoint') }}</p>
        </fieldset>
      </div>
      <fieldset class="fieldset"><legend class="fieldset-legend">{{ t('apis.noteLegend') }}</legend><textarea v-model="form.note" class="textarea textarea-bordered w-full" rows="2"></textarea></fieldset>
      <SchemaEditor v-model:req="form.reqSchema" v-model:resp="form.respSchema" :req-error="errors.reqSchema" :resp-error="errors.respSchema" />
    </div>
    <div class="modal-action">
      <button class="btn" @click="dlg = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="saving" @click="save">
        <span v-if="saving" class="loading loading-spinner loading-sm"></span>{{ t('apis.save') }}
      </button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// Owns the whole create/edit flow: fetching the parameter trees for edit (they only exist in
// GET /knot/apis/:id's flat parameters), validation, and the save orchestration
// (POST/PATCH + one PUT /parameters per non-blank schema side).
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { toast } from '../../ui/feedback'
import { useForm } from '../../ui/useForm'
import { isJsonOrEmpty, paramsToSchemaText, schemaToNodes } from '../../ui/knotSchema'
import AppModal from '../../ui/AppModal.vue'
import SchemaEditor from './SchemaEditor.vue'
import type { ApiGroup, ApiItem } from './types'

const props = defineProps<{ groups: ApiGroup[] }>()
const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()

const dlg = ref(false)
const saving = ref(false)
// msgs are truthy markers; display copy comes from t('apis.err*') in the template (locale-safe)
const { form, errors, run: runSave, reset: resetForm } = useForm(
  {
    groupId: [{ type: 'required', msg: 'groupId' }],
    name: [{ type: 'required', msg: 'name' }],
    endpoint: [{ type: 'required', msg: 'endpoint' }],
    reqSchema: [{ type: 'custom', msg: 'reqSchema', check: (v: string) => isJsonOrEmpty(v) }],
    respSchema: [{ type: 'custom', msg: 'respSchema', check: (v: string) => isJsonOrEmpty(v) }],
  },
  { id: null as number | null, groupId: null as number | null, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' },
)

defineExpose({
  // Create no longer requires a selected group up front: the modal defaults to the
  // current group but the group select is an explicit required pick (apis-entry).
  openCreate(defaultGroupId: number | null) {
    resetForm({ id: null, groupId: defaultGroupId, name: '', type: 'HTTP', method: 'GET', endpoint: '', note: '', reqSchema: '', respSchema: '' })
    dlg.value = true
  },
  async openEdit(row: ApiItem) {
    try {
      // Parameter trees only exist in the flat parameters of GET /knot/apis/:id; rebuild the request/response trees after fetching
      const { data } = await api.get(`/knot/apis/${row.id}`)
      const d = data.data
      resetForm({
        id: d.id, groupId: d.groupId, name: d.name, type: d.type, method: d.method || 'GET',
        endpoint: d.endpoint, note: d.note || '',
        reqSchema: paramsToSchemaText(d.parameters || [], 'request'),
        respSchema: paramsToSchemaText(d.parameters || [], 'response'),
      })
      dlg.value = true
    } catch (e) { toast(errMsg(e), 'error') }
  },
})

function groupNameOf(gid: number | null): string {
  return props.groups.find((g) => g.id === gid)?.name ?? t('apis.unknownGroup')
}

async function save() {
  if (saving.value) return
  await runSave(async () => {
    const f = { ...form }
    // groupId is always submitted with the body: required on create; on edit the field is locked in the UI, so the value is the original group
    const base = { groupId: f.groupId, name: f.name.trim(), endpoint: f.endpoint.trim(), method: f.type === 'HTTP' ? f.method : '', type: f.type, note: f.note || '' }
    const req = f.reqSchema.trim() ? JSON.parse(f.reqSchema) : undefined
    const resp = f.respSchema.trim() ? JSON.parse(f.respSchema) : undefined
    saving.value = true
    try {
      let id = f.id as number
      if (id) await api.patch(`/knot/apis/${id}`, base)
      else id = (await api.post('/knot/apis', base)).data.data.id
      // request/response each submit their parameter tree; blank skips it (stored parameters are not overwritten)
      if (req !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'request', parameters: schemaToNodes(req) })
      if (resp !== undefined) await api.put(`/knot/apis/${id}/parameters`, { paramType: 'response', parameters: schemaToNodes(resp) })
      dlg.value = false
      emit('saved')
    } catch (e) { toast(errMsg(e), 'error') } finally { saving.value = false }
  })
}
</script>
