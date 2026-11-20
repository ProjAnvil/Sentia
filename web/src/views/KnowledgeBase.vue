<template>
  <div>
    <PageSkeleton v-if="loading" variant="table" />
    <ErrorState v-else-if="error" :error="error" @retry="reload" />

    <!-- Empty-state guide (spec §5): no repo has produced the four-doc set — run perception indexing on the repos page -->
    <div v-else-if="!repos.length" class="card bg-base-100 shadow-sm">
      <div class="card-body items-center text-center gap-3 py-16">
        <Icon name="book-open" :size="36" class="opacity-30" />
        <p class="max-w-md">{{ t('kb.emptyGuide') }}</p>
        <button class="btn btn-sm btn-outline btn-primary" @click="router.push('/materials/repos')">
          {{ t('kb.goRepos') }}
        </button>
      </div>
    </div>

    <!-- Data state: cross-repo search bar (sidebar IA §14.10) + left repo list + right four-doc pane -->
    <template v-else>
      <div class="flex flex-wrap items-center gap-2 mb-3">
        <!-- In-page project scope (kb-management §6.1): the same useProject store as the sidebar switcher —
             not a second source of truth. setProject makes Layout's router-view :key remount this page,
             so the /kb aggregate reloads narrowed by the interceptor-injected project_id. -->
        <select
          class="select select-bordered select-sm w-44"
          :value="project.projectId"
          :aria-label="t('kb.projectScope')"
          @change="onProjectChange"
        >
          <option :value="0">{{ t('common.allProjects') }}</option>
          <option v-for="p in project.projects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <div class="join">
          <input
            v-model.trim="keyword"
            class="input input-bordered input-sm join-item w-72"
            :placeholder="t('kb.searchPlaceholder')"
            :aria-label="t('kb.searchLabel')"
            type="search"
          />
          <span v-if="searching" class="btn btn-sm btn-ghost pointer-events-none join-item">
            <span class="loading loading-spinner loading-xs"></span>
          </span>
        </div>
        <!-- Match count while a term is active (empty keyword = full aggregate view, no notice) -->
        <p v-if="keyword" class="text-xs text-base-content/50">
          {{ t('kb.matchCount', { matched: visibleRepos.length, total: repos.length }) }}
        </p>
      </div>

      <!-- Search empty-result state: notice + clear (keeps the search box reachable above) -->
      <div v-if="!visibleRepos.length" class="card bg-base-100 shadow-sm">
        <div class="card-body items-center text-center gap-3 py-16">
          <Icon name="book-open" :size="36" class="opacity-30" />
          <p class="max-w-md">{{ t('kb.emptyFiltered') }}</p>
          <button class="btn btn-sm btn-outline btn-primary" @click="keyword = ''">{{ t('kb.clearSearch') }}</button>
        </div>
      </div>

      <div v-else class="grid grid-cols-1 lg:grid-cols-[15rem_1fr] gap-4 items-start">
        <nav class="card bg-base-100 shadow-sm py-2" :aria-label="t('kb.repoList')">
          <ul class="menu w-full gap-0.5 px-1">
            <template v-for="group in repoGroups" :key="group.key">
              <!-- Project group header (kb-management §6.1): a non-button li.menu-title so the e2e button
                   counts over the repo list stay stable; rendered only in the all-projects view (a single
                   project view is a flat list). Empty groups never produce a header (computed from the
                   visible list); repos missing from GET /repos fall into the "ungrouped" bucket (edge B-5). -->
              <li v-if="isAllProjects" class="menu-title px-2 pt-2 pb-1">
                <span class="text-xs truncate">{{ group.label }}</span>
              </li>
              <li v-for="r in group.repos" :key="r.repo_id">
                <button
                  :class="{ 'menu-active': r.repo_id === activeRepoId }"
                  :aria-current="r.repo_id === activeRepoId ? 'true' : undefined"
                  class="w-full"
                  @click="switchRepo(r.repo_id)"
                >
                  <Icon name="git-branch" :size="16" class="shrink-0" />
                  <span class="truncate" :title="r.repo_name">{{ r.repo_name }}</span>
                  <span class="badge badge-ghost badge-sm ms-auto shrink-0">{{ r.docs.length }}</span>
                </button>
              </li>
            </template>
          </ul>
        </nav>

        <section class="card bg-base-100 shadow-sm min-w-0" :aria-label="activeRepo?.repo_name">
          <div class="card-body p-4 gap-3">
            <div class="flex items-center justify-between gap-2 min-w-0">
              <h2 class="text-sm font-semibold truncate">{{ activeRepo?.repo_name }}</h2>
              <!-- While the editor is open the save/cancel pair replaces the management cluster (design B-2).
                   State semantics — real :disabled: dirty/saving are transient states, not permission
                   denials (disabled-semantics matrix, UIUX C+D). -->
              <div v-if="editingActive" class="flex items-center gap-1 shrink-0">
                <button
                  class="btn btn-ghost btn-xs"
                  :disabled="saving"
                  @click="cancelEdit"
                >{{ t('kb.cancelEdit') }}</button>
                <button
                  class="btn btn-primary btn-xs"
                  :disabled="!dirty || saving"
                  @click="saveEdit"
                >
                  <span v-if="saving" class="loading loading-spinner loading-xs"></span>{{ saving ? t('kb.savingEdit') : t('kb.saveEdit') }}
                </button>
              </div>
              <!-- Management cluster (kb-management §6.1): rendered but denied without kb:write (same
                   PM-readonly paradigm as the APIs page — not v-if-hidden). FILE_INDEX has no edit entry
                   (product ruling D-KB1: machine artifact, regenerate/delete only). Permission →
                   DeniedButton (aria-disabled + toast); any in-flight write is a state disable for the
                   whole cluster, keeping the operations mutually exclusive. -->
              <div v-else class="flex items-center gap-1 shrink-0">
                <DeniedButton
                  v-if="activeKind !== 'FILE_INDEX'"
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="startEdit"
                >{{ t('kb.actionEdit') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="delDoc"
                >{{ t('kb.actionDelete') }}</DeniedButton>
                <DeniedButton
                  class="btn btn-ghost btn-xs"
                  :denied="!canKbWrite"
                  :denied-reason="deniedText"
                  :disabled="busy"
                  @click="regen"
                >
                  <span v-if="regenerating" class="loading loading-spinner loading-xs"></span>{{ regenerating ? t('kb.regenRunning') : t('kb.actionRegenerate') }}
                </DeniedButton>
              </div>
              <span class="text-xs text-base-content/40 shrink-0">{{ activeRepo?.docs.length }} {{ t('kb.docUnit') }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <div class="tabs tabs-bordered" role="tablist" :aria-label="t('kb.docTabs')">
                <button
                  v-for="d in activeDocs"
                  :key="d.kind"
                  role="tab"
                  class="tab"
                  :aria-selected="activeKind === d.kind ? 'true' : 'false'"
                  :class="{ 'tab-active': activeKind === d.kind }"
                  @click="switchKind(d.kind)"
                >{{ d.kind }}</button>
              </div>
              <!-- Missing-kind manual creation (kb-management §6.1: PUT upsert); FILE_INDEX is excluded
                   (D-KB1 — the perception pipeline is its only producer, regenerate instead) -->
              <DeniedButton
                v-for="k in missingKinds"
                :key="k"
                class="btn btn-ghost btn-xs text-base-content/60"
                :denied="!canKbWrite"
                :denied-reason="deniedText"
                :disabled="busy"
                @click="startCreate(k)"
              >+ {{ t('kb.createMissing', { kind: k }) }}</DeniedButton>
            </div>
            <!-- Edit mode (design B-2): the unified Vditor markdown editor replaces the rendered view
                 (ruling #4 — its input events drive the draft, so the dirty guard keeps working);
                 tab/repo/project switches while dirty go through confirmDialog (discard guard) -->
            <MarkdownEditor
              v-if="editingActive"
              v-model="draft"
              min-height="40vh"
              testid="md-editor-kb"
              :aria-label="t('kb.editDocTitle')"
            />
            <!-- md rendering (sidebar IA §14.10): S8 markdown.ts — escape-first XSS-safe renderer,
                 fenced blocks become pre/code with whitespace preserved; .md-body global styles (style.css).
                 Mermaid fences render in-place (2026-11-20) via the useMermaid watcher -->
            <div
              v-else
              ref="mdRef"
              class="md-body max-h-[55vh] overflow-auto rounded border border-base-200 bg-base-100 p-3"
              v-html="renderedDoc"
            ></div>
          </div>
        </section>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import { renderMarkdown } from '../ui/markdown'
import { useMermaid } from '../ui/useMermaid'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import { useDirtyConfirm } from '../ui/useDirtyConfirm'
import { confirmDialog, toast } from '../ui/feedback'
import { rbacDeniedText } from '../ui/labels'
import { useProject } from '../stores/project'
import { useAuth } from '../stores/auth'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import Icon from '../ui/Icon.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import MarkdownEditor from '../ui/MarkdownEditor.vue'

interface KBDocItem {
  kind: string
  content: string
}
interface KBRepoDocs {
  repo_id: number
  repo_name: string
  docs: KBDocItem[]
}
// Row of GET /repos (_skipProject): repo → project mapping for the all-projects grouping.
// The /kb aggregate itself carries no project fields, so the grouping joins the two by repo id.
interface RepoMeta {
  id: number
  name: string
  project_id: number | null
  project_name: string | null
}

const { t } = useI18n()
const router = useRouter()
const project = useProject()
const auth = useAuth()
onMounted(() => project.ensureLoaded())

// Four states (E2 contract): one GET /kb aggregate returns the repo-grouped four-doc set (project_id is
// injected by the global interceptor for the current project; switching projects remounts this page via
// Layout's :key for an automatic reload). GET /repos rides along (_skipProject: the mapping must cover
// every repo of the aggregate regardless of the current scope). _silent: failures surface through
// ErrorState, not the global toast.
const { data, loading, error, reload } = useAsyncPage(async () => {
  const [kb, repoList] = await Promise.all([
    api.get('/kb', { _silent: true }),
    api.get('/repos', { _silent: true, _skipProject: true }),
  ])
  return { kb: (kb.data || []) as KBRepoDocs[], meta: (repoList.data || []) as RepoMeta[] }
})
const repos = computed(() => data.value?.kb || [])
const repoMeta = computed(() => {
  const m = new Map<number, RepoMeta>()
  for (const r of data.value?.meta || []) m.set(r.id, r)
  return m
})

// ---------- Project scope (kb-management §6.1) ----------
const isAllProjects = computed(() => project.projectId === 0)
// Dirty edit guard on scope switch: canceled → snap the <select> back to the store value
async function onProjectChange(e: Event) {
  const el = e.target as HTMLSelectElement
  const id = Number(el.value) || 0
  if (id === project.projectId) return
  if (dirty.value && !(await confirmDiscard())) {
    el.value = String(project.projectId)
    return
  }
  project.setProject(id)
}

// Repo list grouped by project — headers only in the all-projects view (single project = flat list).
// Group order follows the project-switcher list; unmapped projects keep first-appearance order; the
// ungrouped bucket goes last. Empty groups never materialize (the source is the already-filtered list).
interface RepoGroup {
  key: string
  label: string
  repos: KBRepoDocs[]
}
const repoGroups = computed<RepoGroup[]>(() => {
  const list = visibleRepos.value
  if (!isAllProjects.value) return [{ key: 'project', label: '', repos: list }]
  const groups: RepoGroup[] = []
  const byKey = new Map<string, RepoGroup>()
  for (const r of list) {
    const meta = repoMeta.value.get(r.repo_id)
    const key = meta?.project_id ? `p${meta.project_id}` : 'ungrouped'
    let g = byKey.get(key)
    if (!g) {
      g = { key, label: meta?.project_name || t('kb.ungroupedProject'), repos: [] }
      byKey.set(key, g)
      groups.push(g)
    }
    g.repos.push(r)
  }
  const order = (g: RepoGroup) => {
    if (g.key === 'ungrouped') return 1_000_000
    const idx = project.projects.findIndex((p) => `p${p.id}` === g.key)
    return idx >= 0 ? idx : 500_000
  }
  return groups.sort((a, b) => order(a) - order(b))
})

// ---------- Cross-repo search (sidebar IA §14.10) ----------
// Client-side filter over the already-fetched aggregate: repo name / doc kind / doc content,
// case-insensitive includes. The flat list IS the cross-repo aggregate view; empty keyword = full list.
const norm = (s: string) => s.toLowerCase()
const docMatches = (d: KBDocItem, kw: string) =>
  norm(d.kind).includes(norm(kw)) || norm(d.content).includes(norm(kw))
const repoMatches = (r: KBRepoDocs, kw: string) =>
  norm(r.repo_name).includes(norm(kw)) || r.docs.some((d) => docMatches(d, kw))

const { keyword, results, searching, refresh: refreshSearch } = useDebouncedSearch({
  mode: 'local',
  local: {
    source: () => repos.value,
    predicate: (r, kw) => repoMatches(r as KBRepoDocs, kw),
  },
})
// After the aggregate reloads (reload swapped the array reference), re-filter with the active
// keyword — same pattern as DataTable's watch(rows) → search.refresh()
watch(repos, () => refreshSearch())
// Debounced: results only hold a subset while a term is active; clearing resets to the full aggregate
const visibleRepos = computed(() => (keyword.value ? (results.value as KBRepoDocs[]) : repos.value))

// Selected repo: default to the first entry when data arrives; filtering narrows the list (fall back to
// the first visible repo); if the current one disappears after reload (repo deleted), same fallback applies
const activeRepoId = ref(0)
watch(
  visibleRepos,
  (list) => {
    if (!list.length) return
    if (!list.some((r) => r.repo_id === activeRepoId.value)) activeRepoId.value = list[0].repo_id
  },
  { immediate: true },
)
const activeRepo = computed(() => visibleRepos.value.find((r) => r.repo_id === activeRepoId.value))

// Canonical four-doc order (spec §5): README → SUMMARY → ARCHITECTURE → FILE_INDEX; backend returns kinds alphabetically, unknown kinds appended
const KIND_ORDER = ['README', 'SUMMARY', 'ARCHITECTURE', 'FILE_INDEX']
const kindRank = (k: string) => {
  const i = KIND_ORDER.indexOf(k)
  return i === -1 ? KIND_ORDER.length : i
}
const activeDocs = computed(() =>
  [...(activeRepo.value?.docs || [])].sort((a, b) => kindRank(a.kind) - kindRank(b.kind) || a.kind.localeCompare(b.kind)),
)

// Four-doc tabs: keep the same kind when switching repos (README stays open); fall back to the repo's first doc when missing
const activeKind = ref('')
watch(
  activeDocs,
  (docs) => {
    if (docs.length && !docs.some((d) => d.kind === activeKind.value)) activeKind.value = docs[0].kind
  },
  { immediate: true },
)
const activeDoc = computed(() => activeDocs.value.find((d) => d.kind === activeKind.value))

// While a term is active and the selected repo got filtered in, jump to its first matching doc kind
// (canonical four-doc order above); a name-only repo match keeps the current tab.
watch([visibleRepos, keyword], () => {
  if (!keyword.value || !visibleRepos.value.length) return
  const kinds = activeDocs.value.filter((d) => docMatches(d, keyword.value)).map((d) => d.kind)
  if (kinds.length && !kinds.includes(activeKind.value)) activeKind.value = kinds[0]
})

// ---------- Management (kb-management spec §6.1): edit / create-missing / delete / regenerate ----------
// Permission: kb:write via the global matrix (can() is admin-pass-through). Buttons stay rendered but
// btn-disabled + denied tooltip for read-only roles — the APIs-page PM-readonly paradigm.
const canKbWrite = computed(() => auth.can('kb:write'))
const deniedText = rbacDeniedText(['kb:write'])

// One edit session at a time, keyed by (repo, kind). The editor renders only when the active tab matches
// the session; a watch-driven jump (search auto-selection) stashes it instead of dropping the draft, and
// every click-driven switch asks for confirmation while dirty.
const editing = ref<{ repoId: number; kind: string; draft: string; snapshot: string } | null>(null)
const saving = ref(false)
const deleting = ref(false)
const regenerating = ref(false)
const busy = computed(() => saving.value || deleting.value || regenerating.value)

const editingActive = computed(
  () => !!editing.value && editing.value.repoId === activeRepoId.value && editing.value.kind === activeKind.value,
)
const draft = computed({
  get: () => editing.value?.draft ?? '',
  set: (v: string) => {
    if (editing.value) editing.value.draft = v
  },
})
// dirty = draft differs from the snapshot taken when the session opened (design B.6)
const dirty = computed(() => !!editing.value && editing.value.draft !== editing.value.snapshot)

// Missing kinds offered for manual creation (FILE_INDEX excluded, D-KB1)
const missingKinds = computed(() =>
  ['README', 'SUMMARY', 'ARCHITECTURE'].filter((k) => !(activeRepo.value?.docs || []).some((d) => d.kind === k)),
)

// Replace the aggregate array wholesale (fresh object identity) so the visibleRepos/activeRepoId and
// activeDocs/activeKind fallback watches all fire — in-place splices would leave stale selections.
function setKb(next: KBRepoDocs[]) {
  if (data.value) data.value = { ...data.value, kb: next }
}

// Discard guard (UIUX-G closeout): migrated onto the shared composable with the
// KB-specific copy as overrides (kb.editDocTitle / kb.editingDirtyConfirm replace
// the common.discard* defaults). Call sites keep their explicit dirty checks —
// the composable re-checks isDirty, so a clean state resolves true without a dialog.
const { confirmDiscard } = useDirtyConfirm({
  isDirty: () => dirty.value,
  title: () => t('kb.editDocTitle'),
  message: () => t('kb.editingDirtyConfirm'),
})

// Route-level guard (UIUX-G closeout): in-page switches already asked through
// confirmDiscard; leaving the page (sidebar link / browser back) dropped the
// draft silently. Cancel the navigation unless the user confirms the discard.
onBeforeRouteLeave(async () => {
  if (!(await confirmDiscard())) return false
})

// Full-page unload (tab close / reload) with a dirty draft: the router cannot
// intercept this, so a native beforeunload prompt is the only guard. Component-
// scoped — mounted only while dirty, removed on cleanup.
function onBeforeUnload(e: BeforeUnloadEvent) {
  e.preventDefault()
}
watch(dirty, (d) => {
  if (d) window.addEventListener('beforeunload', onBeforeUnload)
  else window.removeEventListener('beforeunload', onBeforeUnload)
})
onUnmounted(() => window.removeEventListener('beforeunload', onBeforeUnload))

// Shared guard: before overwriting/leaving an unsaved session, ask once
async function maybeDiscardThen(fn: () => void) {
  if (editing.value && dirty.value && !(await confirmDiscard())) return
  editing.value = null
  fn()
}

// Exit the editor; a session opened on a not-yet-existing kind falls back to the first remaining tab
function exitEdit() {
  editing.value = null
  if (activeDocs.value.length && !activeDocs.value.some((d) => d.kind === activeKind.value)) {
    activeKind.value = activeDocs.value[0].kind
  }
}

// Permission guards are gone from these handlers: the cluster entries are DeniedButtons,
// which intercept a denied click with an explaining toast before the handler can run.
function startEdit() {
  if (busy.value || !activeDoc.value) return
  const repoId = activeRepoId.value
  const kind = activeKind.value
  void maybeDiscardThen(() => {
    editing.value = { repoId, kind, draft: activeDoc.value!.content, snapshot: activeDoc.value!.content }
  })
}

function startCreate(kind: string) {
  if (busy.value) return
  const repoId = activeRepoId.value
  void maybeDiscardThen(() => {
    // Open the editor on the missing kind: activeKind points at it, the tab itself appears on save
    activeKind.value = kind
    editing.value = { repoId, kind, draft: '', snapshot: '' }
  })
}

async function cancelEdit() {
  if (saving.value) return
  if (dirty.value && !(await confirmDiscard())) return
  exitEdit()
}

async function saveEdit() {
  const ed = editing.value
  if (!ed || !dirty.value || saving.value || !canKbWrite.value) return
  saving.value = true
  try {
    // PUT /repos/:id/kb/:kind (upsert): 200 returns the stored doc; FILE_INDEX/blank content → 400
    const { data: doc } = await api.put(`/repos/${ed.repoId}/kb/${ed.kind}`, { content: ed.draft })
    const content = (doc as KBDocItem | undefined)?.content ?? ed.draft
    setKb(
      repos.value.map((r) => {
        if (r.repo_id !== ed.repoId) return r
        const existing = r.docs.find((d) => d.kind === ed.kind)
        const docs = existing
          ? r.docs.map((d) => (d.kind === ed.kind ? { ...d, content } : d))
          : [...r.docs, { kind: ed.kind, content }]
        return { ...r, docs }
      }),
    )
    editing.value = null
    toast(t('kb.editedToast', { kind: ed.kind }), 'success')
  } catch {
    // Interceptor already toasted; the editor and the draft stay in place (content not lost)
  } finally {
    saving.value = false
  }
}

async function delDoc() {
  if (busy.value || !activeRepo.value) return
  const repoId = activeRepoId.value
  const repoName = activeRepo.value.repo_name
  const kind = activeKind.value
  const ok = await confirmDialog(t('kb.delDocConfirm', { repo: repoName, kind }), t('kb.delDocTitle'), {
    confirmText: t('kb.actionDelete'),
    tone: 'danger',
  })
  if (!ok) return
  deleting.value = true
  try {
    await api.delete(`/repos/${repoId}/kb/${kind}`)
    setKb(
      repos.value
        .map((r) => (r.repo_id === repoId ? { ...r, docs: r.docs.filter((d) => d.kind !== kind) } : r))
        .filter((r) => r.docs.length > 0), // a repo out of docs leaves the aggregate view; empty overall → page empty state
    )
    if (editing.value && editing.value.repoId === repoId && editing.value.kind === kind) editing.value = null
    // Tabs fall back via the activeDocs watch (first remaining kind)
    toast(t('kb.deletedToast', { kind }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    deleting.value = false
  }
}

async function regen() {
  if (busy.value || !activeRepo.value) return
  const repoId = activeRepoId.value
  const repoName = activeRepo.value.repo_name
  const ok = await confirmDialog(t('kb.regenConfirm', { repo: repoName }), t('kb.regenTitle'), {
    confirmText: t('kb.actionRegenerate'),
    tone: 'danger', // overwrites manual edits (kb:write) — destructive despite the "regenerate" name
  })
  if (!ok) return
  // Regeneration overwrites everything, manual edits included — drop any edit session on this repo
  if (editing.value && editing.value.repoId === repoId) editing.value = null
  regenerating.value = true
  try {
    // POST /repos/:id/kb re-runs the perception pipeline (can exceed 1s: the button spins and the
    // whole cluster is disabled meanwhile); 200 returns the refreshed doc list
    const { data: docs } = await api.post(`/repos/${repoId}/kb`)
    setKb(repos.value.map((r) => (r.repo_id === repoId ? { ...r, docs: (docs || []) as KBDocItem[] } : r)))
    toast(t('kb.regenToast', { repo: repoName }), 'success')
  } catch {
    // Interceptor already toasted
  } finally {
    regenerating.value = false
  }
}

// Dirty guards on click-driven navigation (tab / repo); watch-driven jumps (search auto-selection)
// stash the session instead — the draft survives a round trip back to the same tab.
async function switchKind(kind: string) {
  if (kind === activeKind.value) return
  if (dirty.value && !(await confirmDiscard())) return
  editing.value = null
  activeKind.value = kind
}
async function switchRepo(id: number) {
  if (id === activeRepoId.value) return
  if (dirty.value && !(await confirmDiscard())) return
  editing.value = null
  activeRepoId.value = id
}

// md rendering (§14.10): renderMarkdown is escape-first XSS-safe (see ui/markdown.ts), v-html is fine here.
// Mermaid fences in the rendered doc (2026-11-20): the container ref re-runs the
// renderer after every content/remount change (idempotent, already-drawn diagrams skip).
const renderedDoc = computed(() => renderMarkdown(activeDoc.value?.content || ''))
const { mdRef } = useMermaid(() => renderedDoc.value)
</script>
