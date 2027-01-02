<template>
  <!-- Forced first-login credential setup (onboarding UI spec §4.6): full-screen
       page outside Layout, no way to dismiss — the only escape is sign-out. -->
  <div data-testid="firstlogin-page" class="bg-base-200 min-h-screen flex items-center justify-center p-4">
    <div class="card bg-base-100 w-full max-w-md shadow-sm">
      <div class="card-body gap-4">
        <div>
          <h1 class="card-title text-lg font-bold">{{ t('firstlogin.title') }}</h1>
          <p class="text-sm text-base-content/60 mt-1">{{ t('firstlogin.subtitle') }}</p>
        </div>

        <form class="flex flex-col gap-3" @submit.prevent="submit">
          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('firstlogin.name') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <input
              v-model="name"
              class="input input-bordered w-full"
              :placeholder="t('firstlogin.namePh')"
              data-testid="firstlogin-name-input"
            />
          </fieldset>

          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('firstlogin.newPassword') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <PasswordInput
              v-model="password"
              :placeholder="t('firstlogin.newPassword')"
              test-id="firstlogin-password-input"
              toggle-test-id="firstlogin-toggle-password"
            />
          </fieldset>

          <fieldset class="fieldset">
            <legend class="fieldset-legend">{{ t('firstlogin.confirmPassword') }}<span class="text-error" aria-hidden="true">*</span></legend>
            <PasswordInput
              v-model="confirm"
              :placeholder="t('firstlogin.confirmPassword')"
              test-id="firstlogin-confirm-input"
              toggle-test-id="firstlogin-toggle-confirm"
            />
          </fieldset>

          <!-- Length-bucket strength bar (UI spec §4.6): no fancy entropy animation -->
          <progress
            class="progress progress-primary progress-sm w-full"
            :value="strength"
            max="4"
            aria-hidden="true"
          />

          <ul class="flex flex-col text-xs gap-2" aria-live="polite">
            <li data-testid="firstlogin-rule-len" :class="password.length >= 8 ? 'text-success' : 'text-base-content/60'">
              {{ password.length >= 8 ? '✓' : '○' }} {{ t('firstlogin.ruleLen') }}
            </li>
            <li
              data-testid="firstlogin-rule-diff"
              :class="diffRejected ? 'text-error' : 'text-base-content/60'"
            >
              {{ diffRejected ? '✗' : '○' }} {{ t('firstlogin.ruleDiff') }}
            </li>
          </ul>

          <p v-if="error || mismatch" data-testid="firstlogin-error" class="text-xs text-error" role="alert">
            {{ error || t('firstlogin.errMismatch') }}
          </p>

          <button
            type="submit"
            class="btn btn-primary w-full"
            :disabled="!canSubmit || loading"
            data-testid="firstlogin-submit"
          >
            <span v-if="loading" class="loading loading-spinner loading-sm" aria-hidden="true"></span>
            {{ t('firstlogin.submit') }}
          </button>
        </form>

        <button
          type="button"
          class="btn btn-ghost btn-xs text-base-content/50 w-full"
          data-testid="firstlogin-logout"
          @click="signOut"
        >
          {{ t('firstlogin.logout') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// Submit precheck covers what the client can judge (name filled, length ≥ 8,
// confirm match); "must differ from the initial password" is enforced by the
// server — the initial password never reaches this page.
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import { errMsg } from '../api/http'
import { toast } from '../ui/feedback'
import PasswordInput from '../ui/PasswordInput.vue'

const { t } = useI18n()
const router = useRouter()
const auth = useAuth()

const name = ref<string>((auth.user?.name as string) || '')
const password = ref('')
const confirm = ref('')
const error = ref('')
const rejectedCode = ref('')
const loading = ref(false)

// Hard refresh lands here with an empty pinia: load the session so the name
// prefills (UI spec §4.6) before the user starts typing (review I2).
onMounted(async () => {
  if (!auth.user) {
    try {
      await auth.fetchMe()
    } catch {
      /* the guard/interceptor handles auth failures */
    }
  }
  if (!name.value) name.value = (auth.user?.name as string) || ''
})

const strength = computed(() => {
  const len = password.value.length
  if (len === 0) return 0
  if (len < 8) return 1
  if (len < 12) return 2
  if (len < 16) return 3
  return 4
})

const canSubmit = computed(
  () =>
    name.value.trim() !== '' &&
    password.value.length >= 8 &&
    password.value === confirm.value,
)

// Live inline validation once the confirm field has content (UI spec §4.6)
const mismatch = computed(() => confirm.value !== '' && password.value !== confirm.value)

// Review M10: the client cannot see the initial password, so "must differ"
// cannot be pre-checked — but when the server rejects an otherwise-valid
// (length-passing) password, the same-as-initial rule is the likely cause and
// the rule line lights up.
const diffRejected = computed(
  () => error.value !== '' && rejectedCode.value === 'USER_PASSWORD_TOO_WEAK' && password.value.length >= 8,
)

async function submit() {
  if (!canSubmit.value) return
  loading.value = true
  error.value = ''
  rejectedCode.value = ''
  try {
    await auth.completeFirstLogin(name.value.trim(), password.value)
    toast(t('firstlogin.doneToast'))
    router.push('/')
  } catch (e: any) {
    rejectedCode.value = e?.code || ''
    // 401 is redirected by the interceptor; other codes land on the inline line
    error.value = e?.code === 'AUTH_UNAUTHENTICATED' ? t('firstlogin.stale') : errMsg(e)
  } finally {
    loading.value = false
  }
}

async function signOut() {
  await auth.logout()
  router.push('/login')
}
</script>
