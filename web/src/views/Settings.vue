<template>
  <div class="max-w-3xl space-y-4">
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <h3 class="font-bold text-lg">LLM 配置</h3>
        <p class="text-xs text-base-content/50 mb-3">
          OpenAI 兼容端点。不配置时 workflow 与 chatbot 自动走规则降级，随时可补配。
        </p>
        <div class="space-y-3">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">端点地址</legend>
            <input v-model="llm.base" class="input input-bordered w-full" placeholder="https://api.openai.com/v1" />
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">API Key（加密存储）</legend>
            <div class="flex gap-2">
              <input
                v-model="llm.key"
                type="password"
                class="input input-bordered flex-1"
                :placeholder="llmKeySet ? '已配置（输入以更换，留空保持不变）' : 'sk-...'"
              />
              <button v-if="llmKeySet" class="btn btn-ghost btn-sm" @click="clearKey">清除</button>
            </div>
          </fieldset>
          <fieldset class="fieldset">
            <legend class="fieldset-legend">模型</legend>
            <input v-model="llm.model" class="input input-bordered w-full" placeholder="gpt-4o-mini" />
          </fieldset>
          <div class="flex gap-2">
            <button class="btn btn-primary btn-sm" @click="saveLLM">保存</button>
            <button class="btn btn-sm" :class="{ loading: testing }" :disabled="!llm.base" @click="testLLM">测试连接</button>
            <span v-if="testResult" class="text-sm self-center" :class="testOk ? 'text-success' : 'text-error'">{{ testResult }}</span>
          </div>
        </div>
      </div>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <h3 class="font-bold text-lg">CI 发布 Webhook</h3>
        <p class="text-xs text-base-content/50 mb-3">B8 发布确认后向该地址 POST 发布事件。</p>
        <div class="flex gap-2">
          <input v-model="webhook" class="input input-bordered flex-1" placeholder="https://ci.example.com/sentia-release" />
          <button class="btn btn-primary btn-sm" @click="saveWebhook">保存</button>
        </div>
      </div>
    </div>

    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <h3 class="font-bold text-lg">环境探测开关</h3>
        <p class="text-xs text-base-content/50 mb-3">关闭的探测项不再出现在机器环境物料中。</p>
        <div class="flex gap-4 flex-wrap">
          <label v-for="p in probeOptions" :key="p.key" class="label cursor-pointer gap-2">
            <input v-model="probeOff" type="checkbox" class="checkbox checkbox-sm" :value="p.key" />
            <span class="label-text">{{ p.name }}</span>
          </label>
        </div>
        <button class="btn btn-primary btn-sm mt-3" @click="saveProbes">保存</button>
      </div>
    </div>

    <p class="text-xs text-base-content/40">设置保存在平台数据库中，密钥项 AES-GCM 加密；服务重启后生效，LLM 配置即时生效。</p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import { useAuth } from '../stores/auth'

const auth = useAuth()
const llm = ref<any>({ base: '', key: '', model: '' })
const llmKeySet = ref(false)
const webhook = ref('')
const probeOff = ref<string[]>([])
const probeOptions = [
  { key: 'uv', name: 'uv' },
  { key: 'python3', name: 'python3' },
  { key: 'java', name: 'JAVA_HOME / JDK' },
]
const testing = ref(false)
const testResult = ref('')
const testOk = ref(false)

async function load() {
  const { data } = await api.get('/settings')
  for (const s of data) {
    if (s.key === 'llm.base') llm.value.base = s.value
    if (s.key === 'llm.model') llm.value.model = s.value
    if (s.key === 'llm.key') llmKeySet.value = s.set
    if (s.key === 'ci.webhook' && s.set) webhook.value = '（已配置）'
    if (s.key === 'probe.disabled' && s.value) probeOff.value = s.value.split(',').filter(Boolean)
  }
}

async function put(key: string, value: string, okMsg: string) {
  await api.put('/settings', { key, value })
  toast(okMsg, 'success')
}

async function saveLLM() {
  try {
    await put('llm.base', llm.value.base, '端点已保存')
    if (llm.value.model) await put('llm.model', llm.value.model, '')
    if (llm.value.key) {
      await put('llm.key', llm.value.key, '')
      llmKeySet.value = true
      llm.value.key = ''
    }
    await auth.fetchMe()
    toast('LLM 配置已保存', 'success')
  } catch (e) { toast(errMsg(e), 'error') }
}

async function clearKey() {
  await put('llm.key', '', 'API Key 已清除')
  llmKeySet.value = false
  await auth.fetchMe()
}

async function saveWebhook() {
  if (webhook.value.startsWith('（')) {
    toast('已配置，无需保存；输入新地址以更换', 'info')
    return
  }
  try {
    await put('ci.webhook', webhook.value, 'Webhook 已保存')
    webhook.value = webhook.value ? '（已配置）' : ''
  } catch (e) { toast(errMsg(e), 'error') }
}

async function saveProbes() {
  try {
    await put('probe.disabled', probeOff.value.join(','), '探测开关已保存')
  } catch (e) { toast(errMsg(e), 'error') }
}

async function testLLM() {
  testing.value = true
  testResult.value = ''
  try {
    const { data } = await api.post('/settings/test-llm', {})
    testOk.value = true
    testResult.value = `连通正常，模型回复：${data.response?.slice(0, 40)}`
  } catch (e: any) {
    testOk.value = false
    testResult.value = errMsg(e)
  } finally {
    testing.value = false
  }
}

onMounted(load)
</script>
