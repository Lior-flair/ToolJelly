import assert from 'node:assert/strict'
import { createServer } from 'vite'
const server = await createServer({ configFile: false, optimizeDeps: { noDiscovery: true }, server: { middlewareMode: true, hmr: false, ws: false } })
const { parseMenus, matchMenus, menuNames, mergeMenus } = await server.ssrLoadModule('/src/components/analysis/menus.ts').finally(() => server.close())

const users = 'src/views/admin/Users.vue'
const dialog = 'src/views/admin/modules/Edit.vue'
const index = {
  rows: [{page: users,route:'/admin/users'}],
  imports: { [users]: [dialog], [dialog]: [users], 'src/views/shop/Users.vue': [] },
  hints: { labels: { 'menu.users':'用户管理' }, fields:{title:['caption']}, patterns:[{prefix:'/src/views/admin/',field:'screen',suffix:'s.vue'}] },
}
const menus = parseMenus(JSON.stringify({token:'ignore',data:{menus:[
  {id:2,parentId:1,caption:'menu.users',path:'users'},
  {id:1,caption:'系统',path:'/admin'},
  {id:3,caption:'编辑',screen:'User'},
  {id:4,caption:'同名页面',component:'Users'},
]}}),index.hints)
assert.equal(menus.length,3)
const matches = matchMenus(index,menus)
assert.equal(matches[0].file,users)
assert.equal(matches[0].path,'/admin/users')
assert.equal(matches[1].status,'guess')
assert.equal(matches[2].status,'missing')
assert.deepEqual(menuNames(index,matches)(dialog).map(m=>m.title),['系统 / 用户管理','编辑'])
assert.equal(mergeMenus(menus,menus).length,3)
assert.equal(matchMenus(index,[{...menus[2],override:users}])[0].status,'manual')
assert.equal(matchMenus(index,[{...menus[2],override:'missing.vue'}])[0].status,'missing')
assert.deepEqual(parseMenus('{"data":[{"custom":"配置","loc":"admin/Users"}]}',{}, {title:'custom',component:'loc'}),[{title:'配置',component:'admin/Users',path:''}])
console.log('Menu hierarchy, routing, inference, overrides and component ownership passed')

const wrapped = parseMenus(JSON.stringify({result:[{menu_id:2,parent_menu_id:1,menu_name:'Users',route_path:'users'},{menu_id:1,menu_name:'Admin',menu_path:'#/admin/'}]}),{})
assert.deepEqual(wrapped,[{title:'Admin / Users',path:'/admin/users',component:''}])
assert.equal(parseMenus('[{"meta":{"label":"Home"},"path":"#/home?tab=1"}]',{})[0].path,'/home')
