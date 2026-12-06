<template>
  <!-- Modern AI chat shell (2026-12): one semantic three-column grid.
       DOM order is left → main → right so screen readers meet the navigation and
       the conversation before the addressable right panel. No daisyUI drawer hack. -->
  <div class="chat-shell" data-testid="chat-shell" :data-panel="rightPanel">
    <!-- ① Left: sessions + the only policy entry point -->
    <aside class="chat-sidebar" :aria-label="t('chat.sessionSelect')">
      <div class="chat-sidebar-header">
        <button type="button" class="btn btn-primary btn-sm" @click="newSession">{{ t('chat.newSession') }}</button>
        <button
          type="button"
          class="btn btn-ghost btn-sm btn-square"
          :aria-label="t('chat.policyTitle')"
          :title="t('chat.policyTitle')"
          :aria-expanded="rightPanel === 'policy'"
          aria-controls="chat-right-panel"
          data-testid="chat-policy-btn"
          @click="openPolicy"
        ><Icon name="shield" :size="16" /><span class="sr-only">{{ t('chat.policyTitle') }}</span></button>
        <!-- <1024: the sidebar collapses into this top toolbar (same openSession handler) -->
        <select
          v-model.number="currentSession"
          class="select select-bordered select-sm chat-session-select"
          :aria-label="t('chat.sessionSelect')"
          @change="openSession(currentSession)"
        >
          <option v-for="s in sessions" :key="s.id" :value="s.id">{{ s.title || t('chat.sessionTitle', { id: s.id }) }}</option>
        </select>
      </div>
      <ul class="chat-session-list" :aria-label="t('chat.sessionSelect')">
        <!-- B7: local optimistic placeholder (not sent means not stored; discarded on refresh) -->
        <li v-if="placeholderActive">
          <div class="chat-fs-12 chat-muted italic font-medium cursor-default px-3 py-2" :title="t('chat.placeholderHint')">
            {{ t('chat.placeholderTitle') }}
          </div>
        </li>
        <li v-for="s in sessions" :key="s.id">
          <button
            type="button"
            class="chat-session-item"
            :aria-current="s.id === currentSession ? 'true' : undefined"
            @click="openSession(s.id)"
          >{{ s.title || t('chat.sessionTitle', { id: s.id }) }}</button>
        </li>
      </ul>
    </aside>

    <!-- ② Main: conversation + composer. Inert only while an overlay panel covers it. -->
    <main
      class="chat-main"
      :inert="overlayOpen || undefined"
      :aria-hidden="overlayOpen ? 'true' : undefined"
    >
      <div v-if="opening" class="flex-1 overflow-y-auto p-4 space-y-4" role="status" :aria-label="t('chat.loadingAria')">
        <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-10 w-3/5"></div></div>
        <div class="chat chat-end"><div class="chat-bubble bg-base-200 skeleton h-8 w-2/5"></div></div>
        <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-12 w-2/3"></div></div>
      </div>
      <div v-else-if="openError" class="flex-1 flex items-center justify-center p-4">
        <div role="alert" class="chat-fs-13 chat-error-bar max-w-md py-3">
          <span>{{ t('chat.loadFailed', { msg: openError }) }}</span>
          <button type="button" class="btn btn-xs btn-outline" @click="openSession(currentSession || sessions[0]?.id)">{{ t('chat.retry') }}</button>
        </div>
      </div>
      <div
        v-else
        ref="msgBox"
        class="chat-log flex-1 overflow-y-auto p-4 space-y-4 relative"
        role="log"
        aria-live="polite"
        :aria-label="streaming ? t('chat.streamingAria') : undefined"
        @scroll="onScroll"
      >
        <div v-if="!messages.length" class="chat-empty py-16 px-4">
          <p class="chat-fs-18 font-semibold">{{ t('chat.emptyTitle') }}</p>
          <p class="chat-fs-13 mt-1">{{ t('chat.emptyHint') }}</p>
        </div>
        <div v-for="(m, i) in messages" :key="i" class="chat" :class="m.role === 'user' ? 'chat-end' : 'chat-start'">
          <template v-if="m.role === 'assistant'">
            <!-- Tool usage lives at the TOP of the answer, before the prose. -->
            <ToolTimeline v-if="m.events?.length" :events="m.events" :live="m.pending" class="w-full max-w-[80%]" />
            <div v-if="m.pending && !m.events?.length" class="chat-bubble bg-base-200 text-base-content">
              <span class="loading loading-dots loading-sm" aria-hidden="true"></span>
              <span class="sr-only">{{ t('chat.streamingAria') }}</span>
            </div>
            <div
              v-else-if="m.content"
              class="chat-bubble md-body chat-assistant-bubble"
              :class="{ 'chat-opacity-70': m.failed || m.stopped }"
              v-html="renderChatMarkdown(m.content, isStreamingTail(i, m))"
              @click="onInlineCite"
            ></div>
            <ConfirmCard
              v-if="m.confirm"
              :confirmation="m.confirm"
              :state="m.confirmState"
              @decision="(d) => onConfirmDecision(m, d)"
            />
            <Cards
              v-for="(card, j) in cardsOf(m)"
              :key="j"
              :card="card"
              class="chat-start-item"
              @notify="(uid, name) => onNotifyHolder(m, card, uid, name)"
            />
            <button
              v-if="m.citations?.length"
              type="button"
              class="chat-link-btn mt-0.5"
              :data-testid="`chat-cite-badge-${i}`"
              @click="openCitation(firstCitationNumber(m))"
            >
              <Icon name="book-open" :size="13" />
              <span class="badge badge-xs badge-ghost">{{ t('chat.citationCount', { n: m.citations.length }) }}</span>
            </button>
            <div v-if="m.stale" class="chat-fs-12 chat-warning-text mt-0.5" data-testid="chat-kb-stale">
              {{ t('chat.kb.staleMarker', { time: m.stale.built_at }) }}
            </div>
            <div v-if="m.stopped" class="chat-fs-12 chat-muted mt-0.5">{{ t('chat.stopped') }}</div>
            <div v-if="m.failed" class="chat-error-bar mt-1 chat-fs-12">
              <span>{{ t('chat.interrupted') }}</span>
              <button type="button" class="btn btn-xs" @click="resend(m.content || lastUserQuestion)">{{ t('chat.resend') }}</button>
            </div>
          </template>
          <template v-else>
            <div class="chat-bubble chat-user-bubble max-w-[80%] whitespace-pre-wrap chat-fs-14">{{ m.content }}</div>
            <div v-if="m.attachments?.length" class="flex flex-wrap gap-1 justify-end mt-0.5">
              <span v-for="a in m.attachments" :key="a.id" class="badge badge-sm badge-ghost gap-1">
                <Icon name="paperclip" :size="12" />{{ a.name }}
              </span>
            </div>
          </template>
        </div>
        <!-- stick-to-bottom released: jump back to latest -->
        <button
          v-if="detached"
          type="button"
          class="chat-icon-btn chat-jump-bottom absolute right-4 bottom-2 shadow"
          data-testid="chat-jump-bottom"
          :aria-label="t('chat.jumpBottom')"
          :title="t('chat.jumpBottom')"
          @click="scrollToBottom(true)"
        ><Icon name="arrow-down" :size="16" /></button>
      </div>
      <div class="chat-composer">
        <div v-if="pendingAttachments.length" class="flex flex-wrap gap-1 mb-2">
          <span v-for="a in pendingAttachments" :key="a.id" class="badge badge-sm gap-1" data-testid="chat-attach-chip">
            <Icon name="paperclip" :size="12" />{{ a.name }}
            <button type="button" class="btn btn-ghost btn-xs" :aria-label="t('chat.attachRemove')" @click="pendingAttachments = pendingAttachments.filter((x) => x.id !== a.id)">
              <Icon name="x" :size="12" />
            </button>
          </span>
        </div>
        <div class="flex gap-2 items-end">
          <button
            type="button"
            class="btn btn-ghost btn-square btn-sm"
            :aria-label="t('chat.attach')"
            :title="t('chat.attach')"
            :disabled="!canChat || uploading"
            data-testid="chat-attach-btn"
            @click="(fileInput as HTMLInputElement)?.click()"
          >
            <span v-if="uploading" class="loading loading-spinner loading-xs" aria-hidden="true"></span>
            <Icon v-else name="paperclip" :size="16" />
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
              <span v-if="streaming && !assistantLive" class="loading loading-spinner loading-sm" aria-hidden="true"></span>{{ t('chat.send') }}
            </DeniedButton>
            <button
              v-if="streaming"
              type="button"
              class="btn btn-outline btn-error btn-sm"
              data-testid="chat-stop-btn"
              @click="stream.stop()"
            >{{ t('chat.stop') }}</button>
          </div>
        </div>
        <p class="chat-fs-12 chat-muted mt-2">{{ t('chat.footnote') }}</p>
      </div>
    </main>

    <!-- ③ Right: one addressable panel. Scrim is overlay-only (xl docks the panel). -->
    <div v-if="overlayOpen" class="chat-scrim" aria-hidden="true" @click="closePanel"></div>
    <ChatRightPanel
      :open="rightPanel !== 'none'"
      :title="panelTitle"
      :evidence-on="evidenceOn"
      :count="panelCount"
      @close="closePanel"
      @toggle-evidence="toggleEvidence"
    >
      <AgentPolicyPanel v-if="rightPanel === 'policy'" :open="true" @close="closePanel" />
      <div v-else-if="evidenceOn" data-testid="chat-evidence-ledger" class="flex-1 min-h-0 overflow-y-auto">
        <ChatCitationList
          :citations="allCitations"
          :loading="citationsLoading"
          :empty-text="t('chat.kb.evidenceEmpty')"
          :highlight="highlightedCitation"
          @open-source="openEvidence"
          @jump="jump"
        />
      </div>
      <div v-else class="chat-tabs-wrap">
        <div
          role="tablist"
          class="chat-tabs"
          :aria-label="t('chat.retrievalTitle')"
          @keydown.left.prevent="cycleTab(-1)"
          @keydown.right.prevent="cycleTab(1)"
        >
          <button
            v-for="tab in tabs"
            :key="tab.key"
            :id="`chat-tab-${tab.key}`"
            type="button"
            role="tab"
            class="chat-tab"
            :class="{ 'chat-tab-active': drawerTab === tab.key }"
            :aria-selected="drawerTab === tab.key"
            :aria-controls="`chat-tabpanel-${tab.key}`"
            :tabindex="drawerTab === tab.key ? 0 : -1"
            @click="drawerTab = tab.key"
          >{{ tab.label }}<span v-if="tab.count" class="badge badge-xs badge-ghost ml-1">{{ tab.count }}</span></button>
        </div>
        <div
          role="tabpanel"
          class="chat-tabpanel"
          :id="`chat-tabpanel-${drawerTab}`"
          :aria-labelledby="`chat-tab-${drawerTab}`"
        >
          <ChatCitationList
            v-if="drawerTab === 'citations'"
            :citations="allCitations"
            :loading="citationsLoading"
            :highlight="highlightedCitation"
            @open-source="openEvidence"
            @jump="jump"
          />
          <div v-else-if="drawerTab === 'impacts'" class="p-2 space-y-1">
            <p v-if="!allImpacts.length" class="chat-fs-13 chat-muted py-4 text-center">{{ t('chat.impactsEmpty') }}</p>
            <button
              v-for="(it, k) in allImpacts"
              :key="k"
              type="button"
              class="chat-impact-item"
              data-testid="impact-item"
              :title="t('chat.impactHint', { type: it.type, id: it.id, depth: it.depth })"
              @click="jumpEntity(router, it.type, it.id, it.name)"
            >
              <span class="truncate">{{ it.name }}</span>
              <span class="badge badge-outline badge-xs">{{ it.type }}</span>
              <span class="badge badge-ghost badge-xs shrink-0">{{ it.depth }}</span>
            </button>
          </div>
          <div v-else class="p-3 space-y-3">
            <div class="chat-memory-card">
              <h4 class="chat-fs-12 chat-muted font-semibold">{{ t('chat.memorySummaryTitle') }}</h4>
              <p v-if="sessionSummary" class="chat-fs-13 whitespace-pre-wrap" data-testid="memory-summary">{{ sessionSummary }}</p>
              <p v-else class="chat-fs-13 chat-muted">{{ t('chat.memoryEmpty') }}</p>
            </div>
            <div>
              <h4 class="chat-fs-12 chat-muted font-semibold mb-1">{{ t('chat.recentMessages') }}</h4>
              <ul class="space-y-1">
                <li v-for="(m, i) in recentMessages" :key="i" class="chat-fs-13 flex gap-2 items-start">
                  <span class="badge badge-xs shrink-0" :class="m.role === 'user' ? 'badge-primary' : 'badge-ghost'">{{ m.role }}</span>
                  <span class="line-clamp-2 chat-muted">{{ m.content }}</span>
                </li>
              </ul>
            </div>
          </div>
        </div>
      </div>
    </ChatRightPanel>
  </div>
