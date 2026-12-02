// S4.7 — scripted OpenAI-compatible SSE stub for the chat-kb e2e instance.
// Routed by the prompt/tool history, not by a fixed call counter: the agent may
// ask kbcli_search, verify with sentia_grep or sentia_read_file, then answer
// with seeded [1]/[2]. Run with `node --experimental-strip-types ... --serve`;
// it has no build step.
import { createServer } from 'node:http'
import type { IncomingMessage, ServerResponse } from 'node:http'
import * as path from 'node:path'

export const SEEDED_EVIDENCE = [
  { number: 1, kb: 'docs', path: '/kb/retry.md', lines: '10-20', title: 'Retry policy' },
  { number: 2, kb: 'base-1', path: '/kb/retry.md', lines: '34-40', title: 'Retry limits' },
]

interface StubMessage {
  role: string
  content?: unknown
  tool_calls?: unknown
}

interface StubBody {
  model?: string
  messages?: StubMessage[]
  stream?: boolean
}

// The evidence path is the one sentia_read_file may open: the A1 e2e adds this
// directory as a base to the KB e2e instance (project P0001) and indexes it.
export function evidenceFilePath(): string {
  return path.join(process.cwd(), '.e2e-kb-data', 'kb', 'P0001', 'manual', 'retry.md')
}

/** The SCV source file the A6 code question opens after grep. */
export function scvEvidenceFilePath(): string {
  return path.join(process.cwd(), '.e2e-kb-data', 'scv', 'repos', 'order-svc', 'internal', 'retry.go')
}

/** The SCV source root passed to sentia_grep by the A6 code question. */
export function scvReposRoot(): string {
  return path.join(process.cwd(), '.e2e-kb-data', 'scv', 'repos')
}

const recorded: StubBody[] = []

/** Recorded completions bodies, used by acceptance e2e to inspect tool calls. */
export function recordedRequests(): StubBody[] {
  return recorded.slice()
}

/** Clears the recording between e2e tests on the shared stub instance. */
export function resetRequests(): void {
  recorded.length = 0
}

function chunk(delta: Record<string, unknown>, finish: string | null, id: string, model: string): string {
  return `data: ${JSON.stringify({
    id,
    object: 'chat.completion.chunk',
    created: 1_700_000_000,
    model,
    choices: [{ index: 0, delta, finish_reason: finish }],
  })}\n\n`
}

const DONE = 'data: [DONE]\n\n'

const ANSWER = 'Seeded evidence: retry policy is documented in [1]; the limit is in [2].'
const A1_ANSWER = 'The retry policy waits two hundred milliseconds in [1]; the limit is in [2].'
const A2_ANSWER = 'The workflow plan is ready.'
const A6_ANSWER = 'The SCV analysis document [1] points to the implementation in [2].'

function toolCall(name: string, args: Record<string, unknown>, id: string) {
  return [{ index: 0, id, type: 'function', function: { name, arguments: JSON.stringify(args) } }]
}

type Phase = 'search' | 'grep' | 'read' | 'scv-read' | 'plan' | 'answer'

type Scenario = 'legacy' | 'a1' | 'a2' | 'a6'

function messageText(message: StubMessage): string {
  const content = message.content
  return typeof content === 'string' ? content : JSON.stringify(content || '')
}

/** The scenario is keyed on the user's question, never on a global counter. */
export function scenarioOf(body: StubBody): Scenario {
  const userText = (body.messages || [])
    .filter((message) => message.role === 'user')
    .map(messageText)
    .join('\n')
  if (userText.includes('工作流') || userText.toLowerCase().includes('workflow')) return 'a2'
  if (userText.includes('代码') || userText.toLowerCase().includes('code')) return 'a6'
  if (userText.includes('重试策略')) return 'a1'
  return 'legacy'
}

/** The phase is derived from the tool history, never from a global counter. */
export function phaseOf(body: StubBody): Phase {
  // A completion whose system prompt is kbcli's condense prompt is an answer,
  // not an agent tool call: the engine needs the standalone query text.
  if (isEngineCondense(body) || isEngineTranslation(body)) return 'answer'
  // Tool names also appear in the system prompt's tool manifest, so the phase
  // is keyed on the call ids this stub emitted (they come back as tool_call_id).
  const history = JSON.stringify(body.messages || [])
  if (history.includes('call_sentia_read_file') || history.includes('call_plan_workflow')) return 'answer'
  if (history.includes('call_sentia_grep')) return scenarioOf(body) === 'a6' ? 'scv-read' : 'answer'
  if (history.includes('call_kbcli_search')) return scenarioOf(body) === 'a1' ? 'read' : 'grep'
  return scenarioOf(body) === 'a2' ? 'plan' : 'search'
}

// The engine's own condense prompt. When this stub sees it as the system
// message it is answering kbcli, not the Sentia agent: reply with the
// standalone query so the real engine performs anaphora resolution. The agent
// still receives the user's original words in the kbcli_search tool call.
const CONDENSE_SYSTEM_MARKERS = [
  'Judge whether the current question can stand alone',
  '判断「当前问题」脱离对话历史后是否仍能独立用于知识库检索',
]
const TRANSLATION_SYSTEM_MARKER = 'Translate the retrieval query into English.'
const A1_CONDENSE_REWRITE = '支付服务的重试策略'

function systemOf(body: StubBody): string {
  return (body.messages || []).find((m) => m.role === 'system') ? String((body.messages || []).find((m) => m.role === 'system')!.content || '') : ''
}

