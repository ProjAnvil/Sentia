// P0 product boundary (docs/product/security-and-limits.md §"Chat write boundary"):
// chat manages Sentia material only, exposes one read-only kbcli_search tool, has
// no delete tool, and may create Sentia entities only after confirmation — each
// write goes through RBAC and lands an audit row with via=agent.
//
// The shared openaiSSE stub used by chat-kb.spec.ts only scripts read tools; it
// cannot emit sentia_request_write. This spec therefore binds the chat feature to
// a temporary provider pointing at a minimal write-request stub
// (helpers/writeStub.ts) for the duration of the test and restores the original
// binding in finally. The legacy llm.base setting was removed by the provider
// registry; binding one product function leaves the global provider untouched.
// The chat UI, ConfirmCard, SSE resume, RunGuarded, RBAC and audit path are all
// real; only the model's tool choice is scripted. Material is never deleted
// through chat — cleanup uses the API.
import { expect, test, type Page } from '@playwright/test'
import { authHeaders, login, PM, unwrap } from './helpers'
import { startWriteStub, type WriteStubHandle } from './helpers/writeStub'

const KB_BASE = 'http://127.0.0.1:8402'
// Existing demo accounts (helpers.ts exposes PM/DEV/QA/… but not these two).
const ADMIN = { email: 'admin@sentia.local', password: 'sentia-admin', name: '系统管理员' }
const OPS = { email: 'ops@jiade.demo', password: 'demo123', name: '郑凯' }

interface PolicyRow {
  name: string
  risk: string
  default: string
  effective: string
}

