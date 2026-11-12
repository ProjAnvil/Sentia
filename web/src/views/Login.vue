<template>
  <div class="min-h-screen flex items-center justify-center bg-base-200">
    <div class="card bg-base-100 w-96 shadow-xl">
      <div class="card-body">
        <h2 class="card-title text-2xl">Sentia</h2>
        <p class="text-sm text-base-content/60 -mt-1">{{ t('common.tagline') }}</p>
        <form class="mt-4 space-y-3" @submit.prevent="submit">
          <input v-model="email" class="input input-bordered w-full" :placeholder="t('common.email')" />
          <input v-model="password" type="password" class="input input-bordered w-full" :placeholder="t('common.password')" />
          <button class="btn btn-primary w-full" :disabled="loading" type="submit">
            <span v-if="loading" class="loading loading-spinner loading-sm"></span>{{ t('common.login') }}
          </button>
        </form>
        <p class="text-xs text-base-content/50 mt-4">{{ t('common.defaultAdmin') }}</p>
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
    // errMsg (error-code spec §5.1): on 401 the interceptor doesn't toast; this goes through the errText fallback chain
    // to render entries like err.AUTH_INVALID_CREDENTIALS. The third argument passes through e.code (the interceptor
    // already attached it to the err object); FeedbackHost renders data-code for e2e code assertions (§6.2).
    toast(errMsg(e), 'error', e?.code)
  } finally {
    loading.value = false
  }
}
</script>
