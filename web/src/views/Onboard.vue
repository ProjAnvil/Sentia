<template>
  <!-- /onboard: first-use wizard (UI spec §4.1-§4.3). Full-screen page outside
       Layout; skippable via "maybe later" (localStorage flag, guard re-reads it). -->
  <div data-testid="onboard-page" class="bg-base-200 min-h-screen flex items-center justify-center p-4">
    <div class="w-full max-w-5xl space-y-8">
      <ol data-testid="onboard-steps" class="steps steps-sm w-full">
        <li :class="{ 'step-primary': step !== 'choose' }" :aria-current="step === 'choose' ? 'step' : undefined">{{ t('onboard.stepChoose') }}</li>
        <li :class="{ 'step-primary': step === 'done' }" :aria-current="step === 'preset' ? 'step' : undefined">{{ t('onboard.stepConfigure') }}</li>
        <li :aria-current="step === 'done' ? 'step' : undefined">{{ t('onboard.stepDone') }}</li>
      </ol>

      <!-- Step 1: choose how to add members -->
      <div v-if="step === 'choose'" class="space-y-6">
        <div class="text-center">
          <h1 class="text-3xl font-bold">{{ t('onboard.title') }}</h1>
          <p class="text-base-content/60 mt-2">{{ t('onboard.subtitle') }}</p>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div data-testid="onboard-option-manual" class="card card-border bg-base-100">
            <div class="card-body">
              <span class="badge badge-ghost self-start">{{ t('onboard.optionManualTitle') }}</span>
              <h2 class="card-title">{{ t('onboard.optionManualTitle') }}</h2>
              <p class="text-sm text-base-content/60">{{ t('onboard.optionManualDesc') }}</p>
              <div class="card-actions justify-end">
                <button class="btn btn-outline" data-testid="onboard-option-manual-cta" @click="goManual">{{ t('onboard.goManual') }}</button>
              </div>
            </div>
          </div>

          <div data-testid="onboard-option-preset" class="card card-border bg-base-100 border-primary/40">
            <div class="card-body">
              <span class="badge badge-primary self-end">{{ t('onboard.recommended') }}</span>
              <h2 class="card-title">{{ t('onboard.optionPresetTitle') }}</h2>
              <p class="text-sm text-base-content/60">{{ t('onboard.optionPresetDesc') }}</p>
              <div class="card-actions justify-end">
                <button class="btn btn-primary" data-testid="onboard-option-preset-cta" @click="step = 'preset'">{{ t('onboard.goPreset') }}</button>
              </div>
            </div>
          </div>
        </div>

        <div class="text-center space-y-1">
          <button class="link link-hover text-base-content/60 text-sm" data-testid="onboard-skip" @click="skip">{{ t('onboard.later') }}</button>
          <p class="text-xs text-base-content/50">{{ t('onboard.laterHint') }}</p>
        </div>
      </div>

      <!-- Step 2: preset provisioning (back returns to Step 1) -->
      <div v-else-if="step === 'preset'" class="space-y-4">
        <button class="btn btn-ghost btn-sm -ml-2" data-testid="preset-back" @click="step = 'choose'">
          ← {{ t('preset.back') }}
        </button>
        <PresetProvision @finish="onProvisioned" />
      </div>

      <!-- Step 3: credential summary -->
      <div v-else data-testid="preset-result" class="space-y-4">
        <h2 class="card-title text-xl text-success">{{ t('preset.doneTitle') }}</h2>
        <p class="text-sm text-base-content/60">{{ t('preset.doneDesc', { n: provisioned.length }) }}</p>

        <div role="alert" class="alert alert-warning text-sm">
          <span>{{ t('preset.securityNote') }}</span>
        </div>

        <table data-testid="preset-result-table" class="table table-zebra table-sm bg-base-100 rounded">
          <thead>
            <tr>
              <th>{{ t('preset.name') }}</th>
              <th>{{ t('preset.email') }}</th>
              <th>{{ t('org.groups') }}</th>
              <th>{{ t('org.initialPassword') }}</th>
              <th>{{ t('org.credentialStatus') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in provisioned" :key="row.id" :data-testid="`preset-result-row-${i}`">
              <td>{{ row.name }}</td>
              <td class="text-base-content/70">{{ row.email }}</td>
              <td>
                <span v-for="g in row.groups" :key="g" class="badge badge-ghost badge-sm mr-1">{{ t(`group.${g}`) }}</span>
              </td>
              <td class="font-mono text-xs" :data-testid="`preset-result-password-${i}`">{{ row.password }}</td>
              <td><span class="badge badge-warning badge-sm" :data-testid="`preset-result-status-${i}`">{{ t('preset.statusPending') }}</span></td>
              <td>
                <button class="btn btn-xs btn-ghost" :data-testid="`preset-result-copy-${i}`" @click="copy(row.password)">{{ t('common.copy') }}</button>
              </td>
            </tr>
          </tbody>
        </table>

        <div class="flex flex-wrap items-center gap-2 justify-between">
          <button class="btn btn-outline" data-testid="preset-result-copy-all" @click="copyAll">{{ t('preset.copyAll') }}</button>
          <div class="flex gap-2">
            <router-link class="btn btn-outline" to="/settings/org" data-testid="preset-result-go-org">{{ t('preset.goOrg') }}</router-link>
            <router-link class="btn btn-primary" to="/" data-testid="preset-result-go-dash">{{ t('preset.goDash') }}</router-link>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../stores/auth'
import { toast } from '../ui/feedback'
import { copyText } from '../ui/clipboard'
import { dismissOnboard } from '../routerNav'
import PresetProvision from '../ui/PresetProvision.vue'
import type { ProvisionedUser } from '../ui/presets'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuth()

type Step = 'choose' | 'preset' | 'done'
const step = ref<Step>('choose')
const provisioned = ref<ProvisionedUser[]>([])

onMounted(async () => {
  // Hard refresh starts with an empty pinia: load the session first, or the
  // deep link below would bounce a legit admin straight back home (review I2).
  if (!auth.user) await auth.fetchMe().catch(() => {})
  // Deep link (?step=preset) is the dashboard-checklist re-entry point (§0.3);
  // direct visits after onboarding completed fall back to home.
  if (route.query.step === 'preset') step.value = 'preset'
  if (!auth.firstRun && !auth.user?.is_admin) router.replace('/')
})

function skip() {
  dismissOnboard()
  router.push('/')
}

function goManual() {
  dismissOnboard()
  router.push('/settings/org')
}

async function onProvisioned(rows: ProvisionedUser[]) {
  provisioned.value = rows
  step.value = 'done'
  // Refresh the session snapshot: with ≥1 member existing first_run flips to
  // false, so the guard stops funneling every navigation back to /onboard.
  await auth.fetchMe().catch(() => {})
  if (rows.length) toast(t('preset.toastCreated', { n: rows.length }))
}

async function copy(text: string) {
  const ok = await copyText(text)
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}

// Hand-off block (UI spec §4.3): pasteable plain text for IM channels.
async function copyAll() {
  const lines = [
    t('preset.copyAllHeader'),
    ...provisioned.value.map((r) => `${r.name}  ${r.email}  ${t('org.initialPassword')}: ${r.password}`),
    `${t('preset.copyAllLoginAt')}: ${location.origin}/login`,
  ]
  const ok = await copyText(lines.join('\n'))
  toast(ok ? t('common.copied') : t('common.copyFailed'), ok ? 'success' : 'error')
}
</script>
