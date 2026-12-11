// codeJump.ts — turn a review-agent evidence `file_line` into a shareable
// code-browser URL. Evidence paths are repo-relative (e.g.
// `internal/agent/woca.go:125`); the browser reads them from the local repo
// copy registered in Sentia, so no absolute disk path travels in the URL.
import { keyOf } from './entityKeys'

export interface FileLineRef {
  path: string
  line: number | null
}

// Accept `path`, `path:line`, and `path:line-endLine`. The last colon wins so
// a colon inside a directory name does not swallow the line number.
const LINE_SUFFIX = /^(.*):(\d+)(?:-(\d+))?$/

/**
 * Parse one evidence location. Returns null for empty input or a path that
 * escapes the repo root (`..`); the backend file API rejects those anyway.
 */
export function parseFileLine(raw: string): FileLineRef | null {
  if (typeof raw !== 'string') return null
  const text = raw.trim()
  if (!text) return null

  const m = LINE_SUFFIX.exec(text)
  const pathPart = m ? m[1] : text
  const linePart = m ? Number(m[2]) : null

  let path = pathPart.trim().replace(/^\.\/+/, '').replace(/^\/+/, '')
  if (!path) return null
  if (path.split('/').includes('..')) return null

  const line = linePart !== null && Number.isSafeInteger(linePart) && linePart > 0 ? linePart : null
  return { path, line }
}

/** Build the deep link opened in a new tab. `rev` is deliberately omitted. */
export function codeJumpHref(repoKey: string, ref: FileLineRef): string {
  const params = [`tab=code`, `path=${encodeURIComponent(ref.path)}`]
  if (ref.line) params.push(`line=${ref.line}`)
  return `/materials/repos/${encodeURIComponent(repoKey)}?${params.join('&')}`
}

/**
 * Resolve a repo id to its human key and build the deep link. A missing key
 * returns null so the caller can render a plain, non-clickable card.
 */
export async function resolveCodeJump(repoId: number, rawFileLine: string): Promise<string | null> {
  const ref = parseFileLine(rawFileLine)
  if (!ref || !repoId) return null
  const key = await keyOf('repo', repoId)
  return key ? codeJumpHref(key, ref) : null
}
