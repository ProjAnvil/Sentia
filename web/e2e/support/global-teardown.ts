// Playwright global teardown: every data-backed webServer gets a fresh directory
// on the next run, and test-created /tmp fixture roots do not leak between runs.
import { cleanE2eArtifacts } from './e2e-environment'

export default async function globalTeardown(): Promise<void> {
  cleanE2eArtifacts()
}
