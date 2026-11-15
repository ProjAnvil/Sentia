// Unit-test layer for pure functions (sidebar-ia-completion task 6).
// Standalone config — deliberately NOT extending vite.config.ts so the app build
// plugins (vue/tailwindcss) and their pipelines stay untouched; vitest never
// participates in `vite build`, keeping the dist byte-identical.
// Default environment is node (pure functions only); spec files that pull in
// modules touching DOM globals (labels/specGroups/format import i18n, which reads
// localStorage and sets document.documentElement.lang at module load; useForm
// focuses invalid fields via document.querySelector) opt in per-file with a
// `// @vitest-environment jsdom` docblock. format.ts joined the i18n importers with
// the bilingual wait ladder (final review M-6 of batch 2).
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  // plugin-vue is required to compile .vue SFCs in component specs (FirstLogin.spec.ts
  // and later onboarding specs). Still a standalone config: `vite build` never reads it,
  // so the shipped dist stays byte-identical.
  plugins: [vue()],
  test: {
    environment: 'node',
    include: ['src/**/*.spec.ts'],
    coverage: {
      provider: 'v8',
      // Full gate face (knowledge-archive plan T7): everything the archive/embedding
      // work must keep covered — the views/features split components (incl. the T8
      // modal and T15 Embedding card when they land), the records api, and the
      // labels single source. Files not yet loaded by any spec don't count against
      // the thresholds; they enter the report (and the ≥70% gate) as their tests
      // arrive (T9/T15+).
      include: [
        'src/views/features/**',
        'src/views/settings/General.vue',
        'src/api/featureRecords.ts',
        'src/ui/labels.ts',
      ],
      thresholds: { lines: 70, functions: 70, branches: 70, statements: 70 },
    },
  },
})
