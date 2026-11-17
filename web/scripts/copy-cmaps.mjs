// copy-cmaps.mjs (PRD multiformat spec §8): pdf.js 6.x only ships CMap files for CJK PDFs
// as a separate node_modules/pdfjs-dist/cmaps tree — they are NOT part of the bundle. The
// preview passes cMapUrl:'/cmaps/', so the files must sit under Vite's public dir where
// they are served verbatim and ride into dist on every build. postinstall runs this script
// (works for npm install AND npm ci, dev and CI alike — a vite plugin copy would silently
// skip the dev server, and a hand-committed copy would drift from the installed pdfjs-dist
// version). Cross-platform node:fs (no cp -r shell dependency); loud failure when the
// source tree is missing so a broken install never ships aCJK-broken preview.
import { cpSync, existsSync, rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const src = fileURLToPath(new URL('../node_modules/pdfjs-dist/cmaps', import.meta.url))
const dest = fileURLToPath(new URL('../public/cmaps', import.meta.url))

if (!existsSync(src)) {
  console.error(`copy-cmaps: ${src} not found — install pdfjs-dist (vue-pdf-embed dependency) first`)
  process.exit(1)
}
// Replace wholesale: a stale cmap from an older pdfjs-dist must never survive an upgrade.
rmSync(dest, { recursive: true, force: true })
cpSync(src, dest, { recursive: true })
console.log(`copy-cmaps: pdfjs-dist cmaps -> public/cmaps`)
