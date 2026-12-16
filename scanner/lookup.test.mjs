import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import test from 'node:test'

test('lookup follows imported methods, actions and shared components', t => {
  const dir = mkdtempSync(path.join(os.tmpdir(), 'lookup-'))
  t.after(() => rmSync(dir, { recursive: true, force: true }))
  function source(file, code) {
    const target = path.join(dir, file)
    mkdirSync(path.dirname(target), { recursive: true })
    writeFileSync(target, code)
  }
  source('package.json', '{}')
  source('src/api.ts', `
    export const list = () => api.get('/users/list')
    export function remove() { return request({ method: 'DELETE', url: '/users/remove' }) }
    // fetch('/obsolete')
    const example = "api.get('/example')" // fetch('/ignored')
  `)
  source('src/router.ts', `[{ path: '/users', name: 'Users', component: () => import('./views/Users.vue'), meta: { title: '用户管理' } }]`)
  source('src/views/Users.vue', `<script setup>
    import { list as query, remove } from '@/api'
    import Picker from '../components/Picker.vue'
    function load() { query() }
    onMounted(load)
  </script><template><button @click="load">查询</button><Picker /></template>`)
  source('src/components/Picker.vue', `<script setup>
    import { remove } from '../api'
    function erase() { if (allowed) { remove() } }
  </script><template><button @click="erase">删除</button></template>`)
  source('src/pages/Tasks.vue', `<script setup>
    import Picker from '../components/Picker.vue'
  </script><template><picker /></template>`)
  source('src/locales/zh-CN.json', JSON.stringify({menu:{users:'账号管理'}}))
  source('.env.test','VITE_WEB_URL=https://portal.example.org\nVITE_APP_BASE_API=/api\nVITE_PRIVATE_TOKEN=excluded')
  source('.env.production','VITE_WEB_URL=https://portal.example.org?key=excluded\nVITE_API_URL=https://service.example.org/v1')
  source('src/routes.ts', "const router = { history:createWebHashHistory(), routes:[{path:'/login'}] }")
  source('src/navigation.ts', "api.get('/getRouters'); api.post('/menu/delete'); // api.get('/getMenus')")
  source('src/menu.ts', "const map = { Account: () => import('./views/Users.vue') }; const build = menu => ({title:menu.caption,children: menu.nodes,component: modules[`/src/views/${menu.screen}s.vue`]})")
  const { lookup, menuHints } = JSON.parse(execFileSync(process.execPath, [fileURLToPath(new URL('./src/scanner.mjs', import.meta.url)), dir]))
  assert.equal(menuHints.labels['menu.users'],'账号管理')
  assert.deepEqual(menuHints.fields.title,['caption'])
  assert.deepEqual(menuHints.fields.children,['nodes'])
  assert.deepEqual(menuHints.patterns,[{prefix:'/src/views/',field:'screen',suffix:'s.vue'}])
  assert.deepEqual(menuHints.aliases,[['Account','src/views/Users.vue']])
  assert.equal(JSON.stringify(menuHints).includes('excluded'),false)
  assert.equal(menuHints.login.login,'/#/login')
  assert.deepEqual(menuHints.login.endpoints,[{url:'/getRouters',method:'GET',score:4}])
  assert.equal(menuHints.login.environments.find(e=>e.name==='test').base,'/api')
  assert.equal(lookup.filter(r => r.file !== 'src/navigation.ts').length, 4, JSON.stringify(lookup))
  const direct = lookup.filter(r => !r.indirect && r.page)
  assert.deepEqual(direct.map(r => r.event).sort(), ['click', 'load'])
  assert.ok(direct.every(r => r.title === '用户管理' && r.path === '/users/list' && r.route === '/users'))
  const shared = lookup.filter(r => r.indirect)
  assert.deepEqual(shared.map(r => r.page).sort(), ['src/pages/Tasks.vue', 'src/views/Users.vue'])
  assert.ok(shared.every(r => r.method === 'DELETE' && r.label === '删除'))
  assert.ok(shared.every(r => r.callFile === 'src/components/Picker.vue' && r.callLine === 3))
  assert.ok(shared.every(r => r.handler === 'erase'))
})
