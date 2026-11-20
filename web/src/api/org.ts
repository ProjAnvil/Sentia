// Org-tree API client (org management tab redo, 2026-11-20).
// Backend contract (parallel-developed; envelope {code,message,data,request_id} is
// unwrapped once by the shared axios instance in api/http.ts, so every function
// below already sees the raw payload):
//   GET    /org/tree?with_members=1   → root array; nodes embed members (cap 50/node,
//                                       members_truncated flags the overflow)
//   POST   /org/nodes                 {name,parent_id,type,sort?} → node (parent_id 0 = root)
//   PUT    /org/nodes/:id             {name?,parent_id?,sort?} → {ok:true} (parent_id change = move)
//   DELETE /org/nodes/:id             → {ok:true}
//   GET    /org/nodes/:id/members     ?limit=&offset= → {items,total}
//   PUT    /org/nodes/:id/members/:uid      attach upsert  → {ok:true}
//   DELETE /org/nodes/:id/members/:uid      detach        → {ok:true}
//   PUT    /org/nodes/:id/members/:uid/lead {is_lead}     → {ok:true}
// New error codes (err dictionary carries zh/en): ORG_NODE_NOT_FOUND, ORG_NODE_CYCLE,
// ORG_NODE_DEPTH_EXCEEDED, ORG_NODE_DUPLICATE_NAME, ORG_NODE_HAS_CHILDREN,
// ORG_ATTACHMENT_REQUIRED, ORG_MEMBERSHIP_LIMIT.
// Mutation failures toast through the shared interceptor (non-silent); callers only
// toast successes.
import { api } from './http'

export type OrgNodeType = 'department' | 'group'

export interface OrgMember {
  user_id: number
  name: string
  email: string
  is_lead: boolean
}

export interface OrgNode {
  id: number
  name: string
  type: OrgNodeType
  sort: number
  member_count: number
  lead_count: number
  children?: OrgNode[]
  // Present with ?with_members=1; single-node cap 50 (members_truncated flags overflow,
  // the rest arrives via the paginated members endpoint).
  members?: OrgMember[]
  members_truncated?: boolean
}

export interface NodeMembersPage {
  items: OrgMember[]
  total: number
}

/** Embed the first page of members into every node (left-pane attach counts + inline rows).
 * silent=true marks the page-level fetch (four-state contract: failures surface via the
 * page's ErrorState, not the interceptor toast). */
export async function fetchOrgTree(withMembers = true, silent = false): Promise<OrgNode[]> {
  const { data } = await api.get('/org/tree', {
    params: withMembers ? { with_members: 1 } : {},
    _silent: silent,
  })
  return (data || []) as OrgNode[]
}

export async function createOrgNode(body: { name: string; parent_id: number; type: OrgNodeType; sort?: number }): Promise<OrgNode> {
  const { data } = await api.post('/org/nodes', body)
  return data as OrgNode
}

/** parent_id change = move. Backend wire semantics (org_handlers.go): parent_id is a
 * plain number — 0 addresses the root level, and in PUT a JSON null is a NO-OP pointer
 * (absent field), so the client always sends 0 to move a node to the root. */
export async function updateOrgNode(id: number, body: { name?: string; parent_id?: number; sort?: number }): Promise<void> {
  await api.put(`/org/nodes/${id}`, body)
}

export async function deleteOrgNode(id: number): Promise<void> {
  await api.delete(`/org/nodes/${id}`)
}

export async function fetchNodeMembers(id: number, limit: number, offset: number): Promise<NodeMembersPage> {
  const { data } = await api.get(`/org/nodes/${id}/members`, { params: { limit, offset } })
  return (data || { items: [], total: 0 }) as NodeMembersPage
}

export async function attachMember(nodeId: number, userId: number): Promise<void> {
  await api.put(`/org/nodes/${nodeId}/members/${userId}`)
}

export async function detachMember(nodeId: number, userId: number): Promise<void> {
  await api.delete(`/org/nodes/${nodeId}/members/${userId}`)
}

export async function setMemberLead(nodeId: number, userId: number, isLead: boolean): Promise<void> {
  await api.put(`/org/nodes/${nodeId}/members/${userId}/lead`, { is_lead: isLead })
}

// ---------- pure tree helpers (shared by the page, the tree component and specs) ----------

/** Depth-first flatten with a depth marker (move-dialog candidates, add-to lists). */
export function flattenOrgTree(nodes: OrgNode[], depth = 0): Array<OrgNode & { depth: number }> {
  return nodes.flatMap((n) => [{ ...n, depth }, ...flattenOrgTree(n.children || [], depth + 1)])
}

export function findOrgNode(nodes: OrgNode[], id: number): OrgNode | null {
  for (const n of nodes) {
    if (n.id === id) return n
    const hit = findOrgNode(n.children || [], id)
    if (hit) return hit
  }
  return null
}

/** Collect a node plus all of its descendants (move-dialog exclusion set, cycle guard UX). */
export function collectSubtreeIds(nodes: OrgNode[], id: number): Set<number> {
  const node = findOrgNode(nodes, id)
  const out = new Set<number>()
  if (!node) return out
  const walk = (n: OrgNode) => {
    out.add(n.id)
    ;(n.children || []).forEach(walk)
  }
  walk(node)
  return out
}

/** user_id → attachment count across the whole tree (left-pane badge source). */
export function countAttachments(nodes: OrgNode[]): Map<number, number> {
  const counts = new Map<number, number>()
  const walk = (list: OrgNode[]) => {
    for (const n of list) {
      for (const m of n.members || []) counts.set(m.user_id, (counts.get(m.user_id) || 0) + 1)
      walk(n.children || [])
    }
  }
  walk(nodes)
  return counts
}
