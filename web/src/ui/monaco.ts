// Monaco lazy singleton (2026-11-22 immersive viewer): the editor bundle is ~2-3MB, so
// it loads ON DEMAND — only when a user first flips the workbench viewer into immersive
// mode. Workers ride Vite's ?worker imports (each its own chunk); language services are
// limited to the common set (json/css/html/typescript) — everything else falls back to
// Monaco's plain-text tokenizer, no worker needed.
export type Monaco = typeof import('monaco-editor')

let monacoPromise: Promise<Monaco> | null = null

export function loadMonaco(): Promise<Monaco> {
  if (!monacoPromise) {
    monacoPromise = (async () => {
      const [monaco, editorWorker, jsonWorker, cssWorker, htmlWorker, tsWorker] = await Promise.all([
        import('monaco-editor'),
        import('monaco-editor/esm/vs/editor/editor.worker?worker'),
        import('monaco-editor/esm/vs/language/json/json.worker?worker'),
        import('monaco-editor/esm/vs/language/css/css.worker?worker'),
        import('monaco-editor/esm/vs/language/html/html.worker?worker'),
        import('monaco-editor/esm/vs/language/typescript/ts.worker?worker'),
      ])
      ;(self as unknown as { MonacoEnvironment: unknown }).MonacoEnvironment = {
        getWorker(_workerId: string, label: string): Worker {
          switch (label) {
            case 'json':
              return new jsonWorker.default()
            case 'css':
            case 'scss':
            case 'less':
              return new cssWorker.default()
            case 'html':
            case 'handlebars':
            case 'razor':
              return new htmlWorker.default()
            case 'typescript':
            case 'javascript':
              return new tsWorker.default()
            default:
              return new editorWorker.default()
          }
        },
      }
      return monaco
    })()
  }
  return monacoPromise
}
