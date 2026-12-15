import { locale } from './i18n'
import messages from './serverMessages.json'

// Only translate known application messages. Never pass user content or command output here.
const format = /%(?:\.2)?[dsqvwf]/g
const literal = (s: string) => s.replace(/[.*+?^$\x7b\x7d()|[\]\\]/g, '\\$&')
const rules = messages.map(([source, translation]) => {
  const parts = source.split(format)
  return {
    source, translation, prefix: parts[0],
    pattern: parts.length > 1 ? new RegExp('^' + parts.map(literal).join('([\\s\\S]*?)') + '$') : null,
    english: /[\u3400-\u9fff]/.test(source),
  }
})

export function serverText(value?: string): string {
  if (!value) return ''
  const english = locale.value === 'en-US'
  for (const rule of rules) {
    if (rule.english !== english || !value.startsWith(rule.prefix)) continue
    if (!rule.pattern) {
      if (rule.source === value) return rule.translation
      continue
    }
    const match = rule.pattern.exec(value)
    if (match) {
      let i = 0
      return rule.translation.replace(format, () => {
        const part = match[++i]
        return rule.source.startsWith('%s时出错') && part.length < value.length ? serverText(part) : part
      })
    }
  }
  return value
}
