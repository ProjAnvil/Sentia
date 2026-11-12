// Line-level LCS diff (P1-3 §A2): pure functions, zero dependencies, unified view.
// When total lines >3000, degrade with aggregation: diff the first/last 200 lines each + collapse the middle into omission rows.
// i18n (P1 Task 6): the collapse-row copy lives in common.diffFolded (named-arg {n});
// zh renders byte-identical to the retired template literal (diff.spec asserts it verbatim).
import { i18n } from '../i18n'
export interface DiffLine {
  type: 'ctx' | 'add' | 'del'
  text: string
  oldNo?: number
  newNo?: number
}

const LIMIT = 3000
const EDGE = 200

// LCS backtrack (dp filled back-to-front, flattened Int32Array; at ≤3000 lines dp is at most ~2.25M cells)
function lcs(a: string[], b: string[]): DiffLine[] {
  const n = a.length
  const m = b.length
  const w = m + 1
  const dp = new Int32Array((n + 1) * w)
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i * w + j] = a[i] === b[j] ? dp[(i + 1) * w + j + 1] + 1 : Math.max(dp[(i + 1) * w + j], dp[i * w + j + 1])
    }
  }
  const out: DiffLine[] = []
  let i = 0
  let j = 0
  let oldNo = 0
  let newNo = 0
  const push = (type: DiffLine['type'], text: string, o?: number, nw?: number) => out.push({ type, text, ...(o ? { oldNo: o } : {}), ...(nw ? { newNo: nw } : {}) })
  while (i < n && j < m) {
    if (a[i] === b[j]) push('ctx', a[i], ++oldNo, ++newNo), i++, j++
    else if (dp[(i + 1) * w + j] >= dp[i * w + j + 1]) push('del', a[i], ++oldNo), i++
    else push('add', b[j], undefined, ++newNo), j++
  }
  while (i < n) push('del', a[i++], ++oldNo)
  while (j < m) push('add', b[j++], undefined, ++newNo)
  return out
}

// Degradation: head/tail 200 lines each diff via LCS as usual, the middle aggregates into omission rows (keeping a sense of add/remove volume)
function collapsed(a: string[], b: string[]): DiffLine[] {
  const ah = a.slice(0, EDGE)
  const at = a.slice(-EDGE)
  const bh = b.slice(0, EDGE)
  const bt = b.slice(-EDGE)
  const midOld = Math.max(0, a.length - EDGE * 2)
  const midNew = Math.max(0, b.length - EDGE * 2)
  const out = lcs(ah, bh)
  if (midOld > 0) out.push({ type: 'del', text: i18n.global.t('common.diffFolded', { n: midOld }) })
  if (midNew > 0) out.push({ type: 'add', text: i18n.global.t('common.diffFolded', { n: midNew }) })
  return midOld + midNew > 0 ? out.concat(lcs(at, bt)) : out
}

export function lineDiff(aText: string, bText: string): DiffLine[] {
  const a = aText.split('\n')
  const b = bText.split('\n')
  if (a.length + b.length > LIMIT) return collapsed(a, b)
  return lcs(a, b)
}

// Whether the result hit aggregation degradation (the view then shows "content is long; only changed regions plus 200 context lines are shown")
export function diffCollapsed(aText: string, bText: string): boolean {
  return aText.split('\n').length + bText.split('\n').length > LIMIT
}
