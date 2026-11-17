import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      // PRD preview (multiformat spec §8): vue-pdf-embed's essential build hardcodes the
      // pdfjs-dist LEGACY entry (~2× size for old-browser polyfills). Evergreen browsers are
      // already the baseline (daisyUI5/tailwind4), so alias every legacy resolution to the
      // modern build — one shared pdfjs instance for the component AND the worker config.
      'pdfjs-dist/legacy/build/pdf.mjs': 'pdfjs-dist/build/pdf.mjs',
    },
  },
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    // Review P2-5: 1500 (3x default) masked the un-split vendor bundle. Split the stable
    // framework deps so the app chunk reflects app code size; views stay per-route lazy.
    chunkSizeWarningLimit: 700,
    rollupOptions: {
      output: {
        manualChunks: {
          'vue-vendor': ['vue', 'vue-router', 'pinia'],
          'i18n': ['vue-i18n'],
          'axios': ['axios'],
        },
      },
    },
    // daisyUI 5 的 @scope 嵌套选择器（如 .join 内裸 > :where(...)）esbuild 不认识，
    // 压缩报 "Invalid empty selector" 且可能丢规则；lightningcss 原生支持 @scope。
    cssMinify: 'lightningcss',
  },
  server: {
    port: 5173,
    proxy: { '^/api/': 'http://localhost:8321' },
  },
})
