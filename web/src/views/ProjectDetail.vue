<template>
  <div>
    <PageSkeleton v-if="loading" variant="detail" />
    <ErrorState v-else-if="error" :error="error" :title="t('projd.loadFailed')" @retry="reload" />
    <!-- Unresolvable :pkey (deleted project / mistyped key) is 404 semantics, same contract as the other key-resolved detail pages -->
    <NotFoundState
      v-else-if="!proj"
      :title="t('projd.notFoundTitle')"
      :desc="t('projd.notFoundDesc', { key: String(route.params.pkey || '') })"
      :back-to="{ to: '/materials/projects', text: t('projd.backToList') }"
    />
    <template v-else>
      <div class="breadcrumbs breadcrumbs-text-sm mb-3">
        <ul>
          <li><router-link to="/materials/projects">{{ t('menu.projects') }}</router-link></li>
          <li class="opacity-60" aria-current="page"><KeyBadge>{{ proj.key }}</KeyBadge> {{ proj.name }}</li>
        </ul>
      </div>

      <!-- Header card: key badge (copyable) + name + group + entry links (daisyUI adoption spec: stats/status surface project health at a glance) -->
      <div class="card bg-base-100 shadow-sm mb-4">
        <div class="card-body p-5">
          <div class="flex items-center gap-2 flex-wrap min-w-0">
            <button
              class="badge badge-ghost badge-sm font-mono cursor-pointer"
              :title="t('common.copyKey', { key: proj.key })"
              :aria-label="t('common.copyKey', { key: proj.key })"
              @click="copyKey"
            >{{ proj.key }}</button>
            <h3 class="text-lg font-bold truncate">{{ proj.name }}</h3>
            <span v-if="proj.group_name" class="badge badge-sm badge-outline">{{ proj.group_name }}</span>
            <button
              class="btn btn-xs btn-ghost text-primary ml-auto"
              :title="t('projd.manage')"
              @click="router.push({ path: '/materials/projects', query: { focus: proj.key, keyword: proj.name } })"
            >{{ t('projd.manage') }}</button>
          </div>
          <div class="stats stats-vertical sm:stats-horizontal shadow-sm bg-base-200/50 mt-2">
            <div class="stat">
              <div class="stat-title text-xs">{{ t('projd.statFeatures') }}</div>
              <div class="stat-value text-2xl text-primary">{{ counts.features }}</div>
            </div>
            <div class="stat">
              <div class="stat-title text-xs">{{ t('projd.statRepos') }}</div>
              <div class="stat-value text-2xl text-primary">{{ counts.repos }}</div>
            </div>
            <div class="stat">
              <div class="stat-title text-xs">{{ t('projd.statMembers') }}</div>
              <div class="stat-value text-2xl">{{ members.length }}</div>
            </div>
          </div>
          <!-- Global lists stay flat pages; the global project context was adopted from this
               route's :pkey (Layout watcher), so Layout re-appends ?project=<key> on arrival. -->
          <div class="flex items-center gap-2 flex-wrap mt-3">
            <router-link to="/features" class="btn btn-xs btn-outline">{{ t('menu.features') }}</router-link>
            <router-link to="/materials/repos" class="btn btn-xs btn-outline">{{ t('menu.repos') }}</router-link>
            <router-link to="/sprints" class="btn btn-xs btn-outline">{{ t('menu.sprints') }}</router-link>
            <router-link to="/test-cases" class="btn btn-xs btn-outline">{{ t('menu.test-cases') }}</router-link>
          </div>
        </div>
      </div>

      <!-- Members card (read-only here; add/remove stays on the projects management page) -->
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body p-5">
          <h3 class="font-bold mb-2">{{ t('projd.membersTitle') }}</h3>
          <div v-if="!members.length" class="text-sm text-base-content/40 py-4 text-center">{{ t('projd.membersEmpty') }}</div>
          <ul v-else class="divide-y divide-base-200">
            <li v-for="m in members" :key="m.user_id" class="flex items-center gap-2 py-2 text-sm">
              <span class="truncate">{{ m.user?.name || `#${m.user_id}` }}</span>
              <!-- member role badge stays the raw role value (owner/member), same as the projects page -->
              <span class="badge badge-sm badge-ghost ml-auto">{{ m.role }}</span>
            </li>
          </ul>
        </div>
      </div>

      <!-- Coding executor: project administrators override the system default for
           this project. The card reads its own can_edit flag from the server. -->
      <AgentExecutorCard class="mt-4" scope="project" :project-id="proj.id" />
    </template>
  </div>
</template>

<script setup lang="ts">
// ProjectDetail (/projects/:pkey, human-key cutover): the shareable project home — the
// project used to have no detail surface at all (list + modal only). The route addresses
// the project by key; resolution goes through entityKeys (useProject store + fallback
// fetch), and Layout adopts the :pkey as the global project context on entry.
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import { toast } from '../ui/feedback'
import { copyText } from '../ui/clipboard'
import { projectByKey } from '../ui/entityKeys'
import { useAsyncPage } from '../ui/useAsyncPage'
import PageSkeleton from '../ui/PageSkeleton.vue'
import ErrorState from '../ui/ErrorState.vue'
import NotFoundState from '../ui/NotFoundState.vue'
import KeyBadge from '../ui/KeyBadge.vue'
import AgentExecutorCard from '../ui/settings/AgentExecutorCard.vue'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

// Main fetch: key resolution first (null → NotFound), then members + feature/repo counts.
// Counts read the paginated lists' totals (size=1); failures of the two counts degrade to
// 0 rather than failing the whole page — the header (name/key/members) still renders.
const { data: pageData, loading, error, reload } = useAsyncPage(async () => {
  const proj = await projectByKey(String(route.params.pkey || ''))
  if (!proj) return null
  const [membersRes, featRes, repoRes] = await Promise.all([
    api.get(`/projects/${proj.id}/members`, { _silent: true }).catch(() => ({ data: [] })),
    api.get('/features', { params: { project_id: proj.id, page: 1, size: 1 }, _skipProject: true, _silent: true })
      .catch(() => ({ data: null })),
    api.get('/repos', { params: { project_id: proj.id, page: 1, size: 1 }, _skipProject: true, _silent: true })
      .catch(() => ({ data: null })),
  ])
  const totalOf = (d: any): number => {
    if (!d) return 0
    // progressive envelope {items,total}; bare-array tolerated defensively
    if (Array.isArray(d)) return d.length
    return Number(d.total ?? (Array.isArray(d.items) ? d.items.length : 0)) || 0
  }
  return {
    proj,
    members: Array.isArray(membersRes.data) ? membersRes.data : [],
    counts: { features: totalOf(featRes.data), repos: totalOf(repoRes.data) },
  }
}, { watchDeps: () => route.params.pkey })

const proj = computed(() => pageData.value?.proj || null)
const members = computed(() => pageData.value?.members || [])
const counts = computed(() => pageData.value?.counts || { features: 0, repos: 0 })

async function copyKey() {
  if (!proj.value?.key) return
  const ok = await copyText(proj.value.key)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}
</script>
