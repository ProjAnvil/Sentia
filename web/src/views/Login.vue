<template>
  <div class="min-h-screen flex items-center justify-center bg-base-200">
    <div class="card bg-base-100 w-96 shadow-xl">
      <div class="card-body">
        <h2 class="card-title text-2xl">Sentia</h2>
        <p class="text-sm text-base-content/60 -mt-1">研发物料感知与交付平台</p>
        <form class="mt-4 space-y-3" @submit.prevent="submit">
          <input v-model="email" class="input input-bordered w-full" :placeholder="t('common.email')" />
          <input v-model="password" type="password" class="input input-bordered w-full" :placeholder="t('common.password')" />
          <button class="btn btn-primary w-full" :disabled="loading" type="submit">
            <span v-if="loading" class="loading loading-spinner loading-sm"></span>{{ t('common.login') }}
          </button>
        </form>
        <p class="text-xs text-base-content/50 mt-4">默认管理员：admin@sentia.local / sentia-admin</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import { toast } from '../ui/feedback'
import { errMsg } from '../api/http'

const email = ref('')
const password = ref('')
const loading = ref(false)
const router = useRouter()
const { t } = useI18n()
const auth = useAuth()

async function submit() {
  loading.value = true
  try {
    await auth.login(email.value, password.value)
    router.push('/')
  } catch (e: any) {
    // errMsg（错误码规格 §5.1）：401 时拦截器不 toast，此处经 errText 回退链
    // 渲染 err.AUTH_INVALID_CREDENTIALS 等词条。第三参透传 e.code（拦截器
    // 已挂到 err 对象），FeedbackHost 渲染 data-code 供 e2e 断码（§6.2）。
    toast(errMsg(e), 'error', e?.code)
  } finally {
    loading.value = false
  }
}
</script>
