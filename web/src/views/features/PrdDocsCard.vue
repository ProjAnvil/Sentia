<script setup lang="ts">
// PRD documents card (PRD multiformat spec §8): the feature's uploaded originals — name /
// format badge / status (transcribing rows show the images_done/images progress) / preview
// (PrdFilePreview dispatcher) / download / delete. Self-contained props-style component
// (ExecTab pattern): fetches GET /features/:id/prd on mount, refetches on featureId change,
// and polls every 5s ONLY while some document still lags (status parsing or images_done <
// images — the transcription cursors); usePolling's unmount stop rides the card's v-if.
// Rendering nothing when the list is empty keeps the detail page noise-free — the header's
// upload button is the empty state. Delete is prd:write-gated (DeniedButton affordance).
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../../api/http'
import { listPrdDocs, deletePrdDoc, getPrdFile, type PrdDoc } from '../../api/features'
import { toast, confirmDialog } from '../../ui/feedback'
import { usePolling } from '../../ui/usePolling'
import { useAuth } from '../../stores/auth'
import { rbacDeniedText } from '../../ui/labels'
import DeniedButton from '../../ui/DeniedButton.vue'
import { saveBlob } from '../../ui/download'
import PrdFilePreview from '../../ui/preview/PrdFilePreview.vue'
import type { PrdPreviewFile } from '../../ui/preview/kind'

const props = defineProps<{ featureId: number | string }>()
const { t } = useI18n()
const auth = useAuth()

// DELETE gate is prd:write alone (spec §7) — narrower than the header's dual-checked canWrite
const canPrdWrite = computed(() => auth.can('prd:write'))
const deniedText = rbacDeniedText(['prd:write'])

const docs = ref<PrdDoc[]>([])
const loadError = ref<any>(null)
const loading = ref(false)
const deletingId = ref<number | null>(null)

async function load(silent = false) {
  if (!silent) {
    loading.value = true
    loadError.value = null
  }
  try {
    const { data } = await listPrdDocs(props.featureId)
    docs.value = data?.items || []
  } catch (e) {
    if (!silent) loadError.value = e // polling failures degrade silently (usePolling contract)
  } finally {
    if (!silent) loading.value = false
  }
}

// ---------- transcription polling: 5s, only while some doc lags ----------
// parsing = upload still in flight server-side; images_done < images = background vision
// transcription running (spec §2: the cursors ARE the progress state). All caught up → stop.
const lagging = computed(() =>
  docs.value.some((d) => d.status === 'parsing' || (d.images > 0 && d.images_done < d.images)),
)
const polling = usePolling(async () => {
  await load(true)
})
watch(lagging, (v) => (v ? polling.start() : polling.stop()))

// Fresh-upload wake-up (header's upload modal emits saved): silent refresh so the new row
// appears without a page reload; the shell's own load() still refreshes the header fields.
defineExpose({ reload: () => load(true) })

onMounted(load)
// feature switch inside the detail shell: drop the stale list, refetch (polling re-evaluates)
watch(
  () => props.featureId,
  () => {
    docs.value = []
    load()
  },
)

// ---------- status cell ----------
function statusOf(d: PrdDoc): { key: string; cls: string; text: string } {
  if (d.status === 'parsing') return { key: 'parsing', cls: 'badge-warning', text: t('fd.prdStatusParsing') }
  if (d.status === 'failed') return { key: 'failed', cls: 'badge-error', text: t('fd.prdStatusFailed') }
  if (d.images > 0 && d.images_done < d.images) {
    return { key: 'transcribing', cls: 'badge-info', text: t('fd.prdTranscribing', { done: d.images_done, total: d.images }) }
  }
  return { key: 'ready', cls: 'badge-success', text: t('fd.prdStatusReady') }
}

// Format badge: extension from the mime whitelist mapping (PDF/DOCX/XLSX/TXT/MD display forms)
const FORMAT_LABEL: Record<string, string> = {
  'application/pdf': 'PDF',
  'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'DOCX',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'XLSX',
}
function formatOf(d: PrdDoc): string {
  if (FORMAT_LABEL[d.mime_type]) return FORMAT_LABEL[d.mime_type]
  if (d.mime_type.startsWith('text/markdown')) return 'MD'
  if (d.mime_type.startsWith('text/')) return 'TXT'
  return d.mime_type.split('/')[1]?.toUpperCase() || 'FILE'
}

