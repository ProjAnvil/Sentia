<template>
  <div class="min-h-screen flex items-center justify-center bg-base-200 px-4">
    <div class="card bg-base-100 w-full max-w-md shadow-xl">
      <div class="card-body">
        <h2 class="card-title text-2xl">Sentia</h2>
        <p class="text-sm text-base-content/60 -mt-1">{{ t('common.tagline') }}</p>
        <!-- Semantic sign-in form (review P1, autofill-sign-in-form + final I-2): visible labels +
             autocomplete tokens + inputmode=email + required let password managers autofill and
             mobile keyboards adapt. Deliberately NOT type="email": account identifiers are not
             format-enforced (Org invite only requires presence; the backend validates nothing),
             so the native email check would lock out non-email accounts. -->
        <form class="mt-4 space-y-3" @submit.prevent="submit">
          <div class="space-y-1">
            <label for="login-email" class="text-sm font-medium">{{ t('common.email') }}</label>
            <input
              id="login-email"
              v-model="email"
              type="text"
              inputmode="email"
              name="email"
              autocomplete="username"
              spellcheck="false"
              required
              class="input input-bordered w-full"
              :placeholder="t('common.email')"
            />
          </div>
          <div class="space-y-1">
            <label for="login-password" class="text-sm font-medium">{{ t('common.password') }}</label>
            <input
              id="login-password"
              v-model="password"
              type="password"
              name="password"
              autocomplete="current-password"
              required
              class="input input-bordered w-full"
              :placeholder="t('common.password')"
            />
          </div>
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