function isEngineCondense(body: StubBody): boolean {
  const system = systemOf(body)
  return CONDENSE_SYSTEM_MARKERS.some((marker) => system.includes(marker))
}

function isEngineTranslation(body: StubBody): boolean {
  return systemOf(body).includes(TRANSLATION_SYSTEM_MARKER)
}

/** The user's own words, passed to kbcli_search without a scripted rewrite. */
export function originalQuery(body: StubBody): string {
  const texts = (body.messages || []).filter((m) => m.role === 'user').map(messageText)
  return texts[texts.length - 1] || 'retry policy'
}

function answerText(body: StubBody): string {
  if (isEngineCondense(body)) return A1_CONDENSE_REWRITE
  if (isEngineTranslation(body)) return originalQuery(body)
  if (scenarioOf(body) === 'a2') return A2_ANSWER
  if (scenarioOf(body) === 'a1') return A1_ANSWER
  if (scenarioOf(body) === 'a6') return A6_ANSWER
  return ANSWER
}

function nextCall(body: StubBody) {
  const phase = phaseOf(body)
  if (phase === 'plan') {
    return toolCall('sentia_plan_workflow_run',
      { feature_key: 'F0001', prd_text: 'Draft the retry workflow' }, 'call_plan_workflow')
  }
  if (phase === 'read') {
    return toolCall('sentia_read_file',
      { path: evidenceFilePath(), offset: 0, limit: 5 }, 'call_sentia_read_file')
  }
  if (phase === 'scv-read') {
    return toolCall('sentia_read_file',
      { path: scvEvidenceFilePath(), offset: 0, limit: 20 }, 'call_sentia_read_file')
  }
  if (phase === 'grep') {
    return toolCall('sentia_grep', scenarioOf(body) === 'a6'
      ? { pattern: 'retry', root: scvReposRoot(), limit: 2 }
      : { pattern: 'retry', limit: 2 }, 'call_sentia_grep')
  }
  return toolCall('kbcli_search', { query: originalQuery(body) }, 'call_kbcli_search')
}

/** Scripted frames for one chat-completions request. */
export function scriptedChunks(body: StubBody): string[] {
  const model = body.model || 'stub-model'
  const id = 'chatcmpl-stub'
  const phase = phaseOf(body)
  if (phase === 'answer') {
    const text = answerText(body)
    const split = Math.min(24, text.length)
    return [
      chunk({ role: 'assistant', content: '' }, null, id, model),
      chunk({ content: text.slice(0, split) }, null, id, model),
      chunk({ content: text.slice(split) }, null, id, model),
      chunk({}, 'stop', id, model),
      DONE,
    ]
  }
  const calls = nextCall(body)
  return [
    chunk({ role: 'assistant', content: '' }, null, id, model),
    chunk({ tool_calls: calls }, null, id, model),
    chunk({}, 'tool_calls', id, model),
    DONE,
  ]
}

/** The agent's ChatModel may call completions without streaming: answer in JSON. */
export function scriptedJSON(body: StubBody) {
  const model = body.model || 'stub-model'
  const phase = phaseOf(body)
  const message = phase === 'answer'
    ? { role: 'assistant', content: answerText(body) }
    : { role: 'assistant', content: null, tool_calls: nextCall(body) }
  return {
    id: 'chatcmpl-stub-json',
    object: 'chat.completion',
    created: 1_700_000_000,
    model,
    choices: [{ index: 0, message, finish_reason: phase === 'answer' ? 'stop' : 'tool_calls' }],
    usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
  }
}

function handleCompletions(req: IncomingMessage, res: ServerResponse): void {
  const parts: Buffer[] = []
  req.on('data', (part: Buffer) => parts.push(part))
  req.on('end', () => {
    let body: StubBody = {}
    try {
      body = JSON.parse(Buffer.concat(parts).toString('utf8')) as StubBody
    } catch {
      res.writeHead(400, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ error: 'invalid JSON' }))
      return
    }
    recorded.push(body)
    if (body.stream === true) {
      res.writeHead(200, {
        'Content-Type': 'text/event-stream; charset=utf-8',
        'Cache-Control': 'no-cache',
        Connection: 'keep-alive',
      })
      for (const frame of scriptedChunks(body)) res.write(frame)
    } else {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify(scriptedJSON(body)))
      return
    }
    res.end()
  })
}

/** Start the standalone stub. Playwright owns its lifetime via webServer. */
export function startStubServer(port = 8401) {
  const server = createServer((req, res) => {
    if (req.url === '/health') {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ ok: true }))
      return
    }
    if (req.method === 'GET' && req.url === '/debug/requests') {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ requests: recordedRequests() }))
      return
    }
    if (req.method === 'POST' && req.url === '/debug/reset') {
      resetRequests()
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ ok: true }))
      return
    }
    if (req.method === 'POST' && req.url === '/v1/chat/completions') {
      handleCompletions(req, res)
      return
    }
    res.writeHead(404, { 'Content-Type': 'application/json' })
    res.end(JSON.stringify({ error: 'not found' }))
  })
  server.listen(port, '127.0.0.1', () => {
    console.log(`openai-sse stub listening on http://127.0.0.1:${port}`)
  })
  return server
}

if (process.argv.includes('--serve')) {
  const portArg = process.argv.find((a) => a.startsWith('--port='))
  startStubServer(portArg ? Number(portArg.slice('--port='.length)) : 8401)
}
