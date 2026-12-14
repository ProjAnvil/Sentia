<template>
  <div>
    <DataTable
      v-model:page="page"
      v-model:keyword="keyword"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="6"
      :highlight-id="highlightId"
      :searchable="{ placeholder: t('rel.searchPh'), predicate: matchRelease }"
      @retry="reload"
    >
      <template #columns>
        <th>{{ t('rel.colVersion') }}</th><th>{{ t('rel.colFeature') }}</th><th>{{ t('rel.colStatus') }}</th><th>CI Webhook</th><th>{{ t('rel.colCreatedAt') }}</th><th></th>
      </template>
      <template #row="{ row, highlighted }">
        <tr :class="highlighted ? 'ring-1 ring-primary bg-primary/10' : ''" :data-highlight="highlighted || undefined">
          <td class="font-mono">
            <!-- Shareable-detail ruling (2026-11-20): the row itself opens the detail —
                 a right panel whose state rides ?release=<key|id> in the URL. -->
            <button
              class="btn btn-xs btn-ghost btn-link px-0 font-mono no-underline"
              :aria-label="t('rel.openDetail', { version: row.version })"
              :data-testid="`rel-open-${row.id}`"
              @click="openDetail(row)"
            >{{ row.version }}</button>
          </td>
          <td>{{ row.feature_title }}</td>
          <td><StatusBadge size="sm" :name="releaseStatusName(row.status)" :cls="releaseStatusBadgeClass(row.status)" />
            <p class="text-xs">{{ t('rel.production') }} · {{ t(`rel.state.${row.production_status || 'unconfirmed'}`) }}</p>
          </td>
          <td class="max-w-48 truncate text-xs" :title="row.webhook_status">{{ row.webhook_status }}</td>
          <td class="text-xs">{{ row.created_at }}</td>
          <td class="text-right whitespace-nowrap">
            <DeniedButton
              v-if="row.status === 'draft'"
              class="btn btn-xs btn-ghost text-primary"
              :denied="!canConfirm"
              :denied-reason="deniedText"
              :disabled="busyId === row.id"
              @click="archive(row)"
            ><span v-if="busyId === row.id" class="loading loading-spinner loading-xs"></span>{{ t('rel.archive') }}</DeniedButton>
            <DeniedButton
              class="btn btn-xs btn-ghost"
              :denied="!canConfirm"
              :denied-reason="deniedText"
              :disabled="busyId === row.id"
              @click="resend(row)"
          >{{ t('rel.resend') }}</DeniedButton>
          </td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <template v-if="sourceTotal === 0">{{ t('rel.emptyGuide') }}</template>
        <template v-else>
          {{ t('rel.emptyFiltered') }} <button class="btn btn-xs" @click="keyword = ''">{{ t('rel.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>

    <ReleaseDetailPanel :open="detailOpen" :release-id="detailId" @close="closeDetail" @changed="reload" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast, confirmDialog } from '../ui/feedback'
import { useAsyncPage } from '../ui/useAsyncPage'
import DataTable from '../ui/DataTable.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import ReleaseDetailPanel from './releases/ReleaseDetailPanel.vue'
import { releaseStatusName, releaseStatusBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
// Archive / resend webhook require gate:confirm on the backend
const canConfirm = computed(() => auth.can('gate:confirm'))
const deniedText = rbacDeniedText(['gate:confirm'])

const route = useRoute()
const router = useRouter()
const page = ref(1)
const keyword = ref('')
const busyId = ref<number | null>(null)

// Detail panel + URL sync (?release=<key|id>): the panel state lives in the address
// bar — a colleague can open the same release straight from a shared link.
const detailOpen = ref(false)
const detailId = ref<number | null>(null)

// P1-7 jump context (release entity target page). Human-key cutover: ?focus=<key> resolves
// to the row id once the list lands.
const highlightId = ref<number | null>(null)
const focusKey = ref('')
onMounted(() => {
  const f = route.query.focus
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  focusKey.value = String(Array.isArray(f) ? f[0] : f || '')
  // Clear consumed jump params but PRESERVE ?release= (shared deep links, 2026-11-20).
  if (focusKey.value || kw) {
    const rest = { ...route.query }
    delete rest.focus
    delete rest.keyword
    router.replace({ query: rest })
  }
})

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/releases', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])
watch(list, (rows) => {
  if (!rows?.length) return
  if (focusKey.value) {
    const row = rows.find((r) => String(r.key || '') === focusKey.value)
    if (row) {
      focusKey.value = ''
      highlightId.value = row.id
    }
  }
  // Shared link (?release=RL0001 / numeric id): open the detail panel on arrival.
  if (pendingDetail.value) {
    const row = rows.find((r) => (r.key || String(r.id)) === pendingDetail.value)
    if (row) {
      detailId.value = row.id
      detailOpen.value = true
    }
    pendingDetail.value = ''
  }
}, { immediate: true })

const matchRelease = (row: any, kw: string) =>
  `${row.version} ${row.feature_title || ''}`.toLowerCase().includes(kw.toLowerCase())

// openDetail: prefer the human key in the URL, fall back to the numeric id (legacy
// rows); deep-link mount resolution runs once the list has landed (below).
const pendingDetail = ref(String(Array.isArray(route.query.release) ? route.query.release[0] : route.query.release || ''))
function syncDetailQuery(v: string) {
  const rest = { ...route.query }
  if (v) rest.release = v
  else delete rest.release
  router.replace({ query: rest })
}
function openDetail(row: any) {
  detailId.value = row.id
  detailOpen.value = true
  syncDetailQuery(row.key || String(row.id))
}
function closeDetail() {
  detailOpen.value = false
  syncDetailQuery('')
}

// No permission guards: archive/resend entries are DeniedButtons, which intercept a denied
// click with an explaining toast before these handlers can run (disabled-semantics matrix).
async function archive(row: any) {
  const ok = await confirmDialog(
    t('rel.archiveConfirmText'),
    t('rel.archiveConfirmTitle', { version: row.version }),
    { tone: 'danger', confirmText: t('rel.archiveConfirmBtn') },
  )
  if (!ok) return
  busyId.value = row.id
  try {
    await api.post(`/releases/${row.id}/archive`)
    toast(t('rel.archivedToast', { version: row.version }), 'success')
    reload()
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busyId.value = null }
}

// Resend webhook (danger confirm: external systems may re-run deployment actions)
async function resend(row: any) {
  const ok = await confirmDialog(
    t('rel.resendConfirmText', { version: row.version }),
    t('rel.resendConfirmTitle'),
    { tone: 'danger', confirmText: t('rel.resendConfirmBtn') },
  )
  if (!ok) return
  busyId.value = row.id
  try {
    await api.post(`/releases/${row.id}/resend-webhook`)
    toast(t('rel.resentToast'), 'success')
    setTimeout(reload, 1500) // keep the existing delayed-refresh semantics (waiting for the CI callback to update status)
  } catch (e) { toast(errMsg(e), 'error') }
  finally { busyId.value = null }
}
</script>
