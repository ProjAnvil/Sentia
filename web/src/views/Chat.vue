<template>
  <div class="grid grid-cols-12 gap-4 h-[calc(100vh-120px)]">
    <!-- Session list -->
    <div class="col-span-3 card bg-base-100 shadow-sm flex flex-col min-h-0">
      <div class="p-3 border-b border-base-300">
        <button class="btn btn-primary btn-sm w-full" @click="newSession">新会话</button>
      </div>
      <div class="flex-1 overflow-y-auto p-2 space-y-1">
        <!-- B7: local optimistic placeholder (not sent means not stored; discarded on refresh) -->
        <div
          v-if="placeholderActive"
          class="px-3 py-2 rounded-lg text-sm italic text-base-content/50 bg-primary/10 font-medium cursor-default"
          title="首条消息发送后落库"
        >
          新会话（未发送）
        </div>
        <div
          v-for="s in sessions"
          :key="s.id"
          class="px-3 py-2 rounded-lg text-sm cursor-pointer hover:bg-base-200"
          :class="{ 'bg-primary/10 font-medium': s.id === currentSession }"
          @click="openSession(s.id)"
        >
          {{ s.title || `会话 #${s.id}` }}
        </div>
      </div>
    </div>

    <!-- Chat main area -->
    <div class="col-span-9 card bg-base-100 shadow-sm flex flex-col min-h-0">
      <!-- B7: opening-session loading skeleton (3 bubble-shaped gray blocks) / failure ErrorState (compact) -->
      <div v-if="opening" class="flex-1 overflow-y-auto p-4 space-y-4" role="status" aria-label="加载会话消息中">
        <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-10 w-3/5"></div></div>
        <div class="chat chat-end"><div class="chat-bubble bg-base-200 skeleton h-8 w-2/5"></div></div>
        <div class="chat chat-start"><div class="chat-bubble bg-base-200 skeleton h-12 w-2/3"></div></div>
      </div>
      <div v-else-if="openError" class="flex-1 flex items-center justify-center p-4">
        <div role="alert" class="alert alert-error text-sm max-w-md py-3">
          <span>会话消息加载失败：{{ openError }}</span>
          <div><button class="btn btn-xs btn-outline" @click="openSession(currentSession || sessions[0]?.id)">重试</button></div>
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
            <div
              v-for="(c, j) in m.citations"
              :key="j"
              class="text-xs text-primary cursor-pointer hover:underline"
              @click="jump(c)"
            >[{{ j + 1 }}] {{ c.title }}（{{ c.entity_type }}#{{ c.entity_id }}）</div>
          </div>
          <div v-if="m.impacts?.length" class="mt-1">
            <div class="text-xs text-base-content/50 mb-0.5">影响面（图遍历）：</div>
            <div class="flex flex-wrap gap-1">
              <span
                v-for="(it, k) in m.impacts.slice(0, 12)"
                :key="k"
                class="badge badge-xs badge-outline cursor-pointer"
                :title="`${it.type}#${it.id} · ${it.depth} 跳`"
                @click="jumpEntity(router, it.type, it.id, it.name)"
              >{{ it.name }}</span>
              <span v-if="m.impacts.length > 12" class="badge badge-xs">+{{ m.impacts.length - 12 }}</span>
            </div>
          </div>
          <!-- B7: send failure / stream interruption → inline recovery notice at the assistant bubble position -->
          <div v-if="m.failed" class="mt-1 flex items-center gap-2">
            <span class="text-xs text-error">回答中断</span>
            <button class="btn btn-xs" @click="resend(m.content || lastUserQuestion)">重发</button>
          </div>
        </div>
      </div>
      <div class="p-3 border-t border-base-300">
        <div class="flex gap-2 items-end">
          <textarea
            v-model="question"
            class="textarea textarea-bordered flex-1"
            rows="2"
            placeholder="问点什么，例如：余额查询功能的 spec 是什么？（Enter 发送，Shift+Enter 换行）"
            :disabled="!canChat"
            @keydown.enter.exact.prevent="send()"
          ></textarea>
          <button
            class="btn btn-primary"
            :class="{ 'btn-disabled': !canChat }"
            :title="canChat ? undefined : deniedText"
            :disabled="streaming"
            @click="send()"
          >
            <span v-if="streaming" class="loading loading-spinner loading-sm"></span>发送
          </button>
        </div>
        <p class="text-xs text-base-content/50 mt-2">回答视角跟随当前激活组（右上角切换）。LLM 未配置时返回检索片段列表。</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { jumpEntity } from '../ui/jump'
import { rbacDeniedText } from '../ui/labels'
import { useAuth } from '../stores/auth'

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
    if (!resp.ok || !resp.body) throw new Error('请求失败')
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
      if (done.degraded) toast('LLM 未配置，已返回检索片段', 'warning')
    }
    loadSessions()
  } catch (e: any) {
    // B7: render an inline "answer interrupted [resend]" at the assistant bubble position, not just a toast
    messages.value.push({ role: 'assistant', content: '', failed: true })
    toast(e.message || '请求失败', 'error')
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
function scroll() {
  nextTick(() => {
    if (msgBox.value) msgBox.value.scrollTop = msgBox.value.scrollHeight
  })
}
onMounted(loadSessions)
</script>
