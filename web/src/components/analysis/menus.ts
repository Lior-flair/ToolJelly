import type { LoginHints, MenuSource } from './menuSource'

export type Menu = { title: string; path: string; component: string; override?: string }
export type Match = Menu & { file: string; status: 'exact' | 'guess' | 'missing' | 'manual' }
type Field = 'title' | 'path' | 'component' | 'children'
type Pattern = { prefix: string; field: string; suffix: string }
export type MenuIndex = {
  menuSource?: MenuSource | null
  imports: Record<string, string[]>
  menus: Menu[]
  hints: {
    login?: LoginHints
    patterns?: Pattern[]
    fields?: Partial<Record<Field, string[]>>
    aliases?: [string, string][]
    labels?: Record<string, string>
    routes?: { page: string; route: string }[]
  }
  rows: { page: string; route: string }[]
}
const defaults = {
  title: ['meta.title','meta.label','menu_name','menuName','title','label','text','nameZh','menuTitle','resourceName','name'],
  path: ['path','route_path','menu_path','routePath','menuPath','url','router','route','menuUrl','link'],
  component: ['component','component_path','componentPath','componentKey','view','viewPath','filePath','page','componentName'],
  children: ['children','submenus','childNodes','childList','childMenus','menus','subMenus','child','items','routes','list','menuList','childrenList'],
}
function read(obj: unknown, key: string): unknown {
  for (const part of key.split('.')) {
    if (!obj || typeof obj !== 'object' || !Object.hasOwn(obj, part)) return
    obj = (obj as Record<string, unknown>)[part]
  }
  return obj
}
function first(obj: unknown, keys: string[]) {
  for (const key of keys) {
    const v = read(obj, key)
    if (typeof v === 'string' && v.trim()) return v.trim()
    if (typeof v === 'number') return String(v)
  }
  return ''
}
export function parseMenus(raw: string, hints: MenuIndex['hints'], fields: Partial<Record<Field,string>> = {}) {
  const data: unknown = JSON.parse(raw.replace(/^\uFEFF/, ''))
  const keys = (f: Field) => fields[f]?.trim() ? [fields[f]!.trim()] : [
    ...(hints.fields?.[f] || []).filter(k => f !== 'title' || !/^(id|path|component|name|code|menuId)$/i.test(k)), ...defaults[f],
    ...(f === 'component' ? (hints.patterns || []).map(p => p.field).filter(Boolean) : []),
  ]
  const title = keys('title'), path = keys('path'), component = keys('component'), children = keys('children')
  const list: Menu[] = []
  const clean = (v: string) => v.replace(/^#\//,'/').split(/[?#]/)[0]
  const visited = new Set<unknown>()
  function walk(value: unknown, parent = '', base = '', depth = 0) {
    if (!value || typeof value !== 'object' || visited.has(value) || depth > 48) return
    visited.add(value)
    if (Array.isArray(value)) {
      const byID = new Map<string, unknown>()
      const groups = new Map<unknown, unknown[]>()
      for (const item of value) {
        const id = first(item,['id','menuId','menu_id','resourceId'])
        if (id) byID.set(id,item)
      }
      for (const item of value) {
        const ancestor = byID.get(first(item,['parentId','pid','parentMenuId','parent_id','parent_menu_id']))
        if (ancestor && item !== ancestor) {
          if (!groups.has(ancestor)) groups.set(ancestor,[])
          groups.get(ancestor)!.push(item)
        }
      }
      const nested = new Set([...groups.values()].flat())
      for (const item of value) {
        if (!nested.has(item)) visit(item, parent, base, depth + 1, groups)
      }
      return
    }
    visit(value, parent, base, depth, new Map())
  }
  function visit(obj: unknown, parent: string, base: string, depth: number, groups: Map<unknown, unknown[]>) {
    if (!obj || typeof obj !== 'object' || depth > 48) return
    if (Array.isArray(obj)) return walk(obj, parent, base, depth + 1)
    const name = first(obj, title)
    const route = clean(first(obj,path))
    const view = clean(first(obj,component))
    const nested = children.map(k => read(obj,k)).filter(Array.isArray)
    const flat = groups.get(obj) || []
    const hasChildren = flat.length || nested.some(a => a.length)
    if (!name || (!route && !view && !hasChildren)) {
      for (const v of Object.values(obj)) walk(v,parent,base,depth+1)
      for (const child of flat) visit(child,parent,base,depth+1,groups)
      return
    }
    const full = [parent, name].filter(Boolean).join(' / ')
    const absolute = !route || route.startsWith('/') ? route : base.replace(/\/$/,'') + '/' + route
    if ((route || view) && (!hasChildren || (view && !/^(layout|parentview|routeview|basiclayout|blanklayout)$/i.test(view))) &&
        !/^(button|btn|action|F)$/i.test(first(obj,['menuType','type'])) && !/^https?:/i.test(route)) {
      list.push({ title: full, path: absolute, component: view })
    }
    for (const arr of nested) walk(arr,full,absolute || base,depth+1)
    for (const child of flat) visit(child,full,absolute || base,depth+1,groups)
  }
  walk(data)
  return mergeMenus([],list)
}

export function mergeMenus(existing: Menu[], incoming: Menu[]) {
  const map = new Map<string,Menu>()
  for (const item of [...existing,...incoming]) {
    const key = JSON.stringify([item.path,item.title,item.component])
    map.set(key,{ ...map.get(key), ...item })
  }
  return [...map.values()]
}

function norm(s: string) {
  return s.replaceAll('\\','/').toLowerCase().replace(/\/+/g,'/').replace(/^(?:(?:\.{0,2}|@|~|src)\/)+/,'')
    .replace(/\.(vue|tsx?|jsx?)$/,'').replace(/\/index$/,'').replace(/\/$/,'')
}
export function pageFiles(index: MenuIndex) {
  return [...new Set([...Object.keys(index.imports).filter(f => /\.(vue|jsx|tsx)$/i.test(f) || /(?:^|\/)(views?|pages?)\/.*\.[jt]s$/i.test(f)),
    ...index.rows.map(r => r.page).filter(Boolean), ...(index.hints.routes || []).map(r => r.page).filter(f => Object.hasOwn(index.imports,f))])].sort()
}
export function matchMenus(index: MenuIndex, menus: Menu[]): Match[] {
  const files = pageFiles(index)
  const exact = new Map<string,Set<string>>(), fuzzy = new Map<string,Set<string>>()
  const routes = new Map<string,Set<string>>()
  const add = (map: Map<string,Set<string>>, key: string, file: string) => {
    if (!key || !file) return
    if (!map.has(key)) map.set(key,new Set())
    map.get(key)!.add(file)
  }
  for (const file of files) {
    const key = norm(file)
    add(exact,key,file)
    add(exact,key.replace(/^(views|pages|screens)\//,''),file)
    add(fuzzy,key.split('/').pop()!,file)
  }
  for (const [alias,file] of index.hints.aliases || []) if (Object.hasOwn(index.imports,file)) add(exact,norm(alias),file)
  for (const {page,route} of [...index.rows,...(index.hints.routes || [])]) {
    if (route && Object.hasOwn(index.imports,page)) add(routes,route.toLowerCase(),page)
  }
  const available = new Set(files)
  return menus.map(menu => {
    const make = (file: string,status: Match['status']): Match => ({ ...menu,file,status })
    if (menu.override) return available.has(menu.override) ? make(menu.override,'manual') : make('','missing')
    const view = norm(menu.component), path = norm(menu.path)
    const generated = new Set<string>()
    for (const p of index.hints.patterns || []) {
      const value = /path|url/i.test(p.field) ? menu.path : menu.component || menu.path
      if (value) for (const f of exact.get(norm(p.prefix + value + p.suffix)) || []) generated.add(f)
    }
    for (const [set,status] of [
      [exact.get(view),'exact'],[routes.get(menu.path.toLowerCase()),'exact'],[generated,'guess'],
      [exact.get(path),'guess'],[fuzzy.get((view || path).split('/').pop()!),'guess'],
    ] as const) {
      if (set?.size === 1) return make([...set][0],status)
    }
    return make('','missing')
  })
}

export function menuTitle(title: string, hints: MenuIndex['hints']) {
  const labels = hints.labels || {}
  return title.split(' / ').map(key => Object.hasOwn(labels,key) ? labels[key] : key).join(' / ')
}

export function menuNames(index: MenuIndex, matches: Match[]) {
  const names = new Map<string,Match[]>()
  const parents = new Map<string,string[]>()
  for (const m of matches) {
    if (!m.file) continue
    const title = menuTitle(m.title,index.hints)
    const group = names.get(m.file) || []
    group.push({...m,title})
    names.set(m.file,group)
  }
  for (const [file,imports] of Object.entries(index.imports)) {
    for (const target of imports || []) {
      if (!parents.has(target)) parents.set(target,[])
      parents.get(target)!.push(file)
    }
  }
  const cache = new Map<string,Match[]>()
  return (file: string) => {
    if (cache.has(file)) return cache.get(file)!
    const seen = new Set([file]), queue = [file], found = new Set<Match>()
    for (const current of queue) {
      const direct = names.get(current)
      if (direct) { for (const m of direct) found.add(m); continue }
      for (const owner of parents.get(current) || []) {
        if (seen.has(owner) || /(?:^|\/)(router|routes)(?:\/|\.)/.test(owner)) continue
        seen.add(owner)
        queue.push(owner)
      }
    }
    const result = [...found]
    cache.set(file,result)
    return result
  }
}

