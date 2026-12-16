function readPortalMenus(origin,en){
 if (window.top!==window || location.origin!==new URL(origin).origin) return
 addEventListener("DOMContentLoaded",()=>{
 const button=document.createElement("button")
 button.type="button"
 button.style.cssText="position:fixed;right:22px;bottom:24px;z-index:2147483647;border:1px solid #ffffff70;border-radius:20px;background:#175cd3;color:white;padding:12px 20px;box-shadow:0 6px 24px #1234;cursor:pointer;font:14px system-ui"
 const selector='nav a,aside a,[role=navigation] a,[role=menuitem],.el-menu-item,.ant-menu-item,.sidebar a,.menu a'
 const visited=new Map()
 const titleOf=el=>(el.getAttribute('aria-label')||el.textContent||'').trim().replace(/\s+/g,' ').slice(0,200)
 const routeOf=url=>url.hash.startsWith('#/')?url.hash.slice(1).split('?')[0]:url.pathname
 let navigation=0
 // Some SPA menus expose no href. Match only a user-clicked menu to a same-origin route change.
 document.addEventListener('click',event=>{
   const el=event.target.closest?.(selector)
   if(!event.isTrusted||!el||el.closest('form')||el.querySelector('input,textarea'))return
   const title=titleOf(el),before=routeOf(location),id=++navigation
   setTimeout(()=>{
     const path=routeOf(location)
     if(id===navigation && title && path!==before && location.origin===new URL(origin).origin){
       visited.set(path,{title,path})
       button.textContent=(en?'Read page menus':'读取页面菜单')+' · '+visited.size
     }
   },550)
 },true)
 button.textContent=en?"Read page menus":"读取页面菜单"
 button.onclick=event=>{
 if(!event.isTrusted || location.origin!==new URL(origin).origin) return
 const menus=[...visited.values()]
 for(const el of document.querySelectorAll(selector)){
 if(el.matches('.el-sub-menu,.ant-menu-submenu') || el.closest('form') || el.querySelector('input,textarea'))continue
 const link=el.closest('a')||el.querySelector('a')
 let path=link?.getAttribute('href')||el.getAttribute('data-path')||el.getAttribute('data-route')||el.getAttribute('index')||''
 if(!path || path==='#' || /^\d+(-\d+)*$/.test(path))continue
 try{
 const url=new URL(path,location.href)
 if(url.origin!==location.origin || url.protocol!==location.protocol)continue
 path=routeOf(url)
 }catch{continue}
 const title=titleOf(el)
 if(title && path)menus.push({title,path})
 }
 if(!menus.length){
 button.textContent=en?"Expand the menu and retry":"请展开导航后重试"
 return
 }
 window.toolJellyMenu(JSON.stringify(menus.slice(0,10000)))
 }
 document.body.appendChild(button)
 },{once:true})
}
