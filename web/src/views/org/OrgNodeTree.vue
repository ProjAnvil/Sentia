<template>
  <!-- Recursive org tree renderer (daisyUI 5 has no tree component — verified — so this is
       nested `menu menu-sm` ul lists with self-managed expand state). The page provides the
       actions object via inject (treeContext); props stay serializable so recursion needs no
       emit forwarding. Node rows are the HTML5 drop targets (.drop-ok/.drop-no ring states);
       member rows carry the lead checkbox + badge and the hover/focus [×] unbind. -->
  <ul class="menu menu-sm w-full p-0 gap-0.5">
    <li v-for="node in nodes" :key="node.id">
      <!-- node row (drop target) -->
      <div
        class="group flex items-center gap-1 w-full rounded px-1.5 py-1 hover:bg-base-200/60 transition-shadow"
        :class="dropClass(node.id)"
        :data-drop="dropAttr(node.id)"
        :data-testid="`org-node-${node.id}`"
        @dragover="actions.nodeDragOver(node, $event)"
        @dragleave="actions.nodeDragLeave(node, $event)"
        @drop="actions.nodeDrop(node, $event)"
      >
        <button
          class="btn btn-ghost btn-xs w-6 min-h-0 px-0"
          :aria-expanded="isExpanded(node.id) ? 'true' : 'false'"
          :aria-label="isExpanded(node.id) ? t('org.collapseNode') : t('org.expandNode')"
          :data-testid="`org-node-toggle-${node.id}`"
          @click="actions.toggle(node.id)"
        >
          <span class="text-xs opacity-60" aria-hidden="true">{{ isExpanded(node.id) ? '▾' : '▸' }}</span>
        </button>
        <span class="truncate text-sm flex-1 min-w-0" :title="node.name">{{ node.name }}</span>
        <span v-if="node.type === 'group'" class="badge badge-ghost badge-xs shrink-0">{{ t('org.typeGroup') }}</span>
        <span class="badge badge-ghost badge-xs shrink-0" :data-testid="`org-node-members-${node.id}`">
          {{ t('org.memberBadgeN', { n: node.member_count }) }}
        </span>
        <span
          v-if="node.lead_count"
          class="badge badge-primary badge-soft badge-xs shrink-0"
          :data-testid="`org-node-leads-${node.id}`"
        >{{ t('org.leadBadgeN', { n: node.lead_count }) }}</span>
        <!-- node ops: always visible on touch widths, hover/focus-reveal on lg+ -->
        <span
          v-if="canWrite"
          class="flex items-center gap-0.5 shrink-0 transition-opacity opacity-100 lg:opacity-0 lg:group-hover:opacity-100 lg:group-focus-within:opacity-100"
        >
          <button class="btn btn-ghost btn-xs px-1.5" :data-testid="`org-node-add-${node.id}`" :title="t('org.addChild')" @click.stop="actions.addChild(node)">{{ t('org.addChild') }}</button>
          <button class="btn btn-ghost btn-xs px-1.5" :data-testid="`org-node-rename-${node.id}`" :title="t('org.renameNode')" @click.stop="actions.rename(node)">{{ t('org.renameNode') }}</button>
          <button class="btn btn-ghost btn-xs px-1.5" :data-testid="`org-node-move-${node.id}`" :title="t('org.moveTo')" @click.stop="actions.move(node)">{{ t('org.moveToShort') }}</button>
          <button class="btn btn-ghost btn-xs px-1.5 text-error" :data-testid="`org-node-del-${node.id}`" :title="t('org.deleteNode')" @click.stop="actions.remove(node)">{{ t('org.deleteNode') }}</button>
        </span>
      </div>

      <!-- members under the node (only while expanded) -->
      <div
        v-if="isExpanded(node.id)"
        class="ml-7 border-l border-base-200 pl-1.5 my-0.5 flex flex-col gap-0.5"
        :data-testid="`org-node-members-list-${node.id}`"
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
            :aria-label="t('org.memberLeadAria', { name: m.name })"
            :data-testid="`org-lead-${node.id}-${m.user_id}`"
            @change="(e: Event) => actions.leadToggle(node, m, (e.target as HTMLInputElement).checked)"
          />
          <span class="text-sm truncate flex-1 min-w-0" :title="`${m.name} · ${m.email}`">{{ m.name }}</span>
          <span v-if="m.is_lead" class="badge badge-primary badge-soft badge-xs shrink-0">{{ t('org.legendLead') }}</span>
          <button
            v-if="canWrite"
            class="btn btn-ghost btn-xs btn-square px-0 text-error opacity-0 group-hover/m:opacity-100 focus-visible:opacity-100"
            :aria-label="t('org.detachAria', { name: m.name })"
            :data-testid="`org-detach-${node.id}-${m.user_id}`"
            @click="actions.detachMember(node, m)"
          >
            <span aria-hidden="true" class="text-xs">✕</span>
          </button>
        </div>
        <div v-if="!(node.members || []).length" class="text-xs text-base-content/40 px-1.5 py-0.5">{{ t('org.noMembersInline') }}</div>
        <!-- truncated embed (cap 50): lazy-load the rest through the paginated endpoint -->
        <button
          v-if="node.members_truncated"
          class="btn btn-ghost btn-xs self-start text-primary"
          :data-testid="`org-viewall-${node.id}`"
          :disabled="loadingMembersIds.has(node.id)"
          @click="actions.loadAllMembers(node)"
        >
          <span v-if="loadingMembersIds.has(node.id)" class="loading loading-spinner loading-xs"></span>
          {{ t('org.viewAll', { total: node.member_count }) }}
        </button>
      </div>

      <!-- child nodes -->
      <OrgNodeTree
        v-if="isExpanded(node.id) && (node.children || []).length"
        :nodes="node.children || []"
        :can-write="canWrite"
        :collapsed="collapsed"
        :drop="drop"
        :loading-members-ids="loadingMembersIds"
      />
    </li>
  </ul>
</template>

<script setup lang="ts">
import { inject } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OrgNode } from '../../api/org'
import { ORG_TREE_ACTIONS } from './treeContext'

const props = defineProps<{
  nodes: OrgNode[]
  canWrite: boolean
  /** collapsed node ids (page-owned; absence = expanded — new nodes start expanded) */
  collapsed: Set<number>
  /** active drop highlight {id, ok} from the page */
  drop: { id: number | null; ok: boolean }
  /** nodes currently lazy-loading member pages */
  loadingMembersIds: Set<number>
}>()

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

const isExpanded = (id: number) => !props.collapsed.has(id)
const dropAttr = (id: number) => (props.drop.id === id ? (props.drop.ok ? 'ok' : 'no') : undefined)
const dropClass = (id: number) =>
  props.drop.id === id
    ? props.drop.ok
      ? 'drop-ok ring-2 ring-primary'
      : 'drop-no outline-2 outline-dashed outline-error'
    : ''
</script>
