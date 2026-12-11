import { defineConfig } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import { BIN_PATH, cleanStaleBuildMarker, cleanStaleFixtureDirs } from './e2e/support/e2e-environment'

// Delete the previous run's marker/lock and fixture roots before Playwright
// starts any webServer. Wait-only consumers then cannot mistake a stale binary
// for this run's build, and specs start from clean /tmp fixture directories.
cleanStaleBuildMarker()
cleanStaleFixtureDirs()

// Shared by the build and wait processes so a stale .ready from another run
// can never satisfy this run's waiters, even if config load races with a build.
const RUN_TOKEN = randomUUID()
const RUN_ENV = { SENTIA_E2E_RUN_TOKEN: RUN_TOKEN }

// Sentia end-to-end tests: against the real UI embedded in the single Go binary (vite build -> internal/webui/dist -> embed)
// runs the whole chain. webServer command chain: frontend build -> go build -> isolated temp data dir demo seed -> serve.
// port 8399 avoids the default 8321 (resident dev) and 5173 (vite dev).
const PORT = Number(process.env.SENTIA_E2E_PORT || 8399)
const BASE = `http://127.0.0.1:${PORT}`
// Unique data roots per run. The webServer commands create them fresh, so no
// bulk delete is needed before the run.
const RUN_SUFFIX = RUN_TOKEN.slice(0, 8)
const DATA_DIR = `.e2e-data-${RUN_SUFFIX}`
// Cold-start instance (member onboarding spec): empty db (serve-only, no demo
// seed) so the /onboard wizard and first-login flow run from a true first boot.
const COLD_PORT = Number(process.env.SENTIA_E2E_COLD_PORT || 8400)
const COLD_BASE = `http://127.0.0.1:${COLD_PORT}`
const COLD_DATA_DIR = `.e2e-onboard-data-${RUN_SUFFIX}`
const BIN = BIN_PATH
// S4.7: a second instance with the OpenAI-compatible stub configured as its
// LLM. The plain instance above keeps the no-LLM (degraded) contract.
const STUB_PORT = Number(process.env.SENTIA_E2E_STUB_PORT || 8401)
const STUB_BASE = `http://127.0.0.1:${STUB_PORT}`
const KB_PORT = Number(process.env.SENTIA_E2E_KB_PORT || 8402)
const KB_BASE = `http://127.0.0.1:${KB_PORT}`
const KB_DATA_DIR = `.e2e-kb-data-${RUN_SUFFIX}`

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  // share one backend (one demo data set); run serially to avoid cases stepping on each other state
  fullyParallel: false,
  workers: 1,
  retries: 0,
  globalTeardown: fileURLToPath(new URL('./e2e/support/global-teardown.ts', import.meta.url)),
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
        'node --experimental-strip-types e2e/support/prepare-binary.ts build',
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
      // The first run includes vite build + go build, so relax the startup timeout
      // Must stay above prepare-binary's 300s lock and ready budgets so the
      // webServer itself does not time out before the build helper reports why.
      timeout: 360_000,
      env: RUN_ENV,
      reuseExistingServer: false,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      // Empty-db instance: only the bootstrap admin exists (first_run=true),
      // serving the onboarding specs that override baseURL per test file.
      // Waits for the primary's serialized build instead of rebuilding the
      // shared BIN path; its own data directory is still reset every run.
      command: [
        'node --experimental-strip-types e2e/support/prepare-binary.ts wait',
        `exec ${BIN} serve --addr 127.0.0.1:${COLD_PORT} --data ${COLD_DATA_DIR}`,
      ].join(' && '),
      url: `${COLD_BASE}/`,
      // Above prepare-binary's 300s ready budget (see the primary server).
      timeout: 360_000,
      env: RUN_ENV,
      reuseExistingServer: false,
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
      // Stateless scripted stub: reusing it across runs is intentional.
      reuseExistingServer: true,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
    {
      // KB e2e instance: the same demo world, but llm.base/model/key are injected
      // from the boot command and migrated into sys_core_settings on first serve.
      command: [
        'node --experimental-strip-types e2e/support/prepare-binary.ts wait',
        `SENTIA_NO_BOOT_SWEEP=1 ${BIN} demo --lang zhcn --data ${KB_DATA_DIR}`,
        `SENTIA_NO_BOOT_SWEEP=1 SENTIA_LLM_BASE=${STUB_BASE}/v1 SENTIA_LLM_MODEL=stub-model SENTIA_LLM_KEY=stub-key exec ${BIN} serve --addr 127.0.0.1:${KB_PORT} --data ${KB_DATA_DIR}`,
      ].join(' && '),
      url: `${KB_BASE}/`,
      // Above prepare-binary's 300s ready budget (see the primary server).
      timeout: 360_000,
      env: RUN_ENV,
      reuseExistingServer: false,
      cwd: fileURLToPath(new URL('.', import.meta.url)),
      stdout: 'pipe',
      stderr: 'pipe',
    },
  ],
})
