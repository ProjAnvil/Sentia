// i18n 入口（规格 2026-11-11-i18n DR1）：zh-CN 默认（存量体验不变），en-US fallback；
// 语言持久化 localStorage('sentia_lang')，切换即改 <html lang>。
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

// tKey(namespace, key, fallback)：DB 英文配置（menu key/group 键/setting 键）的展示查询，
// 无词条回退英文原文。非组件上下文（labels.ts 等）用它。
export function tKey(ns: 'menu' | 'group' | 'action' | 'setting' | 'common', key: string, fallback = ''): string {
  const v = i18n.global.t(`${ns}.${key}`)
  return v === `${ns}.${key}` ? fallback || key : v
}

export default i18n

// 命名导出（labels.ts 等非组件上下文直接消费实例）
export { i18n }
