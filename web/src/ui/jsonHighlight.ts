// Tiny JSON syntax highlighter (zero dependency, 2026-11-18): tokenizes pretty-printed
// JSON text into spans — keys (primary), strings (success), numbers (warning), booleans
// and null (info), punctuation dimmed. Returns an HTML string built only from our own
// tokens (input comes from JSON.stringify, never user HTML), safe to v-html.
const TOKEN = /("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)/g

export function highlightJson(text: string): string {
  const esc = (v: string) => v.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  let out = ''
  let last = 0
  for (const m of text.matchAll(TOKEN)) {
    const i = m.index ?? 0
    out += esc(text.slice(last, i))
    if (m[1] !== undefined) {
      // string followed by ":" is a key, otherwise a value
      out += m[2] !== undefined
        ? `<span class="text-primary">${esc(m[1])}</span><span class="text-base-content/40">${esc(m[2])}</span>`
        : `<span class="text-success">${esc(m[1])}</span>`
    } else if (m[3] !== undefined) {
      out += `<span class="text-info">${m[3]}</span>`
    } else if (m[4] !== undefined) {
      out += `<span class="text-warning">${m[4]}</span>`
    }
    last = i + m[0].length
  }
  out += esc(text.slice(last))
  return out
}
