<script setup lang="ts">
// DocsView (docs-unification 2026-11-20): the ONE table+detail browser both doc pages share —
// System requirements (spec, /system-requirements) and tasks (plan, /tasks). Concept ruling: a system
// requirement IS its spec document; the app has exactly two doc categories, each with exactly
// two statuses (reviewing / final); only humans flip reviewing→final, and every
// save (manual edit or agent revision) lands a NEW reviewing version. The list rides the
// unified row shape of GET /system-requirements | /tasks (latest_version/latest_status);
// version history + content fetch lazily per row through GET /features/:id/specs|plans.
// Version/testid identifiers keep the historical `shard-` prefix (internal names only —
// user-visible copy never says shard).
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../../api/http'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { fmtDate } from '../../ui/format'
import { toast, confirmDialog } from '../../ui/feedback'
import { useAuth } from '../../stores/auth'
import DataTable from '../../ui/DataTable.vue'
import DetailPanel from '../../ui/DetailPanel.vue'
import KeyBadge from '../../ui/KeyBadge.vue'
import Icon from '../../ui/Icon.vue'
import MarkdownEditor from '../../ui/MarkdownEditor.vue'
import CommentThread from '../../ui/CommentThread.vue'
import SysreqDelivery from '../features/SysreqDelivery.vue'

const props = defineProps<{ kind: 'spec' | 'plan' }>()

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuth()
const page = ref(1)

// prd:write gates the manual editor, the agent-revision drawer and the finalize action
const canWrite = computed(() => auth.can('prd:write'))

// ---------- list (E2: four states; envelope + project_id injection handled by api/http) ----------
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get(props.kind === 'spec' ? '/system-requirements' : '/tasks', { _silent: true })
  return (data || []) as any[]
})

// Microservice filter source (repo names resolve through the same /repos list the old
// shard-version browser used — page 1 size 100, silent, degraded to empty on failure)
const repos = ref<any[]>([])
async function loadRepos() {
  try {
    const { data } = await api.get('/repos', { _silent: true, params: { page: 1, size: 100 } })
    repos.value = data?.items || data || []
  } catch { repos.value = [] }
}
loadRepos()

const repoFilter = ref(0)
// The repo filter is applied before DataTable's own keyword search (searchable predicate below)
const list = computed(() => {
  const rows = data.value || []
  return repoFilter.value ? rows.filter((r) => r.repo_id === repoFilter.value) : rows
})

const matchRow = (row: any, kw: string) =>
  `${row.title || ''} ${row.feature_title || ''} ${row.feature_key || ''} ${row.repo_name || ''}`
    .toLowerCase()
    .includes(kw.toLowerCase())

// ---------- cross-page links (ruling #2, 2026-11-20) ----------
// Both are PARENT-level links (feature page / spec page): real anchors opening a new
// browser tab — router.resolve supplies the href so the base routing stays honored.
// The rows carry feature_key + project_key (human-key URL, no id resolution).
const featureHref = (row: any) => router.resolve(`/projects/${row.project_key}/features/${row.feature_key}`).href
const specHref = (row: any) => router.resolve(`/system-requirements?sr=${row.key}`).href

// ---------- detail panel (version history + content, lazy per row) ----------
const detail = ref<{ row: any; versions: any[]; versionIdx: number } | null>(null)
const detailLoading = ref(false)

async function fetchVersions(row: any): Promise<any[]> {
  const { data } = await api.get(`/features/${row.feature_id}/${props.kind === 'spec' ? 'specs' : 'plans'}`, {
    _silent: true,
    params: props.kind === 'spec' ? { system_requirement_id: row.id } : {},
  })
  return (data || []).filter((v: any) => v.system_requirement_id === row.id)
}

async function openDetail(row: any) {
  // Editor state never survives a row switch (stale content must not be saved onto another
  // doc); the race guard drops a slower earlier response after a rapid row switch.
  editing.value = false
  editContent.value = ''
  detail.value = { row, versions: [], versionIdx: 0 }
  detailLoading.value = true
  try {
    syncSrQuery(row)
    const versions = await fetchVersions(row)
    if (detail.value?.row !== row) return // superseded by a newer selection
    detail.value = { row, versions, versionIdx: 0 }
  } catch { /* silent: the panel keeps the empty copy */ }
  finally { detailLoading.value = false }
}

