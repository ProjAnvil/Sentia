<template>
  <!-- Create / rename group (ADR 0003 light entry). e2e anchors: placeholder "如：订单服务", footer "创建" (exact), #err-gname. -->
  <AppModal :open="dlg" :title="groupEdit ? t('apis.renameTitle') : t('apis.createGroup')" @close="dlg = false">
    <div class="space-y-3">
      <p class="text-xs text-base-content/40 -mt-2">{{ t('apis.requiredHint') }}</p>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('apis.groupNameLegend') }}<span class="text-error" aria-hidden="true">*</span></legend>
        <input
          v-model.trim="gForm.name" class="input input-bordered w-full" :placeholder="t('apis.groupNamePh')"
          :class="{ 'input-error': groupErrors.name }" :aria-invalid="!!groupErrors.name"
          :aria-describedby="groupErrors.name ? 'err-gname' : undefined"
        />
        <p v-if="groupErrors.name" id="err-gname" class="text-xs text-error mt-1" role="alert">{{ t('apis.errName') }}</p>
      </fieldset>
      <fieldset class="fieldset">
        <legend class="fieldset-legend">{{ t('apis.attachLegend') }}</legend>
        <p class="text-xs text-base-content/40 -mt-1 mb-1">{{ t('apis.attachOptionalHint') }}</p>
        <div v-if="repos.length" class="flex flex-col max-h-48 overflow-y-auto rounded border border-base-200 divide-y divide-base-200">
          <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 px-3 py-1">
            <input v-model="groupRepoIds" type="checkbox" class="checkbox checkbox-xs" :value="r.id" />
            <span class="label-text text-sm truncate">{{ r.name }}</span>
          </label>
        </div>
        <p v-else class="text-xs text-base-content/40">{{ t('apis.noReposHint') }}</p>
      </fieldset>
    </div>
    <div class="modal-action">
      <button class="btn" :disabled="groupSaving" @click="dlg = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="groupSaving" @click="saveGroup">
        <span v-if="groupSaving" class="loading loading-spinner loading-sm"></span>{{ groupEdit ? t('apis.save') : t('apis.createBtn') }}
      </button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// One modal for create + rename (null groupEdit means create). The name goes through useForm;
// repoIds stays separate. The create toast/selection stays with the orchestrator via the saved payload.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import { useForm } from '../../ui/useForm'
import { saveGroupAttach, attachNewGroup } from '../../ui/useGroupAttach'
import AppModal from '../../ui/AppModal.vue'
import type { ApiGroup, RepoGroupLink, RepoItem } from './types'

const props = defineProps<{ repos: RepoItem[]; repoLinks: RepoGroupLink[] }>()
/** gid=null → rename finished (refresh only); otherwise a group was created (attached = repo count, null = attach step failed midway) */
const emit = defineEmits<{ saved: [gid: number | null, attached: number | null] }>()

const { t } = useI18n()
const dlg = ref(false)
const groupEdit = ref<ApiGroup | null>(null)
const groupRepoIds = ref<number[]>([])
const groupSaving = ref(false)
const { form: gForm, errors: groupErrors, run: runGroupSave, reset: resetGroup } = useForm(
  { name: [{ type: 'required', msg: 'name' }] },
  { name: '' },
)

defineExpose({
  // open() = create (blank name, no attaches); open(group) = rename (name + current attaches prefilled)
  open(g?: ApiGroup) {
    groupEdit.value = g || null
    const attached = new Set(g ? props.repoLinks.filter((l) => l.group_id === g.id).map((l) => l.repo_id) : [])
    groupRepoIds.value = props.repos.filter((r) => attached.has(r.id)).map((r) => r.id)
    resetGroup({ name: g?.name || '' })
    dlg.value = true
  },
})

async function saveGroup() {
  if (groupSaving.value) return
  await runGroupSave(async () => {
    groupSaving.value = true
    // [new group id, attached count] on create; [null, null] on rename / failure (refresh either way)
    let created: [number | null, number | null] = [null, null]
    try {
      if (groupEdit.value) {
        const gid = groupEdit.value.id
        await api.patch(`/knot/groups/${gid}`, { name: gForm.name })
        if (await saveGroupAttach(gid, groupRepoIds.value)) dlg.value = false
      } else {
        const { data } = await api.post('/knot/groups', { name: gForm.name })
        const gid = data.data.id
        const done = await attachNewGroup(gid, groupRepoIds.value)
        // Close once the POST succeeds (avoids duplicate groups on retry); a mid-way attach failure no longer reports success
        dlg.value = false
        created = [gid, done]
      }
    } catch {
      // Failure toasts (incl. mid-way PUT failures) come from the http interceptor; the modal stays open for retry
    } finally {
      groupSaving.value = false
      // Refresh regardless of outcome: partially saved attaches must show in the sidebar badges / orphan summary
      emit('saved', created[0], created[1])
    }
  })
}
</script>
