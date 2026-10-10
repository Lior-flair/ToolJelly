<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import {
  ArrowLeftOutlined,
  CheckCircleFilled,
  CloudUploadOutlined,
  CodeOutlined,
  CopyOutlined,
  DeleteOutlined,
  ExportOutlined,
  FileZipOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  LoadingOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  SettingOutlined,
  StopOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import type { NginxBlock, Server } from '../types'

type Mode = 'create' | 'replace'
type Phase = 'form' | 'deploying' | 'success'
type StageState = 'wait' | 'running' | 'done' | 'error'
type Suggestion = {
  port: number
  root: string
  renamed: boolean
  firewallEnabled: boolean
  firewallKind: string
  portAllowed: boolean
}
type DeployEvent = {
  type?: 'stage' | 'progress' | 'command_start' | 'command_output' | 'heartbeat' | 'command_exit'
  stage: string
  status: 'running' | 'done' | 'error'
  message?: string
  path?: string
  loaded?: number
  total?: number
  loadedBytes?: number
  totalBytes?: number
  current?: number
  unit?: string
  command?: string
  stream?: 'stdout' | 'stderr' | 'system'
  text?: string
  elapsedSeconds?: number
  exitCode?: number
}
type TerminalLine = { kind: 'command' | 'stdout' | 'stderr' | 'system'; text: string }

const props = defineProps<{ server: Server; mode: Mode }>()
const emit = defineEmits<{ back: []; finished: [] }>()

const phase = ref<Phase>('form')
const step = ref(0)
const services = ref<NginxBlock[]>([])
const servicesLoading = ref(true)
const serviceQuery = ref('')
const selectedKey = ref('')
const siteName = ref('')
const files = ref<File[]>([])
const fileInput = ref<HTMLInputElement>()
const folderInput = ref<HTMLInputElement>()
const dragging = ref(false)
const preparing = ref(false)
const suggestion = ref<Suggestion>()
const busy = ref(false)
const uploadPercent = ref(0)
const overallPercent = ref(0)
const stageStates = ref<Record<string, StageState>>({})
const stageMessages = ref<Record<string, string>>({})
const logs = ref<TerminalLine[]>([])
const terminalRef = ref<HTMLElement>()
const terminalPinned = ref(true)
const currentCommand = ref('准备部署任务')
const taskElapsed = ref(0)
const deploymentError = ref('')
const openingWebsite = ref(false)
const buildMode = ref<'auto' | 'source' | 'prebuilt'>('auto')
const advancedOpen = ref(false)
const customPort = ref<number | null>(null)
let suggestionRequest = 0
const customPortValid = computed(() => customPort.value == null || (Number.isInteger(customPort.value) && customPort.value >= 1 && customPort.value <= 65535))
watch([siteName, customPort, selectedKey], () => {
  suggestion.value = undefined
  suggestionRequest++
  preparing.value = false
}, { flush: 'sync' })
const npmCache = ref<{ path: string; sizeBytes: number; fileCount: number }>()
const cacheBusy = ref(false)
const deploymentController = ref<AbortController>()
const currentUploadId = ref('')
const cancelling = ref(false)

const isCreate = computed(() => props.mode === 'create')
const selectedService = computed(() => services.value.find(item => serviceKey(item) === selectedKey.value))
const siteNameValid = computed(() => /^[A-Za-z][A-Za-z0-9-]{1,31}$/.test(siteName.value))
const filteredServices = computed(() => {
  const query = serviceQuery.value.trim().toLowerCase()
  const source = [...services.value].sort((a, b) => a.listenPort - b.listenPort)
  if (!query) return source
  return source.filter(service => serviceSearchText(service).includes(query))
})
const totalSize = computed(() => files.value.reduce((sum, file) => sum + file.size, 0))
const stageOrder = computed(() => {
  const zip = files.value.some(file => file.name.toLowerCase().endsWith('.zip'))
  const base = zip ? ['upload', 'unzip', 'build', 'remote_upload', 'publish'] : ['upload', 'remote_upload', 'publish']
  return isCreate.value ? [...base, 'nginx'] : base
})
const stageLabels: Record<string, string> = {
  upload: '读取本地文件',
  unzip: '安全解压',
  build: '自动构建',
  remote_upload: '传输到服务器',
  publish: '替换网站文件',
  nginx: '应用网站配置',
  complete: '发布完成',
}
const targetRoot = computed(() => isCreate.value ? suggestion.value?.root : selectedService.value?.rootPath)
const publishedPort = computed(() => isCreate.value ? suggestion.value?.port : selectedService.value?.listenPort)
const portDisplay = computed(() => isCreate.value
  ? (customPort.value ?? suggestion.value?.port ?? '自动分配（配置检查后显示）')
  : selectedService.value?.listenPort)
const websiteURL = computed(() => {
  const port = publishedPort.value
  if (!port) return ''
  const raw = selectedService.value?.raw || ''
  const secure = port === 443 || /\blisten\b[^;]*\bssl\b/i.test(raw) || /\bssl_certificate\b/i.test(raw) || /\bssl\s+on\s*;/i.test(raw)
  const protocol = secure ? 'https' : 'http'
  const address = props.server.ip.trim().replace(/^\[|\]$/g, '')
  const host = address.includes(':') ? `[${address}]` : address
  const portSuffix = (protocol === 'http' && port === 80) || (protocol === 'https' && port === 443) ? '' : `:${port}`
  return `${protocol}://${host}${portSuffix}/`
})

async function copyWebsiteURL() {
  if (!websiteURL.value) return
  try {
    let copied = false
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(websiteURL.value)
        copied = true
      } catch {
        // WebView permissions can deny the modern API; use selection copy below.
      }
    }
    if (!copied) {
      const textarea = document.createElement('textarea')
      textarea.value = websiteURL.value
      textarea.readOnly = true
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      copied = document.execCommand('copy')
      textarea.remove()
      if (!copied) throw new Error('clipboard unavailable')
    }
    message.success('访问链接已复制')
  } catch {
    message.error('复制失败，请手动选择链接复制')
  }
}

