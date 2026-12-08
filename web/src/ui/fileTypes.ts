// File-type icons for the repo browser. Colors are per-language identities (like VS Code's
// file-icon theme), not theme-dependent UI colors, so they stay legible on both daisyUI themes:
// the document body uses a low-opacity fill while the outline and short label carry the full color.
export interface FileKind {
  label: string
  color: string
}

const DEFAULT: FileKind = { label: 'FILE', color: '#64748B' }
export const FOLDER_COLOR = '#D9A441'

const BY_EXT: Record<string, FileKind> = {
  go: { label: 'GO', color: '#0089B8' },
  ts: { label: 'TS', color: '#2F74C0' }, tsx: { label: 'TS', color: '#2F74C0' },
  mts: { label: 'TS', color: '#2F74C0' },
  js: { label: 'JS', color: '#B58900' }, jsx: { label: 'JS', color: '#B58900' },
  mjs: { label: 'JS', color: '#B58900' }, cjs: { label: 'JS', color: '#B58900' },
  vue: { label: 'VUE', color: '#2E9E6B' },
  py: { label: 'PY', color: '#2F6FA8' },
  java: { label: 'JAVA', color: '#B85C22' }, kt: { label: 'KT', color: '#7B52AB' },
  rs: { label: 'RS', color: '#B5693F' },
  sql: { label: 'SQL', color: '#B26A00' },
  json: { label: 'JSON', color: '#8A6A2F' }, jsonc: { label: 'JSON', color: '#8A6A2F' },
  md: { label: 'MD', color: '#5B6472' }, markdown: { label: 'MD', color: '#5B6472' },
  yaml: { label: 'YAML', color: '#B03038' }, yml: { label: 'YAML', color: '#B03038' },
  sh: { label: 'SH', color: '#3F8F4A' }, bash: { label: 'SH', color: '#3F8F4A' }, zsh: { label: 'SH', color: '#3F8F4A' },
  html: { label: 'HTML', color: '#C04A28' }, htm: { label: 'HTML', color: '#C04A28' },
  css: { label: 'CSS', color: '#4B3C86' }, scss: { label: 'CSS', color: '#4B3C86' }, less: { label: 'CSS', color: '#4B3C86' },
  xml: { label: 'XML', color: '#C05A22' }, svg: { label: 'SVG', color: '#C05A22' },
  proto: { label: 'PB', color: '#2C66B8' },
  toml: { label: 'CFG', color: '#8A4B32' }, ini: { label: 'CFG', color: '#8A4B32' }, conf: { label: 'CFG', color: '#8A4B32' },
  c: { label: 'C', color: '#3A6EA5' }, h: { label: 'H', color: '#3A6EA5' },
  cpp: { label: 'C++', color: '#3A6EA5' }, cc: { label: 'C++', color: '#3A6EA5' }, hpp: { label: 'C++', color: '#3A6EA5' },
  png: { label: 'IMG', color: '#8A44B5' }, jpg: { label: 'IMG', color: '#8A44B5' }, jpeg: { label: 'IMG', color: '#8A44B5' },
  gif: { label: 'IMG', color: '#8A44B5' }, webp: { label: 'IMG', color: '#8A44B5' },
  pdf: { label: 'PDF', color: '#B23A3A' },
  rb: { label: 'RB', color: '#A63A3A' }, php: { label: 'PHP', color: '#5A5A9A' },
  swift: { label: 'SW', color: '#C05A22' }, cs: { label: 'CS', color: '#6A3F9E' },
}

const BY_NAME: Record<string, FileKind> = {
  'go.mod': { label: 'GO', color: '#0089B8' },
  'go.sum': { label: 'GO', color: '#0089B8' },
  Dockerfile: { label: 'DOCK', color: '#2A72B8' },
  Makefile: { label: 'MAKE', color: '#8A6A2F' },
  'package.json': { label: 'PKG', color: '#8A6A2F' },
  'tsconfig.json': { label: 'TS', color: '#2F74C0' },
  '.gitignore': { label: 'GIT', color: '#B85C22' },
  'README.md': { label: 'MD', color: '#5B6472' },
  LICENSE: { label: 'LIC', color: '#5B6472' },
}

/** Resolve the icon identity of a repo-relative path. */
export function fileKindOf(path: string): FileKind {
  const name = path.split('/').pop() || path
  if (BY_NAME[name]) return BY_NAME[name]
  const ext = name.includes('.') ? name.split('.').pop()!.toLowerCase() : ''
  return BY_EXT[ext] || DEFAULT
}