interface AuditRow {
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

interface ProviderState {
  providers: { id: string; name: string }[]
  global_id: string
  bindings: Record<string, string>
}

async function providerState(page: Page, h: Record<string, string>): Promise<ProviderState> {
  return page.request.get('/api/llm-providers', { headers: h }).then(unwrap)
}

// Exact tool inventories, not name patterns: a new destructive tool must fail
// review here instead of silently passing a loose "delete|remove|purge" check.
// sentia_request_write is a readonly manifest entry excluded from /tool-policies.
const READONLY_POLICY_TOOLS = [
  'kbcli_search',
  'sentia_get_run_status',
  'sentia_grep',
  'sentia_guide_approval',
  'sentia_plan_workflow_run',
  'sentia_read_file',
  'sentia_search_entities',
] as const
const WRITE_POLICY_TOOLS = [
  'sentia_create_defect',
  'sentia_create_feature',
  'sentia_start_workflow_run',
] as const
// MCP projects the readonly manifest entries plus its own repo/design tools.
const MCP_TOOLS = [
  'kbcli_search',
  'sentia_context_overview',
  'sentia_design_create_version',
  'sentia_design_list_drafts',
  'sentia_design_list_versions',
  'sentia_design_upsert_draft',
  'sentia_get_run_status',
  'sentia_grep',
  'sentia_guide_approval',
  'sentia_plan_workflow_run',
  'sentia_read_file',
  'sentia_repo_get_kb',
  'sentia_repo_list_files',
  'sentia_repo_read_file',
  'sentia_request_write',
  'sentia_search_entities',
] as const

function uniqueMarker(): string {
  return `e2e-wb-${Date.now()}-${Math.floor(Math.random() * 1e6)}`
}

async function mcpToolNames(page: Page, h: Record<string, string>): Promise<string[]> {
  const res = await page.request.post('/mcp', {
    headers: { ...h, 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream' },
    data: { jsonrpc: '2.0', id: 1, method: 'tools/list', params: {} },
  })
  expect(res.ok(), 'MCP tools/list is reachable').toBe(true)
  const raw = await res.text()
  // StreamableHTTP may answer as JSON or as an SSE frame; accept both.
  const payload = raw.trimStart().startsWith('event:')
    ? JSON.parse(raw.split('\n').find((l) => l.startsWith('data: '))!.slice(6))
    : JSON.parse(raw)
  expect(payload.error, 'MCP tools/list has no JSON-RPC error').toBeFalsy()
  return ((payload.result?.tools || []) as { name: string }[]).map((t) => t.name)
}

async function pinProjectAndOpenChat(page: Page): Promise<number> {
  const h = await authHeaders(page)
  const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const project = projects[0]
  expect(project?.key, 'e2e boot data has a project key').toBeTruthy()
  await page.evaluate(({ key, id }) => {
    localStorage.setItem('sentia_project', key)
    localStorage.setItem('sentia_projects_cache', JSON.stringify([{ id, key, name: key }]))
  }, { key: String(project.key), id: Number(project.id) })
  await page.goto('/chat')
  return Number(project.id)
}

async function ask(page: Page, question: string) {
  await page.locator('textarea[placeholder*="问点什么"]').fill(question)
  await page.getByRole('button', { name: '发送', exact: true }).click()
}

async function featuresWithTitle(page: Page, h: Record<string, string>, title: string): Promise<any[]> {
  const all = await page.request.get('/api/features', { headers: h }).then(unwrap)
  return (all as any[]).filter((f) => f.title === title)
}

async function auditRows(page: Page, h: Record<string, string>): Promise<AuditRow[]> {
  return (await page.request.get('/api/audit', { headers: h }).then(unwrap)) as AuditRow[]
}

test.describe('chat write boundary', () => {
  test.use({ baseURL: KB_BASE })

  test('manifest is read-only/no-delete and confirmation gates one audited RBAC write', async ({ page }) => {
    const marker = uniqueMarker()
    const featureTitle = `E2E Chat Boundary ${marker}`
    const description = `Dedicated P0 fixture for chat write boundary (${marker}).`
    let stub: WriteStubHandle | undefined
    let adminH: Record<string, string> | undefined
    let pmH: Record<string, string> | undefined
    let initialChatBinding: string | undefined
    let restoreChatProvider: (() => Promise<void>) | undefined
    let projectId = 0
    let createdId = 0

    // One shared budget for all three chat-turn waits: three independent 30s
    // waits could outlast the 60s case timeout.
    const waitDeadline = Date.now() + 30_000
    const remainingWait = (label: string): number => {
      const ms = waitDeadline - Date.now()
      if (ms <= 0) throw new Error(`chat wait budget exhausted before ${label}`)
      return ms
    }

    try {
      // ---- 1. Tool manifest visible to chat: kbcli_search is readonly, no delete tool. ----
      await login(page, PM)
      pmH = await authHeaders(page)
      const policies = (await page.request.get('/api/chat/tool-policies', { headers: pmH }).then(unwrap)) as {
        policies: PolicyRow[]
      }
      expect(Array.isArray(policies.policies), 'chat tool manifest is available').toBe(true)
      const kbSearch = policies.policies.find((p) => p.name === 'kbcli_search')
      expect(kbSearch, 'kbcli_search is in the chat tool manifest').toBeTruthy()
      expect(kbSearch!.risk, 'kbcli_search is readonly').toBe('readonly')
      const createFeature = policies.policies.find((p) => p.name === 'sentia_create_feature')
      expect(createFeature, 'write tools are part of the manifest').toBeTruthy()
      expect(createFeature!.default, 'writes require confirmation by default').toBe('ask')
      expect(createFeature!.effective, 'writes require confirmation in the effective policy').toBe('ask')
      expect(
        policies.policies.filter((p) => p.risk === 'readonly').map((p) => p.name).sort(),
        'readonly tools are exactly the reviewed allowlist',
      ).toEqual([...READONLY_POLICY_TOOLS].sort())
      expect(
        policies.policies.filter((p) => p.risk === 'write').map((p) => p.name).sort(),
        'write tools are exactly the reviewed operation allowlist',
      ).toEqual([...WRITE_POLICY_TOOLS].sort())

      // The same manifest has a second projection (MCP tools); check it too.
      const mcpNames = await mcpToolNames(page, pmH)
      expect(mcpNames, 'kbcli_search is projected to MCP').toContain('kbcli_search')
      expect(
        [...mcpNames].sort(),
        'MCP projection is exactly the reviewed tool inventory',
      ).toEqual([...MCP_TOOLS].sort())

      // ---- 2. Bind only the chat feature to the scripted endpoint (restored in finally). ----
      await login(page, ADMIN)
      adminH = await authHeaders(page)
      initialChatBinding = (await providerState(page, adminH)).bindings.chat

      await login(page, PM)
      pmH = await authHeaders(page)
      projectId = await pinProjectAndOpenChat(page)
      const projectKey = (await page.request.get('/api/projects', { headers: pmH }).then(unwrap))
        .find((p: any) => Number(p.id) === projectId).key
      stub = await startWriteStub('sentia_create_feature', {
        project_id: projectId,
        project_key: String(projectKey),
        title: featureTitle,
        description,
      })
      const providerName = `e2e-chat-write-${marker}`
      const providerCreated = await page.request.post('/api/llm-providers', {
        headers: adminH,
        data: { name: providerName, base_url: stub.base, key: 'sk-e2e-write-boundary', model: 'e2e-write-stub' },
      })
      expect(providerCreated.ok(), 'admin creates the temporary chat provider').toBe(true)
      const createdProvider = await unwrap(providerCreated) as { id: string }
      restoreChatProvider = async () => {
        const previous = initialChatBinding
        const restored = previous
          ? await page.request.put('/api/llm-providers/bindings/chat', {
            headers: adminH!, data: { provider_id: previous },
          })
          : await page.request.delete('/api/llm-providers/bindings/chat', { headers: adminH! })
        if (!restored.ok()) throw new Error(`chat binding restore returned ${restored.status()}`)
        const removed = await page.request.delete(`/api/llm-providers/${createdProvider.id}`, { headers: adminH! })
        if (!removed.ok()) throw new Error(`temporary provider cleanup returned ${removed.status()}`)
      }
      const bound = await page.request.put('/api/llm-providers/bindings/chat', {
        headers: adminH,
        data: { provider_id: createdProvider.id },
      })
      expect(bound.ok(), 'admin binds chat to the scripted model endpoint').toBe(true)

      // ---- 3. Deny: the card is shown but no write happens. ----
      await ask(page, `${marker} please create the fixture feature (deny turn)`)
      const firstCard = page.getByTestId('confirm-card').last()
      await expect(firstCard, 'a confirmation card is shown for the write').toBeVisible({
        timeout: remainingWait('the first confirmation card'),
      })
      await expect(firstCard, 'the card names the write tool').toContainText('sentia_create_feature')
      await expect(firstCard, 'the card shows the dedicated fixture title').toContainText(featureTitle)
      await firstCard.getByTestId('confirm-cancel').click()
      await expect(firstCard.getByTestId('confirm-rejected'), 'denial is recorded on the card').toBeVisible()
      expect(await featuresWithTitle(page, pmH, featureTitle), 'deny created no Sentia entity').toEqual([])
      const afterDeny = await auditRows(page, adminH)
      expect(
        afterDeny.filter((a) => a.action === 'agent.feature.create' && a.detail.includes(featureTitle)),
        'deny wrote no agent audit row',
      ).toEqual([])

      // ---- 4. Approve: exactly one Sentia feature is created under RBAC, with via=agent audit. ----
      await ask(page, `${marker} please create the fixture feature (approve turn)`)
      const secondCard = page.getByTestId('confirm-card').last()
      await expect(secondCard, 'the second turn shows its own confirmation card').toBeVisible({
        timeout: remainingWait('the second confirmation card'),
      })
      await expect(secondCard.getByTestId('confirm-approve')).toBeVisible()
      await secondCard.getByTestId('confirm-approve').click()
      await expect(secondCard.getByTestId('confirm-approved'), 'approval executed the write').toBeVisible()

      const created = await featuresWithTitle(page, pmH, featureTitle)
      expect(created.length, 'exactly one Sentia feature was created').toBe(1)
      createdId = Number(created[0].id)
      expect(created[0].created_by, 'the write ran on behalf of the chat user').toBe(PM.name)

      const afterApprove = await auditRows(page, adminH)
      const agentRows = afterApprove.filter(
        (a) => a.action === 'agent.feature.create' && a.detail.includes(featureTitle),
      )
      expect(agentRows.length, 'exactly one agent audit row for the write').toBe(1)
      const row = agentRows[0]
      expect(row.user_name, 'audit actor is the chat user').toBe(PM.name)
      expect(row.action, 'audit action is the agent write verb').toBe('agent.feature.create')
      expect(row.entity_type, 'audit target type is the agent tool surface').toBe('agent_tool')
      expect(row.entity_id, 'audit target id is present').toBe(0)
      expect(row.detail, 'audit detail carries the write arguments').toContain(featureTitle)
      expect(row.via, 'audit records the agent execution surface').toBe('agent')
      expect(typeof row.request_id, 'audit request id field is present').toBe('string')
      expect(row.request_id.length, 'the chat request id was captured').toBeGreaterThan(0)
      expect(Number.isNaN(Date.parse(row.ts)), 'audit timestamp is parseable').toBe(false)

      // ---- 5. RBAC: a role without feature:write never reaches a confirmation. ----
      await login(page, OPS)
      const opsH = await authHeaders(page)
      await pinProjectAndOpenChat(page)
      await ask(page, `${marker} please create the fixture feature (ops turn)`)
      const answer = page.locator('.chat-start .chat-bubble').last()
      await expect
        .poll(() => answer.innerText(), {
          timeout: remainingWait('the denied turn finishes'),
          message: 'the denied turn finishes',
        })
        .toContain('Write stub turn complete.')
      expect(await page.getByTestId('confirm-card').count(), 'no card is offered to an unauthorized user').toBe(0)
      expect(
        await featuresWithTitle(page, opsH, featureTitle),
        'the denied role created no additional entity',
      ).toHaveLength(1)
      const afterOps = await auditRows(page, adminH)
      const denied = afterOps.filter(
        (a) =>
          a.action === 'rbac.denied' &&
          a.via === 'agent' &&
          a.user_name === OPS.name &&
          a.detail.includes('sentia_create_feature') &&
          a.detail.includes('feature:write'),
      )
      expect(denied.length, 'RBAC denial is audited on the agent surface').toBeGreaterThan(0)
    } finally {
      const cleanupErrors: unknown[] = []
      if (createdId && adminH) {
        try {
          const deleted = await page.request.delete(`/api/features/${createdId}`, {
            headers: adminH,
            timeout: 15_000,
          })
          if (!deleted.ok()) throw new Error(`feature cleanup returned ${deleted.status()}`)
          const missing = await page.request.get(`/api/features/${createdId}`, { headers: adminH })
          expect(missing.status(), 'fixture feature is gone after cleanup').toBe(404)
        } catch (error) {
          cleanupErrors.push(error)
        }
      }
      if (restoreChatProvider) {
        try {
          if (!adminH) throw new Error('provider restore state is missing')
          await restoreChatProvider()
          const after = await providerState(page, adminH)
          expect(after.bindings.chat || '', 'original chat provider binding is restored').toBe(
            initialChatBinding || '',
          )
        } catch (error) {
          cleanupErrors.push(error)
        }
      }
      if (stub) {
        try {
          await stub.close()
        } catch (error) {
          cleanupErrors.push(error)
        }
      }
      if (cleanupErrors.length > 0) {
        for (const error of cleanupErrors) console.warn(`Chat boundary cleanup error: ${String(error)}`)
        throw cleanupErrors[0]
      }
    }
  })
})
