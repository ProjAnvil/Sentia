<template>
  <!-- Monaco-backed code editor. The ~2-3MB engine chunk loads lazily through loadMonaco()
       (and the component itself is imported via defineAsyncComponent by every caller), so neither
       the design list pages nor the repo detail page pay for it until an editor is mounted.
       readOnly drives the code-library viewer; editable mode drives the SQL/JSON design editors. -->
  <div
    class="flex flex-col min-w-0 w-full min-h-0"
    :class="{ 'h-full': fill }"
    :style="fill ? undefined : { height }"
  >
    <template v-if="state === 'loading'">
      <div class="flex flex-col gap-1.5 py-1" role="status" aria-label="Loading editor">
        <div v-for="i in 8" :key="i" class="skeleton h-5 w-full"></div>
      </div>
    </template>
    <pre
      v-else-if="state === 'error'"
      class="text-xs font-mono whitespace-pre bg-base-200 rounded-box p-3 m-0 overflow-auto flex-1 min-h-0"
    >{{ modelValue }}</pre>
    <div
      v-show="state === 'ready'"
      ref="hostEl"
      class="border border-base-200 rounded overflow-hidden flex-1 min-h-0"
      data-testid="code-editor"
    ></div>
  </div>
</template>

<script setup lang="ts">
// Projection + optional edit surface. Models are created once per mount and disposed on unmount.
// The engine never writes back to the DOM on its own: content changes emit update:modelValue,
// external value changes are pushed in with setValue guarded against an emit loop.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { loadMonaco, type Monaco } from './monaco'
import { monacoThemeNow } from './monacoLang'

const props = withDefaults(defineProps<{
  modelValue?: string
  language?: string
  readOnly?: boolean
  /** Fixed height unless fill=true (then the editor fills its parent). */
  height?: string
  /** Fill the parent box — used by the repo browser's flex column. */
  fill?: boolean
  minimap?: boolean
}>(), {
  modelValue: '', language: 'plaintext', readOnly: false,
  height: '28rem', fill: false, minimap: false,
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
  error: [reason: unknown]
}>()

const hostEl = ref<HTMLDivElement>()
const state = ref<'loading' | 'ready' | 'error'>('loading')

let monaco: Monaco | null = null
let editor: import('monaco-editor').editor.IStandaloneCodeEditor | null = null
let model: import('monaco-editor').editor.ITextModel | null = null
let contentSub: import('monaco-editor').IDisposable | null = null
let themeObserver: MutationObserver | null = null
let resizeObserver: ResizeObserver | null = null
let applying = false

function build() {
  if (!hostEl.value || !monaco) return
  editor = monaco.editor.create(hostEl.value, {
    value: props.modelValue,
    language: props.language,
    readOnly: props.readOnly,
    automaticLayout: true,
    theme: monacoThemeNow(),
    fontSize: 13,
    lineHeight: 20,
    minimap: { enabled: props.minimap },
    scrollBeyondLastLine: false,
    renderLineHighlight: props.readOnly ? 'none' : 'line',
    hideCursorInOverviewRuler: true,
    scrollbar: { alwaysConsumeMouseWheel: false },
    wordWrap: props.readOnly ? 'off' : 'on',
    tabSize: 2,
  })
  model = editor.getModel()
  if (model) {
    contentSub = model.onDidChangeContent(() => {
      if (applying || !model) return
      emit('update:modelValue', model.getValue())
    })
  }
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => editor?.layout())
    resizeObserver.observe(hostEl.value)
  }
}

onMounted(async () => {
  try {
    monaco = await loadMonaco()
  } catch (e) {
    state.value = 'error'
    emit('error', e)
    return
  }
  state.value = 'ready'
  // v-show reveals the host synchronously; create the editor on the next frame so it has a box.
  requestAnimationFrame(build)
  themeObserver = new MutationObserver(() => {
    editor?.updateOptions({ theme: monacoThemeNow() })
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
})

watch(() => props.modelValue, (v) => {
  if (!model || v === model.getValue()) return
  applying = true
  model.setValue(v)
  applying = false
})
watch(() => props.language, (v) => {
  if (model && monaco) monaco.editor.setModelLanguage(model, v)
})
watch(() => props.readOnly, (v) => editor?.updateOptions({ readOnly: v }))
watch(() => props.minimap, (v) => editor?.updateOptions({ minimap: { enabled: v } }))

onBeforeUnmount(() => {
  themeObserver?.disconnect()
  resizeObserver?.disconnect()
  contentSub?.dispose()
  model?.dispose()
  editor?.dispose()
  editor = model = null
})
</script>
