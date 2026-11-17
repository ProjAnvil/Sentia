<template>
  <!-- RepoPicker (scale-readiness D4): the unified server-backed repo selector replacing
       the three full-list pickers (AttachModal / GroupModal / PipelinesNew step2 adopt it
       in T6). Everything renders inside AppModal — the house dialog pattern — so Esc /
       backdrop / focus trapping come from the native <dialog>. Selection is live v-model:
       checkbox/radio/chip changes emit update:modelValue immediately; save additionally
       emits confirm (single mode passes the picked id, multi the id array) and cancel/x
       just emits close — the parent owns the open flag and any cancel-revert snapshot. -->
  <AppModal :open="open" :title="title || t('repopicker.title')" max-w="max-w-2xl" @close="emit('close')">
    <!-- Header row: debounced search + project facet (only when >1 project) + selected count -->
    <div class="flex flex-wrap items-center gap-2 mb-3">
      <input
        v-model="keyword" type="search" class="input input-bordered input-sm w-52"
        :placeholder="t('repopicker.searchPh')" :aria-label="t('repo.searchAria')"
      />
      <select
        v-if="projects.length > 1" v-model="projectId"
        class="select select-bordered select-sm" :aria-label="t('repo.filterProject')"
      >
        <option :value="0">{{ t('repopicker.projectAll') }}</option>
        <option v-for="p in projects" :key="p.id" :value="p.id">{{ p.name }}</option>
      </select>
      <span v-if="searching" class="loading loading-spinner loading-xs text-base-content/40"></span>
      <span v-if="mode === 'multi'" class="ml-auto text-sm text-base-content/60" aria-live="polite">
        {{ t('repopicker.selectedN', { n: selectedIds.length }) }}
      </span>
    </div>

    <!-- Chips zone (multi): selected repos by id→name, resolved from EVERYTHING ever
         loaded (nameMap) — chips survive page loads and filter swaps; ids never loaded
         in this session (parent-seeded) fall back to #id. -->
    <div v-if="mode === 'multi' && chips.length" class="flex flex-wrap gap-1 mb-3">
      <span v-for="c in chips" :key="c.id" class="badge badge-outline gap-1">
        {{ c.name }}
        <button
          type="button" class="btn btn-ghost btn-xs btn-circle -mr-1"
          :aria-label="t('repopicker.removeAria', { name: c.name })" @click="removeChip(c.id)"
        >✕</button>
      </span>
    </div>

    <!-- List: native inputs nested in <label> (modern-web-guidance D6). Items accumulate
         across load-more; a q/project change resets to the new page 1. -->
    <div class="max-h-[50vh] overflow-y-auto flex flex-col gap-1">
      <div v-if="loading && !items.length" class="text-sm text-base-content/50 py-4 text-center">
        <span class="loading loading-spinner loading-sm"></span>
      </div>
      <template v-else>
        <label v-for="r in items" :key="r.id" class="label cursor-pointer justify-start gap-2 py-1">
          <input
            v-if="mode === 'multi'" v-model="selectedIds" type="checkbox"
            class="checkbox checkbox-sm checkbox-primary" :value="r.id"
          />
          <input
            v-else v-model="selectedId" type="radio" name="repopicker-single"
            class="radio radio-sm radio-primary" :value="r.id"
          />
          <span class="label-text">{{ r.name }}</span>
          <span v-if="r.project_name" class="label-text text-xs text-base-content/50">{{ r.project_name }}</span>
        </label>
        <p v-if="!items.length" class="text-sm text-base-content/40 py-4 text-center">
          {{ error ? t('table.loadFailed') : t('repopicker.noMatch') }}
        </p>
        <button
          v-if="items.length < total" type="button" class="btn btn-ghost btn-sm mt-2"
          :disabled="loading" @click="loadMore"
        >
          <span v-if="loading" class="loading loading-spinner loading-xs"></span>
          {{ t('repopicker.loadMore') }} {{ t('repopicker.moreN', { n: items.length, total }) }}
        </button>
        <!-- Append-failure notice (T5 review): the fetch is _silent, and the empty-list
             error copy above only renders when there are no rows — without this, a failed
             load-more on a populated list gave zero feedback. Rows stay; the button above
             re-enables (loading=false) so the same click retries the same page. -->
        <p v-if="error && items.length" role="alert" class="text-xs text-error mt-1 text-center">
          {{ t('table.loadFailed') }}
        </p>
      </template>
    </div>

    <!-- Optional site chrome injected above the footer (T6: AttachModal's save-progress
         line + side-effect hint ride here so adopting the picker loses no site copy). -->
    <slot name="footer"></slot>

    <!-- Footer: tri-state select-all + actions.
         RULING (T5, recorded in the task report): the spec's "select all current
         filtered results" is
         unimplementable as written — with server-side filtering the client never holds
         the full id set behind a filter (a 137-hit filter owns 3 pages of ids, only page
         1 is loaded). Loading every page up front would defeat the load-more design.
         Deviation: the checkbox selects the LOADED ids (select-loaded n); load-more
         extends that window on demand. indeterminate = some-but-not-all loaded. -->
    <div class="modal-action items-center">
      <label v-if="mode === 'multi' && items.length" class="label cursor-pointer gap-2 mr-auto">
        <input
          type="checkbox" class="checkbox checkbox-sm checkbox-primary"
          :checked="allLoadedSelected" :indeterminate="someLoadedSelected && !allLoadedSelected"
          @change="toggleAllLoaded"
        />
        <span class="label-text">{{ t('repopicker.selectLoaded', { n: items.length }) }}</span>
      </label>
      <button type="button" class="btn" @click="emit('close')">{{ t('repopicker.cancel') }}</button>
      <button type="button" class="btn btn-primary" @click="confirmPick">{{ t('repopicker.save') }}</button>
    </div>
  </AppModal>
