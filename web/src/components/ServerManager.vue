<script setup lang="ts">
import { serverText } from '../serverText'
import { t } from '../i18n'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CloudServerOutlined, ReloadOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons-vue'
import axios from 'axios'
import { api, messageOf } from '../api'
import { dateLabel, environments } from '../resources'
import type { Server } from '../types'

const props = defineProps<{ visible: boolean; open: boolean; servers: Server[]; connectedId?: number }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  connected: [server: Server]
  updated: [id: number, server?: Server]
  disconnect: []
  'servers-changed': []
}>()

const blank = () => ({ nginxMode:'auto', nginxContainer:'', environment:'other', note:'', name: '', ip: '', port: 22, username: 'root', password: '' })
const form = reactive(blank())
const editing = ref<Server>()
const containers=ref<string[]>([])
const nginxModes=computed(()=>[
  {value:'auto',label:t('自动检测')},{value:'host',label:t('宿主机')},
  {value:'docker',label:'Docker'},{value:'none',label:t('不使用 Nginx')},
])
watch(()=>[form.nginxMode,editing.value?.id,props.connectedId,props.open] as const,async ([mode,id,connected,open],_,onCleanup)=>{
  containers.value=[]
  if(!open||mode!=='docker'||!id||id!==connected) return
  let active=true
  onCleanup(()=>{active=false})
  try {
    const {data}=await api.get<string[]>('/servers/'+id+'/nginx/containers')
    if(active) containers.value=data
  } catch(e) { if(active) message.warning(messageOf(e)) }
})
const authError = ref('')
const passwordField = ref<{ focus: () => void }>()

const saving = ref(false)
const connectingId = ref<number>()
const validAddress = computed(() => isValidServerAddress(form.ip))
const working = computed(() => saving.value || connectingId.value != null)
const requiresPassword = computed(() => !editing.value || !!authError.value || form.ip.trim() !== editing.value.ip || form.port !== editing.value.port)
const canSave = computed(() => (form.nginxMode!=='docker'||/^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/.test(form.nginxContainer)) && validAddress.value && form.port > 0 && form.port <= 65535 && !!form.username.trim() && Number.isInteger(form.port) && (!requiresPassword.value || !!form.password))

function isValidServerAddress(value: string) {
  let address = value.trim()
  if (!address) return false
  if (address.includes('://')) {
    try {
      const parsed = new URL(address)
      if (!['http:', 'https:', 'ssh:'].includes(parsed.protocol) || parsed.username || parsed.password) return false
      address = parsed.hostname
    } catch {
      return false
    }
  }
  address = address.replace(/^\[|\]$/g, '').replace(/\.$/, '')
  if (/^[0-9a-f:]+$/i.test(address) && address.includes(':')) return true
  if (/^\d+(?:\.\d+){3}$/.test(address)) return address.split('.').every(part => Number(part) <= 255)
  return address.length <= 253 && address.split('.').every(label => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(label))
}

function resetForm() {
  editing.value = undefined
  authError.value = ''

  Object.assign(form, blank())
}
watch(() => props.open, open=>{if(!open) resetForm()})

function edit(server: Server, reason = '') {
  emit('update:open',true)
  editing.value = server
  authError.value = reason
  const { name, ip, port, username } = server
  Object.assign(form, { nginxMode:server.nginxMode||'auto', nginxContainer:server.nginxContainer||'', environment:server.environment||'other', note:server.note,name, ip, port, username, password: '' })
  if (reason) nextTick(() => passwordField.value?.focus())
}

function showFailure(error: unknown, server?: Server) {
  const code = axios.isAxiosError(error) && error.response?.data?.code
  if (server && (code === 'ssh_auth_failed' || code === 'credential_unavailable')) {
    edit(server, messageOf(error))
  } else {
    message.error(messageOf(error))
  }
}

function connected(server: Server, data: { syncError?: string; syncedServices?: number }) {
  emit('connected', server)
  emit('update:open', false)
  if (data.syncError) message.warning(t('已连接，但网站扫描失败：') + serverText(data.syncError))
  else message.success(t('连接成功，发现网站数：{0}', data.syncedServices || 0))
}

async function saveServer(andConnect=true) {
  if (!canSave.value || working.value) return
  const server = editing.value
  const retry = !!authError.value
  saving.value = true
  try {
    if (server) {
      const { data } = await api.put('/servers/' + server.id, form, { params: retry ? { connect: true } : undefined })
      if (!retry) emit('servers-changed')
      if (retry) connected(data.server, data)
      else {
        emit('updated', server.id, data.disconnected ? undefined : data.server)
        message.success(data.disconnected && props.connectedId === server.id ? t('修改已保存，请重新连接') : t('服务器信息已保存'))
      }
      emit('update:open',false)
    } else {
      const { data } = await api.post('/servers', form)
      emit('update:open',false)
      if(andConnect) await connect(data)
      if(!andConnect || failed.value) emit('servers-changed')
    }
  } catch (error) {
    showFailure(error, server ? { ...server, username: form.username } : undefined)
  } finally {
    saving.value = false
  }
}

