// codeJump.spec.ts — repo-relative evidence locations → new-tab code-browser URL.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { parseFileLine, codeJumpHref, resolveCodeJump } from '../codeJump'

const keyOfMock = vi.hoisted(() => vi.fn())
vi.mock('../entityKeys', () => ({ keyOf: (...args: unknown[]) => keyOfMock(...args) }))

beforeEach(() => {
  vi.clearAllMocks()
  keyOfMock.mockResolvedValue('RP0001')
})

describe('parseFileLine', () => {
  it('splits path:line and keeps the repo-relative path', () => {
    expect(parseFileLine('internal/agent/woca.go:125')).toEqual({ path: 'internal/agent/woca.go', line: 125 })
  })

  it('uses the start of a line range', () => {
    expect(parseFileLine('web/src/App.vue:10-24')).toEqual({ path: 'web/src/App.vue', line: 10 })
  })

  it('accepts a bare path and strips ./ and leading slashes', () => {
    expect(parseFileLine('./docs/README.md')).toEqual({ path: 'docs/README.md', line: null })
    expect(parseFileLine('/go.mod')).toEqual({ path: 'go.mod', line: null })
  })

  it('rejects empty input, traversal, and non-positive lines', () => {
    expect(parseFileLine('')).toBeNull()
    expect(parseFileLine('   ')).toBeNull()
    expect(parseFileLine('../secret.env:1')).toBeNull()
    expect(parseFileLine('a/b/../c.go:2')).toBeNull()
    expect(parseFileLine('a.go:0')).toEqual({ path: 'a.go', line: null })
  })
})

describe('codeJumpHref', () => {
  it('encodes the path and carries tab, path and line', () => {
    const href = codeJumpHref('RP0001', { path: 'internal/a b/c.go', line: 42 })
    expect(href).toBe('/materials/repos/RP0001?tab=code&path=internal%2Fa%20b%2Fc.go&line=42')
  })

  it('omits line when the evidence has none', () => {
    expect(codeJumpHref('RP0001', { path: 'go.mod', line: null }))
      .toBe('/materials/repos/RP0001?tab=code&path=go.mod')
  })
})

describe('resolveCodeJump', () => {
  it('resolves the repo human key and builds the deep link', async () => {
    const href = await resolveCodeJump(7, 'internal/agent/woca.go:125')
    expect(keyOfMock).toHaveBeenCalledWith('repo', 7)
    expect(href).toBe('/materials/repos/RP0001?tab=code&path=internal%2Fagent%2Fwoca.go&line=125')
  })

  it('returns null for an unresolved repo key or bad location', async () => {
    keyOfMock.mockResolvedValue(undefined)
    expect(await resolveCodeJump(7, 'a.go:1')).toBeNull()
    expect(await resolveCodeJump(0, 'a.go:1')).toBeNull()
    expect(await resolveCodeJump(7, '../x:1')).toBeNull()
  })
})
