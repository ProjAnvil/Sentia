// 行级 LCS diff（P1-3 §A2）：纯函数、零依赖、unified 视图。
// 行数总和 >3000 时聚合降级：头部/尾部各 200 行 diff + 中段以省略行折叠。
export interface DiffLine {
  type: 'ctx' | 'add' | 'del'
  text: string
  oldNo?: number
  newNo?: number
}

const LIMIT = 3000
const EDGE = 200

// LCS 回溯（dp 从后往前填，Int32Array 平铺；≤3000 行时 dp 最多 ~2.25M 格）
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

// 降级：头/尾各 200 行照常 LCS，中段聚合为省略行（保留增删体量感知）
function collapsed(a: string[], b: string[]): DiffLine[] {
  const ah = a.slice(0, EDGE)
  const at = a.slice(-EDGE)
  const bh = b.slice(0, EDGE)
  const bt = b.slice(-EDGE)
  const midOld = Math.max(0, a.length - EDGE * 2)
  const midNew = Math.max(0, b.length - EDGE * 2)
  const out = lcs(ah, bh)
  if (midOld > 0) out.push({ type: 'del', text: `⋯ 中段 ${midOld} 行已折叠（内容较长）⋯` })
  if (midNew > 0) out.push({ type: 'add', text: `⋯ 中段 ${midNew} 行已折叠（内容较长）⋯` })
  return midOld + midNew > 0 ? out.concat(lcs(at, bt)) : out
}

export function lineDiff(aText: string, bText: string): DiffLine[] {
  const a = aText.split('\n')
  const b = bText.split('\n')
  if (a.length + b.length > LIMIT) return collapsed(a, b)
  return lcs(a, b)
}

// 结果是否发生了聚合降级（视图据此展示「内容较长，仅展示变更区与前后 200 行」）
export function diffCollapsed(aText: string, bText: string): boolean {
  return aText.split('\n').length + bText.split('\n').length > LIMIT
}
