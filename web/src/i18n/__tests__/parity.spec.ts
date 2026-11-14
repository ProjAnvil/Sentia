// parity.spec.ts: zh-CN / en-US dictionaries must carry identical key sets
// (i18n spec DR; PRD onboarding acceptance #5). Values may differ, keys may not.
import { describe, expect, it } from 'vitest'
import zh from '../zh-CN'
import en from '../en-US'

function flatten(obj: Record<string, unknown>, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) => {
    const key = prefix ? `${prefix}.${k}` : k
    return v && typeof v === 'object' ? flatten(v as Record<string, unknown>, key) : [key]
  })
}

describe('i18n dictionary parity', () => {
  it('zh-CN and en-US expose exactly the same keys', () => {
    const zhKeys = new Set(flatten(zh))
    const enKeys = new Set(flatten(en))
    const missingInEn = [...zhKeys].filter((k) => !enKeys.has(k))
    const missingInZh = [...enKeys].filter((k) => !zhKeys.has(k))
    expect(missingInEn, 'keys present in zh-CN but missing in en-US').toEqual([])
    expect(missingInZh, 'keys present in en-US but missing in zh-CN').toEqual([])
  })
})
