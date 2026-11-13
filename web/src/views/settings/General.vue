<template>
  <div class="max-w-3xl">
    <div class="card bg-base-100 shadow-sm">
      <div class="card-body p-5">
        <fieldset class="fieldset">
          <legend class="fieldset-legend">{{ t('settings.general.languageLegend') }}</legend>
          <p class="text-xs text-base-content/50 mb-3">{{ t('settings.general.languageHint') }}</p>
          <div class="space-y-2">
            <!-- Whole label row is the click target; language names stay endonyms in every locale -->
            <label class="label cursor-pointer justify-start gap-3 rounded-lg px-3 py-2.5 hover:bg-base-200/60">
              <input
                type="radio"
                name="ui-locale"
                value="zh-CN"
                class="radio radio-primary radio-sm"
                :checked="locale === 'zh-CN'"
                @change="pick('zh-CN')"
              />
              <span class="text-sm">中文</span>
            </label>
            <label class="label cursor-pointer justify-start gap-3 rounded-lg px-3 py-2.5 hover:bg-base-200/60">
              <input
                type="radio"
                name="ui-locale"
                value="en-US"
                class="radio radio-primary radio-sm"
                :checked="locale === 'en-US'"
                @change="pick('en-US')"
              />
              <span class="text-sm">English</span>
            </label>
          </div>
        </fieldset>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setLocale } from '../../i18n'

const { t, locale } = useI18n()

// Instant apply, no save button and no toast (spec 2026-11-13 §C.2): setLocale is the exact logic the
// old sidebar select used — i18n locale + localStorage('sentia_lang') + <html lang> — only the control
// moved; the radio checked state itself plus the site-wide copy switch is the feedback.
function pick(l: 'zh-CN' | 'en-US') {
  setLocale(l)
}
</script>