</template>

<script setup lang="ts">
// Server fetch contract (T1 envelope): GET /repos always sends {page,size} (they flip the
// envelope shape) and OMITS empty q (T1 ruling — never sent as "") and project_id<=0
// (all-projects = 0 → omitted, per spec §3). _skipProject: the picker owns its project facet,
// so the global switcher's interceptor must not inject its own project_id under all-projects
// (same exception hatch the current pickers use, http.ts §4.1). _silent: failures render
// inline (loadFailed copy) instead of toasting on every keystroke race.
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/http'
import AppModal from './AppModal.vue'
import { useDebouncedSearch } from './useDebouncedSearch'
import { cachedLabelOf } from './entityKeys'

interface RepoRow {
  id: number
  key?: string
  name: string
  project_name?: string
}

const props = withDefaults(
  defineProps<{
    open: boolean
    mode: 'multi' | 'single'
    modelValue: number[] | number
    projects?: { id: number; name: string }[]
    /** Modal title; defaults to the generic repopicker.title */
    title?: string
  }>(),
  { projects: () => [], title: '' },
)

const emit = defineEmits<{
  'update:modelValue': [value: number[] | number]
  confirm: [value: number[] | number]
  close: []
}>()

const { t } = useI18n()

const PAGE_SIZE = 50

// ---------- List state (server pages accumulate via load-more) ----------
const items = ref<RepoRow[]>([]) // loaded-so-far rows (load-more appends)
const total = ref(0) // envelope total (drives the load-more button math)
const page = ref(0) // last successfully loaded page
const loading = ref(false)
const error = ref(false)
const projectId = ref(0) // 0 = all-projects → omitted from the request
let fetchSeq = 0

// Everything ever loaded, by id — chips resolve names across page/filter swaps even when
// the row is no longer in `items`. Never cleared during the component's lifetime.
const nameMap = reactive(new Map<number, string>())

async function fetchPage(next: number, append: boolean) {
  if (!props.open) return // no fetch while closed (mid-debounce promotions land here)
  const my = ++fetchSeq
  loading.value = true
  error.value = false
  try {
    const params: Record<string, unknown> = { page: next, size: PAGE_SIZE }
    if (q.value) params.q = q.value
    if (projectId.value > 0) params.project_id = projectId.value
    const { data } = await api.get('/repos', { params, _silent: true, _skipProject: true })
    if (my !== fetchSeq) return // stale response: a newer filter/page is already in flight
    // Progressive envelope: params always present → {items,total}; bare-array is a
    // defensive fallback only (same guard as Repos.vue)
    const env = Array.isArray(data)
      ? { items: data as RepoRow[], total: (data as RepoRow[]).length }
      : ((data as { items?: RepoRow[]; total?: number } | null) || {})
    const rows = env.items || []
    items.value = append ? [...items.value, ...rows] : rows
    total.value = env.total ?? items.value.length
    page.value = next
    // human-key cutover: name preferred, repo KEY as the degraded label (bare #id never renders)
    for (const r of rows) nameMap.set(r.id, r.name || String(r.key || ''))
  } catch {
    if (my === fetchSeq) {
      error.value = true
      if (!append) items.value = [] // a failed reset leaves the list empty (inline error copy)
    }
  } finally {
    if (my === fetchSeq) loading.value = false
  }
}

