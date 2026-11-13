<template>
  <!-- Attach editing (P1-2 single main entry): check repos, symmetric-difference write-back. -->
  <AppModal :open="dlg" :title="t('apis.attachModalTitle', { name: attachGroup?.name || '' })" max-w="max-w-xl" @close="dlg = false">
    <div class="max-h-[45vh] overflow-y-auto flex flex-col gap-1">
      <label v-for="r in repos" :key="r.id" class="label cursor-pointer justify-start gap-2 py-1">
        <input v-model="attachIds" type="checkbox" class="checkbox checkbox-sm checkbox-primary" :value="r.id" />
        <span class="label-text">{{ r.name }}</span>
      </label>
      <div v-if="!repos.length" class="text-sm text-base-content/40 py-4 text-center">{{ t('apis.noReposHint') }}</div>
    </div>
    <!-- Save progress (symmetric-difference PUT per repo): attaching n/total… -->
    <p v-if="attachProgress" class="mt-3 text-xs text-info">{{ t('apis.attachProgress', { done: attachProgress.done, total: attachProgress.total }) }}</p>
    <p class="mt-3 text-xs text-base-content/50">{{ t('apis.attachSideEffect') }}</p>
    <div class="modal-action">
      <button class="btn" :disabled="attachSaving" @click="dlg = false">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="attachSaving" @click="saveAttach">
        <span v-if="attachSaving" class="loading loading-spinner loading-sm"></span>{{ t('apis.save') }}
      </button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// The checkbox selection is the full desired state; useGroupAttach computes the symmetric
// difference and writes back one PUT per repo (stopping on failure — the modal stays open
// so a retry resumes from the latest mapping).
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from '../../ui/feedback'
import { saveGroupAttach } from '../../ui/useGroupAttach'
import AppModal from '../../ui/AppModal.vue'
import type { ApiGroup, RepoItem } from './types'

defineProps<{ repos: RepoItem[] }>()

const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()

const dlg = ref(false)
const attachGroup = ref<ApiGroup | null>(null)
const attachIds = ref<number[]>([]) // modal checkboxes; an empty array is allowed = detach all
const attachSaving = ref(false)
const attachProgress = ref<{ done: number; total: number } | null>(null)

defineExpose({
  open(group: ApiGroup, attachedIds: number[]) {
    attachGroup.value = group
    attachIds.value = [...attachedIds]
    attachProgress.value = null
    dlg.value = true
  },
})

async function saveAttach() {
  if (!attachGroup.value || attachSaving.value) return
  attachSaving.value = true
  attachProgress.value = { done: 0, total: 0 }
  try {
    const res = await saveGroupAttach(attachGroup.value.id, attachIds.value, {
      onProgress: (done, total) => (attachProgress.value = { done, total }),
    })
    if (res.ok) {
      dlg.value = false
      attachProgress.value = null
      toast(t('apis.attachSavedToast'), 'success')
    } else {
      // Mid-way failure: the modal stays open so it can resume; the first failure toast comes from the interceptor, contextual copy is added here
      toast(t('apis.attachFailedToast', { n: res.done + 1 }), 'warning')
    }
  } catch {
    // Initial mapping fetch failed: the interceptor toasts; the modal stays open for retry
  } finally {
    attachSaving.value = false
  }
  emit('saved')
}
</script>
