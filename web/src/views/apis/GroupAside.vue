<template>
  <!-- Group sidebar (structure frozen for e2e: aside ul li rows, bg-primary/10 selected,
       orphan summary bar). Repo badges ≤2 + "+n" (ADR 0003); hover row actions (P1-2). -->
  <aside class="card bg-base-100 shadow-sm w-full lg:w-56 shrink-0 flex flex-col">
    <div class="flex items-center justify-between px-4 pt-4 pb-1">
      <span class="text-sm font-semibold">{{ t('apis.groups') }}</span>
      <DeniedButton class="btn btn-xs btn-ghost text-primary" :denied="!canWrite" :denied-reason="deniedText" @click="$emit('create')">{{ t('apis.newBtn') }}</DeniedButton>
    </div>
    <ul ref="sidebarEl" class="p-2">
      <li
        v-for="g in groups"
        :key="g.id"
        role="button"
        tabindex="0"
        class="group flex items-start gap-1 px-2 py-1.5 rounded cursor-pointer hover:bg-base-200 focus-visible:bg-base-200"
        :class="g.id === currentId ? 'bg-primary/10' : ''"
        @click="$emit('select', g.id)"
        @keydown.enter.self.prevent="$emit('select', g.id)"
      >
        <div class="flex-1 min-w-0">
          <div class="flex items-center gap-1">
            <span class="flex-1 min-w-0 truncate text-sm" :class="g.id === currentId ? 'font-medium text-primary' : ''">{{ g.name }}</span>
            <span class="badge badge-ghost badge-sm">{{ g.apis.length }}</span>
          </div>
          <!-- repo badges: at most 2 + "+n"; unattached shows the orphan warning (P1-2 single entry-point warning) -->
          <div v-if="repoNamesOf(g.id).length" class="flex flex-wrap gap-0.5 mt-0.5">
            <span v-for="(n, i) in repoNamesOf(g.id).slice(0, 2)" :key="i" class="badge badge-ghost badge-xs max-w-full truncate">{{ n }}</span>
            <span v-if="repoNamesOf(g.id).length > 2" class="badge badge-ghost badge-xs">+{{ repoNamesOf(g.id).length - 2 }}</span>
          </div>
          <div v-else class="mt-0.5">
            <span class="badge badge-xs" :class="flashOrphans ? 'badge-error' : 'badge-warning'">{{ t('apis.orphanBadge') }}</span>
          </div>
        </div>
        <!-- P1-2: the single entry point for attach editing (hover action group).
             max-lg keeps the cluster visible on touch devices (no hover to reveal it).
             Denied clicks are swallowed (no select side effect on the row) and explained. -->
        <span class="flex opacity-0 group-hover:opacity-100 focus-within:opacity-100 max-lg:opacity-100 transition-opacity">
          <DeniedButton class="btn btn-xs btn-ghost px-1" :title="t('apis.attachTitle')" :denied="!canWrite" :denied-reason="deniedText" @click.stop="$emit('attach', g)">{{ t('apis.attachBtn') }}</DeniedButton>
          <DeniedButton class="btn btn-xs btn-ghost px-1" :title="t('apis.rename')" :denied="!canWrite" :denied-reason="deniedText" @click.stop="$emit('rename', g)">{{ t('apis.rename') }}</DeniedButton>
          <DeniedButton class="btn btn-xs btn-ghost px-1 text-error" :title="t('apis.delGroupTitle')" :denied="!canWrite" :denied-reason="deniedText" @click.stop="$emit('delete', g)">{{ t('apis.del') }}</DeniedButton>
        </span>
      </li>
    </ul>
    <!-- P1-2: unified orphan warning — summary bar at the sidebar bottom (click scrolls to top and marks each red) -->
    <button
      v-if="orphanGroups.length"
      class="m-2 mt-auto rounded-lg border border-warning/40 bg-warning/10 p-2 text-left text-warning text-xs leading-relaxed"
      @click="flashOrphanBadges"
    >
      {{ t('apis.orphanSummary', { n: orphanGroups.length }) }}
    </button>
  </aside>
</template>

<script setup lang="ts">
// Pure presentation of the group list: selection, hover actions and the orphan flash are
// local; all mutations are delegated through emits (orchestrator owns the API calls).
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DeniedButton from '../../ui/DeniedButton.vue'
import type { ApiGroup, RepoGroupLink, RepoItem } from './types'

const props = defineProps<{
  groups: ApiGroup[]
  currentId: number | null
  canWrite: boolean
  deniedText: string
  repos: RepoItem[]
  repoLinks: RepoGroupLink[]
}>()

defineEmits<{
  select: [id: number]
  create: []
  rename: [g: ApiGroup]
  delete: [g: ApiGroup]
  attach: [g: ApiGroup]
}>()

const { t } = useI18n()

// groupId → repo name array (entries pointing at deleted repos are skipped so badges never show empty names)
const groupRepos = computed(() => {
  const nameOf = new Map(props.repos.map((r) => [r.id, r.name]))
  const m = new Map<number, string[]>()
  for (const l of props.repoLinks) {
    const n = nameOf.get(l.repo_id)
    if (n === undefined) continue
    m.set(l.group_id, [...(m.get(l.group_id) || []), n])
  }
  return m
})
function repoNamesOf(gid: number): string[] {
  return groupRepos.value.get(gid) || []
}
// Orphan groups (no repo attached): data source for the P1-2 sidebar summary bar
const orphanGroups = computed(() => props.groups.filter((g) => !repoNamesOf(g.id).length))

// Click on the summary bar: scroll the sidebar to top and flash every orphan badge red for 3s
const flashOrphans = ref(false)
const sidebarEl = ref<HTMLElement>()
let orphanTimer: ReturnType<typeof setTimeout> | null = null
function flashOrphanBadges() {
  sidebarEl.value?.scrollTo({ top: 0, behavior: 'smooth' })
  flashOrphans.value = true
  if (orphanTimer) clearTimeout(orphanTimer)
  orphanTimer = setTimeout(() => (flashOrphans.value = false), 3000)
}
onUnmounted(() => {
  if (orphanTimer) clearTimeout(orphanTimer)
})
</script>
