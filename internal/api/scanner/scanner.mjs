import fs from 'node:fs'
import path from 'node:path'

const inputRoot = path.resolve(process.argv[2] || '')
if (!inputRoot || !fs.statSync(inputRoot).isDirectory()) throw new Error('source directory is required')

const ignored = new Set(['node_modules', '.git', 'dist', 'build', 'out', '.output', 'coverage'])
const extensions = new Set(['.vue', '.ts', '.tsx', '.js', '.jsx'])
function findProjectRoot(directory, depth = 0) {
  if (fs.existsSync(path.join(directory, 'package.json')) || fs.existsSync(path.join(directory, 'tsconfig.json'))) return directory
  if (depth >= 4) return directory
  const children = fs.readdirSync(directory, { withFileTypes: true }).filter(entry => entry.isDirectory() && !ignored.has(entry.name))
  if (children.length === 1) return findProjectRoot(path.join(directory, children[0].name), depth + 1)
  for (const child of children) {
    const candidate = path.join(directory, child.name)
    if (fs.existsSync(path.join(candidate, 'package.json'))) return candidate
  }
  return directory
}
const root = findProjectRoot(inputRoot)
const aliases = new Map([['@', 'src']])
try {
  const configPath = path.join(root, 'tsconfig.json')
  if (!fs.lstatSync(configPath).isFile()) throw new Error('not a regular file')
  const raw = fs.readFileSync(configPath, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '').replace(/,\s*([}\]])/g, '$1')
  const config = JSON.parse(raw)
  for (const [key, values] of Object.entries(config.compilerOptions?.paths || {})) {
    const prefix = key.replace(/\/\*$/, '')
    const target = Array.isArray(values) ? values[0]?.replace(/\/\*$/, '') : ''
    if (prefix && target) aliases.set(prefix, target)
  }
} catch {}
const files = [], localeFiles = []
function walk(directory) {
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    if (ignored.has(entry.name)) continue
    const target = path.join(directory, entry.name)
    if (entry.isDirectory()) walk(target)
    else if (entry.isFile() && extensions.has(path.extname(entry.name).toLowerCase())) files.push(target)
    if (entry.isFile() && /(?:locales?|i18n|langs?|languages?)\/.*(?:zh|cn)|(?:zh[-_]?(?:cn|hans)?|cn)\.(?:js|ts|json)$/i.test(relative(target)) && /\.(json|js|ts)$/i.test(entry.name)) localeFiles.push(target)
    if (files.length > 50000) throw new Error('source contains more than 50000 scannable files')
  }
}
walk(root)

const units = []
const usages = []
const routes = []
const permissions = []
const dependencies = []
const warnings = []

