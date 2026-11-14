<template>
  <!-- CredentialCell (UI spec §4.4): members-table credential state cell.
       init → warning badge + lazy plaintext view (audited endpoint), auto
       re-masked after 30s; normal → ready badge only, no view affordance. -->
  <div class="whitespace-nowrap">
    <template v-if="state === 'init'">
      <div class="flex items-center gap-1 flex-wrap">
        <span :data-testid="`org-credential-status-${userId}`" class="badge badge-warning badge-xs">{{ t('org.credentialInit') }}</span>
        <button
          v-if="!revealed"
          class="btn btn-xs btn-ghost"
          :data-testid="`org-credential-view-${userId}`"
          :disabled="busy"
          :title="t('org.credentialHint')"
          @click="reveal"
        >
          <span v-if="busy" class="loading loading-spinner loading-xs" aria-hidden="true"></span>
          {{ t('org.credentialView') }}
        </button>
        <template v-else>
          <code class="font-mono text-xs" :data-testid="`org-credential-password-${userId}`">{{ password }}</code>
          <button class="btn btn-xs btn-ghost" :data-testid="`org-credential-copy-${userId}`" @click="copy">{{ t('common.copy') }}</button>
          <button class="btn btn-xs btn-ghost" :data-testid="`org-credential-hide-${userId}`" @click="mask">{{ t('org.credentialHide') }}</button>
        </template>
      </div>
    </template>
    <span v-else :data-testid="`org-credential-status-${userId}`" class="badge badge-success badge-xs">{{ t('org.credentialChanged') }}</span>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errMsg } from '../api/http'
import { toast } from './feedback'
import { copyText } from './clipboard'

// 30s auto re-mask: the plaintext never lingers on screen unattended (UI spec §4.4).
const REMASK_MS = 30_000

const props = defineProps<{ userId: number; state: string }>()

const { t } = useI18n()
const revealed = ref(false)
const password = ref('')
const busy = ref(false)
let timer: ReturnType<typeof setTimeout> | null = null

async function reveal() {
  busy.value = true
  try {
    const { data } = await api.get(`/users/${props.userId}/initial-password`)
    password.value = data.password
    revealed.value = true
    armTimer()
  } catch (e: any) {
    toast(errMsg(e), 'error', e?.code)
  } finally {
    busy.value = false
  }
}

function armTimer() {
  clearTimer()
  timer = setTimeout(mask, REMASK_MS)
}

function mask() {
  clearTimer()
  revealed.value = false
  password.value = ''
}

async function copy() {
  const ok = await copyText(password.value)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

function clearTimer() {
  if (timer) {
    clearTimeout(timer)
    timer = null
  }
}

onBeforeUnmount(clearTimer)
</script>
