<template>
  <div class="grid grid-cols-12 gap-4 h-[calc(100vh-120px)]">
    <!-- Session list (UIUX-J mobile: <lg the sidebar collapses — the select below switches) -->
    <div class="col-span-3 card bg-base-100 shadow-sm hidden lg:flex flex-col min-h-0">
      <div class="p-3 border-b border-base-300">
        <button class="btn btn-primary btn-sm w-full" @click="newSession">{{ t('chat.newSession') }}</button>
      </div>
      <div class="flex-1 overflow-y-auto p-2 space-y-1">
        <!-- B7: local optimistic placeholder (not sent means not stored; discarded on refresh) -->
        <div
          v-if="placeholderActive"
          class="px-3 py-2 rounded-lg text-sm italic text-base-content/50 bg-primary/10 font-medium cursor-default"
          :title="t('chat.placeholderHint')"
        >
          {{ t('chat.placeholderTitle') }}
        </div>
        <div
          v-for="s in sessions"
          :key="s.id"
          role="button"
          tabindex="0"
          class="px-3 py-2 rounded-lg text-sm cursor-pointer hover:bg-base-200 focus-visible:bg-base-200"
          :class="{ 'bg-primary/10 font-medium': s.id === currentSession }"
          @click="openSession(s.id)"
          @keydown.enter.prevent="openSession(s.id)"
        >
          {{ s.title || t('chat.sessionTitle', { id: s.id }) }}
        </div>
      </div>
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

      <div v-else ref="msgBox" class="flex-1 overflow-y-auto p-4 space-y-4" role="log" aria-live="polite">
        <div v-for="(m, i) in messages" :key="i" class="chat" :class="m.role === 'user' ? 'chat-end' : 'chat-start'">
          <div
            v-if="m.content"
            class="chat-bubble max-w-[80%] whitespace-pre-wrap text-sm"
            :class="[m.role === 'user' ? 'chat-bubble-primary' : '', m.failed ? 'opacity-70' : '']"
          >{{ m.content }}</div>
          <div v-if="m.citations?.length" class="mt-1 space-y-0.5">
            <!-- Keyboard reachability (review #3): the session rows above already use the
                 role=button + Enter/Space pattern; citations get the same treatment. -->
            <div
              v-for="(c, j) in m.citations"
              :key="j"
              role="button"
              tabindex="0"
              class="text-xs text-primary cursor-pointer hover:underline"
              @click="jump(c)"
              @keydown.enter.prevent="jump(c)"
              @keydown.space.prevent="jump(c)"
            >[{{ Number(j) + 1 }}] {{ c.title }}（{{ c.entity_type }} {{ citeLabel(c) }}）</div>
          </div>
          <div v-if="m.impacts?.length" class="mt-1">
            <div class="text-xs text-base-content/50 mb-0.5">{{ t('chat.impactsTitle') }}</div>
            <div class="flex flex-wrap gap-1">
              <span
                v-for="(it, k) in m.impacts.slice(0, 12)"
                :key="k"
                role="button"
                tabindex="0"
                class="badge badge-xs badge-outline cursor-pointer"
                :title="t('chat.impactHint', { type: it.type, id: it.id, depth: it.depth })"
                @click="jumpEntity(router, it.type, it.id, it.name)"
                @keydown.enter.prevent="jumpEntity(router, it.type, it.id, it.name)"
                @keydown.space.prevent="jumpEntity(router, it.type, it.id, it.name)"
              >{{ it.name }}</span>
              <span v-if="m.impacts.length > 12" class="badge badge-xs">+{{ m.impacts.length - 12 }}</span>
            </div>
          </div>
          <!-- B7: send failure / stream interruption → inline recovery notice at the assistant bubble position -->
          <div v-if="m.failed" class="mt-1 flex items-center gap-2">
            <span class="text-xs text-error">{{ t('chat.interrupted') }}</span>
            <button class="btn btn-xs" @click="resend(m.content || lastUserQuestion)">{{ t('chat.resend') }}</button>
          </div>
        </div>
      </div>
      <div class="p-3 border-t border-base-300">
        <div class="flex gap-2 items-end">
          <textarea
            v-model="question"
            class="textarea textarea-bordered flex-1"
            rows="2"
            :placeholder="t('chat.askPh')"
            :disabled="!canChat"
            @keydown.enter.exact.prevent="onEnterKey"
          ></textarea>
          <DeniedButton
            class="btn btn-primary"
            :denied="!canChat"
            :denied-reason="deniedText"
            :disabled="streaming"
            @click="send()"
          >
            <span v-if="streaming" class="loading loading-spinner loading-sm"></span>{{ t('chat.send') }}
          </DeniedButton>
        </div>
        <p class="text-xs text-base-content/50 mt-2">{{ t('chat.footnote') }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { jumpEntity } from '../ui/jump'
import { cachedEntityKeyOf } from '../ui/entityKeys'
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
const streaming = ref(false)
const msgBox = ref<HTMLElement>()
const router = useRouter()

// B7: openSession loading/error states + placeholder session
const opening = ref(false)
const openError = ref('')
// Placeholder session validity period (currentSession=0 and no message stored yet)
const placeholderActive = computed(() => currentSession.value === 0)
// For resending: the latest user message
const lastUserQuestion = ref('')

async function loadSessions() {
  const { data } = await api.get('/chat/sessions')
  sessions.value = data
}
function newSession() {
  messages.value = []
  currentSession.value = 0
  openError.value = ''
}
async function openSession(id: number) {
  if (!id) return
  currentSession.value = id
  opening.value = true
  openError.value = ''
  try {
    const { data } = await api.get(`/chat/sessions/${id}/messages`, { _silent: true })
    // citations passthrough: if backend history carries citations, chips are shown the same way
    messages.value = data.map((m: any) => ({ role: m.role, content: m.content, citations: m.citations }))
  } catch (e) {
    openError.value = errMsg(e)
  } finally {
    opening.value = false
  }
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
  if (!q || streaming.value) return
  lastUserQuestion.value = q
  if (!q0) question.value = ''
  messages.value.push({ role: 'user', content: q })
  streaming.value = true
  scroll()
  try {
    const resp = await fetch('/api/chat', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${localStorage.getItem('sentia_token')}`,
      },
      body: JSON.stringify({ session_id: currentSession.value, message: q }),
    })
    if (!resp.ok || !resp.body) throw new Error(t('common.requestFailed'))
    const reader = resp.body.getReader()
    const decoder = new TextDecoder()
    let buf = ''
    let assistant: any = null
    let done: any = null
    while (true) {
      const { done: eof, value } = await reader.read()
      if (eof) break
      buf += decoder.decode(value, { stream: true })
      const events = buf.split('\n\n')
      buf = events.pop() || ''
      for (const ev of events) {
        const lines = ev.split('\n')
        const evName = lines[0]?.replace('event: ', '')
        const dataLine = lines.find((l) => l.startsWith('data: '))
        if (!dataLine) continue
        const payload = JSON.parse(dataLine.slice(6))
        if (evName === 'session') {
          currentSession.value = payload.session_id
          loadSessions()
        } else if (evName === 'delta') {
          if (!assistant) {
            assistant = { role: 'assistant', content: '' }
            messages.value.push(assistant)
          }
          assistant.content += payload.text
          scroll()
        } else if (evName === 'done') done = payload
        else if (evName === 'error') throw new Error(payload.error)
      }
    }
    if (done) {
      if (assistant) {
        assistant.citations = done.citations
        assistant.impacts = done.impacts
      }
      if (done.degraded) toast(t('chat.degradedToast'), 'warning')
    }
    loadSessions()
  } catch (e: any) {
    // B7: render an inline "answer interrupted [resend]" at the assistant bubble position, not just a toast
    messages.value.push({ role: 'assistant', content: '', failed: true })
    toast(e.message || t('common.requestFailed'), 'error')
  } finally {
    streaming.value = false
    scroll()
  }
}

// Resend: call send again with the original question (a new user+assistant round appends to the message area)
function resend(q: string) {
  if (!q) return
  messages.value = messages.value.filter((m) => !m.failed)
  send(q)
}

function jump(c: any) {
  jumpEntity(router, c.entity_type, c.entity_id, c.title)
}
// Citation suffix: the entity's KEY when its id→key bridge is warmed (repo/testcase/pipeline
// lists, feature/project refs), the bare #id otherwise (cache-only — the citation row must
// not fire fetches; the click-through jumpEntity resolves keys on demand).
function citeLabel(c: any): string {
  return cachedEntityKeyOf(c.entity_type, c.entity_id) || `#${c.entity_id}`
}
function scroll() {
  nextTick(() => {
    if (msgBox.value) msgBox.value.scrollTop = msgBox.value.scrollHeight
  })
}
onMounted(loadSessions)
</script>
