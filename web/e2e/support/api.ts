// Resilient API helpers for workflow fixtures created by RBAC/workflows specs.
// These helpers verify server-visible state after mutations: a timed-out request
// is only treated as successful when the node/matrix state proves it landed.
import { expect, type APIResponse, type Page } from '@playwright/test'
import { unwrap } from '../helpers'

export const API_READ_TIMEOUT_MS = 15_000
export const API_APPROVE_TIMEOUT_MS = 60_000
export const API_DELETE_TIMEOUT_MS = 20_000

export interface RunNode {
  node_id: string
  status: string
  step: number
}

interface MatrixRow {
  role?: string
  action?: string
  allowed?: boolean
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

async function getRunNodes(page: Page, headers: Record<string, string>, runId: number): Promise<RunNode[]> {
  const response = await page.request.get(`/api/runs/${runId}/nodes`, {
    headers,
    timeout: API_READ_TIMEOUT_MS,
  })
  expect(response.ok(), `GET /api/runs/${runId}/nodes should succeed`).toBeTruthy()
  const body: unknown = await unwrap(response)
  if (!Array.isArray(body)) throw new Error(`unexpected /runs/${runId}/nodes payload`)
  return body as RunNode[]
}

async function waitForWaitingGate(page: Page, headers: Record<string, string>, runId: number): Promise<void> {
  await expect
    .poll(async () => (await getRunNodes(page, headers, runId)).filter((n) => n.status === 'waiting_gate').length, {
      timeout: 30_000,
      message: `run ${runId} should expose a waiting gate`,
    })
    .toBeGreaterThan(0)
}

async function confirmsAdvance(
  page: Page,
  headers: Record<string, string>,
  runId: number,
  approvedNodeId: string,
  approvedStep: number,
  targetNodeId: string,
): Promise<boolean> {
  const nodes = await getRunNodes(page, headers, runId)
  const approved = nodes.find((n) => n.node_id === approvedNodeId)
  if (approved?.status !== 'done') return false
  const target = nodes.find((n) => n.node_id === targetNodeId)
  if (target?.status === 'waiting_gate') return true
  // A timeout can land after the approved gate was already persisted; any later
  // node reaching a gate/running/done state proves the workflow advanced.
  return nodes.some((n) => n.step > approvedStep && ['waiting_gate', 'running', 'done'].includes(n.status))
}

async function waitForAdvance(
  page: Page,
  headers: Record<string, string>,
  runId: number,
  approvedNodeId: string,
  approvedStep: number,
  targetNodeId: string,
): Promise<void> {
  await expect
    .poll(
      async () => confirmsAdvance(page, headers, runId, approvedNodeId, approvedStep, targetNodeId),
      { timeout: 20_000, message: `gate ${approvedNodeId} should advance run ${runId} toward ${targetNodeId}` },
    )
    .toBe(true)
}

// Approves waiting gates until targetNodeId is waiting. The approve call itself
// is synchronous on the server (ConfirmGate resumes the graph), but a client
// timeout may hide a decision that was already persisted. Never blindly retry
// an approve: confirm the node state first.
export async function approveGatesUntil(
  page: Page,
  headers: Record<string, string>,
  runId: number,
  targetNodeId: string,
  comment: string,
  maxApprovals = 8,
): Promise<void> {
  for (let attempt = 0; attempt < maxApprovals; attempt++) {
    let nodes = await getRunNodes(page, headers, runId)
    if (nodes.find((n) => n.node_id === targetNodeId)?.status === 'waiting_gate') return

    const gates = nodes.filter((n) => n.status === 'waiting_gate').sort((a, b) => a.step - b.step)
    if (gates.length === 0) {
      await waitForWaitingGate(page, headers, runId)
      continue
    }
    const gate = gates[0]
    if (gate.node_id === targetNodeId) return
    if (gate.node_id === 'B6') {
      const run = await page.request.get(`/api/runs/${runId}`, { headers }).then(unwrap)
      const shards = await page.request.get(`/api/features/${run.feature_id}/system-requirements`, { headers }).then(unwrap)
      for (const sr of shards) {
        const complete = await page.request.post(`/api/system-requirements/${sr.id}/complete`, { headers })
        expect(complete.ok(), `complete ${sr.key}`).toBeTruthy()
      }
    }
    if (gate.node_id === 'B7') {
      const submit = await page.request.post(`/api/runs/${runId}/acceptance`, { headers, data: { environment: 'UAT-E2E' } })
      expect(submit.ok(), 'submit for acceptance').toBeTruthy()
    }

    let response: APIResponse | undefined
    let requestError: unknown
    try {
      response = await page.request.post(`/api/runs/${runId}/nodes/${gate.node_id}/approve`, {
        headers,
        data: { comment },
        timeout: API_APPROVE_TIMEOUT_MS,
      })
    } catch (error) {
      requestError = error
    }

    let advanceConfirmed = true
    let advanceError: unknown
    try {
      await waitForAdvance(page, headers, runId, gate.node_id, gate.step, targetNodeId)
    } catch (error) {
      advanceError = error
      advanceConfirmed = false
    }
    if (!advanceConfirmed) {
      // Surface both causes: a timed-out approve may have landed, but the
      // verification failure is the evidence for why advancement was not seen.
      const causes = [
        requestError ? `approve request failed: ${String(requestError)}` : undefined,
        advanceError ? `advance verification failed: ${String(advanceError)}` : undefined,
        response && !response.ok() ? `approve returned ${response.status()}` : undefined,
      ].filter((detail): detail is string => detail !== undefined)
      throw new Error(
        `gate ${gate.node_id} approve did not advance run ${runId} toward ${targetNodeId}` +
          (causes.length > 0 ? `: ${causes.join('; ')}` : ''),
      )
    }

    await expect
      .poll(async () => (await getRunNodes(page, headers, runId)).find((n) => n.node_id === gate.node_id)?.status, {
        timeout: API_READ_TIMEOUT_MS,
        message: `gate ${gate.node_id} should be done`,
      })
      .toBe('done')
    nodes = await getRunNodes(page, headers, runId)
    if (nodes.find((n) => n.node_id === targetNodeId)?.status === 'waiting_gate') return
  }
  throw new Error(`run ${runId} never reached a waiting ${targetNodeId} gate`)
}

// DELETE is idempotent: a 404 means a prior attempt already removed the row.
// The GET verification is mandatory so a silently failed cleanup cannot leak
// fixture rows into later specs sharing the same server.
export async function deleteFeatureWithRetry(
  page: Page,
  headers: Record<string, string>,
  featureId: number,
  attempts = 3,
): Promise<void> {
  let deleteError: unknown
  for (let attempt = 1; attempt <= attempts; attempt++) {
    try {
      const response = await page.request.delete(`/api/features/${featureId}`, {
        headers,
        timeout: API_DELETE_TIMEOUT_MS,
      })
      if (response.ok() || response.status() === 404) {
        deleteError = undefined
        break
      }
      deleteError = new Error(`DELETE /api/features/${featureId} returned ${response.status()}`)
    } catch (error) {
      deleteError = error
    }
    if (attempt < attempts) await sleep(100 * attempt)
  }

  try {
    await expect
      .poll(
        async () => (await page.request.get(`/api/features/${featureId}`, { headers, timeout: API_READ_TIMEOUT_MS })).status(),
        { timeout: 10_000, message: `feature ${featureId} should be gone after cleanup` },
      )
      .toBe(404)
  } catch (verificationError) {
    // Keep the DELETE failure in the message: it is often the root cause of a
    // cleanup verification that never reaches 404.
    const deleteDetail = deleteError ? `; DELETE error: ${String(deleteError)}` : ''
    throw new Error(`feature ${featureId} cleanup verification failed${deleteDetail}: ${String(verificationError)}`)
  }
}

// Matrix flips are also idempotent; verify the persisted row so a timed-out PUT
// that did land is not re-applied or reported as a failure.
export async function setMatrixPermission(
  page: Page,
  headers: Record<string, string>,
  role: string,
  action: string,
  allowed: boolean,
  attempts = 3,
): Promise<void> {
  let mutationError: unknown
  for (let attempt = 1; attempt <= attempts; attempt++) {
    try {
      const response = await page.request.put('/api/matrix', {
        headers,
        data: { role, action, allowed },
        timeout: API_APPROVE_TIMEOUT_MS,
      })
      if (response.ok()) {
        mutationError = undefined
        break
      }
      mutationError = new Error(`PUT /api/matrix ${role}.${action} returned ${response.status()}`)
    } catch (error) {
      mutationError = error
    }
    if (attempt < attempts) await sleep(100 * attempt)
  }

  try {
    await expect
      .poll(
        async () => {
          const response = await page.request.get('/api/matrix', { headers, timeout: API_READ_TIMEOUT_MS })
          const body: unknown = await unwrap(response)
          if (!Array.isArray(body)) return undefined
          const row = (body as MatrixRow[]).find((r) => r.role === role && r.action === action)
          return row?.allowed
        },
        { timeout: 10_000, message: `matrix ${role}.${action} should be ${String(allowed)}` },
      )
      .toBe(allowed)
  } catch (verificationError) {
    // Keep the PUT failure in the message: it is often the root cause of a
    // matrix verification that never observes the requested value.
    const mutationDetail = mutationError ? `; PUT error: ${String(mutationError)}` : ''
    throw new Error(
      `matrix ${role}.${action} verification failed${mutationDetail}: ${String(verificationError)}`,
    )
  }
}
