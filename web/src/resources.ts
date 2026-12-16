import { computed } from 'vue'
import { t } from './i18n'

export interface Project {
  id: number
  name: string
  key: string
  root: string
  kind: string
  frontend: string
  stack: string
  valid: boolean
  description: string
  createdAt: string
  lastUsed?: string
}
export const kinds = computed<Record<string,string>>(() => ({
  frontend: t('前端'), backend: t('后端'), tool: t('工具'), other: t('其他'),
}))
export const environments = computed<Record<string,string>>(() => ({
  dev: t('开发'), test: t('测试'), staging: t('预发布'), production: t('生产'), other: t('其他'),
}))

export function dateLabel(value?: string | number) {
  return value ? new Date(value).toLocaleString(document.documentElement.lang, {month:'short', day:'numeric',hour:'2-digit',minute:'2-digit'}) : '—'
}
