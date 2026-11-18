// JSON Schema ↔ Knot parameter-tree conversions (apis-redesign 2026-11-13 §A.3, step 1):
// pure functions moved verbatim out of views/APIs.vue so the future SchemaEditor and its
// unit tests share one source. No Vue / no i18n / no HTTP — node-safe.
//
// Semantics (unchanged from the original inline implementation):
// - schema → tree: `required` marks properties; `integer` collapses to Knot's `number`;
//   objects recurse into `properties`, arrays map `items` (object items expand in place,
//   scalar items become a single child named "item");
// - tree → schema: the inverse mapping; arrays rebuild `items` from children
//   (a lone "item" child maps to a scalar schema, several children to an object schema);
// - paramsToSchemaText rebuilds the stored flat parameter rows (parentId links) into the
//   pretty-printed JSON text that backfills the edit modal's textareas.

export interface ParamNode {
  name: string
  type: string
  required: boolean
  description: string
  children: ParamNode[]
}

export interface ParamRow {
  id: number
  parentId: number | null
  name: string
  type: string
  description: string | null
  required: boolean
  paramType: string
}

const TYPE_MAP: Record<string, string> = { integer: 'number', number: 'number', string: 'string', boolean: 'boolean', array: 'array', object: 'object' }

function schemaType(s: any): string {
  const t = typeof s?.type === 'string' ? TYPE_MAP[s.type] : ''
  return t || (s?.properties ? 'object' : 'string')
}

/** JSON Schema object → parameter tree (empty when there is no `properties` object). */
export function schemaToNodes(schema: any): ParamNode[] {
  const props = schema?.properties
  if (!props || typeof props !== 'object') return []
  const req = new Set(Array.isArray(schema.required) ? schema.required : [])
  return Object.keys(props).map((k) => propertyToNode(k, props[k], req.has(k)))
}

export function propertyToNode(name: string, s: any, required: boolean): ParamNode {
  const type = schemaType(s)
  const node: ParamNode = { name, type, required, description: typeof s?.description === 'string' ? s.description : '', children: [] }
  if (type === 'object') node.children = schemaToNodes(s)
  else if (type === 'array') node.children = itemsToNodes(s?.items)
  return node
}

export function itemsToNodes(items: any): ParamNode[] {
  if (!items || typeof items !== 'object') return []
  if (schemaType(items) === 'object') return schemaToNodes(items)
  return [propertyToNode('item', items, false)]
}

/** Stored flat parameter rows (one paramType) → pretty-printed JSON Schema text ('' when none). */
export function paramsToSchemaText(flat: ParamRow[], paramType: string): string {
  const rows = flat.filter((p) => p.paramType === paramType)
  if (!rows.length) return ''
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kids = new Map<number, ParamRow[]>()
  const roots: ParamRow[] = []
  for (const r of rows) {
    if (r.parentId != null && byId.has(r.parentId)) kids.set(r.parentId, [...(kids.get(r.parentId) || []), r])
    else roots.push(r)
  }
  const conv = (r: ParamRow): ParamNode => ({
    name: r.name, type: r.type, required: !!r.required, description: r.description || '',
    children: (kids.get(r.id) || []).map(conv),
  })
  return JSON.stringify(nodesToSchema(roots.map(conv)), null, 2)
}

/** Parameter tree → JSON Schema object (required list omitted when empty). */
export function nodesToSchema(nodes: ParamNode[]): any {
  const properties: any = {}
  const required: string[] = []
  for (const n of nodes) { properties[n.name] = nodeToSchema(n); if (n.required) required.push(n.name) }
  return { type: 'object', properties, ...(required.length ? { required } : {}) }
}

export function nodeToSchema(n: ParamNode): any {
  const s: any = { type: n.type }
  if (n.description) s.description = n.description
  if (n.type === 'object') {
    const required: string[] = []
    const properties: any = {}
    for (const c of n.children || []) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
    s.properties = properties
    if (required.length) s.required = required
  } else if (n.type === 'array') {
    const kids = n.children || []
    if (kids.length === 1 && kids[0].name === 'item') s.items = nodeToSchema(kids[0])
    else if (kids.length) {
      const properties: any = {}
      const required: string[] = []
      for (const c of kids) { properties[c.name] = nodeToSchema(c); if (c.required) required.push(c.name) }
      s.items = { type: 'object', properties, ...(required.length ? { required } : {}) }
    }
  }
  return s
}

/** Field-level validation helper: blank counts as empty; otherwise must parse as JSON. */
export function isJsonOrEmpty(v: string): boolean {
  if (!v || !v.trim()) return true
  try { JSON.parse(v); return true } catch { return false }
}

/** Sample JSON value for one parameter node (API detail preview): scalars get type-shaped
 * placeholders, objects/arrays recurse (arrays sample exactly one element). */
function nodeToSample(n: ParamNode): any {
  switch (n.type) {
    case 'number': return 0
    case 'boolean': return true
    case 'array': {
      const kids = n.children || []
      if (!kids.length) return []
      // one "item" child = scalar items; several = object items
      return [kids.length === 1 && kids[0].name === 'item' ? nodeToSample(kids[0]) : Object.fromEntries(kids.map((c) => [c.name, nodeToSample(c)]))]
    }
    case 'object': return Object.fromEntries((n.children || []).map((c) => [c.name, nodeToSample(c)]))
    default: return ''
  }
}

/** Parameter tree -> sample JSON object for preview ('' when the tree has no fields). */
export function nodesToSampleText(nodes: ParamNode[]): string {
  if (!nodes.length) return ''
  return JSON.stringify(Object.fromEntries(nodes.map((n) => [n.name, nodeToSample(n)])), null, 2)
}

/** Stored flat parameter rows (one paramType) -> parameter tree (GET /knot/apis/:id preview). */
export function paramRowsToNodes(flat: ParamRow[], paramType: string): ParamNode[] {
  const rows = flat.filter((p) => p.paramType === paramType)
  if (!rows.length) return []
  const byId = new Map(rows.map((r) => [r.id, r]))
  const kids = new Map<number, ParamRow[]>()
  const roots: ParamRow[] = []
  for (const r of rows) {
    if (r.parentId != null && byId.has(r.parentId)) kids.set(r.parentId, [...(kids.get(r.parentId) || []), r])
    else roots.push(r)
  }
  const conv = (r: ParamRow): ParamNode => ({ name: r.name, type: r.type, required: !!r.required, description: r.description || '', children: (kids.get(r.id) || []).map(conv) })
  return roots.map(conv)
}
