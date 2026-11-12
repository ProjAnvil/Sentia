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
            <li v-for="r in visibleRepos" :key="r.repo_id">
              <button
                :class="{ 'menu-active': r.repo_id === activeRepoId }"
                :aria-current="r.repo_id === activeRepoId ? 'true' : undefined"
                class="w-full"
                @click="activeRepoId = r.repo_id"
              >
                <Icon name="git-branch" :size="16" class="shrink-0" />
                <span class="truncate" :title="r.repo_name">{{ r.repo_name }}</span>
                <span class="badge badge-ghost badge-sm ms-auto shrink-0">{{ r.docs.length }}</span>
              </button>
            </li>
          </ul>
        </nav>

        <section class="card bg-base-100 shadow-sm min-w-0" :aria-label="activeRepo?.repo_name">
          <div class="card-body p-4 gap-3">
            <div class="flex items-center justify-between gap-2 min-w-0">
              <h2 class="text-sm font-semibold truncate">{{ activeRepo?.repo_name }}</h2>
              <span class="text-xs text-base-content/40 shrink-0">{{ activeRepo?.docs.length }} {{ t('kb.docUnit') }}</span>
            </div>
            <div class="tabs tabs-bordered" role="tablist" :aria-label="t('kb.docTabs')">
              <button
                v-for="d in activeDocs"
                :key="d.kind"
                role="tab"
                class="tab"
                :aria-selected="activeKind === d.kind ? 'true' : 'false'"
                :class="{ 'tab-active': activeKind === d.kind }"
                @click="activeKind = d.kind"
              >{{ d.kind }}</button>
            </div>
            <!-- md rendering (sidebar IA §14.10): S8 markdown.ts — escape-first XSS-safe renderer,
                 fenced blocks become pre/code with whitespace preserved; .md-body global styles (style.css) -->
            <div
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
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
import { renderMarkdown } from '../ui/markdown'
import { useDebouncedSearch } from '../ui/useDebouncedSearch'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import Icon from '../ui/Icon.vue'

interface KBDocItem {
  kind: string
  content: string
}
interface KBRepoDocs {
  repo_id: number
  repo_name: string
  docs: KBDocItem[]
}

const { t } = useI18n()
const router = useRouter()

// Four states (E2 contract): one GET /kb aggregate returns the repo-grouped four-doc set (project_id is
// injected by the global interceptor for the current project; switching projects remounts this page via
// Layout's :key for an automatic reload). _silent: failures surface through ErrorState, not the global toast.
const { data, loading, error, reload } = useAsyncPage(async () => {
  const { data } = await api.get('/kb', { _silent: true })
  return (data || []) as KBRepoDocs[]
})
const repos = computed(() => data.value || [])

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

// md rendering (§14.10): renderMarkdown is escape-first XSS-safe (see ui/markdown.ts), v-html is fine here
const renderedDoc = computed(() => renderMarkdown(activeDoc.value?.content || ''))
</script>
