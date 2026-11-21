<template>
  <!-- Recursive org tree renderer (daisyUI 5 has no tree component — verified — so this is
       a recursive list with self-managed expand state and WAI-ARIA treeview semantics:
       root role=tree, nested role=group, li role=treeitem with aria-level/aria-expanded).
       Hierarchy rides ONE connector system (2026-11-21 UIUX audit): each expanded node
       renders an indent container (ml-3 pl-3 border-l border-base-300) that carries both
       the member rows and the child subtree — padding-based indent keeps boxes inside the
       pane (no nested-ul margin overflow), and the single left rail replaces daisyUI's
       near-invisible menu guide line. Node rows are the HTML5 drop targets
       (.drop-ok/.drop-no ring states); the actions object arrives via inject
       (treeContext) so recursion forwards no emits. -->
  <ul
    class="flex flex-col gap-0.5 w-full min-w-0 p-0"
    :role="depth === 0 ? 'tree' : 'group'"
    :aria-label="depth === 0 ? t('org.treeTitle') : undefined"
  >
    <li
      v-for="node in nodes"
      :key="node.id"
      role="treeitem"
      :aria-level="depth + 1"
      :aria-expanded="isExpanded(node.id) ? 'true' : 'false'"
      class="min-w-0"
    >
      <!-- node row (drop target) -->
      <div
        class="group flex items-center gap-1 w-full min-w-0 rounded px-1.5 py-1 hover:bg-base-200/60 transition-shadow"
        :class="dropClass(node.id)"
        :data-drop="dropAttr(node.id)"
        :data-testid="`org-node-${node.id}`"
        @dragover="actions.nodeDragOver(node, $event)"
        @dragleave="actions.nodeDragLeave(node, $event)"
        @drop="actions.nodeDrop(node, $event)"
      >
        <button
          class="btn btn-ghost btn-xs w-6 min-h-0 px-0 shrink-0"
          :aria-expanded="isExpanded(node.id) ? 'true' : 'false'"
          :aria-label="isExpanded(node.id) ? t('org.collapseNode') : t('org.expandNode')"
          :data-testid="`org-node-toggle-${node.id}`"
          @click="actions.toggle(node.id)"
        >
          <Icon
            name="chevron-right"
            :size="14"
            class="transition-transform duration-150 ease-out motion-reduce:transition-none"
            :class="isExpanded(node.id) ? 'rotate-90' : ''"
          />
        </button>
        <Icon
          :name="node.type === 'group' ? 'users' : 'folder'"
          :size="14"
          class="shrink-0 opacity-60"
        />
        <span class="truncate text-sm flex-1 min-w-0" :title="node.name">{{ node.name }}</span>
        <!-- merged count badge: members and, when present, leads — title carries the full words -->
        <span
          class="badge badge-ghost badge-xs shrink-0"
          :title="badgeTitle(node)"
          :data-testid="`org-node-members-${node.id}`"
        >{{ node.member_count }}<template v-if="node.lead_count"> · {{ node.lead_count }}★</template></span>
        <!-- node ops (write only): add-child stays inline (high-frequency, continues the
             empty-state guide); rename/move/delete collapse into a ⋮ dropdown. Always
             visible on touch widths, hover/focus-reveal on lg+. -->
        <span
          v-if="canWrite"
          class="flex items-center gap-0.5 shrink-0 transition-opacity opacity-100 lg:opacity-0 lg:group-hover:opacity-100 lg:group-focus-within:opacity-100"
        >
          <button class="btn btn-ghost btn-xs px-1.5" :data-testid="`org-node-add-${node.id}`" :title="t('org.addChild')" @click.stop="actions.addChild(node)">{{ t('org.addChild') }}</button>
          <div class="dropdown dropdown-end">
            <button
              tabindex="0"
              class="btn btn-ghost btn-xs btn-square px-0"
              :aria-label="t('org.nodeMenuAria', { name: node.name })"
              :data-testid="`org-node-menu-${node.id}`"
              @click.stop
            >
              <Icon name="ellipsis" :size="14" />
            </button>
            <!-- daisyUI 5 focus-dropdown: blur the clicked item so the panel closes and the
                 trigger becomes clickable again (second open on the same row = dead click) -->
            <ul tabindex="0" class="dropdown-content menu bg-base-100 rounded-box z-20 p-1 shadow border border-base-200 w-40">
              <li><button class="text-sm" :data-testid="`org-node-rename-${node.id}`" @click.stop="rowMenu('rename', node, $event)">{{ t('org.renameNode') }}</button></li>
              <li><button class="text-sm" :data-testid="`org-node-move-${node.id}`" @click.stop="rowMenu('move', node, $event)">{{ t('org.moveToShort') }}</button></li>
              <li><button class="text-sm text-error" :data-testid="`org-node-del-${node.id}`" @click.stop="rowMenu('remove', node, $event)">{{ t('org.deleteNode') }}</button></li>
            </ul>
          </div>
        </span>
      </div>

      <!-- expanded subtree: members + child nodes share the ONE indent rail (padding-based,
           so deep nesting never pushes the right edge badges out of the pane) -->
      <div
        v-if="isExpanded(node.id)"
        class="ml-3 pl-3 border-l border-base-300 my-0.5 flex flex-col gap-0.5 min-w-0"
        :data-testid="`org-subtree-${node.id}`"
      >
        <div
          v-for="m in node.members || []"
          :key="m.user_id"
          class="group/m flex items-center gap-2 rounded px-1.5 py-0.5 hover:bg-base-200/50"
          :data-testid="`org-member-${node.id}-${m.user_id}`"
        >
          <input
            type="checkbox"
            class="checkbox checkbox-xs"
            :checked="m.is_lead"
            :disabled="!canWrite"
            :title="!canWrite ? deniedTitle : undefined"
            :aria-label="t('org.memberLeadAria', { name: m.name })"
            :data-testid="`org-lead-${node.id}-${m.user_id}`"
            @change="(e: Event) => actions.leadToggle(node, m, (e.target as HTMLInputElement).checked)"
          />
          <span class="text-sm truncate flex-1 min-w-0" :title="`${m.name} · ${m.email}`">{{ m.name }}</span>
          <span v-if="m.is_lead" class="badge badge-primary badge-soft badge-xs shrink-0">{{ t('org.legendLead') }}</span>
          <button
            v-if="canWrite"
            class="btn btn-ghost btn-xs btn-square px-0 text-error opacity-100 lg:opacity-0 lg:group-hover/m:opacity-100 lg:group-focus-within/m:opacity-100"
            :aria-label="t('org.detachAria', { name: m.name })"
            :data-testid="`org-detach-${node.id}-${m.user_id}`"
            @click="actions.detachMember(node, m)"
          >
            <span aria-hidden="true" class="text-xs">✕</span>
          </button>
        </div>
        <div v-if="!(node.members || []).length" class="text-xs text-base-content/40 px-1.5 py-0.5">{{ t('org.noMembersInline') }}</div>
        <!-- truncated embed (cap 50): lazy-load the rest through the paginated endpoint —
             admin-only (the endpoint rides feature:read, which a read-only project admin
             does not hold; the embedded first page is their whole view) -->
        <button
          v-if="canWrite && node.members_truncated"
          class="btn btn-ghost btn-xs self-start text-primary"
          :data-testid="`org-viewall-${node.id}`"
          :disabled="loadingMembersIds.has(node.id)"
          @click="actions.loadAllMembers(node)"
        >
          <span v-if="loadingMembersIds.has(node.id)" class="loading loading-spinner loading-xs"></span>
          {{ t('org.viewAll', { total: node.member_count }) }}
        </button>
        <!-- child nodes -->
        <OrgNodeTree
          v-if="(node.children || []).length"
          :nodes="node.children || []"
          :can-write="canWrite"
          :denied-title="deniedTitle"
          :depth="depth + 1"
          :collapsed="collapsed"
          :drop="drop"
          :loading-members-ids="loadingMembersIds"
        />
      </div>
    </li>
  </ul>
