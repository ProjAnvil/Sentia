// presets.spec.ts: data integrity of the built-in role presets (UI spec §0.1).
import { describe, expect, it } from 'vitest'
import { PRESETS } from '../presets'

describe('role presets', () => {
  it('exposes exactly the five decided presets with unique keys', () => {
    expect(PRESETS.map((p) => p.key)).toEqual([
      'product',
      'project_admin',
      'development',
      'testing',
      'operations',
    ])
  })

  it('development carries architect as a second group (ruling 2026-11-14)', () => {
    const dev = PRESETS.find((p) => p.key === 'development')
    expect(dev?.groups).toEqual(['development', 'architect'])
  })

  it('every preset maps to real builtin groups', () => {
    const builtin = ['product', 'development', 'testing', 'operations', 'architect', 'project_admin']
    for (const p of PRESETS) {
      expect(p.groups.length).toBeGreaterThan(0)
      for (const g of p.groups) expect(builtin).toContain(g)
    }
  })
})
