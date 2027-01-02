<template>
  <!-- URL-addressable release detail (2026-11-20 shareable-detail ruling): right
       DetailPanel instead of the old stateless preview modal. The page owns the
       ?release=<key> query; opening/closing syncs it so the view is shareable. -->
  <DetailPanel :open="open" :title="detail?.release.version ? `${detail.release.version}` : t('rel.detailTitle')" @close="emit('close')">
    <div v-if="loading" class="text-xs text-base-content/40 py-8 text-center">{{ t('common.loading') }}</div>
    <div v-else-if="error" class="text-xs text-error py-4">{{ error }}</div>
    <div v-else-if="detail" ref="mdRef" class="flex flex-col gap-4" data-testid="release-detail-body">
      <!-- Identity: key + version + status -->
      <div class="flex items-center gap-2 flex-wrap">
        <KeyBadge v-if="detail.release.key">{{ detail.release.key }}</KeyBadge>
        <StatusBadge size="sm" :name="releaseStatusName(detail.release.status)" :cls="releaseStatusBadgeClass(detail.release.status)" />
        <span class="text-xs text-base-content/50">{{ fmtDate(detail.release.created_at) }}</span>
      </div>

      <ProductionStatus v-if="detail.release.production_status" :release="detail.release" @changed="refresh++; emit('changed')" />
      <p v-else class="text-xs text-base-content/70">{{ t('rel.opsHint') }}</p>
      <button v-if="detail.release.status === 'draft' && auth.can('gate:confirm')" class="btn btn-sm" @click="editing = true">{{ t('fd.edit') }}</button>
      <button v-if="detail.waiting_run_id && auth.can('gate:confirm') && (auth.user?.is_admin || auth.groups.includes('operations'))"
        class="btn btn-sm btn-primary btn-outline min-h-10" :disabled="approving" @click="approveRelease">{{ t('rel.approve') }}</button>
      <ReleaseModal :open="editing" :row="detail.release" @close="editing = false" @saved="refresh++; emit('changed')" />

      <!-- Feature cross-link (nested key URL when the chain resolves): parent link → NEW TAB (ruling #2) -->
      <div class="text-sm">
        <p class="text-xs text-base-content/50 mb-1">{{ t('rel.colFeature') }}</p>
        <router-link
          v-if="detail.project_key && detail.feature_key"
          class="link link-hover underline"
          :to="`/projects/${detail.project_key}/features/${detail.feature_key}`"
          target="_blank"
          rel="noopener"
          :title="t('common.opensInNewTab')"
        >{{ detail.release.feature_title }}</router-link>
        <span v-else>{{ detail.release.feature_title }}</span>
      </div>

      <!-- Release note (md-rendered; XSS-safe by construction via markdown.ts) -->
      <div>
        <p class="text-xs text-base-content/50 mb-1">{{ t('rel.noteTitle') }}</p>
        <div class="md-body rounded border border-base-200 bg-base-200/40 p-3" v-html="noteHtml"></div>
      </div>

      <ReleaseChecklist :release="detail.release">
        <template #rollback>
          <div class="md-body rounded border border-warning/30 bg-warning/10 p-3" v-html="rollbackHtml"></div>
        </template>
      </ReleaseChecklist>

      <!-- CI payload (collapsed <details>; delivery status headline above it) -->
      <div v-if="detail.release.webhook_status" class="text-xs">
        <p class="text-base-content/50 mb-1">CI Webhook</p>
        <p class="truncate" :title="detail.release.webhook_status">{{ detail.release.webhook_status }}</p>
      </div>
      <details v-if="payloadPretty" class="text-xs">
        <summary class="cursor-pointer text-base-content/60 select-none">{{ t('rel.payloadTitle') }}</summary>
        <pre class="mt-2 whitespace-pre-wrap bg-base-200 rounded p-3 max-h-72 overflow-auto">{{ payloadPretty }}</pre>
      </details>
    </div>
  </DetailPanel>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../../api/http'
import { approveNode } from '../../api/features'
import { confirmDialog, toast } from '../../ui/feedback'
import DetailPanel from '../../ui/DetailPanel.vue'
import StatusBadge from '../../ui/StatusBadge.vue'
import KeyBadge from '../../ui/KeyBadge.vue'
import { renderMarkdown } from '../../ui/markdown'
import { useMermaid } from '../../ui/useMermaid'
import { releaseStatusBadgeClass, releaseStatusName } from '../../ui/labels'
import { fmtDate } from '../../ui/format'
import ReleaseChecklist from './ReleaseChecklist.vue'
import ProductionStatus from './ProductionStatus.vue'
import ReleaseModal from '../features/modals/ReleaseModal.vue'
import { useAuth } from '../../stores/auth'

const { t } = useI18n()

const props = defineProps<{ open: boolean; releaseId: number | null }>()
const emit = defineEmits<{ close: []; changed: [] }>()
const auth = useAuth()
const editing = ref(false)
const refresh = ref(0)
const approving = ref(false)

const detail = ref<any>(null)
const loading = ref(false)
const error = ref('')

async function approveRelease() {
  const { waiting_run_id, release } = detail.value
  if (!await confirmDialog(t('rel.approveHint', { version: release.version }), t('rel.approve'))) return
  approving.value = true
  try {
    await approveNode(waiting_run_id, 'B8', t('workflows.approveComment'))
    refresh.value++
    emit('changed')
  } catch (e) { toast(errMsg(e), 'error') }
  finally { approving.value = false }
}

watch(
  () => [props.open, props.releaseId, refresh.value] as const,
  async ([open, id]) => {
    editing.value = false
    if (!open || !id) return
    loading.value = true
    error.value = ''
    detail.value = null
    try {
      const { data } = await api.get(`/releases/${id}`, { _silent: true })
      detail.value = data
    } catch (e) {
      error.value = errMsg(e)
    } finally {
      loading.value = false
    }
  },
  { immediate: true },
)

const noteHtml = computed(() => renderMarkdown(detail.value?.release?.release_note || ''))
const rollbackHtml = computed(() => renderMarkdown(detail.value?.release?.checklist?.rollback?.text ?? detail.value?.release?.rollback_note ?? ''))
// Mermaid fences in the notes (2026-11-20): one coarse re-run over the detail body
// whenever either rendered note changes (or the panel body remounts for a new release).
const { mdRef } = useMermaid(() => noteHtml.value, () => rollbackHtml.value)
const payloadPretty = computed(() => {
  const raw = detail.value?.release?.payload_json
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
})
</script>
