<template>
  <div>
    <!-- Toolbar row (D5, T4 layout precedent): filter bar left in a join, actions right -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <div class="join">
        <!-- Keyword → q: 300ms debounce (useDebouncedSearch contract); the server owns
             filtering — q matches the TITLE only (the former client predicate also
             matched project_name; documented D5 narrowing) -->
        <input
          v-model.trim="keyword"
          class="input input-bordered input-sm join-item w-56"
          :placeholder="t('feat.searchPh')"
          :aria-label="t('feat.searchAria')"
          type="search"
        />
        <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
          <span class="loading loading-spinner loading-xs"></span>
        </span>
        <!-- Status filter (D5): options mirror the legal model.FeatureStates list (an
             unknown value is a backend 400 on the paginated endpoint, never a filter) -->
        <select v-model="statusFilter" class="select select-bordered select-sm join-item w-36" :aria-label="t('feat.filterStatus')">
          <option value="">{{ t('feat.allStatuses') }}</option>
          <option v-for="s in FEATURE_STATES" :key="s" :value="s">{{ featureStateName(s) }}</option>
        </select>
      </div>
      <div class="ml-auto flex items-center gap-2">
        <!-- 2026-11-21 ruling: the two create entries (manual + PRD upload) merged into
             ONE button landing on the /features/new full page — no more small modals. -->
        <DeniedButton
          class="btn btn-primary btn-sm"
          :denied="!canWrite"
          :denied-reason="deniedText"
          @click="router.push('/features/new')"
        >{{ t('feat.create') }}</DeniedButton>
      </div>
    </div>

    <DataTable
      v-model:page="page"
      mode="server"
      :rows="list"
      :total="total"
      :page-size="pageSize"
      :loading="initialLoading"
      :server-loading="serverLoading"
      :error="error"
      :columns="6"
      @request-change="onRequestChange"
      @retry="load"
    >
      <template #columns>
        <th>{{ t('common.colKey') }}</th><th>{{ t('feat.colTitle') }}</th><th>{{ t('feat.colProject') }}</th><th>{{ t('feat.colState') }}</th><th>{{ t('feat.colSprint') }}</th><th>{{ t('feat.colCreator') }}</th>
      </template>
      <template #row="{ row }">
        <!-- B1: keyboard path for clickable rows (tabindex + enter + aria-label) -->
        <tr
          class="hover cursor-pointer"
          tabindex="0"
          :aria-label="t('feat.viewFeature', { key: row.key, title: row.title })"
          @click="goFeature(row)"
          @keydown.enter="goFeature(row)"
        >
          <td>
            <!-- key badge: click copies (row click navigates, so .stop keeps the two apart) -->
            <button
              class="badge badge-ghost badge-sm font-mono cursor-pointer"
              :title="t('common.copyKey', { key: row.key })"
              :aria-label="t('common.copyKey', { key: row.key })"
              @click.stop="copyKey(row.key)"
            >{{ row.key || `#${row.id}` }}</button>
          </td>
          <td>{{ row.title }}</td>
          <td>{{ row.project_name }}</td>
          <td><StatusBadge size="sm" :name="featureStateName(row.state)" :cls="featureStateBadgeClass(row.state)" /></td>
          <td>{{ row.sprint_name }}</td>
          <td>{{ row.created_by }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Server mode: sourceTotal is the envelope total — 0 with active filters is a
             filtered-empty (offer to clear), 0 without filters is the true empty guide -->
        <template v-if="sourceTotal === 0 && !q && !statusFilter">
          {{ t('feat.emptyGuide') }}<DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="router.push('/features/new')">{{ t('feat.create') }}</DeniedButton>
        </template>
        <template v-else>
          {{ t('feat.emptyFiltered') }} <button class="btn btn-xs" @click="clearFilters">{{ t('feat.clearSearch') }}</button>
        </template>
      </template>
    </DataTable>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { toast } from '../ui/feedback'
import { copyText } from '../ui/clipboard'
import { projectKeyOf } from '../ui/entityKeys'
import { useServerPage } from '../ui/useServerPage'
import DataTable from '../ui/DataTable.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import StatusBadge from '../ui/StatusBadge.vue'
import { FEATURE_STATES, featureStateName, featureStateBadgeClass, rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canWrite = computed(() => auth.can('feature:write'))
const deniedText = rbacDeniedText(['feature:write'])

const router = useRouter()

// ---------- Server pagination (D5): orchestration in useServerPage, page owns vocabulary ----------
const keyword = ref('') // filter-bar input; debounced into q by the composable
const statusFilter = ref('') // model.FeatureStates value; '' = all

const {
  page, pageSize, q, items: list, total, serverLoading, initialLoading, error, load, onRequestChange, searching,
} = useServerPage({
  // The page owns the param vocabulary: page+size always travel (they flip the envelope
  // shape) and empty q/status are OMITTED (the T2 carry ruling — empty-string params are
  // dropped, not sent). project_id is never set here: the global switcher's http
  // interceptor injects it (all-projects = 0 → nothing sent). A project switch never
  // reaches a live fetch: Layout's router-view :key remounts the page, which re-reads
  // the URL seeds under the interceptor-injected scope.
  fetch: async (p, size, qv, f) => {
    const params: Record<string, any> = { page: p, size }
    if (qv) params.q = qv
    if (f.status) params.status = f.status
    const { data } = await api.get('/features', { params, _silent: true })
    return data
  },
  keyword,
  filters: { status: statusFilter },
  // Unknown status seeds are dropped before they travel: the paginated /features
  // endpoint 400s them (options mirror the legal model.FeatureStates list).
  queryKeys: { status: { key: 'status', values: FEATURE_STATES } },
})

// Projects option list (registry small table, legacy bare array) feeds the
// project_id → project key lookup the row navigation below needs (option-store bridge
// as fallback when this fetch lost the race).
const projects = ref<any[]>([])
async function pkeyOf(projectId: number): Promise<string | undefined> {
  return projects.value.find((p) => p.id === projectId)?.key || projectKeyOf(projectId)
}
async function goFeature(row: { id: number; key?: string; project_id: number }) {
  const pkey = await pkeyOf(row.project_id)
  if (pkey && row.key) router.push(`/projects/${pkey}/features/${row.key}`)
}
async function copyKey(key?: string) {
  if (!key) return
  const ok = await copyText(key)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

function clearFilters() {
  keyword.value = ''
  statusFilter.value = ''
}

// The first page fetch rides useServerPage's own onMounted; the projects list loads
// alongside it (navigation key lookup only — creation moved to /features/new).
onMounted(() => {
  api.get('/projects', { _silent: true }).then(({ data }: any) => {
    projects.value = data || []
  }).catch(() => { /* rows fall back to the entityKeys store for the key lookup */ })
})
</script>
