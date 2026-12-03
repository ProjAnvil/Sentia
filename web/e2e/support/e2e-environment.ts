// Shared filesystem locations for the Playwright-managed Sentia instances.
// The config deletes the stale build marker/lock and test-created fixture roots
// as it is loaded, before any webServer command starts, so a `wait` consumer can
// never observe a previous run's build and tests cannot inherit stale fixtures.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const WEB_ROOT = fileURLToPath(new URL('../../', import.meta.url))

export const TMP_ROOT = '/tmp/sentia-e2e'
export const BIN_PATH = path.join(TMP_ROOT, 'sentia')
export const BIN_READY_PATH = `${BIN_PATH}.ready`
export const BUILD_LOCK_DIR = path.join(TMP_ROOT, 'build.lock')

export const DATA_DIRS = [
  '.e2e-data',
  '.e2e-onboard-data',
  '.e2e-kb-data',
].map((name) => path.join(WEB_ROOT, name))

// Fixture roots created by individual specs under /tmp. They are cleaned both
// at config load (so a crashed run cannot poison the next one) and in global
// teardown (so the current run leaves nothing behind).
export const TEST_FIXTURE_DIRS = [
  '/tmp/sentia-scv-e2e',
  '/tmp/sentia-scale-e2e-repos',
  '/tmp/sentia-repos-crud-e2e',
]

// All of these roots are created by the e2e suite (webServer commands or specs).
// Removing them in global teardown keeps successive runs from inheriting state.
export const TEMP_DIRS = [TMP_ROOT, ...TEST_FIXTURE_DIRS]

export function cleanStaleBuildMarker(): void {
  fs.rmSync(BIN_READY_PATH, { force: true })
  // A crash between mkdir(build.lock) and its release must not block the next run.
  fs.rmSync(BUILD_LOCK_DIR, { recursive: true, force: true })
}

export function cleanStaleFixtureDirs(): void {
  for (const dir of TEST_FIXTURE_DIRS) fs.rmSync(dir, { recursive: true, force: true })
}

export function cleanE2eArtifacts(): void {
  for (const dir of DATA_DIRS) fs.rmSync(dir, { recursive: true, force: true })
  for (const dir of TEMP_DIRS) fs.rmSync(dir, { recursive: true, force: true })
}
