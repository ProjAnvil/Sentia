// Typed provide/inject contract between the org page (OrgManage) and the recursive
// tree renderer (OrgNodeTree). Recursion would otherwise forward ~10 emits through
// every nesting level; a single actions object keeps the recursion props-only plus
// this one inject. Pure typing module — no runtime behavior beyond the injection key.
import type { InjectionKey } from 'vue'
import type { OrgMember, OrgNode } from '../../api/org'

export interface OrgTreeActions {
  /** collapse/expand a node (state lives in the page, survives tree reloads) */
  toggle(id: number): void
  /** open the create-child dialog preset with this parent */
  addChild(parent: OrgNode): void
  /** open the rename dialog for this node */
  rename(node: OrgNode): void
  /** open the move dialog for this node */
  move(node: OrgNode): void
  /** confirm + DELETE the node (ORG_NODE_HAS_CHILDREN etc. toast via interceptor) */
  remove(node: OrgNode): void
  /** lead checkbox toggle → PUT …/members/:uid/lead */
  leadToggle(node: OrgNode, member: OrgMember, isLead: boolean): void
  /** [×] unbind → DELETE …/members/:uid */
  detachMember(node: OrgNode, member: OrgMember): void
  /** “view all” lazy pagination for members_truncated nodes */
  loadAllMembers(node: OrgNode): void
  /** HTML5 DnD forwarding (page owns the dragged user id + drop highlight state) */
  nodeDragOver(node: OrgNode, e: DragEvent): void
  nodeDragLeave(node: OrgNode, e: DragEvent): void
  nodeDrop(node: OrgNode, e: DragEvent): void
}

export const ORG_TREE_ACTIONS: InjectionKey<OrgTreeActions> = Symbol('org-tree-actions')
