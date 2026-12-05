// Serializes the single Go binary build shared by the data-backed webServers.
// Playwright starts every webServer in parallel; without the lock the primary
// and cold instances can write the same BIN_PATH at the same time.
import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'

// Kept local (rather than imported from e2e-environment.ts) because this file
// is launched directly by Node's TypeScript stripper, which requires explicit
// .ts import extensions that the project's bundler-mode tsconfig disallows.
const WEB_ROOT = process.cwd()
const TMP_ROOT = '/tmp/sentia-e2e'
const BIN_PATH = path.join(TMP_ROOT, 'sentia')
const BIN_READY_PATH = `${BIN_PATH}.ready`
const BUILD_LOCK_DIR = path.join(TMP_ROOT, 'build.lock')

const LOCK_TIMEOUT_MS = 300_000
const READY_TIMEOUT_MS = 300_000
const POLL_INTERVAL_MS = 200

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function isErrno(error: unknown, code: string): boolean {
  return typeof error === 'object' && error !== null && 'code' in error && (error as { code?: string }).code === code
}

function runToken(): string {
  const token = process.env.SENTIA_E2E_RUN_TOKEN
  if (!token) throw new Error('SENTIA_E2E_RUN_TOKEN must be set by playwright.config.ts')
  return token
}

// A .ready file only counts for the run that wrote it. Mismatched tokens are
// treated the same as a missing marker so waiters keep polling.
function readyMatches(token: string): boolean {
  try {
    return fs.readFileSync(BIN_READY_PATH, 'utf8').trim() === token
  } catch (error) {
    if (isErrno(error, 'ENOENT')) return false
    throw error
  }
}

async function acquireBuildLock(): Promise<void> {
  const deadline = Date.now() + LOCK_TIMEOUT_MS
  while (true) {
    try {
      fs.mkdirSync(BUILD_LOCK_DIR)
      return
    } catch (error) {
      if (!isErrno(error, 'EEXIST')) throw error
      if (Date.now() > deadline) {
        throw new Error(`timed out waiting for e2e build lock ${BUILD_LOCK_DIR}`)
      }
      await sleep(POLL_INTERVAL_MS)
    }
  }
}

function releaseBuildLock(): void {
  fs.rmSync(BUILD_LOCK_DIR, { recursive: true, force: true })
}

function run(command: string, args: readonly string[]): void {
  const result = spawnSync(command, [...args], {
    cwd: WEB_ROOT,
    stdio: 'inherit',
    timeout: LOCK_TIMEOUT_MS,
  })
  if (result.error) throw result.error
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} exited with ${String(result.status)}`)
  }
}

export async function buildOnce(): Promise<void> {
  const token = runToken()
  fs.mkdirSync(TMP_ROOT, { recursive: true })
  await acquireBuildLock()
  try {
    // Invalidate any marker from an in-process earlier build before starting.
    fs.rmSync(BIN_READY_PATH, { force: true })
    // Keep the previously embedded assets in place while writing the new
    // build. A clean checkout has no stale files; this avoids a bulk delete
    // of generated assets on developer machines.
    run('npx', ['vite', 'build', '--emptyOutDir', 'false'])
    run('go', ['build', '-o', BIN_PATH, '../cmd/sentia'])
    fs.writeFileSync(BIN_READY_PATH, `${token}\n`)
  } finally {
    releaseBuildLock()
  }
}

export async function waitForBinary(timeoutMs = READY_TIMEOUT_MS): Promise<void> {
  const token = runToken()
  const deadline = Date.now() + timeoutMs
  while (!readyMatches(token)) {
    if (Date.now() > deadline) {
      throw new Error(
        `timed out waiting for ${BIN_READY_PATH} with this run's token; the primary e2e build did not complete`,
      )
    }
    await sleep(POLL_INTERVAL_MS)
  }
  if (!fs.existsSync(BIN_PATH)) {
    throw new Error(`${BIN_READY_PATH} matches this run's token but ${BIN_PATH} is missing`)
  }
}

const mode = process.argv[2]
if (mode === 'build') {
  await buildOnce()
} else if (mode === 'wait') {
  await waitForBinary()
} else {
  throw new Error(`usage: prepare-binary.ts <build|wait>, got ${String(mode)}`)
}
