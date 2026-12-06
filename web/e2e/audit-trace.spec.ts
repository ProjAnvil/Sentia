// P0 audit trace (docs/product/security-and-limits.md: "audit records must exist"):
// a denied mutation and a successful mutation in the same product area must both
// leave auditable rows with actor, action, target and timestamp. A companion
// admin-authored chat.policy.update row proves the non-empty request-id contract
// (renewed store audit rows intentionally carry request_id='').
// Rows are identified by this test's own fixture / by ids minted after a baseline
// snapshot — never by volatile total counts. Cleanup goes through the API.
import { expect, test, type Page } from '@playwright/test'
import { ARCH, authHeaders, login, PM, unwrap } from './helpers'

// Existing demo accounts (helpers.ts exposes PM/ARCH but not these two).
const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin', name: '系统管理员' }
// operations group: feature:write=false (internal/store/store.go seed matrix).
const OPS = { email: 'ops@jiade.demo', password: 'demo123', name: '郑凯' }
// ask is the default, so setting/resetting this override cannot relax a policy.
const POLICY_TOOL = 'sentia_create_feature'

interface AuditRow {
  id: number
  ts: string
  user_id: number
  user_name: string
  action: string
  entity_type: string
  entity_id: number
  detail: string
  via: string
  request_id: string
}

function marker(): string {
  return `e2e-audit-${Date.now()}-${Math.floor(Math.random() * 1e6)}`
}

async function auditRows(page: Page, h: Record<string, string>): Promise<AuditRow[]> {
  return (await page.request.get('/api/audit', { headers: h }).then(unwrap)) as AuditRow[]
}

function assertTraceShape(row: AuditRow, action: string, entityType: string, entityId: number) {
  expect(row.action, 'audit action').toBe(action)
  expect(typeof row.user_id, 'audit actor id is present').toBe('number')
  expect(row.user_id, 'audit actor id is set').toBeGreaterThan(0)
  expect(typeof row.user_name, 'audit actor name is present').toBe('string')
  expect(row.user_name.length, 'audit actor name is set').toBeGreaterThan(0)
  expect(row.entity_type, 'audit target type').toBe(entityType)
  expect(row.entity_id, 'audit target id').toBe(entityId)
  // The non-empty request id is asserted on chat.policy.update below; the
  // renewed feature store path writes request_id='' by design.
  expect(typeof row.request_id, 'audit request id field is present').toBe('string')
  expect(Number.isNaN(Date.parse(row.ts)), 'audit timestamp is parseable').toBe(false)
}

test.describe('audit trace', () => {
  test('denied and successful feature mutations both leave traceable audit rows', async ({ page }) => {
    const tag = marker()
    const deniedTitle = `E2E Audit Denied ${tag}`
    const createdTitle = `E2E Audit Created ${tag}`
    let adminH: Record<string, string> | undefined
    let pmH: Record<string, string> | undefined
    let createdId = 0
    let policySet = false

    try {
      // Baseline: only rows minted after this id belong to this test.
      await login(page, ARCH)
      const archH = await authHeaders(page)
      const baseline = await auditRows(page, archH)
      const baselineMax = baseline.reduce((max, r) => Math.max(max, Number(r.id) || 0), 0)

      // ---- Denied mutation: operations role lacks feature:write. ----
      await login(page, OPS)
      const opsH = await authHeaders(page)
      const denied = await page.request.post('/api/features', {
        headers: opsH,
        data: { title: deniedTitle, description: `Denied P0 audit fixture ${tag}` },
      })
      expect(denied.status(), 'non-privileged feature create is rejected').toBe(403)
      const noFeature = await page.request.get('/api/features', { headers: opsH }).then(unwrap)
      expect(
        (noFeature as any[]).filter((f) => f.title === deniedTitle),
        'the denied mutation created no feature',
      ).toEqual([])

      // ---- Successful mutation in the same product area. ----
      await login(page, PM)
      pmH = await authHeaders(page)
      const ok = await page.request.post('/api/features', {
        headers: pmH,
        data: { title: createdTitle, description: `Successful P0 audit fixture ${tag}` },
      })
      expect(ok.ok(), 'privileged feature create succeeds').toBe(true)
      const created = await ok.json().then((b: any) => b.data ?? b)
      createdId = Number(created.id)
      expect(createdId, 'the created feature has an id').toBeGreaterThan(0)

      // A policy update carries the HTTP request id into its audit row, unlike
      // the renewed feature store path. Tool policy is admin-owned (Settings →
      // Chat Settings); use ask (the default) so this proof never relaxes a
      // policy. The override is reset in finally.
      await login(page, ADMIN)
      adminH = await authHeaders(page)
      const policyUpdate = await page.request.put('/api/chat/tool-policies', {
        headers: adminH!,
        data: { tool: POLICY_TOOL, policy: 'ask' },
      })
      expect(policyUpdate.ok(), 'chat policy update succeeds').toBe(true)
      policySet = true
      const requestId = policyUpdate.headers()['x-request-id']
      expect(requestId, 'policy update response carries a request id').toBeTruthy()

      // ---- Read audit through the API and assert only this test's rows. ----
      await login(page, ARCH)
      const after = (await auditRows(page, archH)).filter((r) => Number(r.id) > baselineMax)

      const deniedRows = after.filter(
        (r) => r.action === 'rbac.denied' && r.user_name === OPS.name && r.detail.includes('feature:write'),
      )
      expect(deniedRows.length, 'the denial left exactly one rbac.denied row for this actor').toBe(1)
      assertTraceShape(deniedRows[0], 'rbac.denied', 'action', 0)
      expect(deniedRows[0].detail, 'the denial names the action and route').toContain('/api/features')

      const createdRows = after.filter((r) => r.action === 'feature.create' && r.detail === createdTitle)
      expect(createdRows.length, 'the success left exactly one feature.create row').toBe(1)
      assertTraceShape(createdRows[0], 'feature.create', 'feature', createdId)
      expect(createdRows[0].user_name, 'the success actor is the creating user').toBe(PM.name)

      const policyRows = after.filter(
        (r) =>
          r.action === 'chat.policy.update' &&
          r.user_name === ADMIN.name &&
          r.request_id === requestId,
      )
      expect(policyRows.length, 'the policy update left exactly one request-linked audit row').toBe(1)
      assertTraceShape(policyRows[0], 'chat.policy.update', 'agent_tool', 0)
      expect(policyRows[0].request_id, 'the audit row carries the HTTP request id').toBe(requestId)
      expect(policyRows[0].request_id.length, 'the audit request id is non-empty').toBeGreaterThan(0)
      expect(policyRows[0].detail, 'the audit detail names the updated tool').toContain(`tool=${POLICY_TOOL}`)
      expect(policyRows[0].detail, 'the audit detail records the policy').toContain('policy="ask"')
    } finally {
      if (policySet && pmH) {
        await page.request.put('/api/chat/tool-policies', {
          headers: pmH,
          data: { tool: POLICY_TOOL, policy: '' },
        })
      }
      if (createdId) {
        if (!adminH) {
          await login(page, ADMIN)
          adminH = await authHeaders(page)
        }
        await page.request.delete(`/api/features/${createdId}`, { headers: adminH })
      }
    }
  })
})
