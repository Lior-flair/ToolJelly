import { ref } from 'vue'
import english from './en.json'

type Locale = 'zh-CN' | 'en-US'
function initialLocale(): Locale {
  if (typeof document === 'undefined') return 'zh-CN'
  // The desktop server uses a different loopback port on each launch.
  const saved = document.cookie.match(/(?:^|; )zds_locale=(en-US|zh-CN)(?:;|$)/)?.[1]
  if (saved) return saved as Locale
  return navigator.language.startsWith('en') ? 'en-US' : 'zh-CN'
}
export const locale = ref<Locale>(initialLocale())
export function toggleLanguage() {
  locale.value = locale.value === 'zh-CN' ? 'en-US' : 'zh-CN'
  document.cookie = 'zds_locale=' + locale.value + '; Path=/; Max-Age=31536000; SameSite=Strict'
}
export function t(key: string, ...values: unknown[]): string {
  return translate(locale.value, key, ...values)
}

export function translate(language: Locale, key: string, ...values: unknown[]): string {
  const text = language === 'en-US' && Object.hasOwn(english, key)
    ? english[key as keyof typeof english] : key
  return text.replace(/\{(\d+)\}/g, (match, index) => index < values.length ? String(values[index]) : match)
}
