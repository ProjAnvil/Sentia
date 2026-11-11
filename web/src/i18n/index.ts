// i18n entry (spec 2026-11-11-i18n DR1): zh-CN default (existing experience unchanged), en-US fallback;
// language persists in localStorage('sentia_lang'); switching updates <html lang> immediately.
import { createI18n } from 'vue-i18n'
import zhCN from './zh-CN'
import enUS from './en-US'

export const LANG_KEY = 'sentia_lang'

const i18n = createI18n({
  legacy: false,
  locale: localStorage.getItem(LANG_KEY) || 'zh-CN',
  fallbackLocale: 'en-US',
  messages: { 'zh-CN': zhCN, 'en-US': enUS },
})

export function setLocale(locale: 'zh-CN' | 'en-US') {
  i18n.global.locale.value = locale
  localStorage.setItem(LANG_KEY, locale)
  document.documentElement.lang = locale === 'zh-CN' ? 'zh-CN' : 'en'
}
document.documentElement.lang = i18n.global.locale.value === 'zh-CN' ? 'zh-CN' : 'en'

// tKey(namespace, key, fallback): display lookup for English DB configuration (menu keys/group keys/setting keys),
// falling back to the English original when no entry exists. Non-component contexts (labels.ts etc.) use it.
export function tKey(ns: 'menu' | 'group' | 'action' | 'setting' | 'common', key: string, fallback = ''): string {
  const v = i18n.global.t(`${ns}.${key}`)
  return v === `${ns}.${key}` ? fallback || key : v
}

export default i18n

// Named exports (non-component contexts like labels.ts consume the instance directly)
export { i18n }
