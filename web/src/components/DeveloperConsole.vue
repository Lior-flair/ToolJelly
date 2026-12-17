<script setup lang="ts">
import { t } from '../i18n'
import FieldHint from './FieldHint.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import {
  ApiOutlined, SearchOutlined, GlobalOutlined,
  CheckCircleFilled,
  CheckOutlined,
  CloudServerOutlined,
  DisconnectOutlined,
  FileTextOutlined,
  PlusOutlined,
  ReloadOutlined,
  SaveOutlined,
  UndoOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import NginxCodeEditor from './NginxCodeEditor.vue'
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
const emit = defineEmits<{ connect: []; disconnect: [] }>()

const sections = computed(() => ([
  { key: 'services', title: t('网站配置'), icon: GlobalOutlined },
  { key: 'proxy', title: t('反向代理'), icon: ApiOutlined },
  { key: 'sources', title: t('配置文件'), icon: FileTextOutlined },
] as const))
const activeTab = ref<typeof sections.value[number]['key']>('services')
const serviceQuery = ref('')
const fileQuery = ref('')
const services = ref<NginxBlock[]>([])
const files = ref<NginxConfigFile[]>([])
const selectedServiceKey = ref('')
const selectedFilePath = ref('')
const loading = ref(false)
let loadSequence = 0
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

const visibleServices = computed(() => services.value.filter(site =>
  [serviceName(site), site.listenPort, site.rootPath].join(' ').toLowerCase().includes(serviceQuery.value.trim().toLowerCase())))
const visibleFiles = computed(() => files.value.filter(file => file.path.toLowerCase().includes(fileQuery.value.trim().toLowerCase())))
const selectedService = computed(() => services.value.find(service => serviceKey(service) === selectedServiceKey.value))
const selectedFile = computed(() => files.value.find(file => file.path === selectedFilePath.value))
const serverDirty = computed(() => !!selectedService.value && serverDraft.value !== serverOriginal.value)
const configReadOnly=computed(()=>files.value.some(file=>file.path===selectedService.value?.file && file.readOnly))
const fileDirty = computed(() => !!selectedFile.value && fileDraft.value !== fileOriginal.value)
const proxiesDirty = computed(() => proxyDrafts.value.some(proxyDirty))
const hasAnyDirty = computed(() => serverDirty.value || fileDirty.value || proxiesDirty.value)

function serviceKey(service: NginxBlock) {
  return `${service.file}::${service.index}`
}

function serviceName(service: NginxBlock) {
  return service.projectTitle || service.rootPath.split('/').filter(Boolean).pop() || t('网站 {0}', service.listenPort)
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
  const request = ++loadSequence
  if (!props.server) {
    loading.value = false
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
    if (request !== loadSequence) return
    services.value = serviceResponse.data ?? []
    files.value = fileResponse.data ?? []
    if (!services.value.some(service => serviceKey(service) === selectedServiceKey.value)) {
      selectedServiceKey.value = services.value[0] ? serviceKey(services.value[0]) : ''
    }
    if (!files.value.some(file => file.path === selectedFilePath.value)) {
      selectedFilePath.value = files.value[0]?.path || ''
    }
    syncServiceEditors()
    syncFileEditor()
  } catch (error) {
    if (request !== loadSequence) return
    message.error(t('读取 Nginx 配置失败：{0}', messageOf(error)))
  } finally {
    if (request === loadSequence) loading.value = false
  }
}

watch(() => props.server?.id, () => {
  services.value = []
  files.value = []
  selectedServiceKey.value = ''
  selectedFilePath.value = ''
  syncServiceEditors()
  syncFileEditor()
  clearCheck()
  loadConfiguration()
})

onMounted(() => {
  if (props.server) loadConfiguration()
})

function chooseService(service: NginxBlock) {
  if (serverDirty.value || proxiesDirty.value) {
    message.warning(t('当前 server 有未保存修改，请先保存或重置'))
    return
  }
  selectedServiceKey.value = serviceKey(service)
  syncServiceEditors()
}

function chooseFile(file: NginxConfigFile) {
  if (fileDirty.value) {
    message.warning(t('当前文件有未保存修改，请先保存或重置'))
    return
  }
  selectedFilePath.value = file.path
  syncFileEditor()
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
    message.success(proxy.isNew ? t('反向代理已新增') : t('反向代理已更新'))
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
    message.success(t('server 配置已保存，请检查配置后再重载'))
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
    message.success(t('配置源码已保存，请检查配置后再重载'))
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
    message.warning(t('请先保存或重置所有修改，再检查服务器上的配置'))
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
      message.success(t('Nginx 配置检查通过'))
    } else {
      checkState.value = 'error'
      message.error(t('Nginx 配置检查未通过'))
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
  if (!props.server || !checkToken.value || hasAnyDirty.value) return
  reloading.value = true
  try {
    await api.post(`/servers/${props.server.id}/nginx/reload`, { token: checkToken.value })
    clearCheck()
    await loadConfiguration()
    message.success(t('Nginx 配置已重载'))
  } catch (error) {
    clearCheck()
    message.error(messageOf(error))
  } finally {
    reloading.value = false
  }
}
const pending = computed(() => !!savingProxyKey.value || savingFile.value || savingServer.value || checking.value || reloading.value)
const modified = computed(() => serverDirty.value ? 'services' : proxiesDirty.value ? 'proxy' : fileDirty.value ? 'sources' : '')
watch(hasAnyDirty, dirty => { if (dirty) clearCheck() })
watch(() => props.server?.id, () => { serviceQuery.value = ''; fileQuery.value = '' })
defineExpose({ dirty: hasAnyDirty, pending })
</script>

