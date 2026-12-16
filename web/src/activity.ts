import english from './en.json'
import { api } from './api'

// Only fixed translation keys can enter the log. Never pass a field value or resource name.
const keys = new Map<string,string>()
for (const [key,value] of Object.entries(english)) {
  if (key.includes('{') || key.length>45) continue
  keys.set(key,key)
  keys.set(value,key)
}
export function observeActions(page:()=>string) {
  const log = (event:Event) => {
    const target=event.target
    if (!(target instanceof Element) || !event.isTrusted) return
    const control=target.closest<HTMLElement>('button,a,[role=tab],[role=menuitem],summary,.ant-select-item,.ant-radio-button-wrapper,.ant-switch,.ant-checkbox-wrapper')
    let action=''
    if(event.type==='change'){
      if(target.matches('input[type=file]')) action='选择文件'
      else if(target.matches('select')) action='切换选项'
      else if(target.matches('textarea,input:not([type=password],[type=checkbox],[type=radio],[type=hidden])')) action='编辑表单'
    }else if(control && !control.matches(':disabled')){
      const label=control.getAttribute('aria-label') || control.title || control.innerText || ''
      action=keys.get(label.trim()) || (control.matches('[role=tab],.ant-select-item,.ant-radio-button-wrapper')?'切换选项':'点击控件')
      if(control.matches('.language-switch')) action='切换语言'
      if(control.matches('.server-switch')) action=control.querySelector('i')?'选择服务器':'选择项目'
    }
    if(action) void api.post('/activity',{page:page(),action}).catch(()=>{})
  }
  document.addEventListener('click',log,true)
  document.addEventListener('change',log,true)
  return ()=>{
    document.removeEventListener('click',log,true)
    document.removeEventListener('change',log,true)
  }
}