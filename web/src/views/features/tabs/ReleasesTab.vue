<script setup lang="ts">
// Releases tab (batch3 task E step 5): release rows — props-style tab (appendix §4:
// { releases, archiving } + reload emit; canWrite/deniedText ride along because the
// tab has no ctx). archiving is a two-way prop (update:archiving): the spinner id
// stays in the shell's ref while the danger-confirmed archive action lives here.
// The edit action opens the ReleaseModal child; its saved bubbles up as reload.
// Batch3 final review I-2: the archive action gates on gate:confirm (the backend's
// POST /releases/:id/archive permission code), so canConfirm/confirmDeniedText ride
// along too — expressed as a DeniedButton plus a handler guard (double-locked).
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { archiveRelease as archiveReleaseApi } from '../../../api/features'
import { toast, confirmDialog } from '../../../ui/feedback'
import DeniedButton from '../../../ui/DeniedButton.vue'
import StatusBadge from '../../../ui/StatusBadge.vue'
import ReleaseModal from '../modals/ReleaseModal.vue'
import { releaseStatusName, releaseStatusBadgeClass } from '../../../ui/labels'

const props = withDefaults(
  defineProps<{
    releases?: any[]
    archiving?: number | null
    canWrite?: boolean
    deniedText?: string
    canConfirm?: boolean
    confirmDeniedText?: string
  }>(),
  { releases: () => [], archiving: null, canWrite: false, deniedText: '', canConfirm: false, confirmDeniedText: '' },
)
const emit = defineEmits<{ reload: []; 'update:archiving': [number | null] }>()
const { t } = useI18n()

const relDlg = ref(false)
const relRow = ref<any>(null)
// No canWrite guard: the row edit entry is a DeniedButton, which intercepts a denied
// click with an explaining toast before this handler can run (disabled-semantics matrix).
function editRelease(rel: any) {
  relRow.value = rel
  relDlg.value = true
}

// Archive the release (danger confirm: locked read-only, irreversible)
async function archiveRelease(rel: any) {
  if (!props.canConfirm) return // backend gate: POST /releases/:id/archive requires gate:confirm
  const ok = await confirmDialog(
    t('fd.archiveConfirmBody'),
    t('fd.archiveConfirmTitle', { version: rel.version }),
    { tone: 'danger', confirmText: t('fd.archiveConfirmBtn') },
  )
  if (!ok) return
  emit('update:archiving', rel.id)
  try {
    await archiveReleaseApi(rel.id)
    toast(t('fd.archivedToast', { version: rel.version }), 'success')
    emit('reload')
  } catch (e) { toast(errMsg(e), 'error') }
  finally { emit('update:archiving', null) }
}
</script>

<template>
  <div>
    <div v-for="rel in releases" :key="rel.id" class="mb-3">
      <div class="flex items-center gap-2">
        <b>{{ rel.version }}</b>
        <StatusBadge size="xs" :name="releaseStatusName(rel.status)" :cls="releaseStatusBadgeClass(rel.status)" />
        <DeniedButton class="btn btn-xs btn-ghost" :denied="!canWrite" :denied-reason="deniedText" @click="editRelease(rel)">{{ t('fd.edit') }}</DeniedButton>
        <!-- I-2: archive's backend permission code is gate:confirm (not feature:write), so the
             denial rides canConfirm/confirmDeniedText; archiving-id stays a native state disable. -->
        <DeniedButton
          v-if="rel.status === 'draft'"
          class="btn btn-xs btn-ghost text-primary"
          :denied="!canConfirm"
          :denied-reason="confirmDeniedText"
          :disabled="archiving === rel.id"
          @click="archiveRelease(rel)"
        >
          <span v-if="archiving === rel.id" class="loading loading-spinner loading-xs"></span>{{ t('fd.archive') }}
        </DeniedButton>
      </div>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-2 mt-1 max-h-40 overflow-auto">{{ rel.release_note }}</pre>
    </div>
    <p v-if="!releases.length" class="text-xs text-base-content/40">{{ t('fd.none') }}</p>
    <ReleaseModal :open="relDlg" :row="relRow" @close="relDlg = false" @saved="emit('reload')" />
  </div>
</template>
