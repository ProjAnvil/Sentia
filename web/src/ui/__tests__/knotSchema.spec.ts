// knotSchema.spec.ts — tree ↔ JSON Schema conversion contract for the APIs page
// (apis-redesign 2026-11-13 §A.3 step 1): moved verbatim from views/APIs.vue, so the
// tests pin the exact semantics the create/edit modal relies on — roundtrips, unknown
// types, empty schemas, invalid JSON guard.
import { describe, it, expect } from 'vitest'
import {
  schemaToNodes,
  propertyToNode,
  itemsToNodes,
  paramsToSchemaText,
  nodesToSchema,
  nodeToSchema,
  isJsonOrEmpty,
  paramRowsToNodes,
  nodesToSampleText,
  type ParamRow,
  type ParamNode,
} from '../knotSchema'

// ParamRow factory (ids only need to be unique within a paramType)
const row = (id: number, parentId: number | null, name: string, type = 'string', required = false, paramType = 'request'): ParamRow => ({
  id, parentId, name, type, description: null, required, paramType,
})

describe('schemaToNodes / propertyToNode / itemsToNodes', () => {
  it('returns [] for null/undefined/non-object schemas and schemas without properties', () => {
    expect(schemaToNodes(null)).toEqual([])
    expect(schemaToNodes(undefined)).toEqual([])
    expect(schemaToNodes({ type: 'string' })).toEqual([])
    expect(schemaToNodes({ type: 'object' })).toEqual([]) // object without properties
  })

  it('maps properties to nodes, marking required ones and keeping declaration order', () => {
    const nodes = schemaToNodes({
      type: 'object',
      properties: { b: { type: 'string' }, a: { type: 'number' } },
      required: ['b'],
    })
    expect(nodes).toEqual([
      { name: 'b', type: 'string', required: true, description: '', children: [] },
      { name: 'a', type: 'number', required: false, description: '', children: [] },
    ])
  })

  it('collapses integer to number (Knot semantics) and keeps descriptions', () => {
    const nodes = schemaToNodes({ type: 'object', properties: { id: { type: 'integer', description: '订单 ID' } } })
    expect(nodes[0].type).toBe('number')
    expect(nodes[0].description).toBe('订单 ID')
  })

  it('falls back to string for unknown types and to object when properties exist', () => {
    expect(schemaToNodes({ properties: { x: {} } })[0].type).toBe('string')
    expect(schemaToNodes({ properties: { x: { type: 'weird' } } })[0].type).toBe('string')
    expect(schemaToNodes({ properties: { x: { properties: { y: { type: 'string' } } } } })[0].type).toBe('object')
  })

  it('nested objects recurse into children', () => {
    const nodes = schemaToNodes({
      type: 'object',
      properties: { addr: { type: 'object', properties: { city: { type: 'string' } } } },
    })
    expect(nodes[0].children).toEqual([
      { name: 'city', type: 'string', required: false, description: '', children: [] },
    ])
  })

  it('array items: object items expand in place, scalar items become one "item" child, missing items give no children', () => {
    const objItems = schemaToNodes({ properties: { tags: { type: 'array', items: { type: 'object', properties: { t: { type: 'string' } } } } } })
    expect(objItems[0].children.map((c) => c.name)).toEqual(['t'])
    const scalarItems = schemaToNodes({ properties: { ids: { type: 'array', items: { type: 'integer' } } } })
    expect(scalarItems[0].children).toEqual([
      { name: 'item', type: 'number', required: false, description: '', children: [] },
    ])
    const noItems = schemaToNodes({ properties: { ids: { type: 'array' } } })
    expect(noItems[0].children).toEqual([])
    expect(itemsToNodes(null)).toEqual([])
  })
})

describe('nodesToSchema / nodeToSchema', () => {
  it('omits the required list when no node is required', () => {
    const s = nodesToSchema([{ name: 'a', type: 'string', required: false, description: '', children: [] }])
    expect(s).toEqual({ type: 'object', properties: { a: { type: 'string' } } })
    expect('required' in s).toBe(false)
  })

  it('a lone "item" array child maps back to a scalar items schema', () => {
    const s = nodesToSchema([
      { name: 'ids', type: 'array', required: false, description: '', children: [
        { name: 'item', type: 'number', required: false, description: '', children: [] },
      ] },
    ])
    expect(s.properties.ids).toEqual({ type: 'array', items: { type: 'number' } })
  })

  it('several array children map back to an object items schema with its own required list', () => {
    const s = nodesToSchema([
      { name: 'list', type: 'array', required: false, description: '', children: [
        { name: 'k', type: 'string', required: true, description: '', children: [] },
        { name: 'v', type: 'string', required: false, description: '', children: [] },
      ] },
    ])
    expect(s.properties.list.items).toEqual({
      type: 'object',
      properties: { k: { type: 'string' }, v: { type: 'string' } },
      required: ['k'],
    })
  })

  it('preserves descriptions and per-child required inside object nodes', () => {
    const s = nodeToSchema({
      name: 'addr', type: 'object', required: true, description: '地址',
      children: [{ name: 'city', type: 'string', required: true, description: '', children: [] }],
    })
    expect(s).toEqual({
      type: 'object', description: '地址',
      properties: { city: { type: 'string' } }, required: ['city'],
    })
  })
})

