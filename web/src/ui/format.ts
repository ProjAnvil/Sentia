// Display formatting utilities (B5 dates / C3 wait durations), sibling of labels.ts.
// i18n (labels.ts pattern): locale resolved at call time, components stay bilingual for free.
import { i18n } from '../i18n'

const isEN = () => i18n.global.locale.value === 'en-US'

// Dates unified as YYYY-MM-DD (empty → —)
export function fmtDate(v: any): string {
  if (!v) return '—'
  const s = String(v)
  const m = /^(\d{4}-\d{2}-\d{2})/.exec(s)
  if (m) return m[1]
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

// Gate wait duration (C3 ladder): <60s just now / n seconds; <60m n minutes; <24h n hours; ≥24h n days
// Bilingual (review #4): the zh ladder previously leaked into en-US Dashboards.
export function fmtWaitSeconds(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  if (isEN()) {
    if (s < 60) return s < 10 ? 'just now' : `${s} s`
    if (s < 3600) return `${Math.floor(s / 60)} min`
    if (s < 86400) return `${Math.floor(s / 3600)} h`
    return `${Math.floor(s / 86400)} d`
  }
  if (s < 60) return s < 10 ? '刚刚' : `${s} 秒`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟`
  if (s < 86400) return `${Math.floor(s / 3600)} 小时`
  return `${Math.floor(s / 86400)} 天`
}

// Whether the wait has timed out (≥24h, dual-channel warning via red text)
export function waitOverdue(sec: number): boolean {
  return sec >= 86400
}