</template>

<script setup lang="ts">
import { inject } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '../../ui/Icon.vue'
import type { OrgNode } from '../../api/org'
import { ORG_TREE_ACTIONS } from './treeContext'

const props = withDefaults(
  defineProps<{
    nodes: OrgNode[]
    canWrite: boolean
    /** denied-explanation title for read-only controls (org:write rbacDeniedText) */
    deniedTitle: string
    /** nesting depth (root = 0): picks role=tree vs role=group and feeds aria-level */
    depth?: number
    /** collapsed node ids (page-owned; absence = expanded — new nodes start expanded) */
    collapsed: Set<number>
    /** active drop highlight {id, ok} from the page */
    drop: { id: number | null; ok: boolean }
    /** nodes currently lazy-loading member pages */
    loadingMembersIds: Set<number>
  }>(),
  { depth: 0 },
)

const { t } = useI18n()
// Actions are provided by OrgManage; the inject is non-null in the real page. A default
// no-op set keeps the component mountable standalone in unit specs without the provider.
const actions = inject(ORG_TREE_ACTIONS, {
  toggle: () => {},
  addChild: () => {},
  rename: () => {},
  move: () => {},
  remove: () => {},
  leadToggle: () => {},
  detachMember: () => {},
  loadAllMembers: () => {},
  nodeDragOver: () => {},
  nodeDragLeave: () => {},
  nodeDrop: () => {},
})

// daisyUI 5 focus-dropdowns keep the trigger pointer-events:none while open — blur the
// clicked item so the panel closes and the trigger becomes clickable again.
function rowMenu(action: 'rename' | 'move' | 'remove', node: OrgNode, e: MouseEvent) {
  ;(e.currentTarget as HTMLElement | null)?.blur()
  if (action === 'rename') actions.rename(node)
  else if (action === 'move') actions.move(node)
  else actions.remove(node)
}

const isExpanded = (id: number) => !props.collapsed.has(id)
const badgeTitle = (node: OrgNode) => {
  const parts = [t('org.memberBadgeN', { n: node.member_count })]
  if (node.lead_count) parts.push(t('org.leadBadgeN', { n: node.lead_count }))
  return parts.join(' · ')
}
const dropAttr = (id: number) => (props.drop.id === id ? (props.drop.ok ? 'ok' : 'no') : undefined)
const dropClass = (id: number) =>
  props.drop.id === id
    ? props.drop.ok
      ? 'drop-ok ring-2 ring-primary'
      : 'drop-no outline-2 outline-dashed outline-error'
    : ''
</script>
