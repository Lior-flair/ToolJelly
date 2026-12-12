import assert from 'node:assert/strict'
import { createServer } from 'vite'

const server = await createServer({ configFile: false, optimizeDeps: { noDiscovery: true }, server: { middlewareMode: true, hmr: false } })
try {
  const { encode, defaults, draw } = await server.ssrLoadModule('/src/qrcode.ts')
  const matrix = encode(defaults.text, defaults.level, defaults.version)
  assert.equal(matrix.getModuleCount(), 41)
  assert.throws(() => encode(' ', 'H', 1), /请输入/)
  assert.throws(() => encode('x'.repeat(3000), 'L', 1), /过长/)
  assert.ok(encode('中文🙂'.repeat(20), 'H', 1).getModuleCount() > 21)

  const calls = []
  const ctx = new Proxy({}, {
    get: (_, method) => (...args) => {
      calls.push([method, ...args])
      if (method === 'measureText') return { width: 140 }
    }
  })
  const canvas = { getContext: () => ctx, toDataURL: () => 'data:image/png;base64,' }
  const count = mode => {
    calls.length = 0
    draw(canvas, matrix, { ...defaults, mode })
    return calls.filter(([method]) => method === 'roundRect').length
  }
  const normal = count(0)
  assert.ok(calls.some(([method]) => method === 'arcTo'))
  const box = count(2)
  assert.ok(calls.some(([method, text]) => method === 'fillText' && text === defaults.label))
  assert.ok(normal > box && box > count(1))
  const div = draw(canvas, matrix, { ...defaults, render: 'div' })
  assert.equal(div.cells.length, normal)
  assert.equal(div.unit, 9)
} finally {
  await server.close()
}
