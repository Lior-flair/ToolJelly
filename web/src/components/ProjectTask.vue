<script setup lang="ts">
import { computed, ref } from 'vue'
import { message } from 'ant-design-vue'
import { api, messageOf } from '../api'
import { defaultProfile, environments, type Project } from '../resources'
import type { Server } from '../types'
import { t } from '../i18n'
const props=defineProps<{project:Project;server?:Server}>()
const emit=defineEmits<{close:[];busy:[flag:boolean]}>()
const backend=props.project.kind==='backend'
const engine=ref(props.project.stack.includes('Go')?'go':'node')
const env=ref('production')
const profile=computed(()=>props.project.profiles?.[env.value]||defaultProfile())
const entry=ref('.')
const artifact=ref('')
const target=ref('')
const unit=ref('')
const healthUrl=ref('')
const healthSeconds=ref(15)
const agreed=ref(false)
const busy=ref(false)
const error=ref('')
async function start(){
  if(busy.value || !agreed.value) return
  busy.value=true
  emit('busy',true)
  error.value=''
  try {
    if(backend){
      if(!props.server) return
      await api.post('/servers/'+props.server.id+'/service-release',{
        projectId:props.project.id,artifact:artifact.value,target:target.value,unit:unit.value,
        healthUrl:healthUrl.value,healthSeconds:healthUrl.value?healthSeconds.value:0,
      },{timeout:600000})
      message.success(t('服务已更新'))
    } else {
      const response=await api.post('/analysis/projects/'+props.project.id+'/build',{
        engine:engine.value,environment:env.value,entry:entry.value,
      },{timeout:1800000,responseType:'blob'})
      const link=document.createElement('a')
      link.href=URL.createObjectURL(response.data)
      link.download=props.project.name+(engine.value==='go'?'.exe':'.zip')
      link.click()
      setTimeout(()=>URL.revokeObjectURL(link.href),30000)
      message.success(t('构建完成'))
    }
    emit('close')
  } catch(e){
    const data=(e as {response?:{data?:unknown}})?.response?.data
    error.value=messageOf(e)
    if(data instanceof Blob) {
      try{error.value=JSON.parse(await data.text()).error||error.value}catch{/* HTTP fallback */}
    }
  } finally {busy.value=false;emit('busy',false)}
}
</script>
<template>
  <a-modal open centered wrap-class-name="jelly-dialog" :title="(backend?t('后端发布'):t('构建工具'))+' · '+project.name"
    :closable="!busy" :keyboard="!busy" :mask-closable="!busy" :confirm-loading="busy"
    :ok-text="backend?t('发布并重启'):t('构建并下载')" :ok-button-props="{disabled:!agreed || (backend&&(!server||!artifact||!unit||!target))}"
    @ok="start" @cancel="!busy&&emit('close')">
    <a-form layout="vertical" :disabled="busy">
      <template v-if="backend">
        <a-alert type="warning" :message="server ? server.name+' · '+server.ip+':'+server.port : t('请先连接服务器')"/>
        <p>{{ t('更新已有 systemd 服务，目标文件须位于 /opt 或 /srv 的应用子目录。') }}</p>
        <a-form-item :label="t('本地产物相对路径')"><a-input v-model:value="artifact" placeholder="target/app.jar"/></a-form-item>
        <a-form-item :label="t('远程文件')"><a-input v-model:value="target" placeholder="/opt/app/app.jar"/></a-form-item>
        <a-form-item label="systemd"><a-input v-model:value="unit" placeholder="app.service"/></a-form-item>
        <a-form-item :label="t('HTTP 健康检查（可选）')" :extra="t('填写服务器回环地址启用自动回滚。留空仅检查启动状态。')">
          <a-input v-model:value.trim="healthUrl" allow-clear placeholder="http://127.0.0.1:8080/health"/>
        </a-form-item>
        <a-form-item v-if="healthUrl" :label="t('观察时长（秒）')" :extra="t('首次就绪等待 10 秒，之后每秒检查。非 2xx、进程退出或重启将触发回滚。')">
          <a-input-number v-model:value="healthSeconds" :min="5" :max="120" :precision="0" :placeholder="'15'"/>
        </a-form-item>
      </template>
      <template v-else>
        <a-form-item :label="t('构建方式')"><a-radio-group v-model:value="engine"><a-radio-button value="go">Go</a-radio-button><a-radio-button value="node">Node.js</a-radio-button></a-radio-group></a-form-item>
        <a-form-item v-if="engine==='go'" :label="t('入口目录')"><a-input v-model:value="entry" placeholder="cmd/server"/></a-form-item>
        <template v-else>
          <a-form-item :label="t('环境')"><a-select v-model:value="env" :options="Object.entries(environments).map(([value,label])=>({value,label}))"/></a-form-item>
          <p>{{ profile.manager }} run {{ profile.script }} → {{ profile.output }}</p>
        </template>
      </template>
      <a-checkbox v-model:checked="agreed">{{ backend?t('已核对目标文件与服务名，同意替换并重启。'):t('信任此项目并允许在本机临时副本中构建。') }}</a-checkbox>
      <a-alert v-if="error" type="error" :message="error"/>
    </a-form>
  </a-modal>
</template>
