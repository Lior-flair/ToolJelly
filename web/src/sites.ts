import { t } from './i18n'
import type { NginxBlock, Server } from './types'

export function siteNameOf(site: NginxBlock) {
  return site.projectTitle || site.rootPath?.split('/').filter(Boolean).pop() || t('网站 ') + site.listenPort
}

export function siteURL(server: Server, port?: number, raw = '') {
  if (!port) return ''
  const secure = port === 443 || /\blisten\b[^;]*\bssl\b|\bssl_certificate\b|\bssl\s+on\s*;/i.test(raw)
  const address = server.ip.trim().replace(/^\[|\]$/g, '')
  const host = address.includes(':') ? '[' + address + ']' : address
  const suffix = port === (secure ? 443 : 80) ? '' : ':' + port
  return (secure ? 'https://' : 'http://') + host + suffix + '/'
}
