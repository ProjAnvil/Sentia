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
          <td class="font-mono">{{ row.version }}</td>
          <td>{{ row.feature_title }}</td>
          <td><span class="badge badge-sm" :class="releaseStatusBadgeClass(row.status)">{{ releaseStatusName(row.status) }}</span></td>
          <td class="max-w-48 truncate text-xs" :title="row.webhook_status">{{ row.webhook_status }}</td>
          <td class="text-xs">{{ row.created_at }}</td>
          <td class="text-right whitespace-nowrap">
            <button class="btn btn-xs btn-ghost" @click="preview(row)">{{ t('rel.view') }}</button>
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

    <AppModal :open="dlg" :title="current?.version || ''" max-w="max-w-2xl" @close="dlg = false">
      <h4 class="font-medium text-sm mt-1">Release Note</h4>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-56 overflow-auto">{{ current?.release_note }}</pre>
      <h4 class="font-medium text-sm mt-3">{{ t('rel.rollbackNote') }}</h4>
      <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 mt-1 max-h-40 overflow-auto">{{ current?.rollback_note }}</pre>
      <div class="modal-action"><button class="btn" @click="dlg = false">{{ t('rel.close') }}</button></div>
    </AppModal>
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
import AppModal from '../ui/AppModal.vue'
import DeniedButton from '../ui/DeniedButton.vue'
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
const dlg = ref(false)
const current = ref<any>(null)
const busyId = ref<number | null>(null)

// P1-7 jump context (release entity target page). Human-key cutover: ?focus=<key> resolves
// to the row id once the list lands.
const highlightId = ref<number | null>(null)
const focusKey = ref('')
onMounted(() => {
  const f = route.query.focus
  const kw = route.query.keyword
  if (kw) keyword.value = String(kw)
  focusKey.value = String(Array.isArray(f) ? f[0] : f || '')
  if (focusKey.value || kw) router.replace({ query: {} })
})

const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/releases', { _silent: true })
  return data || []
})
const list = computed(() => data.value || [])
watch(list, (rows) => {
  if (!focusKey.value || !rows?.length) return
  const row = rows.find((r) => String(r.key || '') === focusKey.value)
  if (!row) return
  focusKey.value = ''
  highlightId.value = row.id
}, { immediate: true })

const matchRelease = (row: any, kw: string) =>
  `${row.version} ${row.feature_title || ''}`.toLowerCase().includes(kw.toLowerCase())

function preview(row: any) { current.value = row; dlg.value = true }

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
