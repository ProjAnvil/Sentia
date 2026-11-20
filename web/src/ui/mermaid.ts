// mermaid.ts (2026-11-20): renders the `pre.mermaid` fences emitted by markdown.ts's
// renderMarkdown into diagrams, everywhere raw markdown output mounts (comment bodies,
// KB docs, template preview, chat messages, release notes). The mermaid chunk is the
// heaviest dependency in the tree, so it loads lazily on first actual use and
// initialize() runs exactly once per page. securityLevel 'strict' keeps a diagram
// source from emitting links/HTML or click interactions — the rendered SVG stays
// inert markup, preserving the escape-first XSS posture of the renderer that fed it.
// Per-node failures never break the host surface: the node keeps its escaped source
// text visible and carries data-mermaid-failed for styling. A later re-render (fresh
// DOM from an updated v-html) retries naturally — important for chat streaming where
// intermediate fence states are invalid diagrams until the last delta lands.

const INIT_CONFIG = { startOnLoad: false, securityLevel: 'strict', theme: 'default' } as const

// The mermaid API rides the module's default export (Mermaid object: initialize/run/…).
type MermaidApi = (typeof import('mermaid'))['default']

// Single shared load: import + initialize once; concurrent callers await the same promise.
let loadPromise: Promise<MermaidApi> | null = null

function loadMermaid(): Promise<MermaidApi> {
  loadPromise ??= import('mermaid').then((m) => {
    m.default.initialize(INIT_CONFIG)
    return m.default
  })
  return loadPromise
}

// Renders every pending `pre.mermaid` inside the container (idempotent: mermaid's own
// data-processed marker and our data-mermaid-failed marker keep re-runs on already
// handled nodes free). Swallows load/render errors per node — a broken diagram must
// never take the surrounding view down.
export async function renderMermaidIn(container: ParentNode): Promise<void> {
  const nodes = Array.from(container.querySelectorAll<HTMLElement>('pre.mermaid')).filter(
    (n) => !n.hasAttribute('data-processed') && !n.hasAttribute('data-mermaid-failed'),
  )
  if (!nodes.length) return
  const mermaid = await loadMermaid()
  for (const node of nodes) {
    const source = node.textContent
    try {
      await mermaid.run({ nodes: [node] })
    } catch {
      // Keep the escaped source visible; a failed node is not retried until the DOM
      // is rebuilt from updated markdown (fresh node → clean slate).
      node.setAttribute('data-mermaid-failed', 'true')
      if (source != null && node.textContent !== source) node.textContent = source
    }
  }
}

// Test seam: forget the memoized module so specs can re-observe initialize().
export function __resetMermaidLoader(): void {
  loadPromise = null
}