async function connect(server: Server) {
  if (connectingId.value != null) return
  failed.value=undefined
  connectingId.value = server.id
  try {
    const { data } = await api.post('/servers/' + server.id + '/connect')
    connected(data.server ?? server, data)
  } catch (error) {
    failed.value=server.id
    showFailure(error, server)
  } finally {
    connectingId.value = undefined
  }
}

function remove(server: Server) {
  Modal.confirm({
    title: t('删除“{0}”？', server.name || server.ip),
    content: t('只会删除本机保存的连接信息，不会影响远程服务器。'),
    okText: t('删除'),
    okType: 'danger',
    cancelText: t('取消'),
    async onOk() {
      try { await api.delete(`/servers/${server.id}`) }
      catch(e){message.error(messageOf(e));return}
      emit('servers-changed')
      emit('updated', server.id)
      message.success(t('连接信息已删除'))
    },
  })
}
const query = ref('')
const environment = ref('')
const status = ref('')
const failed = ref<number>()
const rows = computed(() => props.servers.filter(s =>
  (!environment.value || (s.environment || 'other') === environment.value) &&
  (!status.value || (status.value === 'online') === (props.connectedId === s.id)) &&
  [s.name,s.ip,s.username,s.note].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))

function add(source?:Server) {
  resetForm()
  if (source) Object.assign(form,{...blank(),nginxMode:source.nginxMode||'auto',nginxContainer:source.nginxContainer||'',ip:source.ip,port:source.port,username:source.username,name:source.name,environment:source.environment,note:source.note})
  emit('update:open',true)
}
async function test() {
  saving.value = true
  try {
    await api.post('/servers/test',{...form,id:editing.value?.id})
    message.success(t('测试连接成功'))
  } catch(e) { message.error(messageOf(e)) }
  finally { saving.value=false }
}
defineExpose({connect,add,working,connectingId})
</script>

