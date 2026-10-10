import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { File } from 'node:buffer'
import ts from 'typescript'
const source = await readFile(new URL('../src/localization.ts', import.meta.url), 'utf8')
const compiled = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText
const { flattenTranslations, flatTranslations, scanLanguageFiles } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`)
function file(path, json) {
  const f = new File([typeof json === 'string' ? json : JSON.stringify(json)], path.split('/').at(-1))
  Object.defineProperty(f, 'webkitRelativePath', { value: path })
  return f
}
assert.deepEqual({ ...flattenTranslations({ common: { save: '保存', code: '0012' } }) }, { 'common.save': '保存', 'common.code': '0012' })
assert.deepEqual({ ...flatTranslations({ 'common.save': '保存' }) }, { 'common.save': '保存' })
assert.throws(() => flattenTranslations({ a: ['one'] }), /字符串/)
assert.throws(() => flattenTranslations({ 'a.b': 'one' }), /点号/)
assert.throws(() => flatTranslations({ a: { b: 'one' } }), /字符串/)
const direct = await scanLanguageFiles([file('locales/en.json', { save: 'Save' }), file('locales/zh-CN.json', { save: '保存' })], 'files', true)
assert.deepEqual(direct.languages.map(l => l.name), ['en', 'zh-CN'])
assert.equal(direct.errors.length, 0)
const folders = await scanLanguageFiles([file('locales/en/common.json', { save: 'Save' }), file('locales/en/pages/home.json', { title: 'Home' }), file('locales/zh-CN/common.json', { save: '保存' })], 'folders', true)
assert.deepEqual({ ...folders.languages[0].values }, { 'common.save': 'Save', 'pages.home.title': 'Home' })
assert.equal(folders.errors.length, 0)
const invalid = await scanLanguageFiles([file('locales/en.json', '{invalid'), file('locales/zh.json', { save: '保存' })], 'files', true)
assert.equal(invalid.errors.length, 1)
assert.equal(invalid.languages.length, 1)
const duplicates = await scanLanguageFiles([file('locales/a/en.json', { save: 'Save' }), file('locales/b/en.json', { save: 'Other' })], 'files', true)
assert.equal(duplicates.errors.length, 1)
const safe = await scanLanguageFiles([file('locales/__proto__.json', '{"__proto__":{"value":"safe"}}')], 'files', true)
assert.equal(safe.languages[0].values['__proto__.value'], 'safe')
console.log('Localization directory scanning and key conversion checks passed')
