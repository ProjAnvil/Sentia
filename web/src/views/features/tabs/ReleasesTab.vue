<script setup lang="ts">
// Releases tab (batch3 task E step 5): release rows — props-style tab (appendix §4:
// { releases, archiving } + reload emit; canWrite/deniedText ride along because the
// tab has no ctx). archiving is a two-way prop (update:archiving): the spinner id
// stays in the shell's ref while the danger-confirmed archive action lives here.
// The edit action opens the ReleaseModal child; its saved bubbles up as reload.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../../api/http'
import { archiveRelease as archiveReleaseApi } from '../../../api/features'
import { toast, confirmDialog } from '../../../ui/feedback'
import ReleaseModal from '../modals/ReleaseModal.vue'
import { releaseStatusName, releaseStatusBadgeClass } from '../../../ui/labels'

const props = withDefaults(
  defineProps<{ releases?: any[]; archiving?: number | null; canWrite?: boolean; deniedText?: string }>(),
  { releases: () => [], archiving: null, canWrite: false, deniedText: '' },
)
const emit = defineEmits<{ reload: []; 'update:archiving': [number | null] }>()
const { t } = useI18n()

const relDlg = ref(false)
const relRow = ref<any>(null)
function editRelease(rel: any) {
  if (!props.canWrite) return
  relRow.value = rel
  relDlg.value = true
}

// Archive the release (danger confirm: locked read-only, irreversible)
async function archiveRelease(rel: any) {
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
        <span class="badge badge-xs" :class="releaseStatusBadgeClass(rel.status)">{{ releaseStatusName(rel.status) }}</span>
        <button class="btn btn-xs btn-ghost" :class="{ 'btn-disabled': !canWrite }" :title="canWrite ? undefined : deniedText" @click="editRelease(rel)">{{ t('fd.edit') }}</button>
        <button v-if="rel.status === 'draft'" class="btn btn-xs btn-ghost text-primary" :disabled="archiving === rel.id" @click="archiveRelease(rel)">
          <span v-if="archiving === rel.id" class="loading loading-spinner loading-xs"></span>{{ t('fd.archive') }}
        </button>
      </div>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-2 mt-1 max-h-40 overflow-auto">{{ rel.release_note }}</pre>
    </div>
    <p v-if="!releases.length" class="text-xs text-base-content/40">{{ t('fd.none') }}</p>
    <ReleaseModal :open="relDlg" :row="relRow" @close="relDlg = false" @saved="emit('reload')" />
  </div>
</template>
