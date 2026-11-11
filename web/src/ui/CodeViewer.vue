<template>
  <!-- Shiki 高亮封装（Task 4A 代码浏览）：github-light / github-dark 双主题 +
       defaultColor:false 输出 --shiki-light/--shiki-dark CSS 变量，明暗切换由
       style.css 的 prefers-color-scheme / data-theme 规则驱动（跟 daisyUI 主题，零重渲染）。
       精简 bundle：shiki/core + JS 引擎（无 oniguruma wasm），语言白名单逐个
       动态 import（Vite 拆独立 chunk，dist 不再内嵌全量 200+ 语言）；
       白名单外扩展名回落纯文本 <pre>，不加载任何 chunk。 -->
  <div class="shiki-wrap flex flex-col min-w-0 w-full">
    <div v-if="loading" class="py-10 text-center">
      <span class="loading loading-spinner loading-sm"></span>
    </div>
    <!-- v-html：shiki 输出（内容经 codeToHtml 实体转义，无注入面） -->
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
    /** 仓库内相对路径——扩展名决定高亮语言 */
    path: string
    /** 文件内容（file API 已按 1MB 截断） */
    content: string
    /** 服务端 DetectLanguage 白名单 id（扩展名失配时的兜底，可空） */
    language?: string
  }>(),
  { language: '' },
)

// 扩展名/服务端语言 id → Shiki 语言 id + 按需 loader（覆盖服务端 langByExt
// 白名单全集；白名单之外回落纯文本）。~19 种，与后端 DetectLanguage 对齐。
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

// 单例 highlighter：双主题一次性装载；语言 loadLanguage 按需懒加载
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
let seq = 0 // 竞态序号：快速连续切换文件时只保留最后一次渲染结果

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
    if (id === seq) html.value = '' // 未知语言等异常：回落纯文本
  } finally {
    if (id === seq) loading.value = false
  }
}

watch(() => [props.path, props.content], render, { immediate: true })
</script>
