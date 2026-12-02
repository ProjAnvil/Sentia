<template>
  <!-- Retrieval drawer (chat-daisyui-redesign §4): daisyUI 5's drawer-open class still
       rides the .drawer-toggle sibling (its visibility rules nest under `&~.drawer-side`),
       so the checkbox stays — bound to the same ref as the class. No transition tuning. -->
  <div class="drawer drawer-end h-[calc(100vh-120px)]" :class="{ 'drawer-open': drawerOpen }">
    <input
      type="checkbox"
      class="drawer-toggle"
      :checked="drawerOpen"
      :aria-label="t('chat.retrievalTitle')"
      @change="drawerOpen = ($event.target as HTMLInputElement).checked"
    />
    <div class="drawer-content grid grid-cols-12 gap-4 h-full min-h-0">
      <!-- Session list (UIUX-J mobile: <lg the sidebar collapses — the select below switches) -->
      <div class="col-span-3 card bg-base-100 shadow-sm hidden lg:flex flex-col min-h-0">
        <div class="p-3 border-b border-base-300 flex gap-1">
          <button class="btn btn-primary btn-sm flex-1" @click="newSession">{{ t('chat.newSession') }}</button>
          <button
            class="btn btn-ghost btn-sm btn-square"
            :aria-label="t('chat.policyTitle')"
            :title="t('chat.policyTitle')"
            data-testid="chat-policy-btn"
            @click="policyOpen = true"
          >🛡</button>
        </div>
        <ul class="flex-1 overflow-y-auto menu w-full p-2 gap-1" :aria-label="t('chat.sessionSelect')">
          <!-- B7: local optimistic placeholder (not sent means not stored; discarded on refresh) -->
          <li v-if="placeholderActive">
            <div class="italic text-base-content/50 font-medium cursor-default" :title="t('chat.placeholderHint')">
              {{ t('chat.placeholderTitle') }}
            </div>
          </li>
          <li v-for="s in sessions" :key="s.id">
            <div
              role="button"
              tabindex="0"
              :class="{ 'menu-active': s.id === currentSession }"
              @click="openSession(s.id)"
              @keydown.enter.prevent="openSession(s.id)"
            >{{ s.title || t('chat.sessionTitle', { id: s.id }) }}</div>
          </li>
        </ul>
      </div>

      <!-- Chat main area -->
      <div class="col-span-12 lg:col-span-9 card bg-base-100 shadow-sm flex flex-col min-h-0">
        <!-- UIUX-J mobile: <lg session switching rides this select (same openSession handler
             as the list; options = every stored session; the placeholder session has no row) -->
        <div class="lg:hidden p-3 border-b border-base-300">
          <select
            v-model.number="currentSession"
            class="select select-bordered select-sm w-full"
            :aria-label="t('chat.sessionSelect')"
            @change="openSession(currentSession)"
          >
            <option v-for="s in sessions" :key="s.id" :value="s.id">{{ s.title || t('chat.sessionTitle', { id: s.id }) }}</option>
          </select>
        </div>
        <!-- B7: opening-session loading skeleton (3 bubble-shaped gray blocks) / failure ErrorState (compact) -->
        <div v-if="opening" class="flex-1 overflow-y-auto p-4 space-y-4" role="status" :aria-label="t('chat.loadingAria')">
          <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-10 w-3/5"></div></div>
          <div class="chat chat-end"><div class="chat-bubble bg-base-200 skeleton h-8 w-2/5"></div></div>
          <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-12 w-2/3"></div></div>
        </div>
        <div v-else-if="openError" class="flex-1 flex items-center justify-center p-4">
          <div role="alert" class="alert alert-error text-sm max-w-md py-3">
            <span>{{ t('chat.loadFailed', { msg: openError }) }}</span>
            <div><button class="btn btn-xs btn-outline" @click="openSession(currentSession || sessions[0]?.id)">{{ t('chat.retry') }}</button></div>
          </div>
        </div>

        <div
          v-else
          ref="msgBox"
          class="flex-1 overflow-y-auto p-4 space-y-4 relative"
          role="log"
          aria-live="polite"
          :aria-label="streaming ? t('chat.streamingAria') : undefined"
          @scroll="onScroll"
        >
          <div v-for="(m, i) in messages" :key="i" class="chat" :class="m.role === 'user' ? 'chat-end' : 'chat-start'">
            <template v-if="m.role === 'assistant'">
              <!-- agent tool timeline (UIUX §1): lives above the bubble, collapses after the turn -->
              <ToolTimeline v-if="m.events?.length" :events="m.events" :live="m.pending" class="w-full max-w-[80%] mb-1" />
              <!-- pending: prep runs before the first delta — dots hold the slot (§3.3) -->
              <div v-if="m.pending && !m.events?.length" class="chat-bubble bg-base-200 text-base-content">
                <span class="loading loading-dots loading-sm"></span>
              </div>
              <div
                v-else-if="m.content"
                class="chat-bubble max-w-[80%] md-body"
                :class="{ 'opacity-70': m.failed || m.stopped }"
                v-html="renderMarkdown(m.content)"
              ></div>
              <!-- HITL confirmation card (UIUX §2): inline, never a modal -->
              <ConfirmCard
                v-if="m.confirm"
                :confirmation="m.confirm"
                :state="m.confirmState"
                @decision="(d) => onConfirmDecision(m, d)"
              />
              <!-- result / permission / plan cards from tool results (UIUX §3/§4);
                   permission cards carry the notify-holder action (leftover #3) -->
              <Cards
                v-for="(card, j) in cardsOf(m)"
                :key="j"
                :card="card"
                class="chat-start-item"
                @notify="(uid, name) => onNotifyHolder(m, card, uid, name)"
              />
              <!-- citation badge: the retrieval drawer entry point (kept off failed/empty bubbles) -->
              <button
                v-if="m.citations?.length"
                class="btn btn-xs btn-ghost gap-1 mt-0.5 text-primary"
                :data-testid="`chat-cite-badge-${i}`"
                @click="openDrawer('citations')"
              >
                <span class="badge badge-xs badge-ghost">{{ t('chat.citationCount', { n: m.citations.length }) }}</span>
              </button>
              <!-- kbcli stale marker (S4.6): the engine owns the judgement; the host only
                   shows the build time from tool_end.card.indexes under the answer -->
              <div v-if="m.stale" class="text-xs text-warning mt-0.5" data-testid="chat-kb-stale">
                {{ t('chat.kb.staleMarker', { time: m.stale.built_at }) }}
              </div>
              <!-- stopped marker: partial answer kept (§3.4), no error toast semantics -->
              <div v-if="m.stopped" class="text-xs text-base-content/50 mt-0.5">{{ t('chat.stopped') }}</div>
              <!-- send failure / stream interruption → inline recovery at the bubble position -->
              <div v-if="m.failed" class="mt-1 flex items-center gap-2">
                <span class="text-xs text-error">{{ t('chat.interrupted') }}</span>
                <button class="btn btn-xs" @click="resend(m.content || lastUserQuestion)">{{ t('chat.resend') }}</button>
              </div>
            </template>
            <template v-else>
              <div class="chat-bubble chat-bubble-primary max-w-[80%] whitespace-pre-wrap text-sm">{{ m.content }}</div>
              <div v-if="m.attachments?.length" class="flex flex-wrap gap-1 justify-end mt-0.5">
                <span v-for="a in m.attachments" :key="a.id" class="badge badge-sm badge-ghost gap-1">📎 {{ a.name }}</span>
              </div>
            </template>
          </div>
          <!-- stick-to-bottom released: jump back to latest (§3.5) -->
          <button
            v-if="detached"
            class="btn btn-circle btn-sm absolute right-4 bottom-2 shadow"
            data-testid="chat-jump-bottom"
            :aria-label="t('chat.jumpBottom')"
            @click="scrollToBottom(true)"
          >↓</button>
        </div>
        <div class="p-3 border-t border-base-300">
          <div v-if="pendingAttachments.length" class="flex flex-wrap gap-1 mb-2">
            <span v-for="a in pendingAttachments" :key="a.id" class="badge badge-sm gap-1" data-testid="chat-attach-chip">
              📎 {{ a.name }}
              <button class="btn btn-ghost btn-xs" :aria-label="t('chat.attachRemove')" @click="pendingAttachments = pendingAttachments.filter((x) => x.id !== a.id)">✕</button>
            </span>
          </div>
          <div class="flex gap-2 items-end">
            <button
              class="btn btn-ghost btn-square btn-sm"
              :aria-label="t('chat.attach')"
              :disabled="!canChat || uploading"
              data-testid="chat-attach-btn"
              @click="(fileInput as HTMLInputElement)?.click()"
            >
              <span v-if="uploading" class="loading loading-spinner loading-xs"></span>
              <span v-else>📎</span>
            </button>
            <input ref="fileInput" type="file" class="hidden" accept=".pdf,.docx,.xlsx,.txt,.md" @change="onAttach" />
            <textarea
              v-model="question"
              class="textarea textarea-bordered flex-1"
              rows="2"
              :placeholder="t('chat.askPh')"
              :disabled="!canChat"
              @keydown.enter.exact.prevent="onEnterKey"
            ></textarea>
            <div class="flex flex-col gap-1">
              <DeniedButton
                class="btn btn-primary"
                :denied="!canChat"
                :denied-reason="deniedText"
                :disabled="streaming"
                @click="send()"
              >
                <span v-if="streaming && !assistantLive" class="loading loading-spinner loading-sm"></span>{{ t('chat.send') }}
              </DeniedButton>
              <button
                v-if="streaming"
                class="btn btn-outline btn-error btn-sm"
                data-testid="chat-stop-btn"
                @click="stream.stop()"
              >{{ t('chat.stop') }}</button>
            </div>
          </div>
          <p class="text-xs text-base-content/50 mt-2">{{ t('chat.footnote') }}</p>
        </div>
      </div>
    </div>

    <!-- Agent permission config (spec §12): right-side sub-page, no modal -->
    <AgentPolicyPanel :open="policyOpen" @close="policyOpen = false" />

    <!-- drawer-side: retrieval & memory (z-30 stays under the global nav drawer's z-40) -->
    <div class="drawer-side z-30" data-testid="chat-retrieval-drawer">
      <div class="drawer-overlay" @click="drawerOpen = false"></div>
      <div class="menu w-80 lg:w-96 min-h-full bg-base-200 p-0" role="complementary" :aria-label="t('chat.retrievalTitle')">
        <div class="flex items-center justify-between px-3 py-2 border-b border-base-300">
          <span class="font-semibold text-sm">{{ t('chat.retrievalTitle') }}</span>
          <button class="btn btn-ghost btn-xs btn-square" :aria-label="t('common.close')" @click="drawerOpen = false">✕</button>
        </div>
        <div role="tablist" class="tabs tabs-bordered w-full">
          <button
            role="tab"
            class="tab"
            :class="{ 'tab-active': drawerTab === 'citations' }"
            :aria-selected="drawerTab === 'citations'"
            @click="drawerTab = 'citations'"
          >{{ t('chat.tabCitations') }} <span v-if="liveCitations.length" class="badge badge-xs badge-ghost ml-1">{{ liveCitations.length }}</span></button>
          <button
            role="tab"
            class="tab"
            :class="{ 'tab-active': drawerTab === 'impacts' }"
            :aria-selected="drawerTab === 'impacts'"
            @click="drawerTab = 'impacts'"
          >{{ t('chat.tabImpacts') }} <span v-if="liveImpacts.length" class="badge badge-xs badge-ghost ml-1">{{ liveImpacts.length }}</span></button>
          <button
            role="tab"
            class="tab"
            :class="{ 'tab-active': drawerTab === 'memory' }"
            :aria-selected="drawerTab === 'memory'"
            @click="drawerTab = 'memory'"
          >{{ t('chat.tabMemory') }}</button>
        </div>

        <!-- ① citations -->
        <div v-if="drawerTab === 'citations'" class="p-2 space-y-2 overflow-y-auto">
          <p v-if="citationsLoading" class="text-sm text-base-content/60 flex items-center gap-2 py-4 justify-center">
            <span class="loading loading-dots loading-sm"></span>{{ t('chat.citationsLoading') }}
          </p>
          <p v-else-if="!liveCitations.length" class="text-sm text-base-content/50 py-4 text-center">{{ t('chat.citationsEmpty') }}</p>
          <details
            v-for="(c, j) in liveCitations"
            :key="citationKey(c)"
            class="collapse collapse-arrow border border-base-300 bg-base-100"
            data-testid="citation-item"
          >
            <summary class="collapse-title text-sm font-medium py-2 min-h-0">
              <span class="font-mono text-xs text-base-content/50">[{{ c.number ?? j + 1 }}]</span> {{ c.title || c.path }}
              <span class="badge badge-outline badge-xs ml-1">{{ c.entity_type || c.kb }}</span>
            </summary>
            <div v-if="isKBCitation(c)" class="collapse-content text-xs space-y-1">
              <p data-testid="chat-kb-evidence">
                <span class="opacity-60">{{ t('chat.kb.evidenceKb') }}：</span><span class="font-mono">{{ c.kb }}</span>
              </p>
              <p>
                <span class="opacity-60">{{ t('chat.kb.evidencePath') }}：</span><span class="font-mono break-all">{{ c.path }}</span>
              </p>
              <p v-if="lineRange(c)">{{ t('chat.kb.evidenceLines', { from: lineRange(c).from, to: lineRange(c).to }) }}</p>
              <p class="whitespace-pre-wrap line-clamp-6 text-base-content/70">{{ c.excerpt }}</p>
              <button class="btn btn-ghost btn-xs mt-1 text-primary" data-testid="chat-kb-evidence-open" @click="openEvidence(c)">
                {{ t('chat.kb.openSource') }}
              </button>
            </div>
            <div v-else class="collapse-content text-xs">
              <p class="whitespace-pre-wrap line-clamp-6 text-base-content/70">{{ c.excerpt }}</p>
              <button class="btn btn-ghost btn-xs mt-1 text-primary" @click="jump(c)">
                {{ t('chat.viewCitation') }} <span class="font-mono">{{ citeLabel(c) }}</span>
              </button>
            </div>
          </details>
        </div>

        <!-- ② impacts -->
        <div v-if="drawerTab === 'impacts'" class="p-2 overflow-y-auto">
          <p v-if="!liveImpacts.length" class="text-sm text-base-content/50 py-4 text-center">{{ t('chat.impactsEmpty') }}</p>
          <div
            v-for="(it, k) in liveImpacts"
            :key="k"
            role="button"
            tabindex="0"
            class="px-2 py-1.5 rounded-lg text-sm cursor-pointer hover:bg-base-300/50 flex items-center gap-2"
            data-testid="impact-item"
            :title="t('chat.impactHint', { type: it.type, id: it.id, depth: it.depth })"
            @click="jumpEntity(router, it.type, it.id, it.name)"
            @keydown.enter.prevent="jumpEntity(router, it.type, it.id, it.name)"
          >
            <span class="truncate">{{ it.name }}</span>
            <span class="badge badge-outline badge-xs">{{ it.type }}</span>
            <span class="badge badge-ghost badge-xs shrink-0">{{ it.depth }}</span>
          </div>
        </div>

        <!-- ③ memory -->
        <div v-if="drawerTab === 'memory'" class="p-3 space-y-3 overflow-y-auto">
          <div class="card bg-base-100 shadow-sm">
            <div class="card-body p-3">
              <h4 class="text-xs font-semibold text-base-content/60">{{ t('chat.memorySummaryTitle') }}</h4>
              <p v-if="sessionSummary" class="text-sm whitespace-pre-wrap" data-testid="memory-summary">{{ sessionSummary }}</p>
              <p v-else class="text-sm text-base-content/50">{{ t('chat.memoryEmpty') }}</p>
            </div>
          </div>
          <div>
            <h4 class="text-xs font-semibold text-base-content/60 mb-1">{{ t('chat.recentMessages') }}</h4>
            <ul class="space-y-1">
              <li v-for="(m, i) in recentMessages" :key="i" class="text-sm flex gap-2 items-start">
                <span class="badge badge-xs shrink-0" :class="m.role === 'user' ? 'badge-primary' : 'badge-ghost'">{{ m.role }}</span>
                <span class="line-clamp-2 text-base-content/70">{{ m.content }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// Chat (/chat): daisyUI-componentized rewrite (chat-daisyui-redesign spec 2026-11-19) —
// menu session list, chat-bubble stream with pending dots and markdown, stop control,
// sticky-bottom scrolling, and the retrieval & memory drawer (citations / impacts / memory).
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { jumpEntity } from '../ui/jump'
import { cachedEntityKeyOf } from '../ui/entityKeys'
import { renderMarkdown } from '../ui/markdown'
import { useMermaidIn } from '../ui/useMermaid'
import { useChatStream, staleIndexOf, mergeCitations, citationKey, type StreamCitation, type ToolEvent } from '../ui/useChatStream'
import ToolTimeline from '../ui/chat/ToolTimeline.vue'
import ConfirmCard from '../ui/chat/ConfirmCard.vue'
import Cards from '../ui/chat/Cards.vue'
import AgentPolicyPanel from '../ui/chat/AgentPolicyPanel.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canChat = computed(() => auth.can('chat:use'))
const deniedText = rbacDeniedText(['chat:use'])

const sessions = ref<any[]>([])
const policyOpen = ref(false)
const messages = ref<any[]>([])
const currentSession = ref<number>(0)
const question = ref('')
const msgBox = ref<HTMLElement>()
// Mermaid fences in assistant bubbles (2026-11-20): the scroll box doubles as the
// render root. The source keys on message content lengths so streaming deltas
// (in-place `content +=`) re-run too — intermediate fence states simply fail parse
// and keep their text until the final delta lands (renderMermaidIn retries fresh nodes).
useMermaidIn(msgBox, () => messages.value.map((m) => m.content?.length ?? 0).join(','))

// B7: openSession loading/error states + placeholder session
const opening = ref(false)
const openError = ref('')
// Placeholder session validity period (currentSession=0 and no message stored yet)
const placeholderActive = computed(() => currentSession.value === 0)
// For resending: the latest user message
const lastUserQuestion = ref('')

// ---------- retrieval drawer (§4) ----------
const drawerOpen = ref(false)
const drawerTab = ref<'citations' | 'impacts' | 'memory'>('citations')
const liveCitations = ref<StreamCitation[]>([])
const liveImpacts = ref<any[]>([])
const citationsLoading = ref(false)
// Opening state resets per round; not persisted across visits (§4.3 — no ghost panel).
function openDrawer(tab: 'citations' | 'impacts' | 'memory') {
  drawerTab.value = tab
  drawerOpen.value = true
}
const sessionSummary = computed(() => sessions.value.find((s) => s.id === currentSession.value)?.summary || '')
const recentMessages = computed(() => messages.value.filter((m) => m.content).slice(-6))

// ---------- SSE stream (§3) ----------
const stream = useChatStream()
const streaming = stream.streaming
// assistantLive: the answer bubble already carries text — swaps the send-button spinner state
const assistantLive = ref(false)
let assistant: any = null

// sticky-bottom scrolling (§3.5): auto-follow only while the user sits within 48px of the bottom
const detached = ref(false)
function onScroll() {
  const el = msgBox.value
  if (!el) return
  detached.value = el.scrollHeight - el.scrollTop - el.clientHeight > 48
}
function scrollToBottom(force = false) {
  nextTick(() => {
    if (!msgBox.value) return
    if (force || !detached.value) msgBox.value.scrollTop = msgBox.value.scrollHeight
  })
}

async function loadSessions() {
  const { data } = await api.get('/chat/sessions')
  sessions.value = data
}
function newSession() {
  stream.stop() // leaving the placeholder mid-stream aborts cleanly (§3.4)
  messages.value = []
  currentSession.value = 0
  openError.value = ''
}
async function openSession(id: number) {
  if (!id) return
  stream.stop() // switching sessions mid-stream aborts — no cross-talk (§3.4)
  currentSession.value = id
  opening.value = true
  openError.value = ''
  liveCitations.value = []
  liveImpacts.value = []
  citationsLoading.value = false
  pendingAttachments.value = []
  try {
    const { data } = await api.get(`/chat/sessions/${id}/messages`, { _silent: true })
    messages.value = data.map((m: any) => {
      const msg: any = { role: m.role, content: m.content }
      // Replay the agent-tool event log (agent-tools spec 2026-11-21): the timeline,
      // cards, and a still-pending/decided confirmation restore from ChatMessage.Events.
      if (m.events) {
        try {
          const events: ToolEvent[] = JSON.parse(m.events)
          msg.events = events
          msg.stale = staleIndexOf(events)
          const req = [...events].reverse().find((e) => e.type === 'confirmation_request')
          const decided = [...events].reverse().find((e) => e.type === 'confirmation_decided')
          if (req?.confirmation) {
            msg.confirm = req.confirmation
            msg.confirmState = decided ? (decided.decision === 'approve' ? 'approved' : 'rejected') : 'pending'
          }
        } catch {
          msg.events = []
        }
      }
      return msg
    })
  } catch (e) {
    openError.value = errMsg(e)
  } finally {
    opening.value = false
    scrollToBottom(true)
  }
}

// Cards of one message: the card payloads of finished tool calls (result / permission / plan).
function cardsOf(m: any): Record<string, any>[] {
  return (m.events || []).filter((e: ToolEvent) => e.type === 'tool_end' && e.card).map((e: ToolEvent) => e.card)
}

// IME guard (PM-P0-4): while a Chinese/Japanese/Korean IME is composing, the
// Enter that confirms the candidate must not send the half-composed text —
// `keydown.enter.exact` fires for it too (keyCode 229 carries no modifier
// distinction). e.isComposing is the standard signal across Chromium/FF/Safari.
function onEnterKey(e: KeyboardEvent) {
  if (e.isComposing) return
  void send()
}

async function send(q0?: string) {
  if (!canChat.value) return
  const q = (q0 ?? question.value).trim()
  if ((!q && !pendingAttachments.value.length) || streaming.value) return
  // Attachment references ride the message text (the model learns the ids; tools
  // like sentia_start_workflow_run take attachment_id directly).
  const attachLines = pendingAttachments.value.map((a) => `[attachment id=${a.id} name=${a.name}]`).join('\n')
  const full = attachLines ? (q ? q + '\n' : '') + attachLines : q
  lastUserQuestion.value = full
  if (!q0) question.value = ''
  messages.value.push({ role: 'user', content: q || t('chat.attachOnly'), attachments: [...pendingAttachments.value] })
  pendingAttachments.value = []
  assistant = { role: 'assistant', content: '', pending: true, events: [] }
  messages.value.push(assistant)
  // streaming is owned by the composable (its own re-entry guard reads the same ref —
  // setting it here would make send() bail before the fetch ever fires).
  assistantLive.value = false
  citationsLoading.value = true
  liveCitations.value = []
  liveImpacts.value = []
  scrollToBottom(true)
  await stream.send(currentSession.value, full, turnHandlers(assistant))
  assistantLive.value = false
}

// turnHandlers: the SSE callbacks of one assistant turn (ask or resume share them —
// a resume continues the same bubble: tool events append, deltas append).
function turnHandlers(target: any) {
  return {
    onSession(id: number) {
      currentSession.value = id
      loadSessions()
    },
    onDelta(text: string) {
      if (!target) return
      target.pending = false
      assistantLive.value = true
      target.content += text
      scrollToBottom()
    },
    onMeta(citations: StreamCitation[]) {
      // Prep hits and tool evidence ride separate citations events: merge them
      // so earlier rows survive later events.
      liveCitations.value = mergeCitations(liveCitations.value, citations)
      citationsLoading.value = false
    },
    onToolEvent(ev: ToolEvent) {
      if (!target) return
      target.pending = false
      target.events = [...(target.events || []), ev]
      target.stale = staleIndexOf(target.events)
      scrollToBottom()
    },
    onConfirm(payload: any) {
      if (!target) return
      target.confirm = payload
      target.confirmState = 'pending'
      scrollToBottom()
    },
    onDone(ans: any) {
      if (target) {
        target.pending = false
        // The badge counts the message's citations; dedupe them the same way as
        // the live drawer so both views agree after repeated citations events.
        target.citations = mergeCitations([], ans.citations || [])
        target.impacts = ans.impacts
        if (!target.content && ans.text) target.content = ans.text
      }
      if (ans.citations?.length) liveCitations.value = mergeCitations(liveCitations.value, ans.citations)
      liveImpacts.value = ans.impacts || []
      citationsLoading.value = false
      if (ans.degraded) toast(t('chat.degradedToast'), 'warning')
      loadSessions()
    },
    onError(e: Error) {
      // inline "answer interrupted [resend]" at the assistant bubble position, not just a toast
      if (target) {
        target.pending = false
        target.failed = true
        if (target.confirmState === 'executing') target.confirmState = 'pending'
      }
      citationsLoading.value = false
      toast(e.message || t('common.requestFailed'), 'error')
    },
    onAborted() {
      if (target) {
        target.pending = false
        target.stopped = true // partial text kept (§3.4)
      }
      citationsLoading.value = false
    },
  }
}

// onConfirmDecision answers a paused HITL confirmation through the same SSE surface
// (resume): the turn continues into the same bubble — the tool executes on approve.
async function onConfirmDecision(m: any, decision: 'approve' | 'reject') {
  if (!m?.confirm || streaming.value) return
  m.confirmState = 'executing'
  await stream.resume(currentSession.value, m.confirm.thread_id, decision, turnHandlers(m))
  if (m.confirmState === 'executing') m.confirmState = decision === 'approve' ? 'approved' : 'rejected'
}

// Notify one holder from a permission card (leftover #3): the click is the consent.
const notifiedHolders = ref<Record<string, boolean>>({})
async function onNotifyHolder(_msg: any, card: any, userId: number, name: string) {
  const key = `${card.action}:${userId}`
  if (notifiedHolders.value[key]) return
  try {
    await api.post('/chat/notify', {
      to_user_id: userId,
      action: card.action,
      project_key: card.project || '',
      message: t('chat.permNotifyMessage'),
    }, { _silent: true })
    notifiedHolders.value[key] = true
    toast(t('chat.permNotified', { name }), 'success')
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

// ---------- attachments (S2 flagship: PRD upload inside chat) ----------
const pendingAttachments = ref<{ id: number; name: string }[]>([])
const uploading = ref(false)
const fileInput = ref<HTMLInputElement>()

async function onAttach(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || uploading.value) return
  uploading.value = true
  try {
    const form = new FormData()
    form.append('file', file)
    form.append('session_id', String(currentSession.value || 0))
    const { data } = await api.post('/chat/attachments', form, { _silent: true })
    pendingAttachments.value.push({ id: data.id, name: data.name })
    toast(t('chat.attachDone', { n: data.chars }), 'success')
  } catch (e2) {
    toast(errMsg(e2), 'error', 'CHAT_ATTACHMENT_UNSUPPORTED')
  } finally {
    uploading.value = false
  }
}

// Resend: call send again with the original question (a new user+assistant round appends)
function resend(q: string) {
  if (!q) return
  messages.value = messages.value.filter((m) => !m.failed)
  send(q)
}

function jump(c: any) {
  jumpEntity(router, c.entity_type, c.entity_id, c.title)
}

// KB evidence (S4.6) rides the citations event as {number, kb, path, lines, ...}.
// It has no entity id to jump through jumpEntity, so the click target is the
// knowledge-base page narrowed to that KB and path.
const isKBCitation = (c: StreamCitation) => typeof c.kb === 'string' && !!c.kb
function lineRange(c: StreamCitation): { from: number; to: number } | null {
  const m = /^(\d+)(?:-(\d+))?$/.exec(String(c.lines || '').trim())
  if (!m) return null
  const from = Number(m[1])
  return { from, to: Number(m[2] || m[1]) }
}
function openEvidence(c: StreamCitation) {
  router.push({ path: '/knowledge-base', query: { kb: c.kb || '', path: c.path || '' } })
}
// Citation suffix: the entity's KEY when its id→key bridge is warmed (repo/testcase/pipeline
// lists, feature/project refs), the bare #id otherwise (cache-only — the citation row must
// not fire fetches; the click-through jumpEntity resolves keys on demand).
function citeLabel(c: any): string {
  return cachedEntityKeyOf(c.entity_type, c.entity_id) || `#${c.entity_id}`
}

const router = useRouter()
onMounted(() => {
  loadSessions()
  // Esc closes the drawer (§4.2); typing keys are left alone.
  window.addEventListener('keydown', onKeydown)
})
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && drawerOpen.value) drawerOpen.value = false
}
onBeforeUnmount(() => {
  stream.stop()
  window.removeEventListener('keydown', onKeydown)
})
</script>