</template>

<script setup lang="ts">
// Chat (/chat): modern AI-chat rewrite. The previous daisyUI drawer checkbox and
// the two independent policyOpen/drawerOpen flags are gone: rightPanel is the
// single source of truth for the one right-hand panel slot.
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { jumpEntity } from '../ui/jump'
import { renderMarkdown } from '../ui/markdown'
import { useMermaidIn } from '../ui/useMermaid'
import { useMediaQuery } from '../ui/useMediaQuery'
import Icon from '../ui/Icon.vue'
import { useChatStream, staleIndexOf, mergeCitations, citationKey, type StreamCitation, type ToolEvent } from '../ui/useChatStream'
import ToolTimeline from '../ui/chat/ToolTimeline.vue'
import ConfirmCard from '../ui/chat/ConfirmCard.vue'
import Cards from '../ui/chat/Cards.vue'
import AgentPolicyPanel from '../ui/chat/AgentPolicyPanel.vue'
import ChatRightPanel from '../ui/chat/ChatRightPanel.vue'
import ChatCitationList from '../ui/chat/ChatCitationList.vue'
import DeniedButton from '../ui/DeniedButton.vue'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

const { t } = useI18n()
const auth = useAuth()
const canChat = computed(() => auth.can('chat:use'))
const deniedText = rbacDeniedText(['chat:use'])

