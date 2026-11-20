// copy-vditor.mjs (ruling #4, 2026-11-20): self-host the Vditor runtime assets the
// markdown editor lazy-loads. MarkdownEditor instantiates Vditor with cdn:'/vditor'
// and Vditor appends '/dist/…' to that base for every runtime asset (lute, toolbar
// i18n, icon sets, highlight.js, content themes, emoji images) — so public/vditor
// must mirror node_modules/vditor/dist. The lean set rides along plus mermaid (2026-11-20
// ruling: diagram blocks must render); the heavier optional renderers (katex/mathjax/
// echarts/graphviz/abcjs/markmap/flowchart.js/wavedrom/smiles-drawer/plantuml) stay out;
// their code blocks degrade gracefully to plain fences without the libraries.
// Cross-platform node:fs (no
// cp -r shell dependency) and loud failures (copy-cmaps.mjs conventions) so a broken
// install never ships a half-loaded editor. postinstall chains this after copy-cmaps.
import { cpSync, existsSync, mkdirSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const srcRoot = fileURLToPath(new URL('../node_modules/vditor/dist', import.meta.url))
const destRoot = fileURLToPath(new URL('../public/vditor/dist', import.meta.url))

// dist entries → what needs them
const ENTRIES = [
  'index.css', // base stylesheet (the lazy import also bundles it; kept for parity)
  'index.js', 'index.min.js', // base bundle (app ships its own copy; parity for the cdn root)
  'css', // content-theme styles (preview rendering)
  'images', // emoji + editor chrome
  'js/icons', // toolbar icon sets (ant/material)
  'js/lute', // the markdown engine — required by every mode
  'js/i18n', // toolbar/UI strings (zh_CN, en_US, …)
  'js/highlight.js', // code highlighting (preview.hljs)
  'js/mermaid', // diagram rendering (mermaid code blocks, 2026-11-20)
]

if (!existsSync(srcRoot)) {
  console.error(`copy-vditor: ${srcRoot} not found — install vditor first`)
  process.exit(1)
}
// Replace wholesale: stale assets from an older vditor must never survive an upgrade.
rmSync(fileURLToPath(new URL('../public/vditor', import.meta.url)), { recursive: true, force: true })
mkdirSync(destRoot, { recursive: true })
for (const entry of ENTRIES) {
  const src = join(srcRoot, entry)
  if (!existsSync(src)) {
    console.error(`copy-vditor: ${src} not found — vditor dist layout changed?`)
    process.exit(1)
  }
  cpSync(src, join(destRoot, entry), { recursive: true })
}
console.log('copy-vditor: vditor dist (lean set + mermaid) -> public/vditor/dist')
