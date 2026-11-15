<template>
  <!-- Denied (no entity:write): the DeniedButton disabled-semantics matrix — focusable and
       activatable, aria-disabled, and a denied click explains itself with the rbac toast.
       No menu is rendered at all: dispatch is the only thing this entry does. -->
  <DeniedButton
    v-if="!canWrite"
    class="btn btn-sm btn-outline"
    denied
    :denied-reason="deniedText"
  >✦ {{ t('designs.perceive.action') }} ▾</DeniedButton>

  <!-- Running: one live batch (the composable single-flights). While the strip is visible
       the trigger is REALLY disabled (re-entry guard, spinner copy); once the strip is
       dismissed the same spinner button becomes the restore affordance (spec §5.2 v1.2 —
       dismiss only hides, and this is the way back). -->
  <button
    v-else-if="phase === 'running'"
    type="button"
    class="btn btn-sm btn-outline"
    :disabled="stripVisible"
    @click="emit('restore')"
  >
    <span class="loading loading-spinner loading-xs"></span>{{ t('designs.perceive.running') }}
  </button>

  <!-- Idle / terminal / dispatch-failure: the dispatch dropdown. Menu item 1 follows the
       global project switcher (label only — spec v1.2: dispatch('all') always carries the
       current project id and the backend scopes; the per-repo list below stays the
       composable's repos as loaded, unfiltered here). -->
  <div v-else class="dropdown dropdown-end inline-block">
    <button
      type="button"
      tabindex="0"
      class="btn btn-sm btn-outline"
      :disabled="repos.length === 0"
      :title="noRepo ? t('designs.perceive.noRepo') : undefined"
    >✦ {{ t('designs.perceive.action') }} <span aria-hidden="true">▾</span></button>
    <div tabindex="0" class="dropdown-content bg-base-100 rounded-box z-30 w-56 py-1 shadow border border-base-200">
      <button
        type="button"
        class="block w-full text-left text-sm font-medium px-3 py-2 hover:bg-base-200/60"
        @click="emit('dispatch', 'all')"
      >{{ currentProjectId > 0 ? t('designs.perceive.actionAllProject', { n: repos.length }) : t('designs.perceive.actionAll', { n: repos.length }) }}</button>
      <div role="separator" class="border-t border-base-200/60 my-1"></div>
      <!-- Per-repo dispatch list: its own max-h-40 scroll region (spec §5.1 wireframe) so the
           pinned all-repos action never scrolls away on repo-heavy instances. -->
      <div class="max-h-40 overflow-y-auto">
        <button
          v-for="r in repos"
          :key="r.id"
          type="button"
          class="block w-full text-left text-sm px-3 py-1.5 hover:bg-base-200/60"
          @click="emit('dispatch', [r.id])"
        >{{ r.name }}</button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// PerceiveToolbar — the batch AI-perception dispatch entry rendered in the DataTable
// #toolbar slot beside the "create" button (design-auto-perception spec §5.1, Task 15).
// Purely props-in/emit-out: the repos list, phase machine and single-flight guards all
// live in useDesignPerceive (T14); this component only shapes the three trigger states —
//   denied  → DeniedButton semantics (aria-disabled + toast, no menu)
//   running → real :disabled + spinner while the strip shows; strip-dismissed turns the
//             button into the strip-restore click
//   else    → daisyUI dropdown (contextual all-repos item + per-repo list)
// The only store read is the module-level currentProjectId ref for the label flip.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DeniedButton from '../../ui/DeniedButton.vue'
import { currentProjectId } from '../../stores/project'
import type { PerceivePhase, RepoOption } from './useDesignPerceive'

const props = withDefaults(
  defineProps<{
    /** dispatch targets (GET /repos via useDesignPerceive; project-scoped by the http interceptor when a project is selected) */
    repos: RepoOption[]
    /** repos list still loading — disables the trigger but shows no "no repos" tooltip yet */
    loading?: boolean
    /** the composable's phase: 'running' swaps the trigger to its spinner shape */
    phase: PerceivePhase
    /** entity:write gate — denied renders the DeniedButton expression instead of the menu */
    canWrite?: boolean
    /** rbacDeniedText copy for the denied toast/title (page-owned, same as every other toolbar) */
    deniedText?: string
    /** strip visibility: running+hidden turns the spinner button into the restore click */
    stripVisible?: boolean
  }>(),
  { loading: false, canWrite: true, deniedText: '', stripVisible: true },
)

const emit = defineEmits<{ dispatch: [target: number[] | 'all']; restore: [] }>()

const { t } = useI18n()

// "No repos" is only declared once the load settled — while loading the tooltip stays off.
const noRepo = computed(() => !props.loading && props.repos.length === 0)
</script>
