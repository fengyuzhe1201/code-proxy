import { createI18n } from 'vue-i18n'
import { watch } from 'vue'
import en from './locales/en.json'
import zhCN from './locales/zh-CN.json'

const messages = { en, 'zh-CN': zhCN }
const saved = localStorage.getItem('locale')
const preferred = /^zh(?:-|$)/i.test(navigator.language) ? 'zh-CN' : 'en'
const i18n = createI18n({
  legacy: false,
  locale: Object.hasOwn(messages, saved) ? saved : preferred,
  fallbackLocale: 'en',
  messages
})

watch(i18n.global.locale, (locale, previous) => {
  document.documentElement.lang = locale
  if (previous) localStorage.setItem('locale', locale)
}, { immediate: true })

export default i18n
