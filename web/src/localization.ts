import { t } from './i18n'
export interface LanguageSource {
  name: string
  paths: string[]
  values: Record<string, string>
}

// A dot separates nested keys; reject ambiguous paths instead of overwriting translations.
export function flattenTranslations(value: unknown, prefix = '', output: Record<string, string> = Object.create(null)): Record<string, string> {
  if (!value || Array.isArray(value) || typeof value !== 'object') throw new Error(t('语言 JSON 的根节点必须是对象'))
  for (const [key, child] of Object.entries(value)) {
    if (!key || key.includes('.')) throw new Error(t('嵌套 JSON 的字段不能包含空名称或点号：{0}；平铺文件请选择“平铺 key”', key))
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof child === 'string') {
      if (Object.hasOwn(output, path)) throw new Error(t('重复 key：{0}', path))
      output[path] = child
    } else if (child && !Array.isArray(child) && typeof child === 'object' && Object.keys(child).length) {
      flattenTranslations(child, path, output)
    } else throw new Error(t('key {0} 必须是字符串或非空对象（不支持数组、数字、布尔值或 null）', path))
  }
  return output
}

export function flatTranslations(value: unknown): Record<string, string> {
  if (!value || Array.isArray(value) || typeof value !== 'object') throw new Error(t('语言 JSON 的根节点必须是对象'))
  const output: Record<string, string> = Object.create(null)
  for (const [key, child] of Object.entries(value)) {
    if (!key.trim() || typeof child !== 'string') throw new Error(t('平铺 key {0} 必须对应字符串', key))
    output[key] = child
  }
  return output
}

export async function scanLanguageFiles(files: File[], layout: 'files' | 'folders', nested: boolean): Promise<{ languages: LanguageSource[], errors: string[] }> {
  const groups = new Map<string, LanguageSource>()
  const errors: string[] = []
  for (const file of [...files].sort((a, b) => a.webkitRelativePath.localeCompare(b.webkitRelativePath))) {
    if (!file.name.toLowerCase().endsWith('.json')) continue
    const parts = (file.webkitRelativePath || file.name).split('/').slice(1)
    if (parts.some(part => part.startsWith('.') || part === 'node_modules')) continue
    const name = layout === 'folders' ? (parts.length > 1 ? parts[0] : '') : file.name.replace(/\.json$/i, '')
    if (!name) continue
    const path = file.webkitRelativePath || file.name
    try {
      if (name === 'key') throw new Error(t('语言名称不能为 key'))
      const json: unknown = JSON.parse((await file.text()).replace(/^\uFEFF/, ''))
      const values = nested ? flattenTranslations(json) : flatTranslations(json)
      let group = groups.get(name)
      if (layout === 'files' && group) throw new Error(t('语言文件名重复：{0}，请选择语言文件夹模式或缩小目录范围', name))
      if (!group) { group = { name, paths: [], values: Object.create(null) }; groups.set(name, group) }
      const namespace = layout === 'folders' ? parts.slice(1).join('/').replace(/\.json$/i, '').replaceAll('/', '.') : ''
      const additions: Record<string, string> = Object.create(null)
      for (const [key, value] of Object.entries(values)) {
        const fullKey = namespace ? `${namespace}.${key}` : key
        if (Object.hasOwn(group.values, fullKey)) throw new Error(t('重复 key：{0}', fullKey))
        additions[fullKey] = value
      }
      Object.assign(group.values, additions)
      group.paths.push(path)
    } catch (error) { errors.push(`${path}：${error instanceof Error ? error.message : String(error)}`) }
  }
  return { languages: [...groups.values()].sort((a, b) => a.name.localeCompare(b.name)), errors }
}
