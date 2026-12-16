import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
const script=readFileSync(new URL('../../internal/desktop/menu_reader.js',import.meta.url),'utf8')
const location=new URL('https://fixture.example.org/dashboard')
const window={location}
window.top=window
let result,button,click,afterRoute
window.toolJellyMenu=data=>{result=JSON.parse(data)}
const link=(title,href)=>({
  textContent:title, matches:()=>false, closest(s){return s==='form'?null:this},
  querySelector:()=>null, getAttribute:key=>key==='href'?href:null,
})
const document={
  body:{appendChild(el){button=el}},
  addEventListener(_,fn){click=fn},
  createElement:()=>({style:{}}),
  querySelectorAll:()=>[
    link('Admin','/#/admin?private=value'),
    link('Users','/users?query=value'),
    link('External','https://other.example.org/'),
  ],
}
runInNewContext('('+script+')(location.origin,true)',{
  URL,window,location,document,addEventListener:(_,fn)=>fn(),setTimeout:fn=>{afterRoute=fn}
})
button.onclick({isTrusted:false})
assert.equal(result,undefined)
click({isTrusted:true,target:link('Dashboard','')})
location.hash='#/reports?private=value'
afterRoute()
button.onclick({isTrusted:true})
assert.deepEqual(result,[{title:'Dashboard',path:'/reports'},{title:'Admin',path:'/admin'},{title:'Users',path:'/users'}])
