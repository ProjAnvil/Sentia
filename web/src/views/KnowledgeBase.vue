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

    <!-- Data state: left repo list + right four-doc pane (P0 scope: plain-text md source in a pre, same as the Repos KB modal;
         md→html rendering is P2, no new dependencies) -->
    <div v-else class="grid grid-cols-1 lg:grid-cols-[15rem_1fr] gap-4 items-start">
      <nav class="card bg-base-100 shadow-sm py-2" :aria-label="t('kb.repoList')">
        <ul class="menu w-full gap-0.5 px-1">
          <li v-for="r in repos" :key="r.repo_id">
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
          <!-- Same as the Repos KB modal: whitespace-pre-wrap + max-h scroll, preserving md source layout -->
          <pre class="text-xs whitespace-pre-wrap bg-base-200 rounded p-3 max-h-[55vh] overflow-auto">{{ activeDoc?.content }}</pre>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { useAsyncPage } from '../ui/useAsyncPage'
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

// Selected repo: default to the first entry when data arrives; if the current one disappears after reload (repo deleted), fall back to the first
const activeRepoId = ref(0)
watch(
  repos,
  (list) => {
    if (!list.length) {
      activeRepoId.value = 0
      return
    }
    if (!list.some((r) => r.repo_id === activeRepoId.value)) activeRepoId.value = list[0].repo_id
  },
  { immediate: true },
)
const activeRepo = computed(() => repos.value.find((r) => r.repo_id === activeRepoId.value))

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
</script>
