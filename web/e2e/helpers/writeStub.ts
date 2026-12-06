// Minimal OpenAI-compatible stub for the chat write-boundary P0 test.
//
// The shared openaiSSE stub only scripts read tools (kbcli_search / sentia_grep /
// sentia_read_file / sentia_plan_workflow_run); it cannot emit sentia_request_write,
// so it cannot drive the HITL confirmation card. This stub is the smallest
// addition that does: on the first model call of a turn it requests one write,
// and on the follow-up (after the tool result) it ends the turn with a fixed
// answer. Engine condense/translation prompts are answered with plain text so
// kbcli preparation still works while the endpoint is repointed here.
import { createServer, type Server } from 'node:http'

interface StubMessage {
  role: string
  content?: unknown
  tool_calls?: unknown
  tool_call_id?: string
}

interface StubBody {
  model?: string
  messages?: StubMessage[]
  stream?: boolean
}

export interface WriteStubHandle {
  /** OpenAI-compatible base URL (no trailing slash). */
  base: string
  /** Restore the endpoint when the test finishes. */
  close: () => Promise<void>
}

const CONFIRM_TOOL = 'sentia_request_write'
const TOOL_CALL_ID = 'call_e2e_write_boundary'
const FINAL_ANSWER = 'Write stub turn complete.'
// The agent resumes a confirmation with a human message of this exact shape.
const DECISION_RE = /The user (approved|rejected) the pending operations\b/i

function textOf(m: StubMessage): string {
  return typeof m.content === 'string' ? m.content : JSON.stringify(m.content || '')
}

function systemOf(body: StubBody): string {
  const sys = (body.messages || []).find((m) => m.role === 'system')
  return sys ? textOf(sys) : ''
}

function isEnginePrompt(body: StubBody): boolean {
  const sys = systemOf(body)
  return (
    sys.includes('Judge whether the current question can stand alone') ||
    sys.includes('判断「当前问题」脱离对话历史后是否仍能独立用于知识库检索') ||
    sys.includes('Translate the retrieval query into English.')
  )
}

function hasToolResult(body: StubBody): boolean {
  for (const m of body.messages || []) {
    if (m.role === 'tool' || m.tool_call_id) return true
    for (const call of (m.tool_calls || []) as { function?: { name?: string } }[]) {
      if (call.function?.name === CONFIRM_TOOL) return true
    }
  }
  return false
}

// The agent can issue the same model request more than once while a tool node
// settles. A write stub that replies with a tool call on every request turns
// one user action into two pending operations. Key each turn by its unique
// e2e marker + phase so the stub asks for the write exactly once per turn.
function turnKey(body: StubBody): string {
  const text = (body.messages || []).filter((m) => m.role === 'user').map(textOf).join('\n')
  const marker = text.match(/e2e-wb-\d+-\d+/)?.[0] || text
  const phase = text.match(/\b(deny|approve|ops) turn\b/)?.[1] || ''
  return `${marker}|${phase}`
}

// A resumed approval/rejection seeds the follow-up as a user message, not a
// tool result. Recognize it here so the stub ends the turn instead of asking
// for the same write a second time.
function hasDecision(body: StubBody): boolean {
  return (body.messages || []).some((m) => m.role === 'user' && DECISION_RE.test(textOf(m)))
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

function frames(body: StubBody, answer: string, toolCall: { name: string; arguments: string } | null): string[] {
  const id = 'chatcmpl-e2e-write-stub'
  const model = body.model || 'e2e-write-stub'
  if (!toolCall) {
    const split = Math.min(12, answer.length)
    return [
      chunk({ role: 'assistant', content: '' }, null, id, model),
      chunk({ content: answer.slice(0, split) }, null, id, model),
      chunk({ content: answer.slice(split) }, null, id, model),
      chunk({}, 'stop', id, model),
      'data: [DONE]\n\n',
    ]
  }
  const calls = [
    { index: 0, id: TOOL_CALL_ID, type: 'function', function: { name: toolCall.name, arguments: toolCall.arguments } },
  ]
  return [
    chunk({ role: 'assistant', content: '' }, null, id, model),
    chunk({ tool_calls: calls }, null, id, model),
    chunk({}, 'tool_calls', id, model),
    'data: [DONE]\n\n',
  ]
}

function jsonResponse(body: StubBody, answer: string, toolCall: { name: string; arguments: string } | null) {
  const message = toolCall
    ? {
        role: 'assistant',
        content: null,
        tool_calls: [
          { id: TOOL_CALL_ID, type: 'function', function: { name: toolCall.name, arguments: toolCall.arguments } },
        ],
      }
    : { role: 'assistant', content: answer }
  return {
    id: 'chatcmpl-e2e-write-stub-json',
    object: 'chat.completion',
    created: 1_700_000_000,
    model: body.model || 'e2e-write-stub',
    choices: [{ index: 0, message, finish_reason: toolCall ? 'tool_calls' : 'stop' }],
    usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
  }
}

/** Start a stub that requests exactly the supplied write operation per turn. */
export function startWriteStub(operation: string, args: Record<string, unknown>): Promise<WriteStubHandle> {
  const requested = new Set<string>()
  const server: Server = createServer((req, res) => {
    const parts: Buffer[] = []
    req.on('data', (p: Buffer) => parts.push(p))
    req.on('end', () => {
      let body: StubBody = {}
      try {
        body = JSON.parse(Buffer.concat(parts).toString('utf8')) as StubBody
      } catch {
        res.writeHead(400, { 'Content-Type': 'application/json' })
        res.end(JSON.stringify({ error: 'invalid JSON' }))
        return
      }
      // Engine prompts need a plain string; a decision follow-up needs the
      // final answer. Neither may request the write again.
      const enginePrompt = isEnginePrompt(body)
      const answer = enginePrompt ? originalQuery(body) : FINAL_ANSWER
      const key = turnKey(body)
      const askForWrite = !enginePrompt && !hasDecision(body) && !hasToolResult(body) && !requested.has(key)
      if (askForWrite) requested.add(key)
      const toolCall = askForWrite
        ? { name: CONFIRM_TOOL, arguments: JSON.stringify({ operation, args }) }
        : null
      if (body.stream === true) {
        res.writeHead(200, {
          'Content-Type': 'text/event-stream; charset=utf-8',
          'Cache-Control': 'no-cache',
          Connection: 'keep-alive',
        })
        for (const frame of frames(body, answer, toolCall)) res.write(frame)
        res.end()
        return
      }
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify(jsonResponse(body, answer, toolCall)))
    })
  })
  return new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const address = server.address()
      if (!address || typeof address === 'string') {
        reject(new Error('write stub failed to bind an ephemeral port'))
        return
      }
      const base = `http://127.0.0.1:${address.port}/v1`
      resolve({
        base,
        close: () => new Promise<void>((done) => server.close(() => done())),
      })
    })
  })
}

function originalQuery(body: StubBody): string {
  const texts = (body.messages || []).filter((m) => m.role === 'user').map(textOf)
  return texts[texts.length - 1] || 'write boundary'
}
