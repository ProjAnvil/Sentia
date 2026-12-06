// S4.7 — chat with a seeded OpenAI-compatible SSE stub. This run uses a separate
// Sentia instance whose llm.base/model/key are injected from the e2e boot data;
// the ordinary e2e instance (no LLM) stays on the degraded path in chat.spec.ts.
import { expect, test, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'
import * as fs from 'node:fs'
import * as os from 'node:os'
import * as path from 'node:path'
import { ADMIN, authHeaders, login, PM, unwrap } from './helpers'
import { evidenceFilePath, scvEvidenceFilePath, scvReposRoot } from './stubs/openaiSSE'

const KB_BASE = 'http://127.0.0.1:8402'
const STUB_BASE = 'http://127.0.0.1:8401'

interface StubRequest {
  messages?: { role: string; content?: unknown; tool_calls?: unknown }[]
}

async function pinProject(page: Page): Promise<{ h: Record<string, string>; projectId: number }> {
  await login(page, PM)
  const h = await authHeaders(page)
  const projects = await page.request.get('/api/projects', { headers: h }).then(unwrap)
  const project = projects[0]
  if (!project?.key) throw new Error('e2e boot data has no project key')
  await page.evaluate(({ key, id }) => {
    localStorage.setItem('sentia_project', key)
    localStorage.setItem('sentia_projects_cache', JSON.stringify([{ id, key, name: key }]))
  }, { key: String(project.key), id: Number(project.id) })
  await page.goto('/chat')
  return { h, projectId: Number(project.id) }
}

async function ask(page: Page, question: string) {
  await page.locator('textarea[placeholder*="问点什么"]').fill(question)
  await page.getByRole('button', { name: '发送', exact: true }).click()
}

// Dense timeline contract: balanced folds an all-success turn behind a summary;
// a failed/denied step is already visible, and running/live turns are pinned open.
// Expand only when a summary is actually present, so the tool-name assertions hold
// in every density state without assuming the old always-collapsed UI.
async function expectTimelineTools(page: Page, names: string[]) {
  const timeline = page.getByTestId('tool-timeline').last()
  await expect(timeline).toBeVisible()
  const summary = timeline.getByTestId('tool-timeline-summary')
  if (await summary.count()) await summary.click()
  for (const name of names) await expect(timeline).toContainText(name)
}

// The KB engine resolves its LLM through the `kb` provider binding. The boot
// data only binds `chat`, so point `kb` at the same stubbed endpoint.
async function bindKBToStub(page: Page) {
  await login(page, ADMIN)
  const h = await authHeaders(page)
  const created = await page.request.post('/api/llm-providers', {
    headers: h,
    data: {
      name: `e2e-kb-${Date.now()}`,
      base_url: `${STUB_BASE}/v1`,
      key: 'stub-key',
      model: 'stub-model',
    },
  })
  expect(created.ok(), 'admin creates the temporary KB provider').toBe(true)
  const provider = await unwrap(created) as { id: string }
  const bound = await page.request.put('/api/llm-providers/bindings/kb', {
    headers: h,
    data: { provider_id: provider.id },
  })
  expect(bound.ok(), 'admin binds kb to the scripted model endpoint').toBe(true)
}

async function stubRequests(page: Page): Promise<StubRequest[]> {
  const response = await page.request.get(`${STUB_BASE}/debug/requests`)
  expect(response.ok(), 'stub request log is available').toBe(true)
  return ((await response.json()) as { requests: StubRequest[] }).requests
}

function toolCalls(request: StubRequest): { name: string; arguments: string }[] {
  const calls: { name: string; arguments: string }[] = []
  for (const message of request.messages || []) {
    for (const call of (message.tool_calls || []) as {
      function?: { name?: string; arguments?: string }
    }[]) {
      if (call.function?.name) {
        calls.push({ name: call.function.name, arguments: call.function.arguments || '{}' })
      }
    }
  }
  return calls
}

test.describe('chat with kbcli evidence stub', () => {
  test.use({ baseURL: KB_BASE })

  test('agent answer streams [1]/[2] after kbcli_search and sentia_grep tool calls', async ({ page }) => {
    await pinProject(page)
    await ask(page, 'retry policy evidence')

    // The stub's final answer is scripted around the two seeded evidence numbers.
    const answer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => answer.innerText(), { timeout: 30_000, message: 'stub answer should land' })
      .toContain('[1]')
    await expect(answer).toContainText('[2]')

    // Tool timeline keeps both calls on the existing SSE event names. Density
    // decides whether they sit behind a summary or are already on screen.
    await expectTimelineTools(page, ['kbcli_search', 'sentia_grep'])

    // The retrieval drawer shows the evidence carried by the citations event.
    const badge = page.locator('[data-testid^="chat-cite-badge-"]').last()
    await expect(badge).toBeVisible({ timeout: 15_000 })
    await badge.click()
    const drawer = page.getByTestId('chat-retrieval-drawer')
    await expect(drawer).toBeVisible()
    await expect(drawer.getByTestId('citation-item').first()).toBeVisible()
  })

  // A1: the Chinese pronoun question is asked after an earlier turn. The host
  // keeps both turns as kbcli_search history (verified by the Go acceptance
  // test); here the stub log proves the tool calls and the click-through works.
  test('A1 pronoun question searches with history, reads evidence and cites it', async ({ page }) => {
    const evidence = evidenceFilePath()
    fs.mkdirSync(path.dirname(evidence), { recursive: true })
    const docsRoot = path.join(path.dirname(evidence), '..', 'docs')
    fs.mkdirSync(docsRoot, { recursive: true })
    fs.writeFileSync(evidence, '# Retry policy\nThe retry policy waits two hundred milliseconds between attempts.\n')
    fs.writeFileSync(path.join(docsRoot, 'project-notes.md'), 'Project documentation for retry handling.\n')
    // kbcli searches every project KB at once; the docs KB needs a real index
    // or the missing file fails the whole strict search before evidence exists.
    execFileSync('go', ['run', './e2e/stubs/indexdocs', docsRoot], {
      cwd: process.cwd(), stdio: 'pipe', timeout: 60_000,
    })
    await page.request.post(`${STUB_BASE}/debug/reset`)
    await bindKBToStub(page)
    const { h, projectId } = await pinProject(page)

    // The stub final answer cites [1]/[2] regardless; a real indexed base is
    // needed for the drawer to carry a clickable kbcli citation.
    const name = `kb-a1-${Date.now()}`
    const added = await page.request.post('/api/kb/bases', {
      headers: h,
      data: { project_id: projectId, name, root: path.dirname(evidence), origin: 'manual' },
    })
    expect(added.ok(), 'the evidence base was added').toBe(true)
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const base = (bases as any[]).find((b) => b.name === name)
    expect(base, 'the evidence base is listed').toBeTruthy()
    const indexed = await page.request.post('/api/kb/index', {
      headers: h,
      data: { project_id: projectId, kb_id: base.id },
    })
    expect(indexed.ok(), 'the evidence base was indexed').toBe(true)
    await expect
      .poll(async () => {
        const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return (status as any).statuses.find((s: any) => s.kb === `base-${base.id}`)?.status
      }, { timeout: 30_000, message: 'evidence index reaches ready' })
      .toBe('ready')

    await ask(page, '支付服务的重试策略是什么？')
    const firstAnswer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => firstAnswer.innerText(), { timeout: 30_000, message: 'first answer should land' })
      .toContain('[1]')

    await ask(page, '它用的什么重试策略？')
    const answer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => answer.innerText(), { timeout: 30_000, message: 'A1 answer should land' })
      .toContain('two hundred milliseconds')

    const requests = await stubRequests(page)
    const a1Requests = requests.filter((r) =>
      (r.messages || []).some((m) => m.role === 'user' && String(m.content || '').includes('它用的什么重试策略？')))
    expect(a1Requests.length, 'the pronoun turn reached the stub').toBeGreaterThan(0)
    const calls = a1Requests.flatMap(toolCalls)
    const searches = calls.filter((c) => c.name === 'kbcli_search')
    expect(searches.length, 'kbcli_search was called for the pronoun question').toBeGreaterThan(0)
    // The stub must not pre-generate the standalone question: the host sends
    // the user's own (possibly context-prefixed) words and the engine's
    // condense stage resolves "it" against the stored history.
    const searchQuery = JSON.parse(searches[0].arguments).query as string
    expect(searchQuery.includes('它用的什么重试策略？'), 'kbcli_search carries the original pronoun question').toBe(true)
    expect(searchQuery, 'the stub did not pre-generate the standalone query').not.toBe('支付服务的重试策略')
    const read = calls.find((c) => c.name === 'sentia_read_file')
    expect(read, 'the agent opened the evidence file').toBeTruthy()
    expect(JSON.parse(read!.arguments).path, 'the read follows the evidence path').toBe(evidence)

    const sessions = await page.request.get('/api/chat/sessions', { headers: h }).then(unwrap)
    const sessionId = (sessions as any[])[0]?.id
    expect(sessionId, 'a chat session exists').toBeTruthy()
    const messages = await page.request.get(`/api/chat/sessions/${sessionId}/messages`, { headers: h }).then(unwrap)
    const history = (messages as any[]).map((m) => String(m.content || '')).join('\n')
    expect(history.includes('支付服务'), 'the earlier turn is persisted as kbcli history').toBe(true)
    expect(history.includes('它用的什么重试策略？'), 'the pronoun turn is persisted').toBe(true)

    // The persisted stage report is the engine's own proof that it rewrote the
    // pronoun with a model instead of searching the original words unchanged.
    const persisted = (messages as any[]).flatMap((m: any) => {
      try {
        return JSON.parse(m.events || '[]')
      } catch {
        return []
      }
    })
    const stageEvents = persisted.filter((e: any) => e?.type === 'kb_stages')
    expect(stageEvents.length, 'kb_stages events were persisted').toBeGreaterThan(0)
    const condenseStages = stageEvents
      .flatMap((e: any) => e.stages || [])
      .filter((s: any) => s?.name === 'condense')
    expect(condenseStages.length, 'the engine reported a condense stage per turn').toBeGreaterThan(1)
    const condense = condenseStages[condenseStages.length - 1]
    expect(condense, 'the A1 turn reported a condense stage').toBeTruthy()
    expect(condense.configured, 'condense was configured on').toBe('on')
    expect(condense.ran, 'condense ran with the model, not a fallback').toBe('llm')

    await expectTimelineTools(page, ['kbcli_search', 'sentia_read_file'])

    await page.locator('[data-testid^="chat-cite-badge-"]').last().click()
    const drawer = page.getByTestId('chat-retrieval-drawer')
    const citation = drawer
      .getByTestId('citation-item')
      .filter({ has: page.locator('[data-testid="chat-kb-evidence"]') })
      .first()
    await expect(citation).toBeVisible()
    // Evidence numbers come from the ledger, not the drawer's array position:
    // repeated citations events must merge into one row per source.
    const evidenceRows = drawer.getByTestId('citation-item').filter({
      has: page.locator('[data-testid="chat-kb-evidence"]'),
    })
    await expect(evidenceRows.first().locator('summary'), 'the evidence row shows its ledger number').toContainText('[1]')
    await citation.locator('summary').click()
    await citation.getByTestId('chat-kb-evidence-open').click()
    await expect(page, 'the citation opens the knowledge-base page').toHaveURL(/\/knowledge-base\?.*kb=/)
  })

  // A14: a spec written after the first index is picked up by the next sync and
  // its own text is retrievable from the real published index.
  test('A14 finalized spec text is searchable after a real index update', async ({ page }) => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'kb-a14-'))
    fs.writeFileSync(path.join(root, 'base.md'), 'base document\n')
    const docsRoot = path.join(process.cwd(), '.e2e-kb-data', 'kb', 'P0001', 'docs')
    fs.mkdirSync(docsRoot, { recursive: true })
    fs.writeFileSync(path.join(docsRoot, 'project-notes.md'), 'Project documentation for retry handling.\n')
    execFileSync('go', ['run', './e2e/stubs/indexdocs', docsRoot], {
      cwd: process.cwd(), stdio: 'pipe', timeout: 60_000,
    })

    await page.request.post(`${STUB_BASE}/debug/reset`)
    const { h, projectId } = await pinProject(page)
    const name = `kb-a14-${Date.now()}`
    const added = await page.request.post('/api/kb/bases', {
      headers: h,
      data: { project_id: projectId, name, root, origin: 'manual' },
    })
    expect(added.ok(), 'the spec base was added').toBe(true)
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const base = (bases as any[]).find((b) => b.name === name)
    expect(base, 'the spec base is listed').toBeTruthy()
    const indexed = await page.request.post('/api/kb/index', {
      headers: h,
      data: { project_id: projectId, kb_id: base.id },
    })
    expect(indexed.ok(), 'the spec base was indexed').toBe(true)
    await expect
      .poll(async () => {
        const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return (status as any).statuses.find((s: any) => s.kb === `base-${base.id}`)?.status
      }, { timeout: 30_000, message: 'the spec index reaches ready' })
      .toBe('ready')

    // The finalized spec lands after the first build; the next sync must
    // re-embed it instead of leaving the published version unchanged.
    const marker = 'QUANTUM SPEC RETRY MARKER'
    const spec = path.join(root, 'SR0001.md')
    fs.writeFileSync(spec, `# Final spec\n${marker} waits two hundred milliseconds.\n`)
    const synced = await page.request.post('/api/kb/sync', {
      headers: h,
      data: { project_id: projectId },
    })
    expect(synced.ok(), 'the post-finalize sync succeeds').toBe(true)
    const result = await unwrap(synced)
    expect(Number(result.Updates ?? result.updates), 'the finalized spec produced an index update').toBeGreaterThan(0)

    const chat = await page.request.post('/api/chat', {
      headers: h,
      data: { project_id: projectId, session_id: 0, message: marker, language: 'zh-CN' },
    })
    expect(chat.ok(), 'chat can search the published index').toBe(true)
    expect(await chat.text(), 'the published index returns the finalized spec text').toContain(marker)
  })

  // A6: a code question uses SCV analysis evidence and the Sentia source tools.
  test('A6 code answer greps and reads SCV source under scv/repos', async ({ page }) => {
    const dataDir = path.join(process.cwd(), '.e2e-kb-data')
    const docsRoot = path.join(dataDir, 'kb', 'P0001', 'docs')
    const analysisRoot = path.join(dataDir, 'scv', 'analysis')
    const sourceFile = scvEvidenceFilePath()
    fs.mkdirSync(docsRoot, { recursive: true })
    fs.mkdirSync(analysisRoot, { recursive: true })
    fs.mkdirSync(path.dirname(sourceFile), { recursive: true })
    fs.writeFileSync(path.join(docsRoot, 'project-notes.md'), 'Project documentation for retry handling.\n')
    fs.writeFileSync(path.join(analysisRoot, 'order-svc.md'),
      '# order-svc analysis\nThe retry policy implementation lives in order-svc.\n')
    fs.writeFileSync(sourceFile, 'package retry\nfunc Retry() { /* two hundred milliseconds */ }\n')
    execFileSync('go', ['run', './e2e/stubs/indexdocs', docsRoot], {
      cwd: process.cwd(), stdio: 'pipe', timeout: 60_000,
    })

    await page.request.post(`${STUB_BASE}/debug/reset`)
    const { h, projectId } = await pinProject(page)
    const name = `kb-a6-${Date.now()}`
    const added = await page.request.post('/api/kb/bases', {
      headers: h,
      data: { project_id: projectId, name, root: analysisRoot, origin: 'scv' },
    })
    expect(added.ok(), 'the SCV analysis base was added').toBe(true)
    const bases = await page.request.get(`/api/kb/bases?project_id=${projectId}`, { headers: h }).then(unwrap)
    const base = (bases as any[]).find((b) => b.name === name)
    expect(base, 'the SCV analysis base is listed').toBeTruthy()
    const indexed = await page.request.post('/api/kb/index', {
      headers: h,
      data: { project_id: projectId, kb_id: base.id },
    })
    expect(indexed.ok(), 'the SCV analysis base was indexed').toBe(true)
    await expect
      .poll(async () => {
        const status = await page.request.get(`/api/kb/status?project_id=${projectId}`, { headers: h }).then(unwrap)
        return (status as any).statuses.find((s: any) => s.kb === `base-${base.id}`)?.status
      }, { timeout: 30_000, message: 'SCV analysis index reaches ready' })
      .toBe('ready')

    await ask(page, '这个重试逻辑的代码在哪里？')
    const answer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => answer.innerText(), { timeout: 30_000, message: 'A6 answer should land' })
      .toContain('SCV analysis document')

    const calls = (await stubRequests(page)).flatMap(toolCalls)
    const grep = calls.find((c) => c.name === 'sentia_grep')
    expect(grep, 'sentia_grep was called').toBeTruthy()
    expect(JSON.parse(grep!.arguments).root, 'grep is scoped to scv/repos').toBe(scvReposRoot())
    const read = calls.find((c) => c.name === 'sentia_read_file')
    expect(read, 'sentia_read_file was called').toBeTruthy()
    expect(JSON.parse(read!.arguments).path, 'the source file under scv/repos was read').toBe(sourceFile)

    await expectTimelineTools(page, ['sentia_grep', 'sentia_read_file'])
  })

  // A2: a workflow request in the same chat keeps the existing workflow tool.
  test('A2 workflow request still plans a run after KB evidence turns', async ({ page }) => {
    await page.request.post(`${STUB_BASE}/debug/reset`)
    await pinProject(page)
    await ask(page, '帮我起草一个工作流')
    const answer = page.locator('.chat-start .chat-bubble').last()
    await expect
      .poll(async () => answer.innerText(), { timeout: 30_000, message: 'workflow answer should land' })
      .toContain('workflow plan is ready')

    const calls = (await stubRequests(page)).flatMap(toolCalls)
    expect(calls.some((c) => c.name === 'sentia_plan_workflow_run'), 'the workflow tool was called').toBe(true)
    await expectTimelineTools(page, ['sentia_plan_workflow_run'])
  })

  test('stub server answers only the OpenAI-compatible completions path', async ({ request }) => {
    const response = await request.post(`${STUB_BASE}/v1/chat/completions`, {
      data: { model: 'stub-model', messages: [{ role: 'user', content: 'retry policy' }], stream: true },
    })
    expect(response.ok()).toBe(true)
    const body = await response.text()
    expect(body).toContain('kbcli_search')
    expect(body).toContain('data: [DONE]')
  })
})
