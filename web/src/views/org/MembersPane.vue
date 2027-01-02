<template>
  <!-- Left pane: the member source list. Rows are the HTML5 drag sources (dataTransfer
       carries the user id) and each row offers an "Add to ▾" node picker — a daisyUI
       focus dropdown on lg+ (keyboard: focus opens, items are real buttons; touch/e2e:
       tap/click opens), a drawer trigger below lg (the drawer itself lives in OrgManage). -->
  <div class="card bg-base-100 shadow-sm flex flex-col min-h-0 flex-1" data-testid="org-members-pane">
    <div class="p-3 border-b border-base-300 flex flex-col gap-2">
      <div class="flex items-center gap-2">
        <h3 class="font-semibold text-sm flex-1">{{ t('org.membersTitle') }}</h3>
        <!-- Table-era affordances restored here (2026-11-20): the users table this
             pane replaced carried invite + provision-by-role entries -->
        <DeniedButton
          class="btn btn-ghost btn-xs"
          :denied="!canWrite"
          :denied-reason="deniedReason"
          data-testid="org-preset-open"
          @click="$emit('preset')"
        >{{ t('org.presetBtn') }}</DeniedButton>
        <DeniedButton
          class="btn btn-primary btn-outline btn-sm min-h-10"
          :denied="!canWrite"
          :denied-reason="deniedReason"
          data-testid="org-invite-open"
          @click="$emit('invite')"
        >{{ t('org.invite') }}</DeniedButton>
      </div>
      <label class="input input-sm input-bordered flex items-center gap-2">
        <span class="text-base-content/40" aria-hidden="true">🔍</span>
        <input
          v-model="proxyKeyword"
          type="search"
          class="grow min-w-0"
          :placeholder="t('org.searchPh')"
          :aria-label="t('org.searchPh')"
          data-testid="org-member-search"
        />
      </label>
    </div>

    <div class="flex-1 min-h-0 overflow-y-auto p-2 flex flex-col gap-2">
      <!-- four-state contract: skeleton rows while loading, inline retry on failure -->
      <div v-if="loading" class="flex flex-col gap-2 p-1">
        <div v-for="i in 5" :key="i" class="skeleton h-11 w-full"></div>
      </div>
      <ErrorState v-else-if="error" :error="error" class="my-2" @retry="$emit('retry')" />
      <div v-else-if="!users.length" class="text-sm text-base-content/40 text-center py-8">{{ keyword.trim() ? t('org.noMatchUsers') : t('org.noUsersYet') }}</div>
      <template v-else>
        <div
          v-for="u in users"
          :key="u.id"
          class="group flex items-center gap-2 rounded px-2 py-2 hover:bg-base-200/50"
          :class="canWrite ? 'cursor-grab' : ''"
          :draggable="canWrite"
          :data-testid="`org-user-row-${u.id}`"
          @dragstart="$emit('dragStart', u, $event)"
          @dragend="$emit('dragEnd')"
        >
          <!-- drag affordance: grip marks the source (write only — read-only rows are inert) -->
          <Icon v-if="canWrite" name="grip-vertical" :size="14" class="shrink-0 text-base-content/30 group-hover:text-base-content/60" />
          <UserAvatar :name="u.name" size="sm" />
          <div class="flex-1 min-w-0">
            <div class="text-sm truncate leading-tight">{{ u.name }}</div>
            <div class="text-xs text-base-content/50 truncate leading-tight">{{ u.email }}</div>
          </div>
          <span
            class="badge badge-sm shrink-0"
            :class="(attachCounts.get(u.id) || 0) > 0 ? 'badge-primary badge-soft' : 'badge-ghost'"
            :title="t('org.attachedN', { n: attachCounts.get(u.id) || 0 })"
            :aria-label="t('org.attachedN', { n: attachCounts.get(u.id) || 0 })"
            :data-testid="`org-attach-badge-${u.id}`"
          >{{ attachCounts.get(u.id) || 0 }}</span>

          <!-- init-state members keep the hand-off affordance visible on the row:
               warning badge + one-time plaintext view (normal members show nothing) -->
          <CredentialCell
            v-if="canWrite && u.credential_state === 'init'"
            class="shrink-0"
            :user-id="u.id"
            :state="u.credential_state"
          />

          <!-- row actions (restored 2026-11-20): edit groups / reissue initial
               password / delete — the table's per-row menu -->
          <div v-if="canWrite" class="dropdown dropdown-end shrink-0">
            <button
              tabindex="0"
              class="btn btn-ghost btn-xs btn-square"
              :aria-label="t('org.rowActions', { name: u.name })"
              :data-testid="`org-user-menu-${u.id}`"
              @click.stop
            >⋮</button>
            <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-20 p-1 shadow border border-base-200 w-48">
              <li><button class="text-sm" :data-testid="`org-user-editgroups-${u.id}`" @click.stop="rowAction('editGroups', u, $event)">{{ t('org.editGroups') }}</button></li>
              <li><button class="text-sm" :data-testid="`org-user-resetpw-${u.id}`" @click.stop="rowAction('resetPwd', u, $event)">{{ t('org.resetPwd') }}</button></li>
              <li><button class="text-sm text-error" :data-testid="`org-user-del-${u.id}`" @click.stop="rowAction('del', u, $event)">{{ t('org.del') }}</button></li>
            </ul>
          </div>

          <!-- desktop: inline dropdown of tree nodes; mobile (<lg): drawer picker -->
          <div v-if="isDesktop && canWrite" class="dropdown dropdown-end">
            <button
              tabindex="0"
              class="btn btn-ghost btn-xs whitespace-nowrap"
              :aria-label="t('org.addToAria', { name: u.name })"
              :data-testid="`org-user-addto-${u.id}`"
              @click.stop
            >{{ t('org.addTo') }} <span class="text-[10px] opacity-60" aria-hidden="true">▾</span></button>
            <ul tabindex="0" class="dropdown-content menu flex-nowrap bg-base-100 rounded-box z-20 p-1 shadow border border-base-200 w-60 max-h-64 overflow-y-auto">
              <li v-if="!flatNodes.length"><span class="text-xs text-base-content/40">{{ t('org.emptyTree') }}</span></li>
              <li v-for="n in flatNodes" :key="n.id">
                <button class="text-sm" :data-testid="`org-addto-item-${u.id}-${n.id}`" @click.stop="pickAttach(u, n, $event)">
                  <span class="truncate inline-block" :style="{ paddingLeft: n.depth * 12 + 'px' }">
                    <span v-if="n.type === 'group'" class="badge badge-ghost badge-xs mr-1">{{ t('org.typeGroup') }}</span>{{ n.name }}
                  </span>
                </button>
              </li>
            </ul>
          </div>
          <button
            v-else-if="canWrite"
            class="btn btn-ghost btn-xs whitespace-nowrap"
            :aria-label="t('org.addToAria', { name: u.name })"
            :data-testid="`org-user-addto-${u.id}`"
            @click="$emit('pickNode', u)"
          >{{ t('org.addTo') }} <span class="text-[10px] opacity-60" aria-hidden="true">▾</span></button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import UserAvatar from '../../ui/UserAvatar.vue'
