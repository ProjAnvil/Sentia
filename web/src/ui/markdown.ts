// Minimal markdown renderer (S8 template editor): zero-dependency, XSS-safe by construction —
// the ENTIRE source is HTML-escaped first; every later transform only wraps already-escaped
// text, and link hrefs are restricted to http(s) URLs, so no user input can inject markup.
// Supported: #~###### headings, **bold**, *italic*, `inline code`, ``` fenced blocks
// (info string `mermaid` → <pre class="mermaid"> passthrough for mermaid.ts),
// -/* unordered lists, "1." ordered lists, [text](http…) links, paragraphs,
// and template variables {{name}} → highlighted badge (placeholder syntax used by
// internal/store/templates_sdd.go seeds, e.g. {{feature_title}}).

const VAR_RE = /\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

// Unique template variables in first-seen order (drives the chips row above the editor).
export function extractVariables(src: string): string[] {
  const out: string[] = []
  for (const m of (src || '').matchAll(VAR_RE)) {
    if (!out.includes(m[1])) out.push(m[1])
  }
  return out
}

// Inline transforms: code spans are parked first so their content stays untouched
// by emphasis/variable rules; placeholders \x00C<n>\x00 are restored at the end.
function renderInline(s: string): string {
  const spans: string[] = []
  let t = s.replace(/`([^`\n]+)`/g, (_, c) => {
    spans.push(`<code class="md-code">${c}</code>`)
    return `\x00C${spans.length - 1}\x00`
  })
  // href: only literal http(s) URLs (already escaped, so quotes cannot break out)
  t = t.replace(
    /\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)\)/g,
    '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>',
  )
  t = t.replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
  t = t.replace(/(^|[^*\w])\*([^*\n]+)\*/g, '$1<em>$2</em>')
  t = t.replace(VAR_RE, '<code class="badge badge-ghost badge-sm align-middle font-mono">$1</code>')
  return t.replace(/\x00C(\d+)\x00/g, (_, i) => spans[Number(i)])
}

export function renderMarkdown(src: string): string {
  let text = escapeHtml(src || '')

  // Fenced code blocks out of the way (content untouched, rendered as <pre><code>).
  // A `mermaid` info string is the exception (2026-11-20): the block passes through
  // as <pre class="mermaid"> with its (already escaped) source intact — mermaid.ts
  // renders those nodes client-side; anything mermaid cannot parse stays readable text.
  const blocks: string[] = []
  text = text.replace(/```([^\n]*)\n?([\s\S]*?)(?:```|$)/g, (_, info: string, body: string) => {
    const src = body.replace(/\n$/, '')
    if (info.trim() === 'mermaid') blocks.push(`<pre class="mermaid">${src}</pre>`)
    else blocks.push(`<pre><code>${src}</code></pre>`)
    return `\x00B${blocks.length - 1}\x00`
  })

  const out: string[] = []
  let para: string[] = []
  let list: { ordered: boolean; items: string[] } | null = null
  const flushPara = () => {
    if (para.length) out.push(`<p>${renderInline(para.join(' '))}</p>`)
    para = []
  }
  const flushList = () => {
    if (!list) return
    const tag = list.ordered ? 'ol' : 'ul'
    out.push(`<${tag}>${list.items.map((i) => `<li>${renderInline(i)}</li>`).join('')}</${tag}>`)
    list = null
  }

  for (const raw of text.split('\n')) {
    const line = raw.trimEnd()
    const bm = line.match(/^\x00B(\d+)\x00\s*$/)
    if (bm) {
      flushPara()
      flushList()
      out.push(blocks[Number(bm[1])])
      continue
    }
    const h = line.match(/^(#{1,6})\s+(.*)$/)
    if (h) {
      flushPara()
      flushList()
      const lv = h[1].length
      out.push(`<h${lv}>${renderInline(h[2])}</h${lv}>`)
      continue
    }
    if (!line.trim()) {
      flushPara()
      flushList()
      continue
    }
    const ul = line.match(/^\s*[-*]\s+(.*)$/)
    const ol = line.match(/^\s*\d+[.)]\s+(.*)$/)
    if (ul || ol) {
      flushPara()
      const ordered = !!ol
      if (!list || list.ordered !== ordered) {
        flushList()
        list = { ordered, items: [] }
      }
      list.items.push((ul || ol)![1])
      continue
    }
    flushList()
    para.push(line.trim())
  }
  flushPara()
  flushList()

  // A fenced block sitting inline in a paragraph line is restored in place.
  return out.join('\n').replace(/\x00B(\d+)\x00/g, (_, i) => blocks[Number(i)])
}
