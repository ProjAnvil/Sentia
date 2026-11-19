<script setup lang="ts">
// ShardVersions: the read-only global spec/plan version browser (sidebar IA 2026-11-19, dev module).
// One row per shard (feature × system requirement), collapsed to its latest version; the row click
// opens the right-side DetailPanel with the full version history — content fetches lazily through
// the per-feature endpoint (GET /features/:id/specs|plans), so the list payload stays lean. This page
// is pure browsing: edits live in the workflow context (B4/B5 panels), never here.
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { fmtDate } from '../../ui/format'
import PageSkeleton from '../../ui/PageSkeleton.vue'
import ErrorState from '../../ui/ErrorState.vue'
import DetailPanel from '../../ui/DetailPanel.vue'

const props = defineProps<{ kind: 'specs' | 'plans' }>()

const { t } = useI18n()

// ---------- list ----------
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get(`/${props.kind}`, { _silent: true })
  return (data || []) as any[]
})

// Microservice filter source (repo names resolve through the same /repos list the workflows page uses)
const repos = ref<any[]>([])
async function loadRepos() {
  try {
    const { data } = await api.get('/repos', { _silent: true, params: { page: 1, size: 100 } })
    repos.value = data?.items || data || []
  } catch { repos.value = [] }
}
loadRepos()

const repoFilter = ref(0)
const q = ref('')

// One row per shard: the backend returns created_at DESC, so the FIRST row per
// (feature, system_requirement) carries the latest version.
const shards = computed(() => {
  const seen = new Set<string>()
  const out: any[] = []
  for (const r of data.value || []) {
    const k = `${r.feature_id}:${r.system_requirement_id}`
    if (seen.has(k)) continue
    seen.add(k)
    out.push(r)
  }
  return out
})

const filtered = computed(() => {
  const needle = q.value.trim().toLowerCase()
  return shards.value.filter((r) => {
    if (repoFilter.value && r.repo_id !== repoFilter.value) return false
    if (!needle) return true
    return `${r.feature_key} ${r.feature_title} ${r.title}`.toLowerCase().includes(needle)
  })
})

// ---------- detail panel (version history + content, lazy per shard) ----------
const detail = ref<any | null>(null) // { shard, versions: [], versionIdx }
const detailLoading = ref(false)

async function openDetail(row: any) {
  // Editor state never survives a shard switch (review fix: stale content could be saved onto
  // another shard); the race guard drops a slower earlier response after a rapid row switch.
  editing.value = false
  editContent.value = ''
  detail.value = { shard: row, versions: [], versionIdx: 0 }
  detailLoading.value = true
  try {
    const { data } = await api.get(`/features/${row.feature_id}/${props.kind}`, {
      _silent: true,
      params: props.kind === 'specs' ? { system_requirement_id: row.system_requirement_id } : {},
    })
    if (detail.value?.shard !== row) return // superseded by a newer selection
    const versions = (data || []).filter((v: any) => v.system_requirement_id === row.system_requirement_id)
    detail.value = { shard: row, versions, versionIdx: 0 }
  } catch { /* silent: the panel keeps the empty copy */ }
  finally { detailLoading.value = false }
}

const currentVersion = computed(() => detail.value?.versions?.[detail.value?.versionIdx ?? 0] ?? null)

// ---------- revision (2026-11-19): manual md editor + agent-chat drawer (prd:write) ----------
import { useAuth } from '../../stores/auth'
import { toast } from '../../ui/feedback'
import Icon from '../../ui/Icon.vue'

const auth = useAuth()
const canRevise = computed(() => auth.can('prd:write'))

// manual editor
const editing = ref(false)
const editContent = ref('')
const editSaving = ref(false)
function startEdit() {
  if (editing.value) { editing.value = false; return }
  editContent.value = currentVersion.value?.content || ''
  editing.value = true
}
async function saveEdit() {
  const d = detail.value
  if (!d) return
  editSaving.value = true
  try {
    const { data } = await api.put(`/system-requirements/${d.shard.system_requirement_id}/content`, {
      kind: props.kind === 'specs' ? 'spec' : 'plan',
      content: editContent.value,
    }, { _silent: true })
    toast(t('shards.editSavedToast', { version: data?.version ?? '' }), 'success')
    editing.value = false
    await openDetail(d.shard) // refetch the version history
  } catch { /* interceptor toasts */ }
  finally { editSaving.value = false }
}

// agent revision drawer
const reviseOpen = ref(false)
const reviseInputEl = ref<HTMLTextAreaElement | null>(null)
const reviseInput = ref('')
watch(reviseOpen, (open) => {
  // Focus moves into the drawer on open (dialog semantics); returns to the revise button on close.
  if (open) nextTick(() => reviseInputEl.value?.focus())
  else reviseBtnEl.value?.$el?.focus?.()
})
const reviseBtnEl = ref<any>(null)
const revising = ref(false)
const reviseMessages = ref<{ role: 'user' | 'agent'; text: string }[]>([])
// IME-safe Enter (review fix: keydown.enter modifiers fire mid-composition): commit key
// 229 / isComposing must pass through so Chinese input methods confirm candidates normally.
function onComposerKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    void sendRevise()
  }
}