// Refetch the version history in place (after edit / revise / finalize), keeping the given
// version selected when it still exists (finalize keeps the just-finalized version in view).
async function refreshDetail(keepVersion?: number) {
  const d = detail.value
  if (!d) return
  const versions = await fetchVersions(d.row)
  if (detail.value?.row !== d.row) return
  const idx = keepVersion != null ? Math.max(0, versions.findIndex((v: any) => v.version === keepVersion)) : 0
  detail.value = { row: d.row, versions, versionIdx: idx }
}

const currentVersion = computed(() => detail.value?.versions?.[detail.value?.versionIdx ?? 0] ?? null)

// ---------- URL-shareable detail: ?sr=<SR key | numeric id> on BOTH pages ----------
// Opening a panel writes the param (replace, no history entry); a deep link / hand-edited URL
// opens the panel after the list loads; the query persists while the panel is open and is
// dropped on close — the address bar is always an accurate shareable state.
function srQuery(): string {
  const q = route.query.sr
  const v = Array.isArray(q) ? q[0] : q
  return typeof v === 'string' ? v : ''
}
function rowOfSr(key: string): any | null {
  if (!key) return null
  return (data.value || []).find((r) => r.key === key || String(r.id) === key) || null
}
function syncSrQuery(row: any) {
  if (srQuery() !== row.key) router.replace({ query: { ...route.query, sr: row.key } })
}

// After the list lands, consume a mount-time ?sr (deep link) — the query stays in the URL.
watch(data, (d) => {
  if (!d || detail.value) return
  const row = rowOfSr(srQuery())
  if (row) void openDetail(row)
})

// Hand-edited URL while already on the page: adopt the ?sr change (guarded — openDetail's own
// replace triggers this watcher too, and only a different row re-opens; comparing by id keeps
// a list reload from re-opening the same panel and resetting the version selection).
watch(
  () => route.query.sr,
  () => {
    const row = rowOfSr(srQuery())
    if (row && detail.value?.row?.id !== row.id) void openDetail(row)
  },
)

// ---------- finalize (human-only reviewing→final; prd:write) ----------
const finalizing = ref(false)
async function finalizeDoc() {
  const d = detail.value
  const cur = currentVersion.value
  if (!d || !cur || finalizing.value) return
  const ok = await confirmDialog(
    t('docs.finalizeText'),
    t('docs.finalizeTitle', { title: d.row.title, version: cur.version }),
    { tone: 'danger', confirmText: t('docs.finalizeConfirmBtn') },
  )
  if (!ok) return
  finalizing.value = true
  try {
    const { data } = await api.put(`/system-requirements/${d.row.id}/finalize`, { kind: props.kind }, { _silent: true })
    toast(t('docs.finalizedToast', { version: data?.version ?? cur.version }), 'success')
    await refreshDetail(cur.version) // refetch the version history, keep the finalized version selected
    reload() // keep the list row's status in sync
  } catch { /* interceptor toasts the coded failure */ }
  finally { finalizing.value = false }
}

// ---------- manual md editor (prd:write; every save lands a new reviewing version) ----------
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
    const { data } = await api.put(`/system-requirements/${d.row.id}/content`, {
      kind: props.kind,
      content: editContent.value,
    }, { _silent: true })
    toast(t('docs.editSavedToast', { version: data?.version ?? '' }), 'success')
    editing.value = false
    await refreshDetail() // refetch the version history, land on the new reviewing version
    reload() // keep the list row's status in sync (a saved edit re-enters review)
  } catch { /* interceptor toasts */ }
  finally { editSaving.value = false }
}

// ---------- agent revision drawer (prd:write) ----------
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
    const { data } = await api.post(`/system-requirements/${d.row.id}/revise`, {
      kind: props.kind,
      message: text,
    }, { _silent: true })
    reviseMessages.value.push({ role: 'agent', text: data?.reply || '' })
    if (data?.version) {
      reviseMessages.value.push({ role: 'agent', text: t('docs.reviseSavedNote', { version: data.version }) })
      await refreshDetail()
      detail.value.versionIdx = 0
      reload() // agent-saved drafts re-enter review too — keep the list row in sync
    }
  } catch { /* interceptor toasts the coded failure */ }
  finally { revising.value = false }
}