const sessions = ref<any[]>([])
const messages = ref<any[]>([])
const currentSession = ref<number>(0)
const question = ref('')
const msgBox = ref<HTMLElement>()
// Mermaid fences in assistant bubbles: the scroll box doubles as the render root.
useMermaidIn(msgBox, () => messages.value.map((m) => m.content?.length ?? 0).join(','))

// B7: openSession loading/error states + placeholder session
const opening = ref(false)
const openError = ref('')
const placeholderActive = computed(() => currentSession.value === 0)
const lastUserQuestion = ref('')

// ---------- single right panel state machine ----------
type RightPanel = 'none' | 'evidence' | 'policy'
const rightPanel = ref<RightPanel>('none')
const evidenceOn = ref(false)
const highlightedCitation = ref<number | null>(null)
const drawerTab = ref<'citations' | 'impacts' | 'memory'>('citations')
// At xl the panel is docked beside the conversation; below that it overlays it.
const isDesktop = useMediaQuery('(min-width: 1280px)', true)
const overlayOpen = computed(() => rightPanel.value !== 'none' && !isDesktop.value)

function resetRightPanel() {
  rightPanel.value = 'none'
  evidenceOn.value = false
  highlightedCitation.value = null
  drawerTab.value = 'citations'
}
function closePanel() {
  rightPanel.value = 'none'
  highlightedCitation.value = null
}
function openPolicy() {
  // One slot: opening policy always closes the evidence panel (and vice versa).
  rightPanel.value = rightPanel.value === 'policy' ? 'none' : 'policy'
  highlightedCitation.value = null
}
function toggleEvidence() {
  if (rightPanel.value === 'policy') {
    rightPanel.value = 'evidence'
    evidenceOn.value = true
  } else {
    evidenceOn.value = !evidenceOn.value
  }
  highlightedCitation.value = null
  drawerTab.value = 'citations'
}
function openCitation(n?: number) {
  rightPanel.value = 'evidence'
  evidenceOn.value = true
  highlightedCitation.value = n ?? null
  drawerTab.value = 'citations'
  if (n != null) {
    nextTick(() => {
      const row = document.querySelector<HTMLElement>(`[data-testid="chat-evidence-row-${n}"]`)
      if (row && typeof row.scrollIntoView === 'function') row.scrollIntoView({ block: 'nearest' })
    })
  }
}
const tabs = computed(() => [
  { key: 'citations' as const, label: t('chat.tabCitations'), count: allCitations.value.length },
  { key: 'impacts' as const, label: t('chat.tabImpacts'), count: allImpacts.value.length },
  { key: 'memory' as const, label: t('chat.tabMemory'), count: 0 },
])
function cycleTab(delta: number) {
  const order = ['citations', 'impacts', 'memory'] as const
  const at = order.indexOf(drawerTab.value)
  drawerTab.value = order[(at + delta + order.length) % order.length]
}
const panelTitle = computed(() =>
  rightPanel.value === 'policy'
    ? t('chat.policyTitle')
    : evidenceOn.value
      ? t('chat.kb.evidenceTitle')
      : t('chat.retrievalTitle'),
)
const panelCount = computed(() => {
  if (rightPanel.value === 'policy') return undefined
  return evidenceOn.value
    ? allCitations.value.length
    : drawerTab.value === 'impacts'
      ? allImpacts.value.length
      : drawerTab.value === 'citations'
        ? allCitations.value.length
        : undefined
})