async function openWebsite() {
  if (!websiteURL.value || openingWebsite.value) return
  openingWebsite.value = true
  try {
    await api.post('/system/open-url', { url: websiteURL.value })
  } catch {
    const opened = window.open(websiteURL.value, '_blank', 'noopener,noreferrer')
    if (!opened) message.error('无法打开浏览器，请复制链接后手动访问')
  } finally {
    openingWebsite.value = false
  }
}

function serviceKey(service: NginxBlock) {
  return `${service.file}::${service.index}`
}

function serviceName(service: NginxBlock) {
  if (service.projectTitle) return service.projectTitle
  const name = service.rootPath.split('/').filter(Boolean).pop()
  return name || `网站 ${service.listenPort}`
}

function serviceSearchText(service: NginxBlock) {
  return `${serviceName(service)} ${service.rootPath} ${service.listenPort}`.toLowerCase()
}

function formatBytes(value: number) {
  if (value < 1024 * 1024) return `${Math.max(1, Math.round(value / 1024))} KB`
  return `${(value / 1024 / 1024).toFixed(1)} MB`
}

async function loadServices() {
  servicesLoading.value = true
  try {
    const data: NginxBlock[] = (await api.get(`/servers/${props.server.id}/nginx`)).data
    services.value = data.filter(block => !!block.rootPath && block.listenPort > 0)
  } catch (error) {
    message.error(`读取网站列表失败：${messageOf(error)}`)
  } finally {
    servicesLoading.value = false
  }
}

function chooseService(service: NginxBlock) {
  selectedKey.value = serviceKey(service)
  suggestion.value = undefined
}

function nextStep() {
  if (!selectedService.value) {
    message.warning(isCreate.value ? '请先选择一个相似网站' : '请选择要更新的网站')
    return
  }
  step.value = 1
}

function previousStep() {
  suggestion.value = undefined
  step.value = 0
}

function setFiles(list: File[]) {
  files.value = list
  uploadPercent.value = 0
}

function onFilesSelected(event: Event) {
  setFiles(Array.from((event.target as HTMLInputElement).files || []))
}

function onDrop(event: DragEvent) {
  dragging.value = false
  if (event.dataTransfer?.files.length) setFiles(Array.from(event.dataTransfer.files))
}

