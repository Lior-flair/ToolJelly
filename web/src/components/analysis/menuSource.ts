export type MenuSource = { site: string; endpoint: string; method: 'GET' | 'POST' }
type Environment = { name: string; site?: string; base?: string }
export type LoginHints = {
  environments: Environment[]
  login: string
  endpoints: {url: string; method: MenuSource['method']; score: number}[]
}

export function address(value: string, site?: string) {
  if (!value.trim() || /[?\\\s]/.test(value) || value.startsWith('//')) return ''
  try {
    const url = new URL(value,site)
    if (!['http:','https:'].includes(url.protocol) || url.username || url.password ||
        url.origin === location.origin || (site && url.hash)) return ''
    if (url.hash && !/^#\/[\w/-]*$/.test(url.hash)) return ''
    return url.href
  } catch { return '' }
}

export function suggest(hints: LoginHints, env: Environment) {
  const base = env.base?.replace(/\/$/,'') || ''
  const safeURL = (value:string,base?:string) => {
    try { return new URL(value,base) } catch { return undefined }
  }
  const origin = env.site || (base.startsWith('http') ? safeURL(base)?.origin || '' : '')
  const site = origin && safeURL(origin)?.pathname === '/' && hints.login
    ? safeURL(hints.login,origin)?.href || origin : origin
  const choices = hints.endpoints.map(e => {
    const prefix = base.startsWith('http') ? safeURL(base)?.pathname || '' : base
    const path = prefix && e.url.startsWith(prefix + '/') ? e.url.slice(prefix.length) : e.url
    const endpoint = e.url.startsWith('http') ? e.url : base + path
    return {endpoint,method:e.method,score:e.score}
  })
  const first = choices[0]
  const selected = first && first.score >= 3 && first.score !== choices[1]?.score ? first : undefined
  return {site,choices,endpoint:selected?.endpoint || '',method:selected?.method || 'GET'}
}

export async function getMenu(source: MenuSource, signal: AbortSignal) {
  const response = await fetch(source.endpoint, {
    method:source.method, mode:'cors', credentials:'include', redirect:'error', cache:'no-store',
    referrerPolicy:'no-referrer', headers:{Accept:'application/json'}, signal,
  })
  if (response.status === 401 || response.status === 403) return {status:'login'} as const
  if (!response.ok) return {status:'http', code:response.status} as const
  const max = 10 * 1024 * 1024
  if (!response.body || Number(response.headers.get('Content-Length')) > max) return {status:'invalid'} as const
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let bytes = 0, text = ''
  while (true) {
    const {done,value} = await reader.read()
    if (done) break
    bytes += value.byteLength
    if (bytes > max) { await reader.cancel(); return {status:'invalid'} as const }
    text += decoder.decode(value,{stream:true})
  }
  text += decoder.decode()
  try {
    const data = JSON.parse(text)
    if (['401','403'].includes(String(data?.code))) return {status:'login'} as const
    if (data && typeof data === 'object') return {status:'ok', text} as const
  } catch { /* HTML sign-in pages and malformed JSON are not menu data. */ }
  return {status:'invalid'} as const
}

