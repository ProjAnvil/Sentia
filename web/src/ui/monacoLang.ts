// Monaco language/theme helpers (2026-11-22): intentionally separate from monaco.ts —
// importing this module must never drag the monaco-editor package into resolution
// (vitest's node resolution cannot enter its browser-only exports map); the loader
// stays in monaco.ts and only MonacoView touches it.
export function monacoLangOf(path: string): string {
  const ext = path.split('.').pop()?.toLowerCase() || ''
  return LANG_BY_EXT[ext] || 'plaintext'
}

// daisyUI theme (data-theme on <html>) → Monaco builtin theme.
export function monacoThemeNow(): string {
  const theme = document.documentElement.getAttribute('data-theme') || ''
  return theme.includes('dark') || theme === 'black' ? 'vs-dark' : 'vs'
}

// File extension → Monaco language id (plain text by default — Monaco's tokenizer
// handles the rest without a language worker).
const LANG_BY_EXT: Record<string, string> = {
  go: 'go', ts: 'typescript', tsx: 'typescript', mts: 'typescript',
  js: 'javascript', jsx: 'javascript', mjs: 'javascript', cjs: 'javascript',
  json: 'json', jsonc: 'json', md: 'markdown', markdown: 'markdown',
  py: 'python', java: 'java', rs: 'rust', rb: 'ruby', php: 'php',
  kt: 'kotlin', kts: 'kotlin', swift: 'swift', cs: 'csharp',
  c: 'c', h: 'c', cpp: 'cpp', cc: 'cpp', hpp: 'cpp', m: 'objective-c',
  sql: 'sql', sh: 'shell', bash: 'shell', zsh: 'shell',
  yaml: 'yaml', yml: 'yaml', toml: 'ini', ini: 'ini', conf: 'ini',
  html: 'html', htm: 'html', vue: 'html', xml: 'xml', svg: 'xml',
  css: 'css', scss: 'scss', less: 'less',
}
