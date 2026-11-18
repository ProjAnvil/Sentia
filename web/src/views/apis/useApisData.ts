// Data orchestration for /apis (apis-redesign 2026-11-13 §A.3): the three-way page fetch
// (group tree + repo-group mapping + repo list), current-group selection, cross-group
// server search wiring, the unified refresh, and the ?group= deep-link. Extracted from
// APIs.vue so the page component keeps only delegation; behavior unchanged.
import { computed, onMounted, ref, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../../api/http'
import { useAsyncPage } from '../../ui/useAsyncPage'
import { useDebouncedSearch } from '../../ui/useDebouncedSearch'
import type { ApiGroup, RepoGroupLink, RepoItem } from './types'

export function useApisData(checkedIds: Ref<number[]>) {
  const route = useRoute()
  const router = useRouter()

  const groups = ref<ApiGroup[]>([])
  const repos = ref<RepoItem[]>([]) // GET /repos (carries {id,name})
  const repoLinks = ref<RepoGroupLink[]>([]) // GET /repo-groups full mapping
  const currentId = ref<number | null>(null)
  // Microservice filter (2026-11-18): repos filter which functional groups show in the
  // aside; 0 = all repos. Grouping itself stays functional (Knot groups).
  const repoFilter = ref<number>(0)

  // Cross-group server search (GET /knot/apis?keyword=) — the useDebouncedSearch(server) extracted in P0-5
  const search = useDebouncedSearch({
    mode: 'server',
    server: {
      fetcher: async (kw) => {
        const { data } = await api.get('/knot/apis', { params: { keyword: kw, page: 1, pageSize: 100 }, _silent: true })
        return { items: data.data?.items || [], total: data.data?.total || 0 }
      },
    },
  })
  const keyword = search.keyword
  const searchRows = search.results
  const searchTotal = search.total
  const searching = search.searching

  // Groups linked to the selected repo (via repo-groups); unattached groups only show
  // under "all repositories" — a repo filter is by definition an attachment scope.
  const filteredGroups = computed(() => {
    if (!repoFilter.value) return groups.value
    const linked = new Set(repoLinks.value.filter((l) => l.repo_id === repoFilter.value).map((l) => l.group_id))
    return groups.value.filter((g) => linked.has(g.id))
  })
  const currentGroup = computed(() => filteredGroups.value.find((g) => g.id === currentId.value) || null)
  const apis = computed(() => currentGroup.value?.apis || [])
  // Non-empty keyword → cross-group server-search result table (with a group column); empty → flat view of the current group
  const searchMode = computed(() => keyword.value !== '')
  const truncated = computed(() => searchTotal.value > searchRows.value.length)
  const rows = computed(() => (searchMode.value ? searchRows.value : apis.value))

  function selectGroup(id: number) {
    currentId.value = id
    checkedIds.value = []
  }

  // In search view, checked rows may cross groups: clear the selection whenever the keyword changes
  watch(keyword, () => {
    checkedIds.value = []
  })

  // Group tree + attach mapping + repo list fetched in parallel; page-level requests are _silent (P0-1)
  const { data: pageData, loading, error, reload } = useAsyncPage(async () => {
    const [groupsRes, linksRes, reposRes] = await Promise.all([
      api.get('/knot/groups/with-apis', { _silent: true }),
      api.get('/repo-groups', { _silent: true }),
      api.get('/repos', { _silent: true, _skipProject: true }),
    ])
    return { groups: groupsRes.data.data || [], links: linksRes.data || [], repos: reposRes.data || [] }
  })

  watch(pageData, (d) => {
    if (!d) return
    groups.value = d.groups
    repoLinks.value = d.links
    repos.value = d.repos
    if (!groups.value.some((g) => g.id === currentId.value)) currentId.value = groups.value[0]?.id ?? null
    trimSelection()
  })

  // Repo filter change: re-land the selection inside the filtered group list (and trim
  // the checkbox selection to APIs still visible).
  watch(repoFilter, () => {
    if (!filteredGroups.value.some((g) => g.id === currentId.value)) currentId.value = filteredGroups.value[0]?.id ?? null
    trimSelection()
  })

  function trimSelection() {
    // In search view the selection may cross groups; no trimming to the current group
    if (!searchMode.value) checkedIds.value = checkedIds.value.filter((id) => apis.value.some((a) => a.id === id))
  }

  // Unified refresh after changes: group tree + search results + attach mapping (after saving attaches the sidebar badges refresh via refresh(), P1-2)
  async function refresh() {
    await Promise.all([reload(), searchMode.value ? search.refresh() : undefined])
  }

  // Clicking a group name in search results: clear the keyword to return to the group view with that group selected
  function jumpToGroup(id: number) {
    keyword.value = ''
    selectGroup(id)
  }

  // P1-7: ?group={gid} deep-links to the selected group (Repos page badges / legacy jump fallback)
  onMounted(() => {
    const g = Number(route.query.group)
    if (g > 0) {
      currentId.value = g
      router.replace({ query: {} })
    }
  })

  return {
    groups, filteredGroups, repos, repoLinks, currentId, repoFilter,
    keyword, searchRows, searchTotal, searching,
    currentGroup, apis, searchMode, truncated, rows,
    selectGroup, jumpToGroup, refresh, loading, error, reload,
  }
}
