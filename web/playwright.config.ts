import { defineConfig } from '@playwright/test'
import { fileURLToPath } from 'node:url'

// Sentia 端到端测试：对 Go 单二进制内嵌的真实 UI（vite build → internal/webui/dist → embed）
// 跑全链路。webServer 命令链：前端构建 → go build → 独立临时数据目录 demo 预置 → serve。
// 端口选 8399，避开默认 8321（开发常驻）与 5173（vite dev）。
const PORT = Number(process.env.SENTIA_E2E_PORT || 8399)
const BASE = `http://127.0.0.1:${PORT}`
const DATA_DIR = '.e2e-data'
// Cold-start instance (member onboarding spec): empty db (serve-only, no demo
// seed) so the /onboard wizard and first-login flow run from a true first boot.
const COLD_PORT = Number(process.env.SENTIA_E2E_COLD_PORT || 8400)
const COLD_BASE = `http://127.0.0.1:${COLD_PORT}`
const COLD_DATA_DIR = '.e2e-onboard-data'
const BIN = '/tmp/sentia-e2e/sentia'
// S4.7: a second instance with the OpenAI-compatible stub configured as its
// LLM. The plain instance above keeps the no-LLM (degraded) contract.
const STUB_PORT = Number(process.env.SENTIA_E2E_STUB_PORT || 8401)
const STUB_BASE = `http://127.0.0.1:${STUB_PORT}`
const KB_PORT = Number(process.env.SENTIA_E2E_KB_PORT || 8402)
const KB_BASE = `http://127.0.0.1:${KB_PORT}`
const KB_DATA_DIR = '.e2e-kb-data'

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  // 共享同一个后端（同一份 demo 数据），串行执行避免用例间状态互踩
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'playwright-report' }]],
  use: {
    baseURL: BASE,
    headless: true,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'off',
  },
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
  webServer: [
    {
      command: [
        'npm run build',
        `mkdir -p /tmp/sentia-e2e`,
        `rm -f ${BIN}.ready`,
        `go build -o ${BIN} ../cmd/sentia`,
        `touch ${BIN}.ready`,
        `rm -rf ${DATA_DIR}`,
        // SENTIA_NO_BOOT_SWEEP gates both processes that run the boot sequence: the demo
        // seed plants one deliberately-pending knowledge record for the pending-index
        // badge specs (feature-archive E2/E5), and the phase-2 boot sweep in either the
        // demo or the serve process would consume it before any test observes it.
        // --lang zhcn: the e2e suite asserts the Chinese fixture world (2026-11-19 demo
        // i18n batch: `sentia demo` defaults to English content).
        `SENTIA_NO_BOOT_SWEEP=1 ${BIN} demo --lang zhcn --data ${DATA_DIR}`,
        // The docs KB root is created lazily by perception in production; the
        // demo seed has none, so boot data must provide it for engine.Status.
        `mkdir -p ${DATA_DIR}/kb/P0001/docs`,
        `SENTIA_NO_BOOT_SWEEP=1 exec ${BIN} serve --addr 127.0.0.1:${PORT} --data ${DATA_DIR}`,
      ].join(' && '),
      url: `${BASE}/`,
      // 首次运行包含 vite build + go build，放宽启动超时
      timeout: 300_000,
      reuseExistingServer: !process.env.CI,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      // Empty-db instance: only the bootstrap admin exists (first_run=true),
      // serving the onboarding specs that override baseURL per test file.
      // Builds the binary itself so a cold cache never races webServer[0]'s
      // build for the shared BIN path (review M8).
      command: [
        'mkdir -p /tmp/sentia-e2e',
        `go build -o ${BIN} ../cmd/sentia`,
        `rm -rf ${COLD_DATA_DIR}`,
        `exec ${BIN} serve --addr 127.0.0.1:${COLD_PORT} --data ${COLD_DATA_DIR}`,
      ].join(' && '),
      url: `${COLD_BASE}/`,
      timeout: 60_000,
      reuseExistingServer: !process.env.CI,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      // OpenAI-compatible SSE stub. Native TS stripping keeps the script in one
      // file with the scripted frames; no extra loader dependency.
      command: `exec node --experimental-strip-types e2e/stubs/openaiSSE.ts --serve --port=${STUB_PORT}`,
      url: `${STUB_BASE}/health`,
      timeout: 60_000,
      reuseExistingServer: !process.env.CI,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      // KB e2e instance: the same demo world, but llm.base/model/key are injected
      // from the boot command and migrated into sys_core_settings on first serve.
      command: [
        `while [ ! -f ${BIN}.ready ]; do sleep 1; done`,
        `rm -rf ${KB_DATA_DIR}`,
        `SENTIA_NO_BOOT_SWEEP=1 ${BIN} demo --lang zhcn --data ${KB_DATA_DIR}`,
        `SENTIA_NO_BOOT_SWEEP=1 SENTIA_LLM_BASE=${STUB_BASE}/v1 SENTIA_LLM_MODEL=stub-model SENTIA_LLM_KEY=stub-key exec ${BIN} serve --addr 127.0.0.1:${KB_PORT} --data ${KB_DATA_DIR}`,
      ].join(' && '),
      url: `${KB_BASE}/`,
      timeout: 300_000,
      reuseExistingServer: !process.env.CI,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
  ],
})
