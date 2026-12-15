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
const files = []
function walk(directory) {
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    if (ignored.has(entry.name)) continue
    const target = path.join(directory, entry.name)
    if (entry.isDirectory()) walk(target)
    else if (entry.isFile() && extensions.has(path.extname(entry.name).toLowerCase())) files.push(target)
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
  const dynamic = /\$\{|\+/.test(rawPath)
  const detectedStatus = statusAt(source, match.index)
  usages.push({ file, line: lineOf(source, match.index), method: method.toUpperCase(), path: normalizeAPI(rawPath), raw: match[0].slice(0, 1000), status: dynamic && detectedStatus === 'active' ? 'unresolved' : detectedStatus, evidence: kind, dynamic })
}

for (const filePath of files) {
  const file = relative(filePath)
  const source = fs.readFileSync(filePath, 'utf8')
  if (source.length > 5 * 1024 * 1024) { warnings.push(`${file}: skipped because it exceeds 5 MB`); continue }
  const imports = []
  for (const match of source.matchAll(/(?:(?:import|export)[\s\S]*?from\s*|require\s*\()\s*['"]([^'"]+)['"]/g)) {
    const target = resolveImport(match[1], filePath)
    imports.push(target)
    dependencies.push({ from: file, to: target, status: statusAt(source, match.index), evidence: 'import' })
  }
  const isPage = path.extname(file) === '.vue' || /(^|\/)views?\//i.test(file) || /(^|\/)pages?\//i.test(file)
  units.push({ path: file, kind: isPage ? 'page' : /(^|\/)stores?\//i.test(file) ? 'store' : /(^|\/)hooks?|composables?\//i.test(file) ? 'hook' : /(^|\/)api|services?\//i.test(file) ? 'service' : 'module', imports: [...new Set(imports)] })

  for (const match of source.matchAll(/\b(?:axios|api|request|http)\s*\.\s*(get|post|put|patch|delete|head|options)\s*\(\s*([`'"])(.*?)\2/gis)) pushUsage(file, source, match, match[1], match[3], 'http_call')
  for (const match of source.matchAll(/\bfetch\s*\(\s*([`'"])(.*?)\1\s*(?:,\s*\{([\s\S]{0,500}?)\})?/gi)) {
    const method = match[3]?.match(/method\s*:\s*['"](\w+)['"]/i)?.[1] || 'GET'
    pushUsage(file, source, match, method, match[2], 'fetch')
  }
  for (const match of source.matchAll(/\b(?:url|path)\s*:\s*([`'"])(\/[^'"`]+)\1[\s\S]{0,300}?\bmethod\s*:\s*['"](GET|POST|PUT|PATCH|DELETE)['"]/gi)) pushUsage(file, source, match, match[3], match[2], 'request_config')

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

const result = JSON.stringify({ units, usages, routes, permissions, dependencies, warnings })
if (process.argv[3]) fs.writeFileSync(path.resolve(process.argv[3]), result)
else process.stdout.write(result)
