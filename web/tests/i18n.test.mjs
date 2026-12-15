import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { createServer } from 'vite'

const en = JSON.parse(readFileSync('src/en.json', 'utf8'))
for (const file of readdirSync('src', { recursive: true }).filter(f => /\.(ts|vue)$/.test(f))) {
  const source = readFileSync('src/' + file, 'utf8')
  for (const [, key] of source.matchAll(/\bt\('([^']+)'/g)) {
    if (/\p{Script=Han}/u.test(key)) assert.ok(en[key.replaceAll('\\\\', '\\')], file + ': ' + key)
  }
}
for (const [key, value] of Object.entries(en)) {
  assert.deepEqual(key.match(/\{\d+\}/g)?.sort(), value.match(/\{\d+\}/g)?.sort(), key)
}
const server = await createServer({ configFile: false, optimizeDeps: { noDiscovery: true }, server: { middlewareMode: true, hmr: false, ws: false } })
try {
  const { locale, t } = await server.ssrLoadModule('/src/i18n.ts')
  const { serverText } = await server.ssrLoadModule('/src/serverText.ts')
  locale.value = 'en-US'
  assert.equal(t('已选择 {0} 个文件', 12), '12 files selected')
  assert.equal(serverText('已解析 15 个代码单元和 4 个接口调用'), 'Parsed 15 source units and 4 API calls')
  assert.equal(serverText('本地目录：D:/资料'), 'Local folder: D:/资料')
  locale.value = 'zh-CN'
  assert.equal(t('工作台'), '工作台')
  assert.equal(serverText('server not found'), '未找到服务器')
  assert.equal(serverText('raw error details'), 'raw error details')
} finally {
  await server.close()
}
