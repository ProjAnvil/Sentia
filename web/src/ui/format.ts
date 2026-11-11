// 展示格式化小工具（B5 日期 / C3 等待时长），labels.ts 同级。

// 日期统一 YYYY-MM-DD（空值 → —）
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

// gate 等待时长（C3 阶梯）：<60s 刚刚/n 秒；<60m n 分钟；<24h n 小时；≥24h n 天
export function fmtWaitSeconds(sec: number): string {
  const s = Math.max(0, Math.floor(sec))
  if (s < 60) return s < 10 ? '刚刚' : `${s} 秒`
  if (s < 3600) return `${Math.floor(s / 60)} 分钟`
  if (s < 86400) return `${Math.floor(s / 3600)} 小时`
  return `${Math.floor(s / 86400)} 天`
}

// 等待是否超时（≥24h，文本转红的双通道警示）
export function waitOverdue(sec: number): boolean {
  return sec >= 86400
}
