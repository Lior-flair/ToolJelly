<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import {
  ApiOutlined,
  ArrowLeftOutlined,
  CheckCircleFilled,
  CheckOutlined,
  CloudServerOutlined,
  CodeOutlined,
  DatabaseOutlined,
  DisconnectOutlined,
  FileTextOutlined,
  PlusOutlined,
  ReloadOutlined,
  SaveOutlined,
  UndoOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import NginxCodeEditor from './NginxCodeEditor.vue'
import AnalysisWorkspace from './analysis/AnalysisWorkspace.vue'
import type { NginxBlock, NginxConfigFile, ProxyLocation, Server } from '../types'

type ProxyDraft = {
  key: string
  isNew: boolean
  oldLocation: string
  location: string
  upstream: string
  content: string
  originalLocation: string
  originalUpstream: string
  originalContent: string
}

const props = defineProps<{ server?: Server }>()
const emit = defineEmits<{ back: []; connect: []; disconnect: [] }>()

const activeTab = ref('analysis')
const services = ref<NginxBlock[]>([])
const files = ref<NginxConfigFile[]>([])
const selectedServiceKey = ref('')
const selectedFilePath = ref('')
const loading = ref(false)
const savingServer = ref(false)
const savingProxyKey = ref('')
const savingFile = ref(false)
const checking = ref(false)
const reloading = ref(false)
const checkToken = ref('')
const checkState = ref<'idle' | 'success' | 'error'>('idle')
const checkOutput = ref('')
const serverDraft = ref('')
const serverOriginal = ref('')
const proxyDrafts = ref<ProxyDraft[]>([])
const fileDraft = ref('')
const fileOriginal = ref('')
let proxySequence = 0

const selectedService = computed(() => services.value.find(service => serviceKey(service) === selectedServiceKey.value))
const selectedFile = computed(() => files.value.find(file => file.path === selectedFilePath.value))
const serverDirty = computed(() => !!selectedService.value && serverDraft.value !== serverOriginal.value)
const fileDirty = computed(() => !!selectedFile.value && fileDraft.value !== fileOriginal.value)
const proxiesDirty = computed(() => proxyDrafts.value.some(proxyDirty))
const hasAnyDirty = computed(() => serverDirty.value || fileDirty.value || proxiesDirty.value)

function serviceKey(service: NginxBlock) {
  return `${service.file}::${service.index}`
}

function serviceName(service: NginxBlock) {
  return service.projectTitle || service.rootPath.split('/').filter(Boolean).pop() || `网站 ${service.listenPort}`
}

function proxyDirty(proxy: ProxyDraft) {
  return proxy.isNew || proxy.location !== proxy.originalLocation || proxy.upstream !== proxy.originalUpstream || proxy.content !== proxy.originalContent
}

function proxyValid(proxy: ProxyDraft) {
  if (!/^\/[A-Za-z0-9._~/-]*$/.test(proxy.location)) return false
  try {
    const parsed = new URL(proxy.upstream)
    return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && !!parsed.hostname
  } catch {
    return false
  }
}

function defaultProxyContent(location: string, upstream: string) {
  return `location ${location} {\n  proxy_set_header Host $host;\n  proxy_set_header X-Real-IP $remote_addr;\n  proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n  proxy_pass ${upstream};\n}`
}

function clearCheck() {
  checkToken.value = ''
  checkState.value = 'idle'
  checkOutput.value = ''
}

function syncServiceEditors() {
  const service = selectedService.value
  serverOriginal.value = service?.raw || ''
  serverDraft.value = service?.raw || ''
  proxyDrafts.value = (service?.proxyLocations || []).map(proxy => ({
    key: `proxy-${++proxySequence}`,
    isNew: false,
    oldLocation: proxy.location,
    location: proxy.location,
    upstream: proxy.proxyPass,
    content: proxy.raw.trim(),
    originalLocation: proxy.location,
    originalUpstream: proxy.proxyPass,
    originalContent: proxy.raw.trim(),
  }))
}

function syncFileEditor() {
  const content = selectedFile.value?.content || ''
  fileOriginal.value = content
  fileDraft.value = content
}

async function loadConfiguration() {
  if (!props.server) {
    services.value = []
    files.value = []
    selectedServiceKey.value = ''
    selectedFilePath.value = ''
    syncServiceEditors()
    syncFileEditor()
    return
  }
  loading.value = true
  try {
    const [serviceResponse, fileResponse] = await Promise.all([
      api.get(`/servers/${props.server.id}/nginx`),
      api.get(`/servers/${props.server.id}/nginx/files`),
    ])
    services.value = serviceResponse.data
    files.value = fileResponse.data
    if (!services.value.some(service => serviceKey(service) === selectedServiceKey.value)) {
      selectedServiceKey.value = services.value[0] ? serviceKey(services.value[0]) : ''
    }
    if (!files.value.some(file => file.path === selectedFilePath.value)) {
      selectedFilePath.value = files.value[0]?.path || ''
    }
    syncServiceEditors()
    syncFileEditor()
  } catch (error) {
    message.error(`读取 Nginx 配置失败：${messageOf(error)}`)
  } finally {
    loading.value = false
  }
}

watch(() => props.server?.id, () => {
  selectedServiceKey.value = ''
  selectedFilePath.value = ''
  clearCheck()
  loadConfiguration()
})

onMounted(() => {
  if (props.server) loadConfiguration()
})

function chooseService(service: NginxBlock) {
  if (serverDirty.value || proxiesDirty.value) {
    message.warning('当前 server 有未保存修改，请先保存或重置')
    return
  }
  selectedServiceKey.value = serviceKey(service)
  syncServiceEditors()
}

function chooseFile(file: NginxConfigFile) {
  if (fileDirty.value) {
    message.warning('当前文件有未保存修改，请先保存或重置')
    return
  }
  selectedFilePath.value = file.path
  syncFileEditor()
}

function goBack() {
  if (hasAnyDirty.value) {
    message.warning('还有未保存的配置，请先保存或重置')
    return
  }
  emit('back')
}

function addProxy() {
  let suffix = 1
  let location = '/api/'
  const used = new Set(proxyDrafts.value.map(item => item.location))
  while (used.has(location)) location = `/api-${++suffix}/`
  const upstream = 'http://127.0.0.1:3000'
  proxyDrafts.value.push({
    key: `proxy-${++proxySequence}`,
    isNew: true,
    oldLocation: '',
    location,
    upstream,
    content: defaultProxyContent(location, upstream),
    originalLocation: '',
    originalUpstream: '',
    originalContent: '',
  })
}

function updateProxyLocation(proxy: ProxyDraft, value: string) {
  proxy.location = value
  proxy.content = proxy.content.replace(/(^\s*location\s+(?:(?:=|~\*?|\^~)\s+)?)([^\s{]+)/m, `$1${value}`)
}

function updateProxyTarget(proxy: ProxyDraft, value: string) {
  proxy.upstream = value
  if (/^\s*proxy_pass\s+[^;]+;/m.test(proxy.content)) {
    proxy.content = proxy.content.replace(/(^\s*proxy_pass\s+)[^;]+;/m, `$1${value};`)
  }
}

function updateProxyContent(proxy: ProxyDraft, value: string) {
  proxy.content = value
  const location = value.match(/^\s*location\s+(?:(?:=|~\*?|\^~)\s+)?([^\s{]+)/m)?.[1]
  const upstream = value.match(/^\s*proxy_pass\s+([^;]+);/m)?.[1]?.trim()
  if (location) proxy.location = location
  if (upstream) proxy.upstream = upstream
}

function resetProxy(proxy: ProxyDraft) {
  if (proxy.isNew) {
    proxyDrafts.value = proxyDrafts.value.filter(item => item.key !== proxy.key)
    return
  }
  proxy.location = proxy.originalLocation
  proxy.upstream = proxy.originalUpstream
  proxy.content = proxy.originalContent
}

async function saveProxy(proxy: ProxyDraft) {
  const service = selectedService.value
  if (!props.server || !service || !proxyValid(proxy) || !proxyDirty(proxy) || serverDirty.value || fileDirty.value) return
  savingProxyKey.value = proxy.key
  const pendingDrafts = proxyDrafts.value.filter(item => item.key !== proxy.key && proxyDirty(item)).map(item => ({ ...item }))
  try {
    await api.put(`/servers/${props.server.id}/nginx/proxy`, {
      file: service.file,
      index: service.index,
      oldLocation: proxy.oldLocation,
      location: proxy.location,
      upstream: proxy.upstream,
      content: proxy.content,
    })
    clearCheck()
    await loadConfiguration()
    for (const pending of pendingDrafts) {
      if (pending.isNew) {
        proxyDrafts.value.push(pending)
        continue
      }
      const current = proxyDrafts.value.find(item => item.oldLocation === pending.oldLocation)
      if (current) Object.assign(current, pending)
    }
    message.success(proxy.isNew ? '反向代理已新增' : '反向代理已更新')
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    savingProxyKey.value = ''
  }
}

async function saveServer() {
  const service = selectedService.value
  if (!props.server || !service || !serverDirty.value || proxiesDirty.value || fileDirty.value) return
  savingServer.value = true
  try {
    await api.put(`/servers/${props.server.id}/nginx/server`, { file: service.file, index: service.index, content: serverDraft.value })
    clearCheck()
    await loadConfiguration()
    message.success('server 配置已保存，请检查配置后再重载')
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    savingServer.value = false
  }
}

async function saveFile() {
  const file = selectedFile.value
  if (!props.server || !file || !fileDirty.value || serverDirty.value || proxiesDirty.value) return
  savingFile.value = true
  try {
    await api.put(`/servers/${props.server.id}/nginx/files`, { path: file.path, content: fileDraft.value })
    clearCheck()
    await loadConfiguration()
    message.success('配置源码已保存，请检查配置后再重载')
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    savingFile.value = false
  }
}

async function checkConfiguration() {
  if (!props.server) {
    emit('connect')
    return
  }
  if (hasAnyDirty.value) {
    message.warning('请先保存或重置所有修改，再检查服务器上的配置')
    return
  }
  checking.value = true
  clearCheck()
  try {
    const { data } = await api.post(`/servers/${props.server.id}/nginx/check`)
    checkOutput.value = data.output || ''
    if (data.success && data.token) {
      checkState.value = 'success'
      checkToken.value = data.token
      message.success('Nginx 配置检查通过')
    } else {
      checkState.value = 'error'
      message.error('Nginx 配置检查未通过')
    }
  } catch (error) {
    checkState.value = 'error'
    checkOutput.value = messageOf(error)
    message.error(checkOutput.value)
  } finally {
    checking.value = false
  }
}

async function reloadConfiguration() {
  if (!props.server || !checkToken.value) return
  reloading.value = true
  try {
    await api.post(`/servers/${props.server.id}/nginx/reload`, { token: checkToken.value })
    clearCheck()
    await loadConfiguration()
    message.success('Nginx 配置已重载')
  } catch (error) {
    clearCheck()
    message.error(messageOf(error))
  } finally {
    reloading.value = false
  }
}
</script>

<template>
  <section class="developer-page" aria-labelledby="developer-page-title">
    <header class="developer-page-header glass-panel">
      <button class="back-link developer-back" @click="goBack"><ArrowLeftOutlined />返回首页</button>
      <div class="developer-page-title"><span><CodeOutlined /></span><div><small>DEVELOPER WORKSPACE</small><h1 id="developer-page-title">开发者工作台</h1><p>{{ server ? (server.name || server.ip) : '接口分析无需连接服务器，Nginx 功能按需连接' }}</p></div></div>
      <div class="developer-top-actions">
        <span class="developer-server-status" :class="{ online: !!server }"><i></i>{{ server ? `${server.username}@${server.ip}` : '尚未连接服务器' }}</span>
        <a-button v-if="!server" type="primary" @click="emit('connect')"><CloudServerOutlined />连接服务器</a-button>
        <template v-else>
          <a-button @click="emit('connect')"><CloudServerOutlined />切换服务器</a-button>
          <a-button danger @click="emit('disconnect')"><DisconnectOutlined />断开</a-button>
          <span v-if="checkState !== 'idle'" class="check-status" :class="checkState"><CheckCircleFilled v-if="checkState === 'success'" />{{ checkState === 'success' ? '检查通过' : '检查失败' }}</span>
          <a-button :disabled="hasAnyDirty" :loading="checking" @click="checkConfiguration"><CheckOutlined />检查配置</a-button>
          <a-button type="primary" :disabled="!checkToken" :loading="reloading" @click="reloadConfiguration"><ReloadOutlined />重载配置</a-button>
        </template>
      </div>
    </header>

    <a-alert v-if="checkOutput" class="nginx-check-output" :type="checkState === 'error' ? 'error' : 'success'" show-icon :message="checkState === 'success' ? 'nginx -t 检查通过，可安全重载' : 'nginx -t 检查失败，已禁止重载'" :description="checkOutput" />

    <a-tabs v-model:active-key="activeTab" class="developer-tabs developer-page-tabs">
      <a-tab-pane key="analysis">
        <template #tab><span><DatabaseOutlined />接口影响分析</span></template>
        <AnalysisWorkspace />
      </a-tab-pane>
      <a-tab-pane key="services">
        <template #tab><span><ApiOutlined />Nginx 服务列表</span></template>
        <div v-if="!server" class="developer-connect-empty glass-panel">
          <span><CloudServerOutlined /></span><h2>连接服务器后管理 Nginx</h2><p>接口分析等本地开发工具无需连接；只有读取或修改服务器配置时才需要连接。</p><a-button type="primary" size="large" @click="emit('connect')"><CloudServerOutlined />连接服务器</a-button>
        </div>
        <a-skeleton v-else-if="loading" active :paragraph="{ rows: 10 }" />
        <div v-else class="developer-split service-workspace">
          <aside class="developer-list" aria-label="Nginx 服务">
            <button v-for="service in services" :key="serviceKey(service)" :class="{ active: selectedServiceKey === serviceKey(service) }" @click="chooseService(service)">
              <span><strong>{{ serviceName(service) }}</strong><i>:{{ service.listenPort }}</i></span><small>{{ service.rootPath || '未配置 root' }}</small>
            </button>
            <a-empty v-if="!services.length" description="没有发现 server 配置" />
          </aside>

          <main v-if="selectedService" class="server-detail">
            <header class="server-detail-header">
              <div><span class="detail-icon"><ApiOutlined /></span><span><small>NGINX SERVER</small><strong>{{ serviceName(selectedService) }}</strong></span></div>
              <div class="server-badges"><span>端口 {{ selectedService.listenPort }}</span><span :class="{ active: proxyDrafts.length }">{{ proxyDrafts.length }} 条代理</span></div>
            </header>
            <dl class="server-metadata"><div><dt>配置文件</dt><dd>{{ selectedService.file }}</dd></div><div><dt>网站目录</dt><dd>{{ selectedService.rootPath || '未配置' }}</dd></div><div><dt>Server 索引</dt><dd>#{{ selectedService.index }}</dd></div></dl>

            <section class="proxy-manager">
              <header class="section-toolbar"><div><strong>API 反向代理</strong><small>每条代理均可编辑完整 location 配置</small></div><a-button @click="addProxy"><PlusOutlined />新增代理</a-button></header>
              <div v-if="proxyDrafts.length" class="proxy-list">
                <article v-for="(proxy, index) in proxyDrafts" :key="proxy.key" class="proxy-card">
                  <header><strong>代理 {{ index + 1 }}</strong><span v-if="proxyDirty(proxy)" class="unsaved-label">有修改</span><a-button size="small" :disabled="!proxyDirty(proxy) || savingProxyKey === proxy.key" @click="resetProxy(proxy)"><UndoOutlined />{{ proxy.isNew ? '移除' : '重置' }}</a-button><a-button type="primary" size="small" :disabled="!proxyValid(proxy) || !proxyDirty(proxy) || serverDirty || fileDirty" :loading="savingProxyKey === proxy.key" @click="saveProxy(proxy)"><SaveOutlined />保存</a-button></header>
                  <div class="proxy-fields"><label><span>匹配路径</span><a-input :value="proxy.location" @update:value="updateProxyLocation(proxy, $event)" /></label><label><span>代理目标</span><a-input :value="proxy.upstream" @update:value="updateProxyTarget(proxy, $event)" /></label></div>
                  <NginxCodeEditor :model-value="proxy.content" :aria-label="`代理 ${index + 1} 完整配置`" min-height="180px" @update:model-value="value => updateProxyContent(proxy, value)" />
                </article>
              </div>
              <a-empty v-else description="尚未配置反向代理，可新增多条 API 代理" />
            </section>

            <section class="server-editor-section">
              <header class="section-toolbar"><div><strong>当前 server 完整配置</strong><small>可修改任意 server 指令</small></div><span v-if="serverDirty" class="unsaved-label">有修改</span><a-button :disabled="!serverDirty || savingServer" @click="serverDraft = serverOriginal"><UndoOutlined />重置</a-button><a-button type="primary" :disabled="!serverDirty || proxiesDirty || fileDirty" :loading="savingServer" @click="saveServer"><SaveOutlined />保存</a-button></header>
              <NginxCodeEditor v-model="serverDraft" aria-label="当前 server 完整配置" min-height="440px" />
            </section>
          </main>
        </div>
      </a-tab-pane>

      <a-tab-pane key="sources">
        <template #tab><span><FileTextOutlined />配置文件列表</span></template>
        <div v-if="!server" class="developer-connect-empty glass-panel">
          <span><CloudServerOutlined /></span><h2>连接服务器后读取配置文件</h2><p>连接成功后会在当前页面加载服务器上的 Nginx 配置，不会跳回首页。</p><a-button type="primary" size="large" @click="emit('connect')"><CloudServerOutlined />连接服务器</a-button>
        </div>
        <a-skeleton v-else-if="loading" active :paragraph="{ rows: 10 }" />
        <div v-else class="developer-split source-workspace">
          <aside class="developer-list source-list" aria-label="Nginx 配置文件">
            <button v-for="file in files" :key="file.path" :class="{ active: selectedFilePath === file.path }" :title="file.path" @click="chooseFile(file)"><FileTextOutlined /><span>{{ file.path }}</span></button>
            <a-empty v-if="!files.length" description="没有发现活动配置文件" />
          </aside>
          <main v-if="selectedFile" class="source-editor">
            <header class="source-toolbar"><div><small>当前配置文件</small><strong :title="selectedFile.path">{{ selectedFile.path }}</strong></div><span v-if="fileDirty" class="unsaved-label">有修改</span><a-button :disabled="!fileDirty || savingFile" @click="fileDraft = fileOriginal"><UndoOutlined />重置</a-button><a-button type="primary" :disabled="!fileDirty || serverDirty || proxiesDirty" :loading="savingFile" @click="saveFile"><SaveOutlined />保存</a-button></header>
            <NginxCodeEditor v-model="fileDraft" aria-label="Nginx 配置文件源码" min-height="680px" />
          </main>
        </div>
      </a-tab-pane>
    </a-tabs>
  </section>
</template>
