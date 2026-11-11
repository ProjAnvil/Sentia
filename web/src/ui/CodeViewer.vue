<template>
  <!-- Shiki highlighting wrapper (Task 4A code browsing): github-light / github-dark dual themes +
       defaultColor:false emits --shiki-light/--shiki-dark CSS variables; light/dark switching is driven by the
       prefers-color-scheme / data-theme rules in style.css (follows the daisyUI theme, zero re-render).
       Lean bundle: shiki/core + JS engine (no oniguruma wasm); each allowlisted language gets its own
       dynamic import (Vite splits separate chunks, dist no longer embeds the full 200+ language set);
       extensions outside the allowlist fall back to a plain <pre>, loading no chunk at all. -->
  <div class="shiki-wrap flex flex-col min-w-0 w-full">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-sm"></span>
    </div>
    <!-- v-html: shiki output (content is entity-escaped by codeToHtml, no injection surface) -->
    <div v-else-if="html" class="overflow-auto" v-html="html"></div>
    <pre
      v-else
      class="text-xs font-mono whitespace-pre bg-base-200 rounded-box p-3 m-0 overflow-auto"
    >{{ content }}</pre>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { createHighlighterCore, type HighlighterCore } from 'shiki/core'
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript'

const props = withDefaults(
  defineProps<{
    /** Relative path inside the repo — the extension decides the highlighting language */
    path: string
    /** File content (already truncated at 1MB by the file API) */
    content: string
    /** Server-side DetectLanguage allowlist id (fallback when the extension mismatches, optional) */
    language?: string
  }>(),
  { language: '' },
)

// Extension / server language id → Shiki language id + on-demand loader (covers the full server langByExt
// allowlist; anything outside it falls back to plain text). ~19 entries, aligned with backend DetectLanguage.
const LANGS: Record<string, () => Promise<any>> = {
  go: () => import('@shikijs/langs/go'),
  ts: () => import('@shikijs/langs/typescript'),
  tsx: () => import('@shikijs/langs/tsx'),
  vue: () => import('@shikijs/langs/vue'),
  sql: () => import('@shikijs/langs/sql'),
  yaml: () => import('@shikijs/langs/yaml'),
  yml: () => import('@shikijs/langs/yaml'),
  json: () => import('@shikijs/langs/json'),
  md: () => import('@shikijs/langs/markdown'),
  java: () => import('@shikijs/langs/java'),
  py: () => import('@shikijs/langs/python'),
  rs: () => import('@shikijs/langs/rust'),
  sh: () => import('@shikijs/langs/bash'),
  js: () => import('@shikijs/langs/javascript'),
  css: () => import('@shikijs/langs/css'),
  html: () => import('@shikijs/langs/html'),
  xml: () => import('@shikijs/langs/xml'),
  proto: () => import('@shikijs/langs/protobuf'),
  toml: () => import('@shikijs/langs/toml'),
}

function resolveLang(): string {
  const ext = props.path.includes('.') ? props.path.split('.').pop()!.toLowerCase() : ''
  return LANGS[ext] ? ext : LANGS[props.language] ? props.language : ''
}

// Singleton highlighter: dual themes loaded once; languages lazily loaded via loadLanguage on demand
let highlighter: Promise<HighlighterCore> | null = null
function getHighlighter(): Promise<HighlighterCore> {
  if (!highlighter) {
    highlighter = createHighlighterCore({
      themes: [import('@shikijs/themes/github-light'), import('@shikijs/themes/github-dark')],
      langs: [],
      engine: createJavaScriptRegexEngine({ forgiving: true }),
    })
  }
  return highlighter
}

const html = ref('')
const loading = ref(false)
let seq = 0 // race counter: with rapid consecutive file switches only the last render result is kept

async function render() {
  const lang = resolveLang()
  const id = ++seq
  if (!lang || !props.content) {
    html.value = ''
    loading.value = false
    return
  }
  loading.value = true
  try {
    const hl = await getHighlighter()
    await hl.loadLanguage(LANGS[lang]())
    const out = await hl.codeToHtml(props.content, {
      lang,
      themes: { light: 'github-light', dark: 'github-dark' },
      defaultColor: false,
    })
    if (id === seq) html.value = out
  } catch {
    if (id === seq) html.value = '' // unknown language and similar errors: fall back to plain text
  } finally {
    if (id === seq) loading.value = false
  }
}

watch(() => [props.path, props.content], render, { immediate: true })
</script>