function fmtSize(n: number): string {
  if (n >= 1048576) return `${(n / 1048576).toFixed(1)} MB`
  if (n >= 1024) return `${Math.round(n / 1024)} KB`
  return `${n} B`
}

// ---------- preview ----------
const previewDlg = ref(false)
const previewFile = ref<PrdPreviewFile | null>(null)
function openPreview(d: PrdDoc) {
  previewFile.value = { id: d.id, name: d.original_name, mime: d.mime_type, size: d.size }
  previewDlg.value = true
}

// ---------- download ----------
async function download(d: PrdDoc) {
  try {
    const { data } = await getPrdFile(props.featureId, d.id, true)
    saveBlob(data, d.original_name)
  } catch (e) { toast(errMsg(e), 'error') } // user-initiated: surface even though children fetch silently
}

// ---------- delete ----------
async function del(d: PrdDoc) {
  const ok = await confirmDialog(
    t('fd.prdDelConfirm', { name: d.original_name }),
    t('fd.prdDelTitle'),
    { tone: 'danger', confirmText: t('fd.prdDelConfirmBtn') },
  )
  if (!ok) return
  deletingId.value = d.id
  try {
    await deletePrdDoc(props.featureId, d.id)
    toast(t('fd.deletedToast'), 'success')
    load(true)
  } catch (e) { toast(errMsg(e), 'error') }
  finally { deletingId.value = null }
}
</script>

<template>
  <!-- Rendered only when documents exist (empty list = nothing to browse; the header's upload
       button is the affordance). Errors show inline with retry — the initial load is silent. -->
  <div v-if="docs.length || loadError" class="card bg-base-100 shadow-sm mt-4">
    <div class="card-body p-5">
      <h4 class="font-semibold mb-2">{{ t('fd.prdDocsTitle') }}</h4>

      <div v-if="loading" class="py-6 text-center">
        <span class="loading loading-spinner loading-sm"></span>
      </div>
      <div v-else-if="loadError" role="alert" class="alert alert-error py-2">
        <span class="text-sm">{{ errMsg(loadError) }}</span>
        <button class="btn btn-xs" @click="load()">{{ t('sysreq.retry') }}</button>
      </div>

      <table v-else class="table table-zebra table-sm">
        <thead>
          <tr>
            <th>{{ t('fd.colName') }}</th>
            <th>{{ t('fd.prdColStatus') }}</th>
            <th>{{ t('fd.prdColStats') }}</th>
            <th class="w-48"></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="d in docs" :key="d.id">
            <td class="max-w-72">
              <!-- name is the row's single preview entry (mirrors the requirements table's title button) -->
              <button
                class="btn btn-xs btn-ghost btn-link px-0 font-normal no-underline"
                :aria-label="t('fd.prdPreviewWithName', { name: d.original_name })"
                :title="t('fd.prdPreviewWithName', { name: d.original_name })"
                @click="openPreview(d)"
              >{{ d.original_name }}</button>
              <div class="text-xs text-base-content/50">{{ fmtSize(d.size) }} · {{ formatOf(d) }}</div>
            </td>
            <td>
              <span class="badge badge-sm" :class="statusOf(d).cls">
                <span v-if="statusOf(d).key === 'transcribing' || statusOf(d).key === 'parsing'" class="loading loading-spinner loading-xs mr-1"></span>{{ statusOf(d).text }}
              </span>
            </td>
            <td class="text-xs whitespace-nowrap">{{ t('fd.prdDocStats', { n: d.chars, tables: d.tables, images: d.images }) }}</td>
            <td class="whitespace-nowrap text-right">
              <button class="btn btn-xs btn-ghost" :title="t('fd.prdPreviewWithName', { name: d.original_name })" @click="openPreview(d)">{{ t('fd.prdPreview') }}</button>
              <button class="btn btn-xs btn-ghost" :title="t('fd.prdDownloadTitle')" @click="download(d)">{{ t('fd.prdDownload') }}</button>
              <DeniedButton
                class="btn btn-xs btn-ghost text-error"
                :denied="!canPrdWrite"
                :denied-reason="deniedText"
                @click="del(d)"
              >
                <span v-if="deletingId === d.id" class="loading loading-spinner loading-xs"></span>{{ t('fd.del') }}
              </DeniedButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>

  <!-- Format-specific preview (pdf/docx/xlsx/image; download + close live on its shell) -->
  <PrdFilePreview :open="previewDlg" :file="previewFile" :feature-id="featureId" @close="previewDlg = false" />
</template>