describe('roundtrips (tree ↔ JSON)', () => {
  const rich = {
    type: 'object',
    required: ['id', 'items'],
    properties: {
      id: { type: 'integer', description: '订单 ID' },
      flag: { type: 'boolean' },
      payer: { type: 'object', properties: { name: { type: 'string' }, vip: { type: 'number' } }, required: ['name'] },
      items: { type: 'array', items: { type: 'object', properties: { sku: { type: 'string' }, qty: { type: 'integer' } }, required: ['sku'] } },
      tags: { type: 'array', items: { type: 'string' } },
    },
  }

  it('nodesToSchema(schemaToNodes(x)) reproduces x (integer → number normalization included)', () => {
    const expected = {
      type: 'object',
      required: ['id', 'items'],
      properties: {
        id: { type: 'number', description: '订单 ID' },
        flag: { type: 'boolean' },
        payer: { type: 'object', properties: { name: { type: 'string' }, vip: { type: 'number' } }, required: ['name'] },
        items: { type: 'array', items: { type: 'object', properties: { sku: { type: 'string' }, qty: { type: 'number' } }, required: ['sku'] } },
        tags: { type: 'array', items: { type: 'string' } },
      },
    }
    expect(nodesToSchema(schemaToNodes(rich))).toEqual(expected)
  })

  it('paramsToSchemaText → schemaToNodes → nodesToSchema roundtrips stored flat rows', () => {
    const rows: ParamRow[] = [
      row(1, null, 'id', 'number', true),
      row(2, null, 'payer', 'object', false),
      row(3, 2, 'name', 'string', true),
      row(4, 2, 'vip', 'number', false),
      row(5, null, 'resp-only', 'string', false, 'response'), // other paramType must not leak in
      row(6, 999, 'orphan', 'string', false), // dangling parentId → treated as a root
    ]
    const text = paramsToSchemaText(rows, 'request')
    const back = nodesToSchema(schemaToNodes(JSON.parse(text)))
    expect(back.required).toEqual(['id'])
    expect(Object.keys(back.properties)).toEqual(['id', 'payer', 'orphan'])
    expect(back.properties.payer).toEqual({
      type: 'object',
      properties: { name: { type: 'string' }, vip: { type: 'number' } },
      required: ['name'],
    })
  })

  it('paramsToSchemaText returns "" when the paramType has no rows', () => {
    expect(paramsToSchemaText([row(1, null, 'a', 'string', false, 'response')], 'request')).toBe('')
    expect(paramsToSchemaText([], 'request')).toBe('')
  })
})

describe('isJsonOrEmpty', () => {
  it('blank input passes (blank = leave stored parameters untouched)', () => {
    expect(isJsonOrEmpty('')).toBe(true)
    expect(isJsonOrEmpty('   ')).toBe(true)
  })

  it('valid JSON passes, invalid JSON fails (field-level error path)', () => {
    expect(isJsonOrEmpty('{}')).toBe(true)
    expect(isJsonOrEmpty('{"type":"object"}')).toBe(true)
    expect(isJsonOrEmpty('not json')).toBe(false)
    expect(isJsonOrEmpty('{"type": object}')).toBe(false)
  })
})

describe('nodesToSampleText / paramRowsToNodes (API detail preview)', () => {
  it('builds a sample JSON object: scalars by type, objects/arrays recurse, arrays sample one element', () => {
    const nodes: ParamNode[] = [
      { name: 'id', type: 'number', required: true, description: '', children: [] },
      { name: 'name', type: 'string', required: false, description: '', children: [] },
      { name: 'vip', type: 'boolean', required: false, description: '', children: [] },
      {
        name: 'tags', type: 'array', required: false, description: '', children: [
          { name: 'item', type: 'string', required: false, description: '', children: [] },
        ],
      },
      {
        name: 'payer', type: 'object', required: true, description: '', children: [
          { name: 'acct', type: 'string', required: true, description: '', children: [] },
        ],
      },
    ]
    expect(JSON.parse(nodesToSampleText(nodes))).toEqual({
      id: 0, name: '', vip: true, tags: [''], payer: { acct: '' },
    })
  })

  it('returns "" for an empty tree', () => {
    expect(nodesToSampleText([])).toBe('')
  })

  it('paramRowsToNodes rebuilds the flat rows into a tree by parentId (request/response split)', () => {
    const rows: ParamRow[] = [
      { id: 1, parentId: null, name: 'payer', type: 'object', description: null, required: true, paramType: 'request' },
      { id: 2, parentId: 1, name: 'acct', type: 'string', description: 'account', required: true, paramType: 'request' },
      { id: 3, parentId: null, name: 'code', type: 'number', description: null, required: false, paramType: 'response' },
    ]
    const req = paramRowsToNodes(rows, 'request')
    expect(req).toEqual([
      { name: 'payer', type: 'object', required: true, description: '', children: [
        { name: 'acct', type: 'string', required: true, description: 'account', children: [] },
      ] },
    ])
    expect(paramRowsToNodes(rows, 'response')).toEqual([
      { name: 'code', type: 'number', required: false, description: '', children: [] },
    ])
    expect(paramRowsToNodes(rows, 'nonexistent')).toEqual([])
  })
})
