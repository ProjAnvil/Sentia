// @vitest-environment jsdom
// mermaid.ts — the lazy loader + per-node renderer. The 'mermaid' module is mocked
// (the real one is a multi-megabyte chunk; these tests pin the wiring contract only):
// initialize() runs exactly once with the strict config, run() receives each pending
// pre.mermaid node, and a rejecting run leaves the node's source visible with the
// data-mermaid-failed marker (never rethrown into the host surface).
import { describe, it, expect, vi, beforeEach } from 'vitest'

const mermaidMock = vi.hoisted(() => ({
  default: {
    initialize: vi.fn(),
    run: vi.fn().mockResolvedValue(undefined),
  },
}))
vi.mock('mermaid', () => mermaidMock)

import { renderMermaidIn, __resetMermaidLoader } from '../mermaid'

function container(...sources: string[]): HTMLElement {
  const el = document.createElement('div')
  for (const src of sources) {
    const pre = document.createElement('pre')
    pre.className = 'mermaid'
    pre.textContent = src
    el.appendChild(pre)
  }
  return el
}

beforeEach(() => {
  vi.clearAllMocks()
  mermaidMock.default.run.mockResolvedValue(undefined)
  __resetMermaidLoader()
})

describe('renderMermaidIn', () => {
  it('lazy-initializes mermaid once with the strict config and runs each pending node', async () => {
    const el = container('graph TD; A-->B', 'sequenceDiagram')
    await renderMermaidIn(el)
    expect(mermaidMock.default.initialize).toHaveBeenCalledTimes(1)
    expect(mermaidMock.default.initialize).toHaveBeenCalledWith({
      startOnLoad: false,
      securityLevel: 'strict',
      theme: 'default',
    })
    expect(mermaidMock.default.run).toHaveBeenCalledTimes(2)
    const first = mermaidMock.default.run.mock.calls[0][0] as { nodes: HTMLElement[] }
    expect(first.nodes).toHaveLength(1)
    expect(first.nodes[0].textContent).toBe('graph TD; A-->B')

    // second call: initialize stays single-shot; nodes carry data-processed → skipped
    const el2 = container('graph TD; C-->D')
    el2.querySelector('pre')!.setAttribute('data-processed', 'true')
    await renderMermaidIn(el2)
    expect(mermaidMock.default.initialize).toHaveBeenCalledTimes(1)
    expect(mermaidMock.default.run).toHaveBeenCalledTimes(2)
  })

  it('no pending nodes → mermaid never loads', async () => {
    const el = container()
    await renderMermaidIn(el)
    expect(mermaidMock.default.initialize).not.toHaveBeenCalled()
    expect(mermaidMock.default.run).not.toHaveBeenCalled()
  })

  it('a failing node keeps its source text and is marked data-mermaid-failed; siblings still render', async () => {
    mermaidMock.default.run.mockImplementation(async (opts: { nodes: HTMLElement[] }) => {
      const src = opts.nodes[0].textContent || ''
      if (src.includes('broken')) throw new Error('parse error')
      opts.nodes[0].innerHTML = '<svg>ok</svg>'
    })
    const el = container('broken diagram', 'graph TD; A-->B')
    await renderMermaidIn(el)
    const [failed, ok] = Array.from(el.querySelectorAll('pre.mermaid'))
    expect(failed.getAttribute('data-mermaid-failed')).toBe('true')
    expect(failed.textContent).toBe('broken diagram') // source stays visible
    expect(ok.innerHTML).toBe('<svg>ok</svg>')
    expect(ok.hasAttribute('data-mermaid-failed')).toBe(false)
  })

  it('failed nodes are not retried on the next pass (fresh DOM retries naturally)', async () => {
    const el = container('broken')
    mermaidMock.default.run.mockRejectedValue(new Error('parse error'))
    await renderMermaidIn(el)
    expect(mermaidMock.default.run).toHaveBeenCalledTimes(1)
    await renderMermaidIn(el)
    expect(mermaidMock.default.run).toHaveBeenCalledTimes(1) // data-mermaid-failed excluded
  })
})