function reload() {
  items.value = []
  total.value = 0
  page.value = 0
  fetchPage(1, false)
}

function loadMore() {
  if (loading.value) return
  fetchPage(page.value + 1, true)
}

// ---------- Keyword debounce → q (useDebouncedSearch as the 300ms carrier, Repos.vue
// precedent): the composable supplies debounce + the input spinner; its fetcher only
// promotes the settled keyword into q — the fetch watch below owns the request, which
// must combine q with page/size/project_id. Clearing the box is immediate in the
// composable (no fetcher call), so the side watch promotes the empty value here. ----------
const q = ref('')
const { keyword, searching } = useDebouncedSearch({
  mode: 'server',
  server: {
    fetcher: async (kw: string) => {
      q.value = kw
      return { items: items.value, total: total.value }
    },
  },
})
watch(keyword, (v) => {
  if (!v && q.value) q.value = ''
})

// Filter change while open → reset the list and refetch page 1 (chips/nameMap survive —
// only the loaded window resets). Filters persist across close/open: each open refetches
// page 1 under the current filters (one fetch, no double-fire — the open watch below is
// the sole fetch driver on open, and this watch only reacts to in-session user edits).
watch([q, projectId], () => {
  if (props.open) reload()
})

// ---------- Selection (live v-model) ----------
// Declared BEFORE the open watch below: that watch runs {immediate:true} during setup,
// so it must not touch selection state in its TDZ (T5 review: mounting with open:true
// threw "Cannot access 'seeding' before initialization").
const selectedIds = ref<number[]>([]) // multi working set
const selectedId = ref<number>(0) // single working id
let seeding = false // seeding on open re-assigns the drafts — that must not echo an
// update:modelValue back to the parent; cleared on nextTick once the watchers flushed

function seedSelection() {
  seeding = true
  if (props.mode === 'multi') selectedIds.value = Array.isArray(props.modelValue) ? [...props.modelValue] : []
  else selectedId.value = typeof props.modelValue === 'number' ? props.modelValue : 0
  nextTick(() => {
    seeding = false
  })
}

watch(
  selectedIds,
  (v) => {
    if (!seeding) emit('update:modelValue', [...v])
  },
  { deep: true },
)
watch(selectedId, (v) => {
  if (!seeding) emit('update:modelValue', v)
})

const chips = computed(() => selectedIds.value.map((id) => ({ id, name: nameMap.get(id) || cachedLabelOf('repo', id) })))

function removeChip(id: number) {
  selectedIds.value = selectedIds.value.filter((x) => x !== id)
}

// ---------- Open orchestration ----------
watch(
  () => props.open,
  (open) => {
    if (!open) return
    seedSelection()
    reload()
  },
  { immediate: true },
)

// ---------- Tri-state select-all over the LOADED ids (see template ruling comment) ----------
const loadedIds = computed(() => items.value.map((r) => r.id))
const selectedSet = computed(() => new Set(selectedIds.value))
const allLoadedSelected = computed(() => loadedIds.value.length > 0 && loadedIds.value.every((id) => selectedSet.value.has(id)))
const someLoadedSelected = computed(() => loadedIds.value.some((id) => selectedSet.value.has(id)))

function toggleAllLoaded() {
  if (allLoadedSelected.value) {
    const drop = new Set(loadedIds.value)
    selectedIds.value = selectedIds.value.filter((id) => !drop.has(id))
  } else {
    selectedIds.value = [...new Set([...selectedIds.value, ...loadedIds.value])]
  }
}

function confirmPick() {
  emit('confirm', props.mode === 'multi' ? [...selectedIds.value] : selectedId.value)
}
</script>