function artifactPath(file: File) {
  const relative = file.webkitRelativePath || file.name
  const segments = relative.split('/')
  return segments.length > 1 ? segments.slice(1).join('/') : segments[0]
}

async function prepareSuggestion() {
  if (!isCreate.value || !selectedService.value || !siteNameValid.value || !customPortValid.value) return undefined
  const request = ++suggestionRequest
  preparing.value = true
  try {
    const { data } = await api.post(`/servers/${props.server.id}/deploy/suggest`, {
      referencePort: selectedService.value.listenPort,
      referenceRoot: selectedService.value.rootPath,
      siteName: siteName.value,
      port: customPort.value ?? undefined,
    })
    if (request !== suggestionRequest) return undefined
    suggestion.value = data
    return data as Suggestion
  } catch (error) {
    if (request !== suggestionRequest) return undefined
    suggestion.value = undefined
    message.error(messageOf(error))
    return undefined
  } finally {
    if (request === suggestionRequest) preparing.value = false
  }
}

function uploadStagedFile(serverId: number, uploadId: string, file: File, path: string, onProgress: (loaded: number) => void, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const body = new FormData()
    body.append('path', path)
    body.append('file', file)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/servers/${serverId}/deploy/uploads/${uploadId}/files`)
    xhr.upload.onprogress = event => onProgress(event.loaded)
    xhr.onerror = () => reject(new Error('本地文件上传失败，请检查连接后重试'))
    xhr.onabort = () => reject(new DOMException('发布任务已取消', 'AbortError'))
    signal.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else {
        try { reject(new Error(JSON.parse(xhr.responseText).error || '文件上传失败')) }
        catch { reject(new Error('文件上传失败')) }
      }
    }
    xhr.send(body)
  })
}

function updateOverall(stage: string, status: StageState, event?: DeployEvent) {
  const index = Math.max(0, stageOrder.value.indexOf(stage))
  const segment = 100 / Math.max(1, stageOrder.value.length)
  if (stage === 'upload') return
  let within = status === 'done' ? 1 : 0.25
  const loaded = event?.loadedBytes ?? event?.loaded
  const total = event?.totalBytes ?? event?.total
  if (stage === 'remote_upload' && loaded !== undefined && total) within = Math.min(0.95, loaded / total)
  if (stage === 'unzip' && loaded !== undefined && total) within = Math.min(0.95, loaded / total)
  overallPercent.value = Math.min(99, Math.round((index + within) * segment))
}

async function toggleAdvanced() {
  advancedOpen.value = !advancedOpen.value
  if (advancedOpen.value && !npmCache.value) {
    try { npmCache.value = (await api.get('/system/npm-cache')).data }
    catch (error) { message.error(messageOf(error)) }
  }
}

async function clearBuildCache() {
  cacheBusy.value = true
  try {
    await api.delete('/system/npm-cache')
    npmCache.value = (await api.get('/system/npm-cache')).data
    message.success('npm 下载缓存已清理')
  } catch (error) { message.error(messageOf(error)) }
  finally { cacheBusy.value = false }
}

async function cancelDeployment() {
  if (!busy.value || cancelling.value) return
  cancelling.value = true
  deploymentController.value?.abort()
  const uploadId = currentUploadId.value
  if (uploadId) {
    try { await api.delete(`/servers/${props.server.id}/deploy/uploads/${uploadId}`) } catch { /* deploy may already own and clean the session */ }
  }
  deploymentError.value = '任务已取消，本地临时目录和构建子进程正在清理'
  appendTerminal('system', deploymentError.value)
  busy.value = false
  cancelling.value = false
}

function formatDuration(seconds: number) {
  const minutes = Math.floor(seconds / 60)
  const remaining = seconds % 60
  return `${String(minutes).padStart(2, '0')}:${String(remaining).padStart(2, '0')}`
}

function appendTerminal(kind: TerminalLine['kind'], text: string) {
  if (!text) return
  logs.value.push({ kind, text })
  if (logs.value.length > 2000) logs.value.splice(0, logs.value.length - 2000)
  if (terminalPinned.value) nextTick(scrollToLatest)
}

function scrollToLatest() {
  const terminal = terminalRef.value
  if (!terminal) return
  terminal.scrollTop = terminal.scrollHeight
  terminalPinned.value = true
}

function onTerminalScroll() {
  const terminal = terminalRef.value
  if (!terminal) return
  terminalPinned.value = terminal.scrollHeight - terminal.scrollTop - terminal.clientHeight < 28
}

async function copyTaskDetails() {
  const text = logs.value.map(line => line.text).join('\n')
  try {
    await navigator.clipboard.writeText(text)
    message.success('任务详情已复制')
  } catch {
    message.error('复制失败，请在任务终端中手动选择')
  }
}

function consumeDeployStream(text: string, state: { consumed: number; streamError: string }, final = false) {
  const available = text.slice(state.consumed)
  const lines = available.split('\n')
  if (!final) lines.pop()
  state.consumed += lines.reduce((total, line) => total + line.length + 1, 0)
  for (const line of lines) {
    if (!line.trim()) continue
    const event = JSON.parse(line) as DeployEvent
    if (event.elapsedSeconds !== undefined) taskElapsed.value = event.elapsedSeconds
    if (event.type === 'command_start') {
      currentCommand.value = event.command || '正在执行命令'
      appendTerminal('command', `${event.path || '<任务目录>'}> ${event.command || ''}`)
      continue
    }
    if (event.type === 'command_output') {
      appendTerminal(event.stream === 'stderr' ? 'stderr' : event.stream === 'system' ? 'system' : 'stdout', event.text || '')
      continue
    }
    if (event.type === 'heartbeat') {
      stageMessages.value[event.stage] = `${event.message || '任务仍在运行'} · ${formatDuration(event.elapsedSeconds || 0)}`
      continue
    }
    if (event.type === 'command_exit') {
      const ok = event.status === 'done'
      appendTerminal(ok ? 'system' : 'stderr', `${ok ? '命令完成' : '命令失败'} · 退出码 ${event.exitCode ?? '-'} · ${formatDuration(event.elapsedSeconds || 0)}`)
      continue
    }
    if (event.type === 'progress' && event.stage === 'unzip') {
      const fileProgress = event.total ? `${event.current || 0}/${event.total} 个文件` : '正在解压'
      const byteProgress = event.totalBytes ? ` · ${formatBytes(event.loadedBytes || 0)}/${formatBytes(event.totalBytes)}` : ''
      stageStates.value.unzip = 'running'
      stageMessages.value.unzip = `${fileProgress}${byteProgress}${event.path ? ` · ${event.path}` : ''}`
      updateOverall('unzip', 'running', event)
      continue
    }
    if (event.stage === 'remote_file') {
      updateOverall('remote_upload', 'running', event)
      continue
    }
    const status: StageState = event.status === 'done' ? 'done' : event.status
    stageStates.value[event.stage] = status
    stageMessages.value[event.stage] = event.message || ''
    if (event.message) appendTerminal(event.status === 'error' ? 'stderr' : 'system', event.message)
    updateOverall(event.stage, status, event)
    if (event.status === 'error') state.streamError = event.message || '发布任务失败'
  }
}

async function deploy() {
  if (isCreate.value && !customPortValid.value) {
    message.warning('端口需为 1–65535 的整数')
    return
  }
  if (!selectedService.value) return
  if (isCreate.value && !siteNameValid.value) {
    message.warning('网站名称需为 2–32 位英文字母，可包含数字和连字符')
    return
  }
  if (!files.value.length) {
    message.warning('请选择 ZIP、构建产物或项目文件夹')
    return
  }

  let target = suggestion.value
  if (isCreate.value) {
    target = await prepareSuggestion()
    if (!target) return
  }

  busy.value = true
  const controller = new AbortController()
  deploymentController.value = controller
  phase.value = 'deploying'
  deploymentError.value = ''
  logs.value = []
  currentCommand.value = '上传并准备本地文件'
  taskElapsed.value = 0
  terminalPinned.value = true
  uploadPercent.value = 0
  overallPercent.value = 0
  stageStates.value = Object.fromEntries(stageOrder.value.map(stage => [stage, 'wait']))
  stageMessages.value = {}
  stageStates.value.upload = 'running'

  try {
    const { data } = await api.post(`/servers/${props.server.id}/deploy/uploads`, undefined, { signal: controller.signal })
    const uploadId = data.uploadId as string
    currentUploadId.value = uploadId
    const total = Math.max(1, totalSize.value)
    let completed = 0
    for (const file of files.value) {
      await uploadStagedFile(props.server.id, uploadId, file, artifactPath(file), loaded => {
        uploadPercent.value = Math.round((completed + Math.min(file.size, loaded)) * 100 / total)
        overallPercent.value = Math.round(uploadPercent.value / stageOrder.value.length)
      }, controller.signal)
      completed += file.size
    }
    uploadPercent.value = 100
    stageStates.value.upload = 'done'
    appendTerminal('system', `本地文件读取完成：${files.value.length} 个文件，${formatBytes(totalSize.value)}`)

    const body = new FormData()
    body.append('mode', props.mode)
    body.append('uploadId', uploadId)
    body.append('buildMode', buildMode.value)
    if (isCreate.value && target) {
      body.append('port', String(target.port))
      body.append('root', target.root)
      body.append('templateFile', selectedService.value.file)
      body.append('templateIndex', String(selectedService.value.index))
    } else {
      body.append('port', String(selectedService.value.listenPort))
      body.append('root', selectedService.value.rootPath)
      body.append('serviceFile', selectedService.value.file)
      body.append('serviceIndex', String(selectedService.value.index))
    }

    const stream = { consumed: 0, streamError: '' }
    const response = await api.post(`/servers/${props.server.id}/deploy`, body, {
      timeout: 30 * 60_000,
      responseType: 'text',
      transformResponse: [(value) => value],
      signal: controller.signal,
      onDownloadProgress: progressEvent => {
        const xhr = progressEvent.event?.currentTarget as XMLHttpRequest | undefined
        if (xhr?.responseText) consumeDeployStream(xhr.responseText, stream)
      },
    })
    consumeDeployStream(String(response.data || ''), stream, true)
    if (stream.streamError) throw new Error(stream.streamError)
    overallPercent.value = 100
    phase.value = 'success'
  } catch (error) {
    if (controller.signal.aborted) return
    deploymentError.value = messageOf(error)
    message.error(deploymentError.value)
  } finally {
    busy.value = false
    deploymentController.value = undefined
    currentUploadId.value = ''
  }
}

function retry() {
  phase.value = 'form'
  deploymentError.value = ''
}

onMounted(loadServices)
</script>

<template>
  <section class="wizard-view" aria-labelledby="wizard-title">
    <button v-if="phase === 'form'" class="back-link" @click="step === 0 ? emit('back') : previousStep()">
      <ArrowLeftOutlined />{{ step === 0 ? '返回首页' : '上一步' }}
    </button>

    <template v-if="phase === 'form'">
      <header class="wizard-header">
        <span class="eyebrow">{{ isCreate ? '网站发布 · 新建' : '网站发布 · 更新' }}</span>
        <h1 id="wizard-title">{{ isCreate ? '新建网站' : '更新网站' }}</h1>
        <p>{{ step === 0
          ? (isCreate ? '先选择一个参考网站，系统会自动参照它的设置。' : '选择要更新的网站，然后上传新的文件。')
          : (isCreate ? '给网站起个英文名，再选择要发布的文件。' : '选择新的网页文件，系统会保留原网站的设置。')
        }}</p>
      </header>

      <a-steps :current="step" size="small" class="flow-steps" :items="[
        { title: isCreate ? '选择参考网站' : '选择网站' },
        { title: '选择文件' },
        { title: '自动发布' },
      ]" />

      <div v-if="step === 0" class="wizard-card glass-panel">
        <label class="search-field">
          <span class="sr-only">搜索网站</span>
          <a-input v-model:value="serviceQuery" size="large" :placeholder="isCreate ? '搜索相似网站' : '搜索网站名称'" allow-clear>
            <template #prefix><SearchOutlined /></template>
          </a-input>
        </label>

        <a-skeleton v-if="servicesLoading" active :paragraph="{ rows: 4 }" />
        <a-empty v-else-if="!filteredServices.length" description="没有找到可发布的网站。请让服务器管理员检查网站设置，或选择其他服务器。" />
        <div v-else class="site-list" role="radiogroup" :aria-label="isCreate ? '选择模板网站' : '选择要更新的网站'">
          <button
            v-for="service in filteredServices"
            :key="serviceKey(service)"
            class="site-option"
            :class="{ selected: selectedKey === serviceKey(service) }"
            role="radio"
            :aria-checked="selectedKey === serviceKey(service)"
            @click="chooseService(service)"
          >
            <span class="site-symbol"><GlobalOutlined /></span>
            <span class="site-copy">
              <strong>{{ serviceName(service) }}</strong>
              <span class="site-port">端口：{{ service.listenPort }} · {{ isCreate ? '以这个网站的设置为参考' : '更新这个网站的内容' }}</span>
            </span>
            <span v-if="service.hasProxy" class="site-tag">包含网站接口</span>
            <CheckCircleFilled class="site-check" />
            <span class="site-path" :title="service.rootPath"><FolderOpenOutlined /><span>{{ service.rootPath }}</span></span>
          </button>
        </div>

        <div class="wizard-actions">
          <span>{{ selectedService ? `已选择：${serviceName(selectedService)} · 端口：${selectedService.listenPort}` : '请选择一个网站继续' }}</span>
          <a-button type="primary" size="large" :disabled="!selectedService" @click="nextStep">继续</a-button>
        </div>
      </div>

      <div v-else class="wizard-card glass-panel setup-card">
        <div v-if="isCreate" class="name-section">
          <label for="site-name"><span>网站英文名称</span><small>只用英文字母、数字和短横线，例如 my-site</small></label>
          <a-input
            id="site-name"
            v-model:value="siteName"
            size="large"
            placeholder="例如：marketing-site"
            :status="siteName && !siteNameValid ? 'error' : undefined"
            :maxlength="32"
            @input="suggestion = undefined"
            @blur="prepareSuggestion"
          />
          <p v-if="siteName && !siteNameValid" class="field-error" role="alert">请输入 2–32 位英文字母，可包含数字和连字符。</p>
          <p v-else class="field-hint">系统会自动生成端口和保存路径，也可在构建高级选项中自定义端口。</p>
        </div>

        <div class="upload-section">
          <div class="field-label"><span>网站文件</span><small>支持 ZIP、静态文件或完整项目文件夹，最大 500MB</small></div>
          <div
            class="upload-dropzone"
            :class="{ dragging, ready: files.length }"
            tabindex="0"
            role="button"
            aria-label="选择网站文件"
            @click="fileInput?.click()"
            @keydown.enter="fileInput?.click()"
            @keydown.space.prevent="fileInput?.click()"
            @dragenter.prevent="dragging = true"
            @dragover.prevent
            @dragleave.prevent="dragging = false"
            @drop.prevent="onDrop"
          >
            <span class="upload-visual"><FileZipOutlined v-if="files.length === 1 && files[0].name.toLowerCase().endsWith('.zip')" /><CloudUploadOutlined v-else /></span>
            <strong>{{ files.length ? `已选择 ${files.length} 个文件` : '拖放文件到这里，或点击选择' }}</strong>
            <small>{{ files.length ? `${formatBytes(totalSize)} · 点击可重新选择` : 'ZIP 项目会在本机隔离环境中自动构建' }}</small>
            <input ref="fileInput" hidden type="file" multiple accept=".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.webp,.svg,.ico" @change="onFilesSelected" />
          </div>
          <div class="folder-row">
            <span><FolderOpenOutlined /><span><strong>也可以选择项目文件夹</strong><small>自动保留文件夹内的目录结构</small></span></span>
            <a-button @click="folderInput?.click()">选择文件夹</a-button>
            <input ref="folderInput" hidden type="file" webkitdirectory multiple @change="onFilesSelected" />
          </div>
          <ul v-if="files.length" class="file-preview" aria-label="已选择文件">
            <li v-for="file in files.slice(0, 4)" :key="artifactPath(file)"><CodeOutlined /><span>{{ artifactPath(file) }}</span><small>{{ formatBytes(file.size) }}</small></li>
            <li v-if="files.length > 4" class="more-files">还有 {{ files.length - 4 }} 个文件</li>
          </ul>
        </div>

        <div v-if="isCreate && (preparing || suggestion)" class="auto-config" aria-live="polite">
          <LoadingOutlined v-if="preparing" spin />
          <CheckCircleFilled v-else />
          <div>
            <strong>{{ preparing ? '正在生成安全配置…' : '自动配置已就绪' }}</strong>
            <span v-if="suggestion">
              {{ suggestion.renamed ? '检测到同名目录，已自动添加随机码。' : '目录名称可用。' }}
              {{ suggestion.firewallEnabled ? `已确认 ${suggestion.firewallKind} 允许该端口。` : '未启用防火墙，已确认端口未被 Nginx 占用。' }}
            </span>
          </div>
          <a-popover v-if="suggestion" title="技术详情" trigger="click">
            <template #content><dl class="tech-details"><div><dt>端口</dt><dd>{{ suggestion.port }}</dd></div><div><dt>目录</dt><dd>{{ suggestion.root }}</dd></div></dl></template>
            <a-button type="link">查看详情</a-button>
          </a-popover>
        </div>

        <section class="build-options">
          <button type="button" @click="toggleAdvanced"><span><SettingOutlined /><span><strong>构建高级选项</strong><small>默认自动识别，一般无需修改</small></span></span><i>{{ advancedOpen ? '收起' : '展开' }}</i></button>
          <div v-if="advancedOpen" class="build-options-body">
            <label for="deployment-port"><span><strong>{{ isCreate ? '自定义端口' : '更新端口' }}</strong><small>{{ isCreate ? '留空自动分配，范围 1–65535；发布前检查占用和防火墙。' : '沿用原网站端口，更新时不可自定义。' }}</small></span><a-input-number v-if="isCreate" id="deployment-port" v-model:value="customPort" :min="1" :max="65535" :precision="0" :status="customPortValid ? undefined : 'error'" placeholder="自动分配" @blur="prepareSuggestion" /><a-input-number v-else id="deployment-port" :value="selectedService?.listenPort" disabled /></label>
            <p v-if="isCreate && !customPortValid" class="field-error" role="alert">端口需为 1–65535 的整数。</p>
            <label><span><strong>发布方式</strong><small>“直接发布”不会执行 npm，只发布已有构建产物。</small></span><a-radio-group v-model:value="buildMode"><a-radio-button value="auto">自动识别</a-radio-button><a-radio-button value="source">构建源码</a-radio-button><a-radio-button value="prebuilt">直接发布产物</a-radio-button></a-radio-group></label>
            <label><span><strong>npm 下载缓存</strong><small>{{ npmCache ? `${formatBytes(npmCache.sizeBytes)} · ${npmCache.fileCount} 个文件` : '正在读取缓存状态' }}</small></span><a-button danger :loading="cacheBusy" @click="clearBuildCache"><DeleteOutlined />清理缓存</a-button></label>
          </div>
        </section>

        <div class="publish-summary">
          <span class="summary-icon"><SafetyCertificateOutlined /></span>
          <div><strong>{{ isCreate ? '将复制模板配置并发布新网站' : '只替换网站文件' }}</strong><small>{{ isCreate ? `发布端口：${portDisplay}` : `更新端口：${portDisplay}（不可修改）` }}</small><small>{{ isCreate ? `模板：${selectedService && serviceName(selectedService)}` : 'Nginx 配置、端口和服务状态均保持不变' }}</small></div>
          <a-button
            type="primary"
            size="large"
            :loading="busy || preparing"
            :disabled="!files.length || (isCreate && (!siteNameValid || !customPortValid))"
            @click="deploy"
          >{{ isCreate ? '创建并发布' : '开始更新' }}</a-button>
        </div>
      </div>
    </template>

    <section v-else-if="phase === 'deploying'" class="progress-card glass-panel" aria-live="polite">
      <span class="eyebrow">DEPLOYMENT IN PROGRESS</span>
      <h1>{{ isCreate ? '正在创建网站' : '正在更新网站' }}</h1>
      <p>{{ isCreate ? '发布端口' : '更新端口' }}：{{ publishedPort }}。请保持窗口开启，文件将在校验完成后一次性发布。</p>
      <a-button danger :loading="cancelling" class="cancel-deployment" @click="cancelDeployment"><StopOutlined />取消任务</a-button>
      <div class="progress-number"><strong>{{ overallPercent }}</strong><span>%</span></div>
      <a-progress :percent="overallPercent" :show-info="false" :status="deploymentError ? 'exception' : 'active'" />
      <ol class="stage-list">
        <li v-for="stageName in stageOrder" :key="stageName" :class="stageStates[stageName]">
          <span class="stage-dot"><CheckCircleFilled v-if="stageStates[stageName] === 'done'" /><LoadingOutlined v-else-if="stageStates[stageName] === 'running'" spin /><i v-else></i></span>
          <span><strong>{{ stageLabels[stageName] }}</strong><small>{{ stageMessages[stageName] }}</small></span>
        </li>
      </ol>
      <a-alert v-if="deploymentError" type="error" show-icon :message="deploymentError">
        <template #action><a-button danger @click="retry">返回修改</a-button></template>
      </a-alert>
      <section class="task-terminal" aria-label="CMD 任务详情">
        <header>
          <div><span class="terminal-lights" aria-hidden="true"><i></i><i></i><i></i></span><span><strong>CMD · 任务详情</strong><small>{{ currentCommand }} · {{ formatDuration(taskElapsed) }}</small></span></div>
          <div><a-button v-if="!terminalPinned" type="text" size="small" @click="scrollToLatest">回到最新</a-button><a-button type="text" size="small" :disabled="!logs.length" @click="copyTaskDetails"><CopyOutlined />复制</a-button></div>
        </header>
        <div ref="terminalRef" class="task-terminal-output" role="log" aria-live="polite" @scroll="onTerminalScroll">
          <p v-if="!logs.length" class="terminal-placeholder"><span>C:\任务&gt;</span> 正在等待任务输出…</p>
          <p v-for="(line, index) in logs" :key="index" :class="`terminal-${line.kind}`"><span v-if="line.kind === 'command'">$ </span>{{ line.text }}</p>
        </div>
      </section>
    </section>

    <section v-else class="success-card glass-panel" aria-labelledby="success-title">
      <span class="success-orbit"><CheckCircleFilled /></span>
      <span class="eyebrow">DEPLOYMENT COMPLETE</span>
      <h1 id="success-title">{{ isCreate ? '网站创建成功' : '网站更新成功' }}</h1>
      <p>{{ isCreate ? '新网站配置已通过检查并生效。' : '新文件已发布，网站设置保持不变。' }}</p>
      <dl class="success-details">
        <div><dt>服务器</dt><dd>{{ server.name || server.ip }}</dd></div>
        <div><dt>网站</dt><dd>{{ isCreate ? siteName : (selectedService && serviceName(selectedService)) }}</dd></div>
        <div><dt>{{ isCreate ? '发布端口' : '更新端口' }}</dt><dd>{{ publishedPort }}</dd></div>
        <div><dt>发布目录</dt><dd>{{ targetRoot }}</dd></div>
      </dl>
      <section class="website-access" aria-label="网站访问链接">
        <span class="website-access-icon" aria-hidden="true"><GlobalOutlined /></span>
        <div class="website-address">
          <small>网站访问地址</small>
          <a :href="websiteURL" :title="websiteURL" @click.prevent="openWebsite">{{ websiteURL }}</a>
        </div>
        <a-tooltip title="复制链接">
          <a-button size="large" aria-label="复制网站访问链接" @click="copyWebsiteURL"><CopyOutlined /></a-button>
        </a-tooltip>
        <a-button class="website-open-button" type="primary" size="large" :loading="openingWebsite" @click="openWebsite">
          <ExportOutlined />浏览器打开
        </a-button>
      </section>
      <div class="success-actions"><a-button @click="emit('finished')">返回首页</a-button><a-button type="primary" @click="phase = 'form'; step = 0; files = []; siteName = ''; customPort = null; suggestion = undefined">继续发布</a-button></div>
    </section>
  </section>
</template>
