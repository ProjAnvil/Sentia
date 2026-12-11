// @vitest-environment jsdom
// format.ts — date/wait-duration formatting ladder (task 6).
// jsdom: the en-US branch spec imports ../../i18n, which reads localStorage at module load.
import { describe, it, expect, afterEach } from 'vitest'
import { fmtDate, fmtWaitSeconds, waitOverdue } from '../format'

describe('fmtDate', () => {
  it('empty / falsy input renders the em-dash placeholder', () => {
    expect(fmtDate('')).toBe('—')
    expect(fmtDate(null)).toBe('—')
    expect(fmtDate(undefined)).toBe('—')
    expect(fmtDate(0)).toBe('—')
  })

  it('passes through YYYY-MM-DD and ISO datetime prefixes unchanged (TZ-safe)', () => {
    expect(fmtDate('2026-11-12')).toBe('2026-11-12')
    expect(fmtDate('2026-11-12T23:59:59Z')).toBe('2026-11-12')
    expect(fmtDate('2026-01-05 08:00:00')).toBe('2026-01-05')
  })

  it('formats non-ISO date strings via Date (date-only strings are TZ-safe)', () => {
    expect(fmtDate('2026/11/12')).toBe('2026-11-12')
  })

  it('returns unparseable input as-is', () => {
    expect(fmtDate('not-a-date')).toBe('not-a-date')
  })
})

describe('fmtWaitSeconds (C3 ladder)', () => {
  it('<10s -> just now (negative input clamps to 0)', () => {
    expect(fmtWaitSeconds(-5)).toBe('刚刚')
    expect(fmtWaitSeconds(0)).toBe('刚刚')
    expect(fmtWaitSeconds(9)).toBe('刚刚')
    expect(fmtWaitSeconds(1.9)).toBe('刚刚') // floors to 1
  })

  it('10..59s -> n seconds', () => {
    expect(fmtWaitSeconds(10)).toBe('10 秒')
    expect(fmtWaitSeconds(59)).toBe('59 秒')
  })

  it('60s..1h -> n minutes', () => {
    expect(fmtWaitSeconds(60)).toBe('1 分钟')
    expect(fmtWaitSeconds(3599)).toBe('59 分钟')
  })

  it('1h..24h -> n hours', () => {
    expect(fmtWaitSeconds(3600)).toBe('1 小时')
    expect(fmtWaitSeconds(86399)).toBe('23 小时')
  })

  it('>=24h -> n days', () => {
    expect(fmtWaitSeconds(86400)).toBe('1 天')
    expect(fmtWaitSeconds(90000)).toBe('1 天')
    expect(fmtWaitSeconds(172800)).toBe('2 天')
  })
})

describe('waitOverdue (≥24h warning threshold)', () => {
  it('is false below one day and true at/after it', () => {
    expect(waitOverdue(0)).toBe(false)
    expect(waitOverdue(86399)).toBe(false)
    expect(waitOverdue(86400)).toBe(true)
    expect(waitOverdue(10 * 86400)).toBe(true)
  })
})

// Bilingual ladder (review #4 2026-11-15): fmtWaitSeconds hardcoded Chinese — en-US
// Dashboards rendered a localized "Waited 5 minutes". The en mirror follows the isEN pattern in labels.ts.
import { i18n } from '../../i18n'

describe('fmtWaitSeconds en-US branch', () => {
  afterEach(() => { i18n.global.locale.value = 'zh-CN' })
  it('renders the English ladder under en-US', () => {
    i18n.global.locale.value = 'en-US'
    expect(fmtWaitSeconds(5)).toBe('just now')
    expect(fmtWaitSeconds(30)).toBe('30 s')
    expect(fmtWaitSeconds(90)).toBe('1 min')
    expect(fmtWaitSeconds(3600)).toBe('1 h')
    expect(fmtWaitSeconds(90000)).toBe('1 d')
  })
})