function closeDetail() {
  detail.value = null
  editing.value = false
  reviseOpen.value = false
  reviseMessages.value = []
  // The panel is gone: drop the ?sr param so the URL matches the closed state (other params kept)
  if (srQuery()) {
    const q: Record<string, any> = { ...route.query }
    delete q.sr
    router.replace({ query: q })
  }
}

// Panel title: the doc's own title + its microservice (plain title when the repo is blank)
const panelTitle = computed(() => {
  const row = detail.value?.row
  if (!row) return ''
  return row.repo_name ? t('docs.detailTitle', { title: row.title, repo: row.repo_name }) : row.title
})
</script>

<template>
  <div>
    <!-- Unified docs table: title / feature / (system requirement, plan page only) / service / status / updated-at -->
    <DataTable
      v-model:page="page"
      :rows="list"
      :loading="loading"
      :error="error"
      :columns="kind === 'spec' ? 5 : 6"
      :searchable="{ placeholder: t('docs.searchPh'), predicate: matchRow }"
      @retry="reload"
    >
      <template #toolbar>
        <select
          v-model.number="repoFilter"
          class="select select-bordered select-sm w-48"
          :aria-label="t('docs.filterRepo')"
          data-testid="shard-repo-filter"
        >
          <option :value="0">{{ t('docs.filterRepoAll') }}</option>
          <option v-for="r in repos" :key="r.id" :value="r.id">{{ r.name }}</option>
        </select>
      </template>
      <template #columns>
        <th>{{ t('docs.colTitle') }}</th>
        <th>{{ t('docs.colFeature') }}</th>
        <th v-if="kind === 'plan'">{{ t('docs.colSysreq') }}</th>
        <th>{{ t('docs.colRepo') }}</th>
        <th>{{ t('docs.colStatus') }}</th>
        <th>{{ t('docs.colUpdated') }}</th>
      </template>
      <template #row="{ row }">
        <!-- B1 keyboard path: the whole row opens the DetailPanel -->
        <tr
          class="cursor-pointer hover:bg-base-200"
          tabindex="0"
          role="button"
          :data-testid="`shard-row-${row.id}`"
          :aria-label="t('docs.viewDetail', { title: row.title })"
          :title="t('docs.viewDetail', { title: row.title })"
          @click="openDetail(row)"
          @keydown.enter.self="openDetail(row)"
        >
          <td class="text-xs max-w-56 truncate" :title="row.title">{{ row.title }}</td>
          <td class="text-xs align-top whitespace-nowrap max-w-56">
            <!-- Feature link: a NEW-TAB anchor (ruling #2); stopPropagation keeps the panel closed -->
            <a
              class="align-baseline text-start leading-tight link link-hover underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary rounded"
              :href="featureHref(row)"
              target="_blank"
              rel="noopener"
              :aria-label="t('docs.viewFeature', { title: row.feature_title }) + ' · ' + t('common.opensInNewTab')"
              :title="t('docs.viewFeature', { title: row.feature_title }) + ' · ' + t('common.opensInNewTab')"
              @click.stop
            >
              <KeyBadge size="xs" class="mr-1">{{ row.feature_key }}</KeyBadge>
              <span class="align-middle">{{ row.feature_title }}</span>
            </a>
          </td>
          <td v-if="kind === 'plan'" class="text-xs align-top whitespace-nowrap">
            <!-- SR key badge: opens the SPEC page with this system requirement's panel (?sr=) in a new tab -->
            <a
              class="badge badge-ghost badge-xs font-mono cursor-pointer hover:badge-primary"
              :href="specHref(row)"
              target="_blank"
              rel="noopener"
              :aria-label="t('docs.openSpec', { key: row.key }) + ' · ' + t('common.opensInNewTab')"
              :title="t('docs.openSpec', { key: row.key }) + ' · ' + t('common.opensInNewTab')"
              @click.stop
            >{{ row.key }}</a>
          </td>
          <td class="text-xs align-top">
            {{ row.repo_name }}
            <SysreqDelivery v-if="kind === 'spec'" :row="row" :state="row.feature_state" :allowed="auth.can('feature:write')" @delivered="reload" />
          </td>
          <td class="align-top">
            <!-- Two doc statuses only: reviewing / final; no doc yet → muted dash with a title -->
            <span
              v-if="row.latest_version === 0"
              class="text-xs text-base-content/40"
              :title="t('docs.statusNone')"
            >—</span>
            <span
              v-else
              class="badge badge-xs"
              :class="row.latest_status === 'final' ? 'badge-success' : 'badge-warning'"
            >{{ row.latest_status === 'final' ? t('docs.statusFinal') : t('docs.statusReviewing') }}</span>
          </td>
          <td class="text-xs text-base-content/50 align-top whitespace-nowrap">{{ fmtDate(row.updated_at) }}</td>
        </tr>
      </template>
      <template #empty="{ sourceTotal }">
        <!-- Truly no docs → the per-kind guide copy; repo/keyword filtered to empty → filtered copy -->
        <template v-if="sourceTotal === 0 && !(data || []).length">
          {{ kind === 'spec' ? t('docs.emptyGuideSpec') : t('docs.emptyGuidePlan') }}
          <button v-if="kind === 'spec'" class="btn btn-xs btn-ghost text-primary" @click="router.push('/features')">{{ t('docs.goFeatures') }}</button>
        </template>
        <template v-else>{{ t('docs.emptyFiltered') }}</template>
      </template>
    </DataTable>

    <!-- Version-history detail panel: version switcher + status chip + content, manual editor,
         finalize action and agent revision drawer (all prd:write) -->
    <DetailPanel :open="!!detail" :title="panelTitle" @close="closeDetail">
      <div v-if="detail" class="flex flex-col gap-2 h-full min-h-0">
        <div class="flex items-center gap-2 flex-wrap shrink-0">
          <select
            v-if="detail.versions.length > 0"
            v-model.number="detail.versionIdx"
            class="select select-bordered select-sm w-40"
            :aria-label="t('docs.versionSelect')"
            data-testid="shard-version-select"
          >
            <option v-for="(v, i) in detail.versions" :key="i" :value="i">
              v{{ v.version }}
            </option>
          </select>
          <span v-if="currentVersion" class="badge badge-xs" :class="currentVersion.status === 'final' ? 'badge-success' : 'badge-warning'">
            {{ currentVersion.status === 'final' ? t('docs.statusFinal') : t('docs.statusReviewing') }}
          </span>
          <span class="text-xs text-base-content/50">{{ fmtDate(currentVersion?.created_at) }}</span>
          <span class="ms-auto flex gap-2">
            <template v-if="canWrite">
              <!-- Human-only finalize: offered while the selected version is still reviewing -->
              <button
                v-if="currentVersion?.status === 'reviewing'"
                class="btn btn-xs btn-success btn-outline"
                :disabled="detailLoading || finalizing"
                data-testid="doc-finalize-btn"
                @click="finalizeDoc"
              >
                <span v-if="finalizing" class="loading loading-spinner loading-xs"></span>{{ t('docs.finalizeBtn') }}
              </button>
              <button class="btn btn-xs" :disabled="detailLoading" data-testid="shard-edit-btn" @click="startEdit">
                {{ editing ? t('docs.editCancel') : t('docs.editBtn') }}
              </button>
              <button ref="reviseBtnEl" class="btn btn-xs btn-primary btn-outline" :disabled="detailLoading" data-testid="shard-revise-btn" @click="reviseOpen = true">
                {{ t('docs.reviseBtn') }}
              </button>
            </template>
            <span v-else class="badge badge-warning badge-xs">{{ t('workflows.stageReadonly') }}</span>
          </span>
        </div>
        <div v-if="detailLoading" class="text-xs text-base-content/40 py-6 text-center">{{ t('common.loading') }}</div>
        <!-- Manual editor (ruling #4): the unified Vditor markdown editor (inline IR preview);
             the container keeps the md-editor testid the docs flows address. docType/docId wire
             the doc's asset folder (image upload/paste → relative refs, docs-assets ruling) -->
        <MarkdownEditor
          v-else-if="editing"
          v-model="editContent"
          :doc-type="kind"
          :doc-id="detail.row.id"
          class="flex-1 min-h-0"
          data-testid="md-editor"
        />
        <pre v-else class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 flex-1 overflow-y-auto" data-testid="shard-content">{{ currentVersion?.content || t('workflows.stageEmpty') }}</pre>
        <div v-if="editing" class="flex justify-end gap-2 shrink-0">
          <button class="btn btn-xs" @click="editing = false">{{ t('workflows.reqCancel') }}</button>
          <button class="btn btn-xs btn-primary" :disabled="editSaving" data-testid="shard-edit-save" @click="saveEdit">
            <span v-if="editSaving" class="loading loading-spinner loading-xs"></span>{{ t('workflows.reqSave') }}
          </button>
        </div>

        <!-- Forum thread (ruling #3): one thread per (kind, system requirement) — spec and plan
             keep DISTINCT threads; rides the same scroll column below the content with its own
             max-height scroll so the version/content area keeps flex-1 -->
        <section class="shrink-0 border-t border-base-200 pt-3 mt-1 max-h-64 overflow-y-auto">
          <CommentThread :type="kind" :entity-id="detail.row.id" />
        </section>
      </div>
    </DetailPanel>

    <!-- Agent revision drawer (z-50 rides above the detail panel): instruction → tool loop → new reviewing version -->
    <Teleport to="body">
      <Transition name="detail-panel">
        <div
          v-if="reviseOpen && detail"
          role="dialog"
          aria-modal="true"
          :aria-label="t('docs.reviseTitle', { title: detail.row.title })"
          class="fixed inset-y-0 right-0 z-50 w-full max-w-xl bg-base-100 shadow-2xl border-l border-base-200 flex flex-col"
          data-testid="shard-revise-drawer"
          @keydown.esc.stop.prevent="reviseOpen = false"
        >
          <div class="flex items-center gap-2 px-4 py-3 border-b border-base-200">
            <h3 class="font-semibold text-sm flex-1 truncate">{{ t('docs.reviseTitle', { title: detail.row.title }) }}</h3>
            <KeyBadge size="xs">{{ kind }} v{{ currentVersion?.version }}</KeyBadge>
            <button class="btn btn-xs btn-ghost" :aria-label="t('common.collapseDetail')" data-testid="shard-revise-close" @click="reviseOpen = false">
              <Icon name="chevron-right" :size="16" />
            </button>
          </div>
          <div class="flex flex-col flex-1 overflow-y-auto p-4 gap-3" role="log" aria-live="polite">
            <div v-for="(m, i) in reviseMessages" :key="i" :class="['chat', m.role === 'user' ? 'chat-end' : 'chat-start']">
              <div :class="['chat-bubble text-sm', m.role === 'user' ? 'chat-bubble-primary' : 'max-w-[85%]']"
                class="whitespace-pre-wrap break-words">{{ m.text }}</div>
            </div>
            <div v-if="revising" class="chat chat-start"><div class="chat-bubble text-sm"><span class="loading loading-dots loading-xs"></span></div></div>
            <p v-if="!reviseMessages.length" class="text-xs text-base-content/40 text-center py-6">{{ t('docs.reviseGuide') }}</p>
          </div>
          <div class="p-3 border-t border-base-200 flex gap-2">
            <textarea
              ref="reviseInputEl"
              v-model="reviseInput"
              rows="2"
              class="textarea textarea-bordered flex-1 text-sm"
              :placeholder="t('docs.revisePlaceholder')"
              :aria-label="t('docs.revisePlaceholder')"
              data-testid="shard-revise-input"
              @keydown="onComposerKeydown"
            ></textarea>
            <button class="btn btn-primary btn-sm self-end" :disabled="revising || !reviseInput.trim()" data-testid="shard-revise-send" @click="sendRevise">
              <span v-if="revising" class="loading loading-spinner loading-xs"></span>{{ t('docs.reviseSend') }}
            </button>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