<template>
  <section v-if="visible" class="resources">
    <div class="res-title"><h1>{{ t('服务器管理') }}</h1><small>{{ rows.length }} / {{ servers.length }}</small>
      <a-button type="primary" :disabled="working" @click="add()"><PlusOutlined/>{{ t('新增服务器') }}</a-button>
    </div>
    <div class="res-tools">
      <a-select v-model:value="environment" :options="[{value:'',label:t('全部环境')},...Object.entries(environments).map(([value,label])=>({value,label}))]"/>
      <a-select v-model:value="status" :options="[{value:'',label:t('全部状态')},{value:'online',label:t('已连接')},{value:'offline',label:t('未连接')}]"/>
      <a-input v-model:value="query" allow-clear :placeholder="t('搜索名称或地址')"/>
      <a-button shape="circle" :title="t('刷新')" @click="emit('servers-changed')"><ReloadOutlined/></a-button>
    </div>
    <div class="res-scroll">
      <table><thead><tr><th>{{ t('服务器名称') }}</th><th>{{ t('环境') }}</th><th>{{ t('状态') }}</th><th>{{ t('最近连接') }}</th><th>{{ t('操作') }}</th></tr></thead>
        <tbody><tr v-for="s in rows" :key="s.id">
          <td><div class="res-name"><span class="res-icon backend"><CloudServerOutlined/></span><div><strong :title="s.note">{{ s.name || s.ip }}</strong><small>{{ s.username }}@{{ s.ip }}:{{ s.port }}<template v-if="s.nginxMode==='docker'"> · Docker / {{ s.nginxContainer }}</template></small></div></div></td>
          <td :class="{invalid:s.environment==='production'}">{{ environments[s.environment] || '—' }}</td>
          <td><em v-if="connectingId===s.id">{{ t('连接中…') }}</em><em v-else-if="connectedId===s.id">● {{ t('已连接') }}</em><span v-else>{{ failed===s.id?t('连接失败'):t('未连接') }}</span></td>
          <td>{{ dateLabel(s.lastConnected) }}</td>
          <td><button :disabled="working" @click="connectedId===s.id?emit('disconnect'):connect(s)">{{ connectedId===s.id?t('断开'):t('连接') }}</button>
            <a-popover trigger="click" placement="bottomRight"><button :disabled="working" :aria-label="t('操作')">•••</button>
              <template #content><div class="pick-menu compact">
                <button @click="edit(s)">{{ t('查看与编辑') }}</button>
                <button v-if="connectedId===s.id" @click="connect(s)">{{ t('重新连接') }}</button>
                <button @click="add(s)">{{ t('复制配置') }}</button>
                <button class="invalid" @click="remove(s)">{{ t('删除') }}</button>
              </div></template>
            </a-popover></td>
        </tr></tbody>
      </table><a-empty v-if="!rows.length" :description="t('暂无匹配记录')"/>
    </div>
  </section>
  <a-drawer root-class-name="jelly-drawer"
    :open="open"
    :title="authError ? t('重新登录') : editing ? t('编辑服务器') : t('新增服务器')"
    :closable="!working" :mask-closable="!working" :keyboard="!working"
    placement="right"
    :width="480"
    class="server-drawer"
    @close="emit('update:open', false)"
  >
    <div v-if="!editing" class="drawer-intro">
      <SafetyCertificateOutlined />
      <p><strong>{{ t('凭据仅保存在本机') }}</strong><span>{{ t('密码会加密保存，不会在界面中再次显示。') }}</span></p>
    </div>

    <a-form layout="vertical" class="server-form" :disabled="working" @submit.prevent="saveServer()">
      <a-alert v-if="authError" type="warning" show-icon :message="authError" :description="form.ip + ':' + form.port" />
      <a-form-item v-else :label="t('服务器地址')" :validate-status="form.ip && !validAddress ? 'error' : ''" :help="form.ip && !validAddress ? t('请输入有效的 IP、域名或 http(s) 链接') : ''" :extra="editing ? undefined : t('支持 192.168.1.10、server.example.com 或 https://server.example.com')">
        <a-input v-model:value="form.ip" inputmode="url" autocapitalize="none" :spellcheck="false" :placeholder="t('IP、域名或链接')" />
      </a-form-item>
      <a-form-item :label="t('登录账号')"><a-input v-model:value="form.username" autocomplete="username" /></a-form-item>
      <a-form-item :label="t('登录密码')" :extra="authError ? t('验证成功后会加密保存新的登录信息。') : requiresPassword ? t('新建或变更服务器地址、端口时需要输入密码。') : t('留空保留已保存的密码。')">
        <a-input-password ref="passwordField" v-model:value="form.password" autocomplete="current-password" :placeholder="requiresPassword ? t('请输入登录密码') : t('留空不修改密码')" />
      </a-form-item>
      <div v-if="!authError">

        <a-form-item :label="t('连接端口')" :extra="t('默认端口为 22')"><a-input-number v-model:value="form.port" :min="1" :max="65535" /></a-form-item>
        <a-form-item :label="t('备注名称（可选）')"><a-input v-model:value="form.name" :placeholder="t('例如：公司网站服务器')" /></a-form-item>
        <a-form-item :label="t('环境')"><a-select v-model:value="form.environment" :options="Object.entries(environments).map(([value,label])=>({value,label}))"/></a-form-item>
        <a-form-item :label="t('Nginx 运行环境')">
          <a-select v-model:value="form.nginxMode" :options="nginxModes"/>
        </a-form-item>
        <a-form-item v-if="form.nginxMode==='docker'" :label="t('Nginx 容器名称')" :extra="t('连接后可选择运行中的容器。网站和配置需使用可写的 bind 挂载。')">
          <a-auto-complete v-model:value="form.nginxContainer" placeholder="nginx" :options="containers.map(value=>({value}))"/>
        </a-form-item>
        <a-form-item :label="t('备注')"><a-textarea v-model:value="form.note"/></a-form-item>
      </div>
    </a-form>
    <template #footer>
      <div class="drawer-actions">
        <a-button v-if="!authError" :disabled="!canSave||working" @click="test">{{ t('测试连接') }}</a-button>
        <a-button v-if="!editing" :disabled="!canSave||working" @click="saveServer(false)">{{ t('保存') }}</a-button>
        <a-button type="primary" :disabled="!canSave||working" :loading="saving" @click="saveServer()">{{ authError ? t('验证并保存登录信息') : editing ? t('保存修改') : t('保存并连接') }}</a-button>
      </div>
    </template>
  </a-drawer>
</template>

<style scoped>
.server-form :deep(.ant-form-item) {margin-bottom:16px}
.server-form :deep(.ant-input-password input:focus-visible) {outline:none!important}
.drawer-actions {display:flex;align-items:center;gap:8px;flex-wrap:wrap;justify-content:flex-end;padding:6px}
.server-item {gap:4px;padding:12px 8px}
.server-item .ant-btn-text {padding-inline:8px}
.server-meta {margin-inline:5px}
.server-form .ant-alert {margin-bottom:18px}
.section-heading>span {overflow-wrap:anywhere}
@media(max-width:440px){.server-avatar {display:none}.server-item {flex-wrap:wrap}.server-meta {flex-basis:100%}}
</style>