async function sendRevise() {
  const d = detail.value
  const text = reviseInput.value.trim()
  if (!d || !text || revising.value) return
  reviseMessages.value.push({ role: 'user', text })
  reviseInput.value = ''
  revising.value = true
  try {
    const { data } = await api.post(`/system-requirements/${d.shard.system_requirement_id}/revise`, {
      kind: props.kind === 'specs' ? 'spec' : 'plan',
      message: text,
    }, { _silent: true })
    reviseMessages.value.push({ role: 'agent', text: data?.reply || '' })
    if (data?.version) {
      reviseMessages.value.push({ role: 'agent', text: t('shards.reviseSavedNote', { version: data.version }) })
      await openDetail(d.shard)
      detail.value.versionIdx = 0
    }
  } catch { /* interceptor toasts the coded failure */ }
  finally { revising.value = false }
}

function closeDetail() {
  detail.value = null
  editing.value = false
  reviseOpen.value = false
  reviseMessages.value = []
}
</script>

<template>
  <div>
    <!-- Filter bar: microservice select top-right (2026-11-18 ruling) + text search -->
    <div class="flex justify-between items-center mb-3 flex-wrap gap-2">
      <input
        v-model="q"
        type="search"
        class="input input-bordered input-sm w-64 max-w-full"
        :placeholder="t('shards.searchPh')"
        :aria-label="t('shards.searchAria')"
        data-testid="shard-search"
      >
      <select
        v-model.number="repoFilter"
        class="select select-bordered select-sm w-48"
        :aria-label="t('shards.filterRepo')"
        data-testid="shard-repo-filter"
      >
        <option :value="0">{{ t('shards.filterRepoAll') }}</option>
        <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
      </select>
    </div>

    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <template v-else-if="filtered.length">
      <div class="card bg-base-100 shadow-sm overflow-x-auto">
        <table class="table table-sm">
          <thead>
            <tr>
              <th>{{ t('shards.colFeature') }}</th>
              <th>{{ t('shards.colShard') }}</th>
              <th>{{ t('shards.colVersion') }}</th>
              <th v-if="kind === 'specs'">{{ t('shards.colFrozen') }}</th>
              <th>{{ t('shards.colUpdated') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in filtered"
              :key="`${row.feature_id}:${row.system_requirement_id}`"
              class="cursor-pointer hover:bg-base-200/50 focus-within:bg-base-200/50"
              tabindex="0"
              role="button"
              :data-testid="`shard-row-${row.feature_id}-${row.system_requirement_id}`"
              :aria-label="t('shards.viewDetail', { title: row.title })"
              @click="openDetail(row)"
              @keydown.enter.prevent="openDetail(row)"
            >
              <td class="text-xs align-top whitespace-nowrap">
                <span class="badge badge-ghost badge-xs font-mono mr-1">{{ row.feature_key }}</span>
                <span class="align-middle">{{ row.feature_title }}</span>
              </td>
              <td class="text-xs align-top">
                <span v-if="row.repo_name" class="badge badge-xs badge-outline mr-1">{{ row.repo_name }}</span>
                <button
                  class="align-middle text-start leading-tight hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary rounded"
                  :aria-label="t('shards.viewDetail', { title: row.title })"
                  @click.stop="openDetail(row)"
                  @keydown.enter.prevent="openDetail(row)"
                >{{ row.title }}</button>
              </td>
              <td class="align-top"><span class="badge badge-ghost badge-xs font-mono">v{{ row.version }}</span></td>
              <td v-if="kind === 'specs'" class="align-top">
                <span class="badge badge-xs" :class="row.frozen ? 'badge-success' : 'badge-ghost'">
                  {{ row.frozen ? t('shards.frozen') : t('shards.draft') }}
                </span>
              </td>
              <td class="text-xs text-base-content/50 align-top whitespace-nowrap">{{ fmtDate(row.created_at) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <div v-else class="card bg-base-100 shadow-sm">
      <div class="card-body p-6 text-sm text-base-content/50 text-center">
        <template v-if="(data || []).length">{{ t('shards.emptyFiltered') }}</template>
        <template v-else>{{ t('shards.emptyGuide') }}</template>
      </div>
    </div>

    <!-- Version-history detail panel: version switcher + content, manual editor + agent revision -->
    <DetailPanel
      :open="!!detail"
      :title="t('shards.detailTitle', { feature: detail?.shard?.feature_title || '', repo: detail?.shard?.repo_name || '', title: detail?.shard?.title || '' })"
      @close="closeDetail"
    >
      <div v-if="detail" class="flex flex-col gap-2 h-full min-h-0">
        <div class="flex items-center gap-2 flex-wrap shrink-0">
          <select
            v-if="detail.versions.length > 0"
            v-model.number="detail.versionIdx"
            class="select select-bordered select-sm w-40"
            :aria-label="t('shards.versionSelect')"
            data-testid="shard-version-select"
          >
            <option v-for="(v, i) in detail.versions" :key="i" :value="i">
              v{{ v.version }}{{ kind === 'specs' && v.frozen ? t('shards.versionFrozen') : '' }}
            </option>
          </select>
          <span v-if="kind === 'specs' && currentVersion" class="badge badge-xs" :class="currentVersion.frozen ? 'badge-success' : 'badge-ghost'">
            {{ currentVersion.frozen ? t('shards.frozen') : t('shards.draft') }}
          </span>
          <span class="text-xs text-base-content/50">{{ fmtDate(currentVersion?.created_at) }}</span>
          <span class="ms-auto flex gap-1">
            <button v-if="canRevise" class="btn btn-xs" :disabled="detailLoading" data-testid="shard-edit-btn" @click="startEdit">
              {{ editing ? t('shards.editCancel') : t('shards.editBtn') }}
            </button>
            <button ref="reviseBtnEl" v-if="canRevise" class="btn btn-xs btn-primary btn-outline" :disabled="detailLoading" data-testid="shard-revise-btn" @click="reviseOpen = true">
              {{ t('shards.reviseBtn') }}
            </button>
            <span v-else class="badge badge-warning badge-xs">{{ t('workflows.stageReadonly') }}</span>
          </span>
        </div>
        <div v-if="detailLoading" class="text-xs text-base-content/40 py-6 text-center">{{ t('common.loading') }}</div>
        <textarea
          v-else-if="editing"
          v-model="editContent"
          class="textarea textarea-bordered text-xs font-mono flex-1 min-h-0"
          data-testid="shard-edit-area"
        ></textarea>
        <pre v-else class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 flex-1 overflow-y-auto" data-testid="shard-content">{{ currentVersion?.content || t('workflows.stageEmpty') }}</pre>
        <div v-if="editing" class="flex justify-end gap-2 shrink-0">
          <button class="btn btn-xs" @click="editing = false">{{ t('workflows.reqCancel') }}</button>
          <button class="btn btn-xs btn-primary" :disabled="editSaving" data-testid="shard-edit-save" @click="saveEdit">
            <span v-if="editSaving" class="loading loading-spinner loading-xs"></span>{{ t('workflows.reqSave') }}
          </button>
        </div>
      </div>
    </DetailPanel>

    <!-- Agent revision drawer (z-50 rides above the detail panel): instruction → tool loop → new draft -->
    <Teleport to="body">
      <Transition name="detail-panel">
        <div
          v-if="reviseOpen && detail"
          role="dialog"
          aria-modal="true"
          :aria-label="t('shards.reviseTitle', { title: detail.shard.title })"
          class="fixed inset-y-0 right-0 z-50 w-full max-w-xl bg-base-100 shadow-2xl border-l border-base-200 flex flex-col"
          data-testid="shard-revise-drawer"
          @keydown.esc.stop.prevent="reviseOpen = false"
        >
          <div class="flex items-center gap-2 px-4 py-3 border-b border-base-200">
            <h3 class="font-semibold text-sm flex-1 truncate">{{ t('shards.reviseTitle', { title: detail.shard.title }) }}</h3>
            <span class="badge badge-ghost badge-xs font-mono">{{ kind }} v{{ currentVersion?.version }}</span>
            <button class="btn btn-xs btn-ghost" :aria-label="t('common.collapseDetail')" data-testid="shard-revise-close" @click="reviseOpen = false">
              <Icon name="chevron-right" :size="16" />
            </button>
          </div>
          <div class="flex-1 overflow-y-auto p-4 space-y-3" role="log" aria-live="polite">
            <div v-for="(m, i) in reviseMessages" :key="i" :class="['chat', m.role === 'user' ? 'chat-end' : 'chat-start']">
              <div :class="['chat-bubble text-sm', m.role === 'user' ? 'chat-bubble-primary' : 'max-w-[85%]']"
                class="whitespace-pre-wrap break-words">{{ m.text }}</div>
            </div>
            <div v-if="revising" class="chat chat-start"><div class="chat-bubble text-sm"><span class="loading loading-dots loading-xs"></span></div></div>
            <p v-if="!reviseMessages.length" class="text-xs text-base-content/40 text-center py-6">{{ t('shards.reviseGuide') }}</p>
          </div>
          <div class="p-3 border-t border-base-200 flex gap-2">
            <textarea
              ref="reviseInputEl"
              v-model="reviseInput"
              rows="2"
              class="textarea textarea-bordered flex-1 text-sm"
              :placeholder="t('shards.revisePlaceholder')"
              :aria-label="t('shards.revisePlaceholder')"
              data-testid="shard-revise-input"
              @keydown="onComposerKeydown"
            ></textarea>
            <button class="btn btn-primary btn-sm self-end" :disabled="revising || !reviseInput.trim()" data-testid="shard-revise-send" @click="sendRevise">
              <span v-if="revising" class="loading loading-spinner loading-xs"></span>{{ t('shards.reviseSend') }}
            </button>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