// ---------- retrieval data (one merged source for both evidence states) ----------
const liveCitations = ref<StreamCitation[]>([])
const liveImpacts = ref<any[]>([])
const citationsLoading = ref(false)
// Merge live SSE rows with the citations stored on already-rendered messages:
// one identity per source, so flipping the toggle never renumbers or duplicates.
const allCitations = computed(() =>
  messages.value.reduce<StreamCitation[]>((acc, m) => mergeCitations(acc, m.citations || []), liveCitations.value),
)
const allImpacts = computed(() => {
  const out: any[] = []
  const seen = new Set<string>()
  for (const it of [...liveImpacts.value, ...messages.value.flatMap((m: any) => m.impacts || [])]) {
    const key = `${it.type}:${it.id}`
    if (seen.has(key)) continue
    seen.add(key)
    out.push(it)
  }
  return out
})
const sessionSummary = computed(() => sessions.value.find((s) => s.id === currentSession.value)?.summary || '')
const recentMessages = computed(() => messages.value.filter((m) => m.content).slice(-6))
function firstCitationNumber(m: any): number | undefined {
  const first = m.citations?.[0]
  if (!first) return undefined
  // The badge must point at the same ledger row the renderer draws: a citation
  // without an engine number inherits its merged position, not the message index.
  const at = allCitations.value.findIndex((c) => citationKey(c) === citationKey(first))
  return at < 0 ? undefined : (allCitations.value[at].number ?? at + 1)
}