import ErrorState from '../../ui/ErrorState.vue'
import CredentialCell from '../../ui/CredentialCell.vue'
import DeniedButton from '../../ui/DeniedButton.vue'
import Icon from '../../ui/Icon.vue'
import type { OrgNode } from '../../api/org'
import { flattenOrgTree } from '../../api/org'

export interface OrgUserRow {
  id: number
  name: string
  email: string
  is_admin?: boolean
  [k: string]: unknown
}

const props = defineProps<{
  users: OrgUserRow[]
  loading: boolean
  error: unknown
  keyword: string
  /** full tree (flattened here for the add-to pickers) */
  tree: OrgNode[]
  attachCounts: Map<number, number>
  canWrite: boolean
  deniedReason: string
  isDesktop: boolean
}>()

const emit = defineEmits<{
  search: [kw: string]
  retry: []
  dragStart: [user: OrgUserRow, e: DragEvent]
  dragEnd: []
  attach: [user: OrgUserRow, node: OrgNode]
  pickNode: [user: OrgUserRow]
  invite: []
  preset: []
  editGroups: [user: OrgUserRow]
  resetPwd: [user: OrgUserRow]
  del: [user: OrgUserRow]
}>()

const { t } = useI18n()

// daisyUI 5 focus-dropdowns keep the trigger pointer-events:none while open — blur
// the clicked item so the panel closes and the trigger becomes clickable again
// (otherwise a second "add to" on the same row is a dead click).
function pickAttach(u: OrgUserRow, n: OrgNode, e: MouseEvent) {
  ;(e.currentTarget as HTMLElement | null)?.blur()
  emit('attach', u, n)
}
function rowAction(action: 'editGroups' | 'resetPwd' | 'del', u: OrgUserRow, e: MouseEvent) {
  ;(e.currentTarget as HTMLElement | null)?.blur()
  if (action === 'editGroups') emit('editGroups', u)
  else if (action === 'resetPwd') emit('resetPwd', u)
  else emit('del', u)
}
const flatNodes = computed(() => flattenOrgTree(props.tree))
// v-model passthrough for the search box (parent owns the debounced server fetch)
const proxyKeyword = computed({
  get: () => props.keyword,
  set: (v: string) => emit('search', v),
})
</script>
