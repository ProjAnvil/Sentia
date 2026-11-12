// Unit-test layer for pure functions (sidebar-ia-completion task 6).
// Standalone config — deliberately NOT extending vite.config.ts so the app build
// plugins (vue/tailwindcss) and their pipelines stay untouched; vitest never
// participates in `vite build`, keeping the dist byte-identical.
// Default environment is node (pure functions only); spec files that pull in
// modules touching DOM globals (labels/specGroups import i18n, which reads
// localStorage and sets document.documentElement.lang at module load; useForm
// focuses invalid fields via document.querySelector) opt in per-file with a
// `// @vitest-environment jsdom` docblock.
import { defineConfig } from 'vitest/config'

export default defineConfig({
  test: {
    environment: 'node',
    include: ['src/**/*.spec.ts'],
  },
})
