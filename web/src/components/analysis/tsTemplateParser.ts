import { t } from '../../i18n'
import type tsType from 'typescript'

export type TypeScriptSuggestion = {
  typeNames: string[]
  rootType: string
  routeListPath: string
  fields: Record<string, string[]>
  globalPermissionPaths: string[]
  rolePaths: string[]
  confidence: number
  warnings: string[]
  routeCandidates: Array<{ path: string; score: number }>
}

type Declaration = tsType.InterfaceDeclaration | tsType.TypeAliasDeclaration | tsType.ClassDeclaration
type Candidate = { path: string; elementType: string; score: number }

export async function inferTemplateFromTypeScript(source: string, preferredRoot = '', preferredRoutePath = ''): Promise<TypeScriptSuggestion> {
  if (!source.trim()) throw new Error(t('请粘贴 TypeScript 类型定义'))
  if (source.length > 100_000) throw new Error(t('TypeScript 内容不能超过 100 KB'))

  const ts = await import('typescript')
  const file = ts.createSourceFile('template-input.ts', source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  const syntaxErrors = (file as tsType.SourceFile & { parseDiagnostics: readonly tsType.Diagnostic[] }).parseDiagnostics
  if (syntaxErrors.length) throw new Error(t('TypeScript 语法错误：{0}', ts.flattenDiagnosticMessageText(syntaxErrors[0].messageText, ' ')))

  const declarations = new Map<string, Declaration>()
  file.forEachChild(node => {
    if ((ts.isInterfaceDeclaration(node) || ts.isTypeAliasDeclaration(node) || ts.isClassDeclaration(node)) && node.name) declarations.set(node.name.text, node)
  })
  const typeNames = [...declarations.keys()]
  if (!typeNames.length) throw new Error(t('没有找到 interface、type 或实体类定义'))
  const rootType = declarations.has(preferredRoot) ? preferredRoot : chooseRoot(typeNames)

  const membersOf = (typeName: string): readonly tsType.TypeElement[] | readonly tsType.ClassElement[] => {
    const declaration = declarations.get(typeName)
    if (!declaration) return []
    if (ts.isTypeAliasDeclaration(declaration) && ts.isTypeLiteralNode(declaration.type)) return declaration.type.members
    if (ts.isInterfaceDeclaration(declaration) || ts.isClassDeclaration(declaration)) return declaration.members
    return []
  }
  const propertyName = (member: tsType.TypeElement | tsType.ClassElement) => {
    const name = member.name
    return name && (ts.isIdentifier(name) || ts.isStringLiteral(name)) ? name.text : ''
  }
  const propertyType = (member: tsType.TypeElement | tsType.ClassElement): tsType.TypeNode | undefined =>
    (member as tsType.PropertySignature | tsType.PropertyDeclaration).type
  const referenceName = (node?: tsType.TypeNode): string => {
    if (!node) return ''
    if (ts.isParenthesizedTypeNode(node)) return referenceName(node.type)
    if (ts.isUnionTypeNode(node)) return referenceName(node.types.find(item => item.kind !== ts.SyntaxKind.NullKeyword && item.kind !== ts.SyntaxKind.UndefinedKeyword))
    if (ts.isTypeReferenceNode(node) && ts.isIdentifier(node.typeName)) return node.typeName.text
    return ''
  }
  const arrayElement = (node?: tsType.TypeNode): tsType.TypeNode | undefined => {
    if (!node) return undefined
    if (ts.isArrayTypeNode(node)) return node.elementType
    if (ts.isTypeReferenceNode(node) && ts.isIdentifier(node.typeName) && ['Array', 'ReadonlyArray'].includes(node.typeName.text)) return node.typeArguments?.[0]
    return undefined
  }

  const routeFieldScore = (typeName: string) => {
    const names = membersOf(typeName).map(propertyName).map(name => name.toLowerCase())
    let score = 0
    if (names.some(name => ['path', 'url', 'routepath'].includes(name))) score += 5
    if (names.some(name => ['children', 'routes', 'items'].includes(name))) score += 3
    if (names.some(name => ['component', 'componentpath', 'view'].includes(name))) score += 2
    if (names.some(name => ['name', 'title', 'label'].includes(name))) score += 1
    return score
  }
  const candidates: Candidate[] = []
  const permissionPaths: string[] = []
  const rolePaths: string[] = []
  const visit = (typeName: string, prefix: string, depth: number, visited: Set<string>) => {
    if (depth > 6 || visited.has(typeName)) return
    const nextVisited = new Set(visited).add(typeName)
    for (const member of membersOf(typeName)) {
      const name = propertyName(member)
      if (!name) continue
      const path = prefix ? `${prefix}.${name}` : name
      const node = propertyType(member)
      const element = arrayElement(node)
      if (element) {
        const elementName = referenceName(element)
        const lower = name.toLowerCase()
        if (/permission|perms|authorit/.test(lower)) permissionPaths.push(path)
        if (/roles?|rolecodes?/.test(lower)) rolePaths.push(path)
        if (elementName && declarations.has(elementName)) candidates.push({ path, elementType: elementName, score: routeFieldScore(elementName) })
      } else {
        const nested = referenceName(node)
        if (nested && declarations.has(nested)) visit(nested, path, depth + 1, nextVisited)
      }
    }
  }
  visit(rootType, '', 0, new Set())
  candidates.sort((a, b) => b.score - a.score || a.path.length - b.path.length)
  const route = candidates.find(item => item.path === preferredRoutePath) || candidates[0]
  if (!route || route.score < 5) throw new Error(t('未识别到包含路由地址字段的数组，请确认根类型或手工配置'))

  const routeMembers = membersOf(route.elementType)
  const routeNames = routeMembers.map(propertyName).filter(Boolean)
  const choose = (aliases: string[]) => routeNames.filter(name => aliases.includes(name.toLowerCase()))
  const fields: Record<string, string[]> = {
    routeId: choose(['id', 'routeid', 'menuid', 'key']), name: choose(['name', 'title', 'label']),
    path: choose(['path', 'url', 'routepath']), component: choose(['component', 'componentpath', 'view']),
    permissions: choose(['permission', 'permissions', 'perms', 'authority']), enabled: choose(['enabled', 'visible', 'hidden', 'status']),
    redirect: choose(['redirect']), children: choose(['children', 'routes', 'items']),
  }
  const warnings: string[] = []
  if (!fields.children.length) warnings.push(t('没有识别到子路由字段，请确认该路由是否为平铺结构'))
  if (!fields.component.length) warnings.push(t('没有识别到页面组件字段，后续可能无法自动关联源码页面'))
  const competing = candidates.filter(item => item.score === route.score)
  if (competing.length > 1) warnings.push(t('发现 {0} 个同等可能的路由数组，当前选择 {1}', competing.length, route.path))
  const matchedGroups = Object.values(fields).filter(value => value.length).length
  const confidence = Math.min(98, Math.round(45 + route.score * 4 + matchedGroups * 3 - warnings.length * 5))
  return { typeNames, rootType, routeListPath: route.path, fields, globalPermissionPaths: [...new Set(permissionPaths)], rolePaths: [...new Set(rolePaths)], confidence, warnings, routeCandidates: candidates.map(item => ({ path: item.path, score: item.score })) }
}

function chooseRoot(typeNames: string[]) {
  return typeNames.find(name => /response|result|login/i.test(name)) || typeNames[0]
}
