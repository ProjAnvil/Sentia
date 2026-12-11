<template>
  <div>
    <div class="flex flex-wrap items-end gap-2 mb-3">
      <div class="min-w-0">
        <h2 class="text-xl font-bold">{{ t('defectDrafts.title') }}</h2>
        <p class="text-xs text-base-content/50 mt-1">{{ t('defectDrafts.subtitle') }}</p>
      </div>
      <select
        v-model="status"
        class="select select-bordered select-sm w-40 ml-auto"
        :aria-label="t('defectDrafts.filterStatus')"
      >
        <option value="">{{ t('defectDrafts.statusAll') }}</option>
        <option value="draft">{{ t('defectDrafts.statusDraft') }}</option>
        <option value="confirmed">{{ t('defectDrafts.statusConfirmed') }}</option>
        <option value="rejected">{{ t('defectDrafts.statusRejected') }}</option>
      </select>
      <router-link class="btn btn-sm btn-ghost" to="/defects">{{ t('defectDrafts.backToList') }}</router-link>
    </div>

    <div v-if="loading" class="py-10 flex items-center justify-center gap-2" role="status">
      <span class="loading loading-spinner"></span><span class="text-sm text-base-content/50">{{ t('common.loading') }}</span>
    </div>
    <ErrorState
      v-else-if="error"
      :error="error"
      :title="t('defectDrafts.loadFailed')"
      @retry="load"
    />
    <div v-else-if="!drafts.length" class="alert alert-info text-sm">
      {{ status ? t('defectDrafts.emptyFiltered') : t('defectDrafts.empty') }}
    </div>
    <div v-else class="grid gap-3">
      <DefectDraftCard
        v-for="d in drafts"
        :key="d.id"
        :draft="d"
        :links="links[d.id] || []"
        :can-decide="canWrite"
        @confirm="onConfirm"
        @reject="onReject"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
// DefectDrafts: the human gate for review-agent findings. Evidence locations
// are repo-relative paths; resolveCodeJump turns each into a new-tab deep link
// into /materials/repos/:key?tab=code&path=...&line=...
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errMsg } from '../api/http'
import {
  listDefectDrafts, confirmDefectDraft, rejectDefectDraft,
  parseEvidence, type DefectDraft,
} from '../api/defectDrafts'
import { resolveCodeJump } from '../ui/codeJump'
import { toast, confirmDialog } from '../ui/feedback'
import { useAuth } from '../stores/auth'
import DefectDraftCard from '../ui/DefectDraftCard.vue'
import ErrorState from '../ui/ErrorState.vue'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('defect:write'))

const status = ref('')
const drafts = ref<DefectDraft[]>([])
const links = ref<Record<number, (string | null)[]>>({})
const loading = ref(false)
const error = ref<unknown>(null)
let seq = 0

async function load() {
  const my = ++seq
  loading.value = true
  error.value = null
  try {
    const { data } = await listDefectDrafts(status.value ? { status: status.value } : {})
    const rows: DefectDraft[] = Array.isArray(data) ? data : []
    if (my !== seq) return
    const next: Record<number, (string | null)[]> = {}
    for (const d of rows) {
      const hrefs: (string | null)[] = []
      for (const item of parseEvidence(d.evidence)) {
        hrefs.push(await resolveCodeJump(d.repo_id, item.file_line))
      }
      next[d.id] = hrefs
    }
    if (my !== seq) return
    drafts.value = rows
    links.value = next
  } catch (e) {
    if (my === seq) error.value = e
  } finally {
    if (my === seq) loading.value = false
  }
}

async function onConfirm(id: number) {
  try {
    const { data } = await confirmDefectDraft(id)
    toast(t('defectDrafts.confirmToast', { key: data?.defect_key || '' }), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function onReject(id: number) {
  const d = drafts.value.find((x) => x.id === id)
  const ok = await confirmDialog(
    t('defectDrafts.rejectConfirm', { title: d?.title || `#${id}` }),
    undefined,
    { tone: 'danger' },
  )
  if (!ok) return
  try {
    await rejectDefectDraft(id)
    toast(t('defectDrafts.rejectToast'), 'success')
    await load()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

watch(status, () => { void load() })
void load()
</script>
