// S4.7 — scripted OpenAI-compatible SSE stub for the chat-kb e2e instance.
// Routed by the prompt/tool history, not by a fixed call counter: the agent may
// ask kbcli_search, verify with sentia_grep, then answer with seeded [1]/[2].
// Run with `node --experimental-strip-types ... --serve`; it has no build step.
import { createServer } from 'node:http'
import type { IncomingMessage, ServerResponse } from 'node:http'

export const SEEDED_EVIDENCE = [
  { number: 1, kb: 'docs', path: '/kb/retry.md', lines: '10-20', title: 'Retry policy' },
  { number: 2, kb: 'base-1', path: '/kb/retry.md', lines: '34-40', title: 'Retry limits' },
]

interface StubBody {
  model?: string
  messages?: { role: string; content?: unknown; tool_calls?: unknown }[]
  stream?: boolean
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

function toolCall(name: string, args: Record<string, unknown>, id: string) {
  return [{ index: 0, id, type: 'function', function: { name, arguments: JSON.stringify(args) } }]
}

type Phase = 'search' | 'grep' | 'answer'

/** The phase is derived from the tool history, never from a global counter. */
export function phaseOf(body: StubBody): Phase {
  // Tool names also appear in the system prompt's tool manifest, so the phase
  // is keyed on the call ids this stub emitted (they come back as tool_call_id).
  const history = JSON.stringify(body.messages || [])
  if (history.includes('call_sentia_grep')) return 'answer'
  if (history.includes('call_kbcli_search')) return 'grep'
  return 'search'
}

/** Scripted frames for one chat-completions request. */
export function scriptedChunks(body: StubBody): string[] {
  const model = body.model || 'stub-model'
  const id = 'chatcmpl-stub'
  const phase = phaseOf(body)
  if (phase === 'answer') {
    return [
      chunk({ role: 'assistant', content: '' }, null, id, model),
      chunk({ content: ANSWER.slice(0, 24) }, null, id, model),
      chunk({ content: ANSWER.slice(24) }, null, id, model),
      chunk({}, 'stop', id, model),
      DONE,
    ]
  }
  const calls = phase === 'grep'
    ? toolCall('sentia_grep', { pattern: 'retry', limit: 2 }, 'call_sentia_grep')
    : toolCall('kbcli_search', { query: 'retry policy' }, 'call_kbcli_search')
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
    ? { role: 'assistant', content: ANSWER }
    : {
        role: 'assistant',
        content: null,
        tool_calls: phase === 'grep'
          ? toolCall('sentia_grep', { pattern: 'retry', limit: 2 }, 'call_sentia_grep')
          : toolCall('kbcli_search', { query: 'retry policy' }, 'call_kbcli_search'),
      }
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
