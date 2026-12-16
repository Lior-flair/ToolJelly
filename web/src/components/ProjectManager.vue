<script setup lang="ts">
import { computed, ref } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { FolderOpenOutlined, PlusOutlined, ReloadOutlined, CodeOutlined, CloudServerOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import { t } from '../i18n'
import ProjectTask from './ProjectTask.vue'
import type { Server } from '../types'
import BuildProfiles from './BuildProfiles.vue'
import { dateLabel, kinds, type Project } from '../resources'

const props = defineProps<{projects:Project[]; current?:number; server?:Server}>()
const emit = defineEmits<{busy:[flag:boolean];refresh:[select?:number]; select:[id:number]}>()
const query = ref('')
const kind = ref('')
const status = ref('')
const activeTab = ref('basic')
const task = ref<Project>()
const draft = ref<Partial<Project>>()
const busy = ref(false)
const base = '/analysis/projects'
const rows = computed(() => props.projects.filter(p =>
  (!kind.value || p.kind === kind.value) &&
  (!status.value || (status.value==='unbound' ? !p.root : !!p.root && p.valid === (status.value === 'valid'))) &&
  [p.name,p.root,p.stack].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
function editProject(p:Project) {
  activeTab.value='basic'
  draft.value={...p, profiles:JSON.parse(JSON.stringify(p.profiles || {}))}
}
function add() {
  activeTab.value='basic'
  draft.value = {profiles:{}, name:'', key:'local-'+Date.now(),kind:'frontend',root:'',frontend:'',stack:'',description:''}
}
defineExpose({add})

async function pick(recheck=false) {
  const form = draft.value
  if (!form || busy.value) return
  busy.value = true
  try {
    const {data} = await api.post(recheck ? base+'/'+form.id+'/folder' : '/analysis/pick-project', {}, {timeout:0})
    if (data) Object.assign(form,data,{name:form.name||data.name})
  } catch(e) { message.error(messageOf(e)) }
  finally { busy.value=false }
}
async function save(select=false) {
  const form=draft.value
  if (!form?.root || !form.name?.trim() || busy.value) return
  if (props.projects.some(p=>p.id!==form.id && p.root?.toLowerCase()===form.root!.toLowerCase())) {
    return message.warning(t('项目目录已存在'))
  }
  busy.value=true
  try {
    const {data}=form.id ? await api.put(base+'/'+form.id,form) : await api.post(base,form)
    draft.value=undefined
    emit('refresh',select ? form.id||data.id : undefined)
  } catch(e) { message.error(messageOf(e)) }
  finally {busy.value=false}
}
function remove(p:Project) {
  Modal.confirm({
    title:t('删除“{0}”？',p.name),content:t('删除项目记录及分析索引，保留本地源码和文件。'),okType:'danger',
    async onOk(){
      try { await api.delete(base+'/'+p.id); emit('refresh') }
      catch(e){message.error(messageOf(e))}
    }
  })
}
async function folder(p:Project,copy=false) {
  try {
    if(copy){await navigator.clipboard.writeText(p.root); message.success(t('路径已复制'))}
    else await api.post(base+'/'+p.id+'/folder?open=true')
  } catch(e){message.error(messageOf(e))}
}
</script>

<template>
  <section class="resources">
    <div class="res-title"><h1>{{ t('项目管理') }}</h1><small>{{ rows.length }} / {{ projects.length }}</small>
      <a-button type="primary" @click="add"><PlusOutlined/>{{ t('新增项目') }}</a-button>
    </div>
    <div class="res-tools">
      <div class="res-tabs"><button :class="{chosen:!kind}" @click="kind=''">{{ t('全部') }}</button>
        <button v-for="(label,key) in kinds" :key="key" :class="{chosen:kind===key}" @click="kind=String(key)">{{ label }}</button>
      </div>
      <a-select v-model:value="status" :options="[{value:'',label:t('全部状态')},{value:'valid',label:t('正常')},{value:'missing',label:t('目录失效')},{value:'unbound',label:t('未绑定目录')}]"/>
      <a-input v-model:value="query" allow-clear :placeholder="t('搜索项目或路径')"/>
      <a-button shape="circle" :title="t('刷新')" @click="emit('refresh')"><ReloadOutlined/></a-button>
    </div>
    <div class="res-scroll">
      <table><thead><tr><th>{{ t('项目名称') }}</th><th>{{ t('类型') }}</th><th>{{ t('技术栈') }}</th><th>{{ t('最近使用') }}</th><th>{{ t('操作') }}</th></tr></thead>
      <tbody><tr v-for="p in rows" :key="p.id">
        <td><div class="res-name"><span class="res-icon" :class="p.kind"><component :is="p.kind==='frontend'?GlobalOutlined:p.kind==='backend'?CloudServerOutlined:CodeOutlined"/></span>
          <div><strong>{{ p.name }}</strong> <em v-if="current===p.id">✓ {{ t('当前') }}</em>
            <small :title="p.root">{{ p.root || t('未绑定目录') }}</small></div></div></td>
        <td>{{ kinds[p.kind] }}</td><td>{{ p.stack || '—' }}</td><td>{{ dateLabel(p.lastUsed) }}</td>
        <td><button v-if="!p.valid && p.root" class="invalid" @click="editProject(p)">{{ t('目录失效') }}</button>
          <button v-else-if="current===p.id && p.valid" @click="folder(p)">{{ t('打开') }}</button>
          <button v-else @click="emit('select',p.id)">{{ t('选择') }}</button>
          <a-popover trigger="click" placement="bottomRight"><button :aria-label="t('操作')">•••</button>
            <template #content><div class="pick-menu compact">
              <button v-if="p.root && (p.kind==='backend'||p.kind==='tool')" @click="task=p">{{ p.kind==='backend'?t('后端发布'):t('构建工具') }}</button>
              <button @click="editProject(p)">{{ t('查看与编辑') }}</button>
              <button v-if="p.valid" @click="folder(p)">{{ t('打开目录') }}</button>
              <button v-if="p.root" @click="folder(p,true)">{{ t('复制路径') }}</button>
              <button class="invalid" @click="remove(p)">{{ t('删除') }}</button>
            </div></template>
          </a-popover>
        </td>
      </tr></tbody></table>
      <a-empty v-if="!rows.length" :description="t('暂无匹配记录')"/>
    </div>
  </section>
  <ProjectTask v-if="task" :project="task" :server="server" @busy="emit('busy',$event)" @close="task=undefined"/>
  <a-modal wrap-class-name="jelly-dialog" centered :width="600" :body-style="{maxHeight:'68dvh', overflowY:'auto', paddingRight:'6px'}" :open="!!draft" :title="draft?.id?t('编辑项目'):t('新增项目')" :closable="!busy" :mask-closable="!busy" :keyboard="!busy" @cancel="draft=undefined">
    <a-form v-if="draft" layout="vertical" :disabled="busy">
      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="basic" :tab="t('基本信息')">
          <a-form-item :label="t('项目目录')" required>
            <div class="res-tools"><a-input readonly :value="draft.root" :title="draft.root"/><a-button @click="pick()"><FolderOpenOutlined/>{{ t('选择目录') }}</a-button>
            <a-button v-if="draft.id && draft.root && projects.some(p=>p.id===draft?.id && p.root===draft?.root)" @click="pick(true)">{{ t('重新识别') }}</a-button></div>
          </a-form-item>
          <a-form-item :label="t('项目名称')" required><a-input v-model:value="draft.name" :maxlength="80"/></a-form-item>
          <a-form-item :label="t('项目类型')"><a-select v-model:value="draft.kind" :options="Object.entries(kinds).map(([value,label])=>({value,label}))"/></a-form-item>
          <a-form-item :label="t('技术栈')"><a-input v-model:value="draft.stack"/></a-form-item>
          <a-form-item :label="t('前端子目录')" :extra="t('相对项目根目录，例如 web。前端项目默认使用根目录，其他类型可填 . 指定根目录。')"><a-input v-model:value="draft.frontend"/></a-form-item>
          <a-form-item :label="t('项目描述')"><a-textarea v-model:value="draft.description"/></a-form-item>
          <small v-if="draft.createdAt">{{ t('创建时间') }} · {{ dateLabel(draft.createdAt) }}</small>
        </a-tab-pane>
        <a-tab-pane v-if="draft.profiles && (draft.kind==='frontend' || draft.kind==='tool' || draft.frontend)" key="profiles" :tab="t('多环境构建配置')">
          <BuildProfiles :profiles="draft.profiles"/>
        </a-tab-pane>
      </a-tabs>
    </a-form>
    <template #footer>
      <a-button :disabled="busy" @click="draft=undefined">{{ t('取消') }}</a-button>
      <a-button :disabled="busy || !draft?.root || !draft.name?.trim()" @click="save()">{{ t('保存') }}</a-button>
      <a-button type="primary" :disabled="busy || !draft?.root || !draft.name?.trim()" @click="save(true)">{{ t('保存并选择') }}</a-button>
    </template>
  </a-modal>
</template>