<template>
  <section class="developer-page" aria-labelledby="developer-page-title">
    <header class="workspace-heading">
      <div><h1 id="developer-page-title">{{ t('开发者工作台') }}</h1>
        <p>{{ server ? (server.name || server.ip) + ' · ' + t('网站数：{0} · 配置文件数：{1}', services.length, files.length) : t('连接服务器后管理网站配置和反向代理。') }}</p>
      </div>
      <div v-if="server" class="developer-top-actions">
        <a-button :disabled="hasAnyDirty || pending" @click="emit('connect')"><CloudServerOutlined /> {{ t('切换服务器') }}</a-button>
        <a-button :disabled="hasAnyDirty || pending" @click="emit('disconnect')"><DisconnectOutlined /> {{ t('断开') }}</a-button>
      </div>
    </header>
    <div v-if="!server" class="dev-welcome glass-panel">
      <CloudServerOutlined /><h2>{{ t('连接网站服务器') }}</h2>
      <p>{{ t('编辑网站配置、管理代理规则，或查看完整配置文件。') }}</p>
      <a-button type="primary" size="large" @click="emit('connect')">{{ t('选择服务器') }}</a-button>
    </div>
    <template v-else>
    <div class="dev-command">
      <div class="dev-segments" role="group" :aria-label="t('配置类型')">
        <button v-for="section in sections" :key="section.key" :aria-pressed="activeTab === section.key"
          :disabled="pending || (!!modified && modified !== section.key)" @click="activeTab = section.key">
          <component :is="section.icon" />{{ section.title }}
        </button>
      </div>
      <div class="dev-tools">
        <span v-if="hasAnyDirty" class="unsaved-label">{{ t('有未保存修改') }}</span>
        <span v-else-if="checkState === 'success'"><CheckCircleFilled /> {{ t('检查通过') }}</span>
        <a-button :disabled="hasAnyDirty || pending || loading" :loading="checking" @click="checkConfiguration"><CheckOutlined />{{ t('检查配置') }}</a-button>
        <a-button type="primary" :disabled="hasAnyDirty || !checkToken || pending" :loading="reloading" @click="reloadConfiguration"><ReloadOutlined />{{ t('重载配置') }}</a-button>
      </div>
    </div>
    <a-alert v-if="checkOutput" class="nginx-check-output" :type="checkState === 'error' ? 'error' : 'success'" show-icon :message="checkState === 'success' ? t('nginx -t 检查通过，可安全重载') : t('nginx -t 检查失败，已禁止重载')" :description="checkOutput" />

    <a-skeleton v-if="loading" active :paragraph="{rows: 8}" />
    <div v-else-if="activeTab !== 'sources'" class="developer-split service-workspace">
          <aside class="developer-list" :aria-label="t('Nginx 服务')">
            <a-input v-model:value="serviceQuery" :placeholder="t('搜索网站或端口')" allow-clear><template #prefix><SearchOutlined /></template></a-input>
            <button v-for="service in visibleServices" :key="serviceKey(service)" :class="{ active: selectedServiceKey === serviceKey(service) }" @click="chooseService(service)">
              <span><strong>{{ serviceName(service) }}</strong><i>:{{ service.listenPort }}</i></span><small>{{ service.rootPath || t('未配置 root') }}</small>
            </button>
            <a-empty v-if="!visibleServices.length" :description="t('没有匹配的网站')" />
          </aside>

          <main v-if="selectedService" class="server-detail">
            <header class="server-detail-header">
              <div><span class="detail-icon"><ApiOutlined /></span><span><small>{{ t('当前网站') }}</small><strong>{{ serviceName(selectedService) }}</strong></span></div>
              <div class="server-badges"><span v-if="selectedService.container">Docker · {{ selectedService.container }}</span><span v-if="configReadOnly">{{ t('仅查看') }}</span><span>{{ t('端口') }} {{ selectedService.listenPort }}</span><span :class="{ active: proxyDrafts.length }">{{ proxyDrafts.length }} {{ t('条代理') }}</span></div>
            </header>
            <dl class="server-metadata"><div><dt>{{ t('配置文件') }}</dt><dd>{{ selectedService.file }}</dd></div><div><dt>{{ t('网站目录') }}<FieldHint text="Nginx root" /></dt><dd>{{ selectedService.rootPath || t('未配置') }}</dd></div><div><dt>{{ t('网站序号') }}<FieldHint :text="t('Server 配置块索引')" /></dt><dd>#{{ selectedService.index }}</dd></div></dl>

            <section v-if="activeTab === 'proxy'" class="proxy-manager">
              <header class="section-toolbar"><div><strong>{{ t('代理规则') }}</strong><small>{{ t('设置路径与目标地址，按需展开完整配置') }}</small></div><a-button @click="addProxy"><PlusOutlined />{{ t('新增代理') }}</a-button></header>
              <div v-if="proxyDrafts.length" class="proxy-list">
                <article v-for="(proxy, index) in proxyDrafts" :key="proxy.key" class="proxy-card">
                  <header><strong>{{ t('代理') }} {{ index + 1 }}</strong><span v-if="proxyDirty(proxy)" class="unsaved-label">{{ t('有修改') }}</span><a-button size="small" :disabled="!proxyDirty(proxy) || savingProxyKey === proxy.key" @click="resetProxy(proxy)"><UndoOutlined />{{ proxy.isNew ? t('移除') : t('重置') }}</a-button><a-button type="primary" size="small" :disabled="configReadOnly || !proxyValid(proxy) || !proxyDirty(proxy) || serverDirty || fileDirty" :loading="savingProxyKey === proxy.key" @click="saveProxy(proxy)"><SaveOutlined />{{ t('保存') }}</a-button></header>
                  <div class="proxy-fields"><label><span>{{ t('匹配路径') }}<FieldHint text="Nginx location" /></span><a-input :value="proxy.location" @update:value="updateProxyLocation(proxy, $event)" /></label><label><span>{{ t('代理目标') }}<FieldHint text="Nginx proxy_pass" /></span><a-input :value="proxy.upstream" @update:value="updateProxyTarget(proxy, $event)" /></label></div>
                  <details class="proxy-code"><summary>{{ t('完整配置') }}</summary><NginxCodeEditor :model-value="proxy.content" :aria-label="t('代理 {0} 完整配置', index + 1)" min-height="180px" @update:model-value="value => updateProxyContent(proxy, value)" /></details>
                </article>
              </div>
              <a-empty v-else :description="t('尚未配置反向代理，可新增多条 API 代理')" />
            </section>

            <section v-else class="server-editor-section">
              <header class="section-toolbar"><div><strong>{{ t('网站配置') }}<FieldHint :text="t('当前 Nginx server 配置块')" /></strong><small>{{ t('保存后请检查并重载配置') }}</small></div><span v-if="serverDirty" class="unsaved-label">{{ t('有修改') }}</span><a-button :disabled="!serverDirty || savingServer" @click="serverDraft = serverOriginal"><UndoOutlined />{{ t('重置') }}</a-button><a-button type="primary" :disabled="configReadOnly || !serverDirty || proxiesDirty || fileDirty" :loading="savingServer" @click="saveServer"><SaveOutlined />{{ t('保存') }}</a-button></header>
              <NginxCodeEditor v-model="serverDraft" :aria-label="t('当前 server 完整配置')" min-height="440px" />
            </section>
          </main>
        </div>
    <div v-else class="developer-split source-workspace">
          <aside class="developer-list source-list" :aria-label="t('Nginx 配置文件')">
            <a-input v-model:value="fileQuery" :placeholder="t('搜索文件路径')" allow-clear><template #prefix><SearchOutlined /></template></a-input>
            <button v-for="file in visibleFiles" :key="file.path" :class="{ active: selectedFilePath === file.path }" :title="file.path" @click="chooseFile(file)"><FileTextOutlined /><span><strong>{{ file.path.split('/').pop() }}</strong><small>{{ file.path }}</small></span></button>
            <a-empty v-if="!visibleFiles.length" :description="t('没有匹配的配置文件')" />
          </aside>
          <main v-if="selectedFile" class="source-editor">
            <header class="source-toolbar"><div><small>{{ t('当前配置文件') }}</small><strong :title="selectedFile.path">{{ selectedFile.path }}{{ selectedFile.readOnly ? ' · '+t('仅查看') : '' }}</strong></div><span v-if="fileDirty" class="unsaved-label">{{ t('有修改') }}</span><a-button :disabled="!fileDirty || savingFile" @click="fileDraft = fileOriginal"><UndoOutlined />{{ t('重置') }}</a-button><a-button type="primary" :disabled="selectedFile.readOnly || !fileDirty || serverDirty || proxiesDirty" :loading="savingFile" @click="saveFile"><SaveOutlined />{{ t('保存') }}</a-button></header>
            <NginxCodeEditor v-model="fileDraft" :aria-label="t('Nginx 配置文件源码')" min-height="min(600px, 58vh)" />
          </main>
        </div>
    </template>
  </section>
</template>
