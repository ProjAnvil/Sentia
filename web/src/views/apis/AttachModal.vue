<template>
  <!-- Attach editing (P1-2 single main entry; scale-readiness D4/T6): RepoPicker (multi)
       replaces the bare full-list checkbox grid — server search / load-more / cross-filter
       chips at 100+ repos. The selection stays the FULL desired state; useGroupAttach
       computes the symmetric difference and commits it as ONE batch PUT (platform
       hardening T5: the server applies the per-repo write-backs in a single
       transaction — a failure writes nothing and the modal stays open for a retry).
       Cancel-revert is this wrapper's job per the picker contract: snapshot the ids on
       open, restore them when closing without a save. The progress line + side-effect
       hint ride the picker's footer slot (no site copy lost to the swap). -->
  <RepoPicker
    :open="dlg"
    mode="multi"
    :model-value="attachIds"
    :projects="project.projects"
    :title="t('apis.attachModalTitle', { name: attachGroup?.name || '' })"
    @update:model-value="attachIds = $event as number[]"
    @confirm="saveAttach"
    @close="cancelAttach"
  >
    <template #footer>
      <!-- Save progress (single batch request over the changed repos): writing n/total… -->
      <p v-if="attachProgress" class="mt-3 text-xs text-info">{{ t('apis.attachProgress', { done: attachProgress.done, total: attachProgress.total }) }}</p>
      <p class="mt-3 text-xs text-base-content/50">{{ t('apis.attachSideEffect') }}</p>
    </template>
  </RepoPicker>
</template>

<script setup lang="ts">
// The checkbox selection (now the picker's) is the full desired state; useGroupAttach
// computes the symmetric difference and commits it as ONE batch PUT (single transaction
// server-side). The picker fetches its own server list, so the old `repos` prop (the
// page's full preloaded array) is gone.
// Project facet source (final review I3): the useProject store — the same option-list
// singleton as the sidebar switcher / Repos.vue — instead of reintroducing a repos-style
// page prop; ensureLoaded() is a cached no-op once any page has loaded the switcher.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from '../../ui/feedback'
import { saveGroupAttach } from '../../ui/useGroupAttach'
import RepoPicker from '../../ui/RepoPicker.vue'
import { useProject } from '../../stores/project'
import type { ApiGroup } from './types'

const emit = defineEmits<{ saved: [] }>()

const { t } = useI18n()
const project = useProject()

const dlg = ref(false)
const attachGroup = ref<ApiGroup | null>(null)
const attachIds = ref<number[]>([]) // picker live selection; an empty array is allowed = detach all
const attachSaving = ref(false)
const attachProgress = ref<{ done: number; total: number } | null>(null)
// Cancel-revert snapshot (picker contract): taken on open, restored on close-without-save
let attachSnapshot: number[] = []

defineExpose({
  open(group: ApiGroup, attachedIds: number[]) {
    project.ensureLoaded() // picker facet options (cached store; failures degrade to no facet)
    attachGroup.value = group
    attachIds.value = [...attachedIds]
    attachSnapshot = [...attachedIds]
    attachProgress.value = null
    dlg.value = true
  },
})

// cancel / Esc / backdrop: revert the live edits to the open-time snapshot (the picker's
// live v-model means the wrapper owns the restore). Mid-save closes are ignored — parity
// with the old footer cancel being :disabled="attachSaving".
function cancelAttach() {
  if (attachSaving.value) return
  attachIds.value = [...attachSnapshot]
  dlg.value = false
}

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
      // Batch failure is all-or-nothing (single transaction): nothing was written; the
      // modal stays open and the toast comes from the interceptor, contextual copy here.
      toast(t('apis.attachFailedToast'), 'warning')
    }
  } catch {
    // Initial mapping fetch failed: the interceptor toasts; the modal stays open for retry
  } finally {
    attachSaving.value = false
  }
  emit('saved')
}
</script>
