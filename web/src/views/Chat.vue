<template>
  <div class="grid grid-cols-12 gap-4 h-[calc(100vh-120px)]">
    <!-- 会话列表 -->
    <div class="col-span-3 card bg-base-100 shadow-sm flex flex-col min-h-0">
      <div class="p-3 border-b border-base-300">
        <button class="btn btn-primary btn-sm w-full" @click="newSession">新会话</button>
      </div>
      <div class="flex-1 overflow-y-auto p-2 space-y-1">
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

    <!-- 聊天主区 -->
    <div class="col-span-9 card bg-base-100 shadow-sm flex flex-col min-h-0">
      <div ref="msgBox" class="flex-1 overflow-y-auto p-4 space-y-4">
        <div v-for="(m, i) in messages" :key="i" class="chat" :class="m.role === 'user' ? 'chat-end' : 'chat-start'">
          <div class="chat-bubble max-w-[80%] whitespace-pre-wrap text-sm" :class="m.role === 'user' ? 'chat-bubble-primary' : ''">{{ m.content }}</div>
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
                @click="jumpItem(it)"
              >{{ it.name }}</span>
              <span v-if="m.impacts.length > 12" class="badge badge-xs">+{{ m.impacts.length - 12 }}</span>
            </div>
          </div>
        </div>
      </div>
      <div class="p-3 border-t border-base-300">
        <div class="flex gap-2 items-end">
          <textarea
            v-model="question"
            class="textarea textarea-bordered flex-1"
            rows="2"
            placeholder="问点什么，例如：余额查询功能的 spec 是什么？"
            @keydown.enter.exact.prevent="send"
          ></textarea>
          <button class="btn btn-primary" :class="{ loading: streaming }" @click="send">发送</button>
        </div>
        <p class="text-xs text-base-content/50 mt-2">回答视角跟随当前激活组（右上角切换）。LLM 未配置时返回检索片段列表。</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/http'
import { toast } from '../ui/feedback'

const sessions = ref<any[]>([])
const messages = ref<any[]>([])
const currentSession = ref<number>(0)
const question = ref('')
const streaming = ref(false)
const msgBox = ref<HTMLElement>()
const router = useRouter()

async function loadSessions() {
  const { data } = await api.get('/chat/sessions')
  sessions.value = data
}
function newSession() {
  messages.value = []
  currentSession.value = 0
}
async function openSession(id: number) {
  currentSession.value = id
  const { data } = await api.get(`/chat/sessions/${id}/messages`)
  messages.value = data.map((m: any) => ({ role: m.role, content: m.content }))
}
async function send() {
  if (!question.value.trim() || streaming.value) return
  const q = question.value
  question.value = ''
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
        if (evName === 'session') currentSession.value = payload.session_id
        else if (evName === 'delta') {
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
    toast(e.message, 'error')
  } finally {
    streaming.value = false
    scroll()
  }
}
function jumpItem(it: any) {
  if (['feature', 'requirement', 'spec', 'exploration', 'acceptance'].includes(it.type)) {
    router.push(`/features/${it.id}`)
  } else if (it.type === 'repo') router.push('/repos')
  else if (it.type === 'api') router.push('/apis')
  else if (it.type === 'release') router.push('/releases')
  else if (it.type === 'testcase') router.push('/test-cases')
  else if (it.type === 'redis_key') router.push('/redis-keys')
  else if (it.type === 'database') router.push('/databases')
}
function jump(c: any) {
  if (['feature', 'spec', 'exploration', 'acceptance', 'requirement'].includes(c.entity_type)) {
    router.push(`/features/${c.entity_id}`)
  } else if (c.entity_type === 'testcase') {
    router.push('/test-cases')
  } else if (c.entity_type === 'api') {
    router.push('/apis')
  } else if (c.entity_type === 'release') {
    router.push('/releases')
  } else if (c.entity_type === 'redis_key') {
    router.push('/redis-keys')
  }
}
function scroll() {
  nextTick(() => {
    if (msgBox.value) msgBox.value.scrollTop = msgBox.value.scrollHeight
  })
}
onMounted(loadSessions)
</script>
