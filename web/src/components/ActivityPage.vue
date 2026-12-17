<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { t } from '../i18n'
import { api, messageOf } from '../api'
import { environments, type Project } from '../resources'
import type { Server } from '../types'

type Activity = { id:number; page:string; action:string; status:number; kind:string; createdAt:string }
type Release = { runtime?:string; image?:string; imageId?:string; previousImage?:string; composeFile?:string; composeProject?:string; nginxContainer?:string; id:number; serverId:number; projectId:number; host:string; root:string; port:number; unit:string; environment:string; kind:string; status:string; restorable:boolean; createdAt:string; healthUrl:string; healthSeconds:number; recovery:string }
const props=defineProps<{pages:readonly {key:string;title:string}[];server?:Server;projects:Project[]}>()
const emit=defineEmits<{busy:[value:boolean]}>()
const tab=ref('ui')
const search=ref('')
const loading=ref(false)
const events=ref<Activity[]>([])
const releases=ref<Release[]>([])
const limit=ref(60)
const labels=computed<Record<string,string>>(()=>({create:t('新建网站'),replace:t('更新网站'),rollback:t('回滚'),service:t('后端发布'),interrupted:t('已中断'),running:t('进行中'),success:t('成功'),failed:t('失败')}))
function pageName(key:string){return props.pages.find(p=>p.key===key)?.title||key}
function name(id:number){return props.projects.find(p=>p.id===id)?.name|| (id?'#'+id:t('手动上传'))}
function matches(text:string){return text.toLowerCase().includes(search.value.trim().toLowerCase())}
const actions=computed(()=>events.value.filter(e=>e.kind===tab.value&&matches(pageName(e.page)+' '+t(e.action)+' '+e.status)))
const history=computed(()=>releases.value.filter(r=>matches([name(r.projectId),r.host,r.root,r.unit,r.runtime,r.image,r.composeFile,labels.value[r.kind],environments.value[r.environment]].join(' '))))
const count=computed(()=>tab.value==='history'?history.value.length:actions.value.length)
watch([tab,search],()=>{limit.value=60})
async function refresh(){
  loading.value=true
  try {
    const [a,b]=await Promise.all([api.get('/activity'),api.get('/releases')])
    events.value=a.data||[]
    releases.value=b.data||[]
  }catch(e){message.error(messageOf(e))}
  finally{loading.value=false}
}
onMounted(refresh)
function restore(row:Release){
  Modal.confirm({
    title:t('恢复到此次发布前？'),
    content:[row.host,row.root,row.previousImage||row.unit||row.port,new Date(row.createdAt).toLocaleString(),row.image?t('将使用旧镜像重建服务，数据卷保持不变。'):row.unit?t('将替换服务文件并重启服务。'):t('将替换网站目录，保留当前版本。')].join(' · '),
    okText:t('回滚'),okType:'danger',cancelText:t('取消'),
    async onOk(){
      emit('busy',true)
      try{
        await api.post('/releases/'+row.id+'/rollback',{}, {timeout:600000})
        message.success(t('已恢复'))
      }catch(e){message.error(messageOf(e))}
      finally{emit('busy',false);await refresh()}
    }
  })
}
</script>
<template>
  <section class="resources">
    <div class="res-tools">
      <div class="res-tabs">
        <button v-for="item in [{key:'ui',title:t('页面操作')},{key:'api',title:t('接口操作')},{key:'history',title:t('部署历史')}]" :key="item.key" :class="{chosen:tab===item.key}" @click="tab=item.key">{{ item.title }}</button>
      </div>
      <a-input v-model:value="search" allow-clear :placeholder="t('搜索记录')"/>
      <a-button shape="circle" :loading="loading" :title="t('刷新')" @click="refresh"><ReloadOutlined/></a-button>
    </div>
    <p class="hint">{{ tab==='history'?t('文件快照保存在目标同级目录，容器回滚依赖服务器上的旧镜像。'):t('本机保留最近约 5000 条记录，不记录表单内容。') }}</p>
    <div class="res-scroll">
      <table v-if="tab!=='history'">
        <thead><tr><th>{{ t('时间') }}</th><th>{{ t('来源') }}</th><th>{{ t('操作') }}</th><th>{{ t('状态') }}</th></tr></thead>
        <tbody><tr v-for="e in actions.slice(0,limit)" :key="e.id">
          <td>{{ new Date(e.createdAt).toLocaleString() }}</td><td>{{ pageName(e.page)||'API' }}</td>
          <td>{{ t(e.action) }}</td><td :class="{invalid:e.status>=400}">{{ e.status||'—' }}</td>
        </tr></tbody>
      </table>
      <table v-else>
        <thead><tr><th>{{ t('时间') }}</th><th>{{ t('项目名称') }}</th><th>{{ t('目标服务器') }}</th><th>{{ t('状态') }}</th><th>{{ t('操作') }}</th></tr></thead>
        <tbody><tr v-for="r in history.slice(0,limit)" :key="r.id">
          <td>{{ new Date(r.createdAt).toLocaleString() }}<small>{{ labels[r.kind] }}</small></td>
          <td>{{ name(r.projectId) }}<small>{{ environments[r.environment] }}</small></td>
          <td>{{ r.host }}<small v-if="r.nginxContainer">Docker · {{ r.nginxContainer }}</small><template v-if="r.image">
            <small>{{ r.runtime==='compose'?'Docker Compose':'Docker' }} · {{ r.root }}</small>
            <small v-if="r.composeFile">{{ r.composeProject }} {{ r.composeFile }}</small>
            <small :title="r.imageId">{{ r.image }}</small>
            <small v-if="r.previousImage" :title="r.previousImage">{{ t('旧镜像') }} · {{ r.previousImage.slice(7,19) }}</small>
          </template><small v-else>{{ r.root }} · {{ r.unit||r.port }}</small><small v-if="r.healthUrl">{{ r.healthUrl }} · {{ r.healthSeconds }}s</small></td>
          <td :class="{invalid:r.status==='failed'}">{{ labels[r.status] }}<small v-if="r.recovery">{{ r.recovery==='restored'?t('已自动恢复'):t('需人工核查') }}</small></td>
          <td><a-button v-if="r.restorable" :disabled="server?.id!==r.serverId" @click="restore(r)">{{ t('回滚') }}</a-button><span v-else>—</span></td>
        </tr></tbody>
      </table>
      <a-empty v-if="!count&&!loading" :description="t('暂无匹配记录')"/>
    </div>
    <a-button v-if="count>limit" @click="limit+=60">{{ t('加载更多') }}</a-button>
  </section>
</template>
<style scoped>
.hint {color:var(--muted);font-size:13px}
.resources td {height:58px;text-align:left}
.resources td:last-child {text-align:right}
</style>
