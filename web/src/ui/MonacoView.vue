<template>
  <!-- Immersive read-only viewer (2026-11-22): the real Monaco engine behind the
       workbench's optional mode — DiffEditor for diffs, plain editor for full-content
       views. The ~2-3MB chunk loads lazily on first use (loadMonaco singleton); until
       then a skeleton holds the slot. Theme follows daisyUI's data-theme live. -->
  <div class="flex flex-col gap-1.5">
    <template v-if="loading">
      <div v-for="i in 8" :key="i" class="skeleton h-5 w-full"></div>
    </template>
    <div v-else ref="hostEl" class="border border-base-200 rounded overflow-hidden" :style="{ height }"></div>
  </div>
</template>

<script setup lang="ts">
// Pure projection: value(s) in, editors out, never writes back. Models are recreated on
// content change (diff) / setValue (code) and fully disposed on unmount.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { loadMonaco, type Monaco } from './monaco'
import { monacoThemeNow } from './monacoLang'

const props = withDefaults(defineProps<{
  mode: 'diff' | 'code'
  old?: string
  new?: string
  value?: string
  language?: string
  height?: string
}>(), { old: '', new: '', value: '', language: 'plaintext', height: '30rem' })

const hostEl = ref<HTMLDivElement>()
const loading = ref(true)

let monaco: Monaco | null = null
let diffEditor: import('monaco-editor').editor.IStandaloneDiffEditor | null = null
let editor: import('monaco-editor').editor.IStandaloneCodeEditor | null = null
let oldModel: import('monaco-editor').editor.ITextModel | null = null
let newModel: import('monaco-editor').editor.ITextModel | null = null
let model: import('monaco-editor').editor.ITextModel | null = null
let themeObserver: MutationObserver | null = null

function disposeModels() {
  oldModel?.dispose()
  newModel?.dispose()
  model?.dispose()
  oldModel = newModel = model = null
}

function build() {
  if (!hostEl.value || !monaco) return
  const theme = monacoThemeNow()
  if (props.mode === 'diff') {
    if (!diffEditor) {
      diffEditor = monaco.editor.createDiffEditor(hostEl.value, {
        readOnly: true,
        originalEditable: false,
        enableSplitViewResizing: false,
        renderSideBySide: true,
        automaticLayout: true,
        fontSize: 12,
        scrollbar: { alwaysConsumeMouseWheel: false },
        renderOverviewRuler: false,
      })
      diffEditor.updateOptions({ theme } as unknown as import('monaco-editor').editor.IDiffEditorOptions)
    }
    disposeModels()
    oldModel = monaco.editor.createModel(props.old, props.language)
    newModel = monaco.editor.createModel(props.new, props.language)
    diffEditor.setModel({ original: oldModel, modified: newModel })
    return
  }
  if (!editor) {
    editor = monaco.editor.create(hostEl.value, {
      readOnly: true,
      automaticLayout: true,
      theme,
      fontSize: 12,
      minimap: { enabled: true },
      scrollbar: { alwaysConsumeMouseWheel: false },
      renderLineHighlight: 'none',
    })
  }
  if (!model) {
    model = monaco.editor.createModel(props.value, props.language)
    editor.setModel(model)
  } else {
    model.setValue(props.value)
  }
}

onMounted(async () => {
  try {
    monaco = await loadMonaco()
  } catch {
    loading.value = false
    return // chunk load failure: the caller's lightweight DiffView remains the fallback
  }
  loading.value = false
  requestAnimationFrame(build)
  // follow daisyUI theme flips (data-theme attr on <html>)
  themeObserver = new MutationObserver(() => {
    const theme = monacoThemeNow()
    diffEditor?.updateOptions({ theme } as unknown as import('monaco-editor').editor.IDiffEditorOptions)
    editor?.updateOptions({ theme })
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
})

watch(() => [props.old, props.new, props.value, props.language], () => {
  if (!loading.value) build()
})

onBeforeUnmount(() => {
  themeObserver?.disconnect()
  disposeModels()
  diffEditor?.dispose()
  editor?.dispose()
  diffEditor = editor = null
})
</script>