// ---------- SSE stream ----------
const stream = useChatStream()
const streaming = stream.streaming
const assistantLive = ref(false)
let assistant: any = null

// sticky-bottom scrolling: auto-follow only while the user sits within 48px of the bottom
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
  stream.stop() // leaving the placeholder mid-stream aborts cleanly
  messages.value = []
  currentSession.value = 0
  openError.value = ''
  resetRightPanel()
}
async function openSession(id: number) {
  if (!id) return
  stream.stop() // switching sessions mid-stream aborts — no cross-talk
  currentSession.value = id
  opening.value = true
  openError.value = ''
  liveCitations.value = []
  liveImpacts.value = []
  citationsLoading.value = false
  pendingAttachments.value = []
  resetRightPanel()
  try {
    const { data } = await api.get(`/chat/sessions/${id}/messages`, { _silent: true })
    messages.value = data.map((m: any) => {
      const msg: any = { role: m.role, content: m.content }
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

function cardsOf(m: any): Record<string, any>[] {
  return (m.events || []).filter((e: ToolEvent) => e.type === 'tool_end' && e.card).map((e: ToolEvent) => e.card)
}

// ---------- inline [n] citations ----------
function renderChatMarkdown(src: string, streamingTail = false): string {
  let html = renderMarkdown(src || '')
  // renderMarkdown has already HTML-escaped the source and whitelisted its tags.
  // Park code/pre blocks so a literal [1] inside code stays code.
  const parked: string[] = []
  html = html.replace(/(<pre\b[^>]*>[\s\S]*?<\/pre>|<code\b[^>]*>[\s\S]*?<\/code>)/g, (block) => {
    parked.push(block)
    return `\x00P${parked.length - 1}\x00`
  })
  html = html.replace(/\[(\d{1,3})\]/g, (_, n: string) => {
    const label = t('chat.citeInlineLabel', { n }).replace(/"/g, '&quot;')
    return `<button type="button" class="chat-cite-inline" data-testid="chat-cite-inline-${n}" data-cite-n="${n}" aria-label="${label}">[${n}]</button>`
  })
  html = html.replace(/\x00P(\d+)\x00/g, (_, i: string) => parked[Number(i)])
  if (streamingTail) html += '<span class="chat-stream-cursor" aria-hidden="true"></span>'
  return html
}
function isStreamingTail(i: number, m: any): boolean {
  return streaming.value && i === messages.value.length - 1 && m.role === 'assistant' && !m.pending
}
function onInlineCite(e: Event) {
  const el = (e.target as HTMLElement)?.closest?.('[data-cite-n]')
  if (!el) return
  const n = Number(el.getAttribute('data-cite-n'))
  if (Number.isFinite(n)) openCitation(n)
}

function onEnterKey(e: KeyboardEvent) {
  if (e.isComposing) return
  void send()
}

async function send(q0?: string) {
  if (!canChat.value) return
  const q = (q0 ?? question.value).trim()
  if ((!q && !pendingAttachments.value.length) || streaming.value) return
  const attachLines = pendingAttachments.value.map((a) => `[attachment id=${a.id} name=${a.name}]`).join('\n')
  const full = attachLines ? (q ? q + '\n' : '') + attachLines : q
  lastUserQuestion.value = full
  if (!q0) question.value = ''
  messages.value.push({ role: 'user', content: q || t('chat.attachOnly'), attachments: [...pendingAttachments.value] })
  pendingAttachments.value = []
  assistant = { role: 'assistant', content: '', pending: true, events: [] }
  messages.value.push(assistant)
  assistantLive.value = false
  citationsLoading.value = true
  liveCitations.value = []
  liveImpacts.value = []
  scrollToBottom(true)
  await stream.send(currentSession.value, full, turnHandlers(assistant))
  assistantLive.value = false
}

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
        target.stopped = true // partial text kept
      }
      citationsLoading.value = false
    },
  }
}

async function onConfirmDecision(m: any, decision: 'approve' | 'reject') {
  if (!m?.confirm || streaming.value) return
  m.confirmState = 'executing'
  await stream.resume(currentSession.value, m.confirm.thread_id, decision, turnHandlers(m))
  if (m.confirmState === 'executing') m.confirmState = decision === 'approve' ? 'approved' : 'rejected'
}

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

// ---------- attachments ----------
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

function resend(q: string) {
  if (!q) return
  messages.value = messages.value.filter((m) => !m.failed)
  send(q)
}

function jump(c: any) {
  jumpEntity(router, c.entity_type, c.entity_id, c.title)
}
function openEvidence(c: StreamCitation) {
  router.push({ path: '/knowledge-base', query: { kb: c.kb || '', path: c.path || '' } })
}

const router = useRouter()
onMounted(() => {
  loadSessions()
  window.addEventListener('keydown', onKeydown)
})
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && rightPanel.value !== 'none') closePanel()
}
onBeforeUnmount(() => {
  stream.stop()
  window.removeEventListener('keydown', onKeydown)
})
</script>
