import { describe, it, expect } from 'vitest'
import { enumPairsOf } from '../enumPairs'

describe('enumPairsOf', () => {
  it('projects an object map into key/value rows', () => {
    expect(enumPairsOf('{"ACTIVE": 1, "FROZEN": 2}')).toEqual([
      { key: 'ACTIVE', value: '1' },
      { key: 'FROZEN', value: '2' },
    ])
  })

  it('projects value/label records into key/value rows', () => {
    expect(enumPairsOf('[{"value": 0, "label": "pending"}, {"value": 1, "label": "done"}]')).toEqual([
      { key: '0', value: 'pending' },
      { key: '1', value: 'done' },
    ])
  })

  it('prefers an explicit key field when records carry one', () => {
    expect(enumPairsOf('[{"key": "ACTIVE", "value": 1}]')).toEqual([
      { key: 'ACTIVE', value: '1' },
    ])
  })

  it('renders nested values without throwing and returns no rows for bad input', () => {
    expect(enumPairsOf('{"CFG": {"ttl": 10}}')).toEqual([
      { key: 'CFG', value: '{"ttl":10}' },
    ])
    expect(enumPairsOf('{bad json')).toEqual([])
    expect(enumPairsOf('')).toEqual([])
  })
})