function relative(file) { return path.relative(root, file).split(path.sep).join('/') }
function resolveImport(specifier, importer) {
  let candidate = ''
  if (specifier.startsWith('.')) candidate = path.resolve(path.dirname(importer), specifier)
  else for (const [prefix, target] of aliases) if (specifier === prefix || specifier.startsWith(prefix + '/')) { candidate = path.join(root, target, specifier.slice(prefix.length)); break }
  if (!candidate) return specifier
  for (const suffix of ['', ...extensions, ...[...extensions].map(extension => '/index' + extension)]) {
    const target = candidate + suffix
    if (fs.existsSync(target) && fs.statSync(target).isFile()) return relative(target)
  }
  return relative(candidate)
}
function lineOf(source, index) { return source.slice(0, index).split('\n').length }
function statusAt(source, index) {
  const before = source.slice(0, index)
  const line = before.slice(before.lastIndexOf('\n') + 1).trim()
  if (line.startsWith('//') || line.startsWith('<!--')) return 'commented'
  const blockStart = Math.max(before.lastIndexOf('/*'), before.lastIndexOf('<!--'))
  const blockEnd = Math.max(before.lastIndexOf('*/'), before.lastIndexOf('-->'))
  if (blockStart > blockEnd) return 'commented'
  return /\bif\s*\(|&&|\?\s*\w/.test(line) ? 'conditional' : 'active'
}
function normalizeAPI(value) {
  return value.replace(/\$\{[^}]+\}/g, '{variable}').replace(/:\w+/g, '{variable}').replace(/\/{2,}/g, '/').slice(0, 500)
}
function pushUsage(file, source, match, method, rawPath, kind) {
  const concatenated = /^\s*\+/.test(source.slice(match.index + match[0].length))
  if (concatenated && rawPath.endsWith('/')) rawPath += '{variable}'
  const dynamic = /\$\{|\+|:\w+/.test(rawPath) || concatenated
  const detectedStatus = statusAt(source, match.index)
  usages.push({ offset: match.index, file, line: lineOf(source, match.index), method: method.toUpperCase(), path: normalizeAPI(rawPath.replace(/^https?:\/\/[^/]+/i, '').split(/[?#]/)[0]), raw: match[0].slice(0, 1000), status: dynamic && detectedStatus === 'active' ? 'unresolved' : detectedStatus, evidence: kind, dynamic })
}

// Keep only locations and labels in the lookup. Never evaluate project code.
const modules = new Map()
const parents = new Map()
const pages = new Map()
function add(map, key, item) {
  if (!map.has(key)) map.set(key, [])
  map.get(key).push(item)
}

function inspect(file, filePath, source) {
  const code = source.replace(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`|\/\/[^\n]*|\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g,
    token => /^(\/|<!--)/.test(token) ? token.replace(/[^\n]/g, ' ') : token)
  const bindings = new Map()
  for (const m of code.matchAll(/\bimport\s+([\w$*,{}\s]+?)\s+from\s*['"]([^'"]+)['"]/g)) {
    const target = resolveImport(m[2], filePath)
    const named = m[1].match(/\{([^}]*)\}/)?.[1]
    const primary = m[1].split(/[,{}]/)[0].trim()
    const names = new Map()
    if (primary) names.set(primary.replace(/^\*\s+as\s+/, ''), primary.startsWith('*') ? '*' : 'default')
    for (const part of named?.split(',') || []) {
      const [original, alias] = part.trim().split(/\s+as\s+/)
      if (original) names.set(alias || original, original)
    }
    for (const [local, original] of names) {
      bindings.set(local, target)
      add(parents, target, { file, local, original })
    }
  }
  if (/router|routes/i.test(file) || /createRouter|RouteRecordRaw/.test(code)) {
    for (const m of code.matchAll(/\bpath\s*:\s*['"]([^'"]*)['"]((?:(?!\bpath\s*:|\bchildren\s*:)[\s\S]){0,700})/g)) {
      const spec = m[2].match(/\bcomponent\s*:\s*(?:\(\)\s*=>\s*import\s*\(\s*)?['"]([^'"]+)/)?.[1]
      const target = spec ? resolveImport(spec, filePath) : bindings.get(m[2].match(/\bcomponent\s*:\s*(\w+)/)?.[1])
      if (target) add(pages, target, { route: m[1], title: m[2].match(/\btitle\s*:\s*['"]([^'"]+)/)?.[1] || m[2].match(/\bname\s*:\s*['"]([^'"]+)/)?.[1] })
    }
  }
  const masked = code.replace(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`/g, s => ' '.repeat(s.length))
  const stack = [], ends = new Map(), scopes = []
  for (const b of masked.matchAll(/[{}]/g)) {
    if (b[0] === '{') stack.push(b.index)
    else if (stack.length) ends.set(stack.pop(), b.index)
  }
  for (const m of masked.matchAll(/(?:\bfunction\s+([\w$]+)\s*\([^)]*\)\s*(?::[^{]+)?|(?:const|let|var)\s+([\w$]+)\s*=\s*(?:async\s*)?(?:\([^)]*\)|\w+)\s*=>\s*|(?:^|[,{])\s*(?:async\s+)?([\w$]+)\s*\([^)]*\)\s*(?=\{))(\{)?/gm)) {
    const start = m.index + m[0].length
    const end = m[4] ? ends.get(start - 1) : masked.indexOf('\n', start)
    const name = m[1] || m[2] || m[3]
    if (/^(if|for|while|switch|catch|with|do|return)$/.test(name)) continue
    scopes.push({ name, start, end: end >= 0 ? end : code.length })
  }
  const actions = []
  for (const m of code.matchAll(/(?:@|v-on:|on)(click|submit|change|search|open)(?:\.\w+)*\s*=\s*["'{]\s*(?:\(\)\s*=>\s*)?([\w$]+)[^>]*>\s*([^<\n]{0,60})/gi))
    actions.push({ name: m[2], event: m[1].toLowerCase(), label: m[3].trim() })
  modules.set(file, { code, masked, scopes, actions, bindings })
}

function contexts(file, pos, seen = new Set()) {
  const { code, masked, scopes, actions } = modules.get(file)
  const owner = scopes.findLast(s => s.start <= pos && pos < s.end)?.name
  const found = actions.filter(a => a.name === owner)
  const inline = code.slice(Math.max(0, pos - 80), pos + 150)
  if (!owner && /(?:@|v-on:|on)(click|submit|change|search|open)\s*=\s*["'{]\s*$/i.test(code.slice(Math.max(0,pos-50),pos))) {
    found.push(...actions.filter(a => a.name === code.slice(pos).match(/^[\w$]+/)?.[0] && inline.includes(a.label)))
  }
  const before = masked.slice(Math.max(0, pos - 140), pos)
  if (/\b(?:onMounted|mounted|created|useEffect|onLoad)\s*\([^{};]*\{?[^{};]*$/.test(before) || ['created','mounted','onLoad'].includes(owner))
    found.push({ event: 'load' })
  if (owner && seen.size < 6 && !seen.has(owner)) {
    seen.add(owner)
    for (const m of masked.matchAll(/\b(?:onMounted|onLoad|useEffect)\s*\(\s*(\w+)\s*[,)]/g))
      if (m[1] === owner) found.push({ event: 'load' })
    for (const m of masked.matchAll(/\b(\w+)\s*\(/g)) {
      if (m[1] !== owner || /function\s+$/.test(masked.slice(Math.max(0,m.index-20),m.index))) continue
      if (scopes.some(s => s.name === owner && s.start > m.index && s.start < m.index + m[0].length + 3)) continue
      found.push(...contexts(file, m.index, seen).filter(a => a.event))
    }
  }
  return (found.length ? found : [{}]).map(a => ({ ...a, owner, line: lineOf(code, pos) }))
}

function buildLookup() {
  const rows = new Map()
  for (const [file, mod] of modules) {
    if (pages.has(file) || /\/components?\//i.test(file)) continue
    if (/(^|\/)(views?|pages?)\//i.test(file) && /\.(vue|jsx?|tsx)$/i.test(file) ||
        file.endsWith('.vue') && !parents.has(file) && !file.endsWith('App.vue'))
      add(pages, file, { title: mod.code.match(/<h1[^>]*>\s*([^<{\n]+)/)?.[1]?.trim() })
  }
  for (const u of usages) {
    // The legacy scan also records commented requests. Exclude comments and string examples here.
    if (u.status === 'commented' || modules.get(u.file).masked[u.offset] === ' ') continue
    const visited = new Set()
    let linked = false
    function save(page, route, chain, ctx, indirect) {
      const row = { method: u.method, path: u.path, file: u.file, line: u.line, page,
        title: route.title || page.replace(/\/index\.\w+$/, '').split('/').pop().replace(/\.\w+$/, ''),
        route: route.route || '', chain, indirect, handler: ctx.owner || '', callLine: ctx.line, callFile: ctx.callFile,
        event: ctx.event || '', label: ctx.label || '', symbol: u.symbol || '',
        confidence: !page || u.dynamic ? 'unknown' : indirect || u.status !== 'active' || !route.route ? 'inferred' : 'confirmed' }
      rows.set(JSON.stringify(row), row)
    }
    function follow(file, pos, chain, indirect, componentContexts) {
      const key = file + ':' + pos + ':' + indirect + ':' + (componentContexts?.[0].line || '')
      if (visited.has(key) || visited.size > 2000 || chain.length > 16) return
      visited.add(key)
      const contextsHere = componentContexts || contexts(file, pos).map(ctx => ({ ...ctx, callFile: file }))
      const name = contextsHere[0].owner
      if (!chain.length) u.symbol = name
      const next = [...chain, file]
      if (pages.has(file)) {
        linked = true
        for (const route of pages.get(file)) for (const ctx of contextsHere) save(file, route, next, ctx, indirect)
        return
      }
      for (const { file: parent, local, original } of parents.get(file) || []) {
        const mod = modules.get(parent)
        if (!mod || next.includes(parent)) continue
        const component = /\.(vue|jsx|tsx)$/.test(file) && original !== '*'
        if (component) {
          const tag = local.replace(/[A-Z]/g, c => '-' + c.toLowerCase()).replace(/^-/, '')
          const match = [...mod.code.matchAll(/<([\w-]+)(?=[\s/>])/g)].find(m => m[1] === local || m[1] === tag)
          if (match) follow(parent, match.index, next, true, contextsHere)
          continue
        }
        if (!name || ![name, '*', 'default'].includes(original)) continue
        if (original === 'default' && !modules.get(file).masked.match(/export\s+default\s+(?:async\s+)?(?:function\s+)?([\w$]+)/g)?.some(exp => exp.endsWith(name))) continue
        for (const m of mod.masked.matchAll(/\b([\w$]+)(?:\s*\.\s*([\w$]+))?\s*(?:<[^;\n>]+>)?\s*\(/g)) {
          if (m[1] === local && (original === '*' ? m[2] === name : !m[2]))
            follow(parent, m.index, next, indirect || chain.length > 0)
        }
      }
    }
    follow(u.file, u.offset, [], false)
    if (!linked) save('', {}, [u.file], {}, false)
    delete u.offset
    delete u.symbol
  }
  return [...rows.values()]
}

// Inspect literal patterns only. Do not import modules or execute router code.
const menuHints = { patterns: [], fields: {}, routes: [], aliases: [], labels: Object.create(null) }
function menuLogic(file, source) {
  if (!/router|route|menu|permission|glob\s*\(|loadView|loadComponent/i.test(file + '\n' + source)) return
  const code = modules.get(file).code
  for (const m of code.matchAll(/(?:\b(title|name|path|component|children)\s*[:=]\s*)(?:[\w$]+\s*\(\s*)?([\w$]+)\.([\w$]+(?:\.[\w$]+)?)/g)) {
    if (!/menu|route|item|node|record|data|^m$|^v$/i.test(m[2])) continue
    const field = m[1] === 'name' ? 'title' : m[1]
    const list = menuHints.fields[field] ||= []
    if (m[3] !== field && !list.includes(m[3])) list.push(m[3])
  }
  for (const m of code.matchAll(/['"`]([^`'"\n]*?(?:views|pages|screens|modules)\/[^`'"\n]*?)(?:\$\{\s*([\w$.]+)\s*\}|['"]\s*\+\s*([\w$.]+)\s*\+\s*['"])([^`'"\n]*)['"`]/gi)) {
    const variable = m[2] || m[3]
    const field = variable.includes('.') ? variable.split('.').slice(1).join('.') : ''
    menuHints.patterns.push({ prefix: m[1], suffix: m[4], field })
  }
  for (const m of code.matchAll(/['"]?([\w./-]+)['"]?\s*:\s*(?:\(\)\s*=>\s*import\s*\(\s*['"]([^'"]+)['"]|([\w$]+)\s*(?=[,}]))/g)) {
    const target = m[2] ? resolveImport(m[2], path.join(root,file)) : modules.get(file).bindings.get(m[3])
    if (target && /\.(vue|tsx|jsx)$/.test(target) && m[1] !== 'component') menuHints.aliases.push([m[1],target])
  }
}
function collectLabels(data, prefix = '', depth = 0) {
  if (!data || typeof data !== 'object' || depth > 12) return
  for (const [key,value] of Object.entries(data)) {
    const name = prefix ? prefix + '.' + key : key
    if (typeof value === 'string' && value.length < 120) menuHints.labels[name] = value
    else if (typeof value === 'object') collectLabels(value, name, depth + 1)
  }
}
for (const file of localeFiles) {
  if (fs.statSync(file).size > 2_000_000) continue
  const source = fs.readFileSync(file,'utf8').replace(/^\uFEFF/, '')
  try { collectLabels(JSON.parse(source)) }
  catch {
    for (const m of source.matchAll(/['"]?([\w.]+)['"]?\s*:\s*['"]([^'"\n]{1,120})['"]/g)) menuHints.labels[m[1]] = m[2]
  }
}

for (const filePath of files) {
  const file = relative(filePath)
  const source = fs.readFileSync(filePath, 'utf8')
  if (source.length > 5 * 1024 * 1024) { warnings.push(`${file}: skipped because it exceeds 5 MB`); continue }
  inspect(file, filePath, source)
  menuLogic(file, source)
  const imports = []
  for (const match of source.matchAll(/(?:(?:import|export)[\s\S]*?from\s*|require\s*\()\s*['"]([^'"]+)['"]/g)) {
    const target = resolveImport(match[1], filePath)
    imports.push(target)
    dependencies.push({ from: file, to: target, status: statusAt(source, match.index), evidence: 'import' })
  }
  const isPage = path.extname(file) === '.vue' || /(^|\/)views?\//i.test(file) || /(^|\/)pages?\//i.test(file)
  units.push({ path: file, kind: isPage ? 'page' : /(^|\/)stores?\//i.test(file) ? 'store' : /(^|\/)hooks?|composables?\//i.test(file) ? 'hook' : /(^|\/)api|services?\//i.test(file) ? 'service' : 'module', imports: [...new Set(imports)] })

  for (const match of source.matchAll(/\b(?:axios|api|request|http)\s*\.\s*(get|post|put|patch|delete|head|options)\s*(?:<[^;\n]+?>\s*)?\(\s*([`'"])(.*?)\2/gis)) pushUsage(file, source, match, match[1], match[3], 'http_call')
  for (const match of source.matchAll(/\bfetch\s*\(\s*([`'"])(.*?)\1\s*(?:,\s*\{([\s\S]{0,500}?)\})?/gi)) {
    const method = match[3]?.match(/method\s*:\s*['"](\w+)['"]/i)?.[1] || 'GET'
    pushUsage(file, source, match, method, match[2], 'fetch')
  }
  for (const match of source.matchAll(/\b(?:url|path)\s*:\s*([`'"])(\/[^'"`]+)\1[^{}]{0,300}?\bmethod\s*:\s*['"](GET|POST|PUT|PATCH|DELETE)['"]/gi)) pushUsage(file, source, match, match[3], match[2], 'request_config')

  for (const match of source.matchAll(/\bmethod\s*:\s*['"](GET|POST|PUT|PATCH|DELETE)['"][^{}]{0,300}?\burl\s*:\s*([`'"])(\/[^'"`]+)\2/gi)) pushUsage(file, source, match, match[1], match[3], 'request_config')

  if (/router|routes/i.test(file) || /createRouter|RouteRecordRaw/.test(source)) {
    for (const match of source.matchAll(/\bpath\s*:\s*['"]([^'"]+)['"][\s\S]{0,500}?(?:component\s*:\s*(?:\(\)\s*=>\s*import\s*\(\s*)?['"]([^'"]+)['"]|name\s*:\s*['"]([^'"]+)['"])/gi)) {
      routes.push({ file, line: lineOf(source, match.index), path: match[1], component: match[2] || '', name: match[3] || '', status: statusAt(source, match.index) })
    }
  }
  const permissionPatterns = [
    /v-permission\s*=\s*["']\s*[\["']*([^"'\]\s,]+)/gi,
    /(?:hasPermission|can)\s*\(\s*["']([^"']+)["']/gi,
    /(?:permission|permissions|perms)\s*:\s*[\["']+([^"'\],]+)/gi,
  ]
  for (const pattern of permissionPatterns) for (const match of source.matchAll(pattern)) {
    permissions.push({ file, line: lineOf(source, match.index), code: match[1].trim().slice(0, 300), status: statusAt(source, match.index) })
  }
  const conditionPatterns = [
    ['role', /(?:hasRole|roles?|roleCodes?)\s*(?:\(|:|=)\s*[\["']+([^"'\],\)]+)/gi],
    ['feature', /(?:featureFlag|features?|isFeatureEnabled)\s*(?:\(|:|=)\s*[\["']+([^"'\],\)]+)/gi],
  ]
  for (const [kind, pattern] of conditionPatterns) for (const match of source.matchAll(pattern)) {
    permissions.push({ file, line: lineOf(source, match.index), code: match[1].trim().slice(0, 300), status: statusAt(source, match.index), kind })
  }
}

for (const [page, links] of pages) for (const link of links) menuHints.routes.push({page, ...link})
// Restrict discovery to public application addresses. Never index whole .env files.
function publicLocation(raw, relative = false) {
  if (!raw || /[?#\s$@{}\\]/.test(raw) || raw.startsWith('//')) return ''
  if (relative && raw.startsWith('/')) return raw
  try {
    const u = new URL(raw)
    if (!['http:', 'https:'].includes(u.protocol) || u.username || u.password) return ''
    return u.origin + u.pathname
  } catch { return '' }
}
function menuSources() {
  const envs = new Map(), endpoints = new Map(), paths = new Set()
  let hashRouter = false
  const config = (name) => {
    if (!envs.has(name)) envs.set(name,{})
    return envs.get(name)
  }
  for (const entry of fs.readdirSync(root,{ withFileTypes:true })) {
    const match = /^\.env(?:\.([\w-]+))?$/.exec(entry.name)
    if (!entry.isFile() || !match || /^(example|sample|template)$/.test(match[1])) continue
    const file = path.join(root,entry.name)
    if (fs.statSync(file).size > 262144) continue
    const source = fs.readFileSync(file,'utf8')
    for (const line of source.split(/\r?\n/)) {
      const pair = /^\s*(?:export\s+)?(?:VITE_|VUE_APP_|REACT_APP_|NEXT_PUBLIC_|NUXT_PUBLIC_)([A-Z_]+)\s*=\s*['"]?([^'"\s]+)['"]?\s*(?:#.*)?$/.exec(line)
      if (!pair) continue
      const key = pair[1].replace(/^(APP|GLOB)_/,'')
      const kind = /^(BASE_API|API_BASE|API_BASE_URL|API_URL|BASE_API_URL|BASE_URL|API_PREFIX)$/.test(key) ? 'base'
        : /^(WEB_URL|URL|SITE_URL|FRONTEND_URL|PUBLIC_URL|LOGIN_URL|WEB_BASE_URL)$/.test(key) ? 'site' : ''
      const value = publicLocation(pair[2], kind === 'base')
      if (value && kind) config(match[1] || '')[kind] = value
    }
  }
  for (const [file,{code}] of modules) {
    if (!config('').base) {
      const literal = code.match(/\bbaseURL\s*:\s*['"]([^'"]+)['"]/i)?.[1]
      if (literal) config('').base = publicLocation(literal,true)
    }
    if (/router|routes/i.test(file) || /createRouter|RouteRecordRaw/.test(code)) {
      if (/\bcreateWebHashHistory\s*\(|\bmode\s*:\s*['"]hash['"]/.test(code)) hashRouter = true
      for (const m of code.matchAll(/\bpath\s*:\s*['"](\/(?:[\w-]+\/)*(?:login|sign-in|signin))['"]/gi)) paths.add(m[1])
    }
  }
  for (const u of usages) {
    if (u.status === 'commented' || u.dynamic || !['GET','POST'].includes(u.method)) continue
    if (modules.get(u.file).masked[u.offset] === ' ') continue
    const raw = u.raw.match(/['"](https?:\/\/[^'"]+)['"]/)?.[1]
    const url = publicLocation(raw || u.path,true)
    if (!url || /(?:delete|update|remove|create|edit|add|save|export|import|assign|grant|reset|toggle|sort|upload|sync|clear|logout)/i.test(url)) continue
    const last = u.path.split('/').filter(Boolean).at(-1) || ''
    const score = /^(getRouters|getRoutes|getUserMenus?|myMenus?|userMenus?|currentMenus?|getMenuTree)$/i.test(last) ? 4
      : /^(getMenus?|menus?|routers?|routes?|menuTree|menuList|getMenuList)$/i.test(last) ? 3
      : /\/menus?\/(tree|list|current|user|all|routers?)\/?$/i.test(u.path) ? 2 : 0
    if (score) endpoints.set(u.method + url,{url, method:u.method,score})
  }
  const defaults = config('')
  const environments = [...envs].filter(([name]) => name).map(([name,config]) => ({name,...defaults,...config}))
  if (!environments.length) environments.push({name:'',...defaults})
  return { environments, login: paths.size === 1 ? (hashRouter ? '/#' : '') + [...paths][0] : '',
    endpoints: [...endpoints.values()].sort((a,b) => b.score - a.score).slice(0,30) }
}
menuHints.login = menuSources()

const result = JSON.stringify({ menuHints, lookup: buildLookup(), units, usages, routes, permissions, dependencies, warnings })
if (process.argv[3]) fs.writeFileSync(path.resolve(process.argv[3]), result)
else process.stdout.write(result)
