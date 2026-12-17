<script setup lang="ts">
import { serverText } from '../serverText'
import { t } from '../i18n'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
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
  SettingOutlined,
  StopOutlined,
} from '@ant-design/icons-vue'
import FieldHint from './FieldHint.vue'
import { siteNameOf as serviceName, siteURL } from '../sites'
import { api, messageOf } from '../api'
import {canPublish, defaultProfile, environments, type Project, type SiteBinding} from '../resources'
import type { NginxBlock, Server } from '../types'

type Mode = 'create' | 'replace'
type Phase = 'form' | 'deploying' | 'success'
type StageState = 'wait' | 'running' | 'done' | 'error'
type Suggestion = {
  hostPort?: number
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

const props = defineProps<{ server: Server; project?: Project; binding?: SiteBinding; mode: Mode; service?: NginxBlock }>()
const emit = defineEmits<{ published: []; finished: [] }>()

const mismatch = computed(() => props.binding && props.binding.projectId !== props.project?.id)
const useProject = ref(canPublish(props.project) && !mismatch.value)
const environment = ref(props.binding?.environment || props.server.environment || 'other')
const profile = computed(() => props.project?.profiles?.[environment.value] || defaultProfile())
const projectMode = ref<'source'|'prebuilt'>('prebuilt')
watch(environment, () => { projectMode.value='prebuilt' })
function confirmProject() {
  const p = profile.value
  const action = projectMode.value === 'source' ? p.manager+' run '+p.script : t('直接发布产物')
  return new Promise<boolean>(resolve=>{
    Modal.confirm({
      title: t('确认项目发布'),
      content: [props.project?.name,environments.value[environment.value],action,p.output,
        (props.server.name || props.server.ip)+' ('+props.server.ip+')',publishedPort.value,targetRoot.value,
        isCreate.value ? t('创建独立网站') : t('将清空网站目录并替换全部文件')].join(' · '),
      okText:t('确认发布'),cancelText:t('取消'),okType: isCreate.value ? 'primary':'danger',
      onOk:()=>{resolve(true)},onCancel:()=>{resolve(false)}
    })
  })
}
const phase = ref<Phase>('form')
watch(phase, () => window.scrollTo(0, 0), { flush: 'post' })
const siteName = ref(useProject.value ? (props.project?.name || '').replace(/[^a-zA-Z0-9-]/g,'-').slice(0,32) : '')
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
const currentCommand = ref(t('准备部署任务'))
const taskElapsed = ref(0)
const deploymentError = ref('')
const openingWebsite = ref(false)
const buildMode = ref<'auto' | 'source' | 'prebuilt'>('auto')
const advancedOpen = ref(false)
const customPort = ref<number | null>(null)
let suggestionRequest = 0
const customPortValid = computed(() => customPort.value == null || (Number.isInteger(customPort.value) && customPort.value >= 1 && customPort.value <= 65535))
watch([siteName, customPort], () => {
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
const selectedService = computed(() => props.service)
const siteNameValid = computed(() => /^[A-Za-z][A-Za-z0-9-]{1,31}$/.test(siteName.value))
const totalSize = computed(() => files.value.reduce((sum, file) => sum + file.size, 0))
const stageOrder = computed(() => {
  const zip = files.value.some(file => file.name.toLowerCase().endsWith('.zip'))
  const base = useProject.value ? ['build','remote_upload','publish'] : zip ? ['upload', 'unzip', 'build', 'remote_upload', 'publish'] : ['upload', 'remote_upload', 'publish']
  return isCreate.value ? [...base, 'nginx'] : base
})
const stageLabels = computed<Record<string, string>>(() => ({
  upload: t('读取本地文件'),
  unzip: t('安全解压'),
  build: t('自动构建'),
  remote_upload: t('传输到服务器'),
  publish: t('替换网站文件'),
  nginx: t('应用网站配置'),
  complete: t('发布完成'),
}))
const targetRoot = computed(() => isCreate.value ? suggestion.value?.root : selectedService.value?.rootPath)
const publishedPort = computed(() => isCreate.value ? suggestion.value?.port : selectedService.value?.listenPort)
const accessPort = computed(() => (isCreate.value ? suggestion.value?.hostPort : selectedService.value?.hostPort) ?? publishedPort.value)
const websiteURL = computed(() => siteURL(props.server, accessPort.value, selectedService.value?.raw))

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
    message.success(t('访问链接已复制'))
  } catch {
    message.error(t('复制失败，请手动选择链接复制'))
  }
}

async function openWebsite() {
  if (!websiteURL.value || openingWebsite.value) return
  openingWebsite.value = true
  try {
    await api.post('/system/open-url', { url: websiteURL.value })
  } catch {
    const opened = window.open(websiteURL.value, '_blank', 'noopener,noreferrer')
    if (!opened) message.error(t('无法打开浏览器，请复制链接后手动访问'))
  } finally {
    openingWebsite.value = false
  }
}

function formatBytes(value: number) {
  if (value < 1024 * 1024) return `${Math.max(1, Math.round(value / 1024))} KB`
  return `${(value / 1024 / 1024).toFixed(1)} MB`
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
  if (!isCreate.value || !siteNameValid.value || !customPortValid.value) return undefined
  const request = ++suggestionRequest
  preparing.value = true
  try {
    const { data } = await api.post(`/servers/${props.server.id}/deploy/suggest`, {
      referencePort: selectedService.value?.listenPort,
      referenceRoot: selectedService.value?.rootPath,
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
    xhr.onerror = () => reject(new Error(t('本地文件上传失败，请检查连接后重试')))
    xhr.onabort = () => reject(new DOMException(t('发布任务已取消'), 'AbortError'))
    signal.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else {
        try { reject(new Error(JSON.parse(xhr.responseText).error || t('文件上传失败'))) }
        catch { reject(new Error(t('文件上传失败'))) }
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
    message.success(t('npm 下载缓存已清理'))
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
  deploymentError.value = t('任务已取消，本地临时目录和构建子进程正在清理')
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
    message.success(t('任务详情已复制'))
  } catch {
    message.error(t('复制失败，请在任务终端中手动选择'))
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
    if (event.message) event.message = serverText(event.message)
    if (event.elapsedSeconds !== undefined) taskElapsed.value = event.elapsedSeconds
    if (event.type === 'command_start') {
      currentCommand.value = event.command || t('正在执行命令')
      appendTerminal('command', `${event.path || t('<任务目录>')}> ${event.command || ''}`)
      continue
    }
    if (event.type === 'command_output') {
      appendTerminal(event.stream === 'stderr' ? 'stderr' : event.stream === 'system' ? 'system' : 'stdout', event.text || '')
      continue
    }
    if (event.type === 'heartbeat') {
      stageMessages.value[event.stage] = `${event.message || t('任务仍在运行')} · ${formatDuration(event.elapsedSeconds || 0)}`
      continue
    }
    if (event.type === 'command_exit') {
      const ok = event.status === 'done'
      appendTerminal(ok ? 'system' : 'stderr', t('{0} · 退出码 {1} · {2}', ok ? t('命令完成') : t('命令失败'), event.exitCode ?? '-', formatDuration(event.elapsedSeconds || 0)))
      continue
    }
    if (event.type === 'progress' && event.stage === 'unzip') {
      const fileProgress = event.total ? t('{0}/{1} 个文件', event.current || 0, event.total) : t('正在解压')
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
    if (event.status === 'error') state.streamError = event.message || t('发布任务失败')
  }
}

async function deploy() {
  if (isCreate.value && !customPortValid.value) {
    message.warning(t('端口需为 1–65535 的整数'))
    return
  }
  if (busy.value || (!isCreate.value && !selectedService.value)) return
  if (isCreate.value && !siteNameValid.value) {
    message.warning(t('网站名称需为 2–32 位英文字母，可包含数字和连字符'))
    return
  }
  if (!useProject.value && !files.value.length) {
    message.warning(t('请选择 ZIP、构建产物或项目文件夹'))
    return
  }

  let target = suggestion.value
  if (isCreate.value) {
    target = await prepareSuggestion()
    if (!target) return
  }

  if (useProject.value && (!props.project || mismatch.value || !await confirmProject())) return
  busy.value = true
  const controller = new AbortController()
  deploymentController.value = controller
  phase.value = 'deploying'
  deploymentError.value = ''
  logs.value = []
  currentCommand.value = t('上传并准备本地文件')
  taskElapsed.value = 0
  terminalPinned.value = true
  uploadPercent.value = 0
  overallPercent.value = 0
  stageStates.value = Object.fromEntries(stageOrder.value.map(stage => [stage, 'wait']))
  stageMessages.value = {}
  stageStates.value.upload = 'running'

  try {
    const body = new FormData()
    body.append('mode', props.mode)
    if (useProject.value && props.project) {
      body.append('projectId', String(props.project.id))
      body.append('environment', environment.value)
      body.append('buildMode', projectMode.value)
      appendTerminal('system', props.project.name+' · '+profile.value.output)
    } else {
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
      appendTerminal('system', t('本地文件读取完成：{0} 个文件，{1}', files.value.length, formatBytes(totalSize.value)))
      body.append('uploadId', uploadId)
      body.append('buildMode', buildMode.value)
    }
    if (isCreate.value && target) {
      body.append('port', String(target.port))
      body.append('root', target.root)
      if (selectedService.value) {
        body.append('templateFile', selectedService.value.file)
        body.append('templateIndex', String(selectedService.value.index))
      } else {
        body.append('defaultTemplate', 'true')
      }
    } else if (selectedService.value) {
      body.append('port', String(selectedService.value.listenPort))
      body.append('root', selectedService.value.rootPath)
      body.append('serviceFile', selectedService.value.file)
      body.append('serviceIndex', String(selectedService.value.index))
    }

    const stream = { consumed: 0, streamError: '' }
    const response = await api.post(`/servers/${props.server.id}/deploy` + (useProject.value ? '/project' : ''), body, {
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
    if (stageStates.value.complete !== 'done') throw new Error(t('未收到发布完成确认，请刷新网站列表核对结果'))
    overallPercent.value = 100
    phase.value = 'success'
    emit('published')
  } catch (error) {
    if (controller.signal.aborted) return
    const payload = (error as {response?:{data?:unknown}})?.response?.data
    deploymentError.value = messageOf(error)
    if (typeof payload==='string') {
      try { deploymentError.value = serverText(JSON.parse(payload).error) || deploymentError.value }
      catch { /* keep the original transport error */ }
    }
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

onBeforeUnmount(() => { suggestionRequest++ })
defineExpose({ busy, phase })
</script>

<template>
  <section class="publish-form">
    <template v-if="phase === 'form'">
      <div class="setup-card">
        <div class="publish-inputs glass-panel">
        <div v-if="isCreate" class="name-section">
          <label for="site-name"><span>{{ t('网站英文名称') }}<FieldHint :text="t('用于生成网站目录名，不会修改页面的 HTML title。')" /></span><small>{{ t('只用英文字母、数字和短横线，例如 my-site') }}</small></label>
          <a-input
            id="site-name"
            v-model:value="siteName"
            size="large"
            :placeholder="t('例如：marketing-site')"
            :status="siteName && !siteNameValid ? 'error' : undefined"
            :maxlength="32"
            @input="suggestion = undefined"
            @blur="prepareSuggestion"
          />
          <p v-if="siteName && !siteNameValid" class="field-error" role="alert">{{ t('请输入 2–32 位英文字母，可包含数字和连字符。') }}</p>
          <p v-else class="field-hint">{{ t('系统会自动生成端口和保存路径，也可在构建高级选项中自定义端口。') }}</p>
        </div>

        <div v-if="canPublish(project)" class="source-switch">
          <a-radio-group v-model:value="useProject" :disabled="preparing">
            <a-radio-button :value="true" :disabled="!!mismatch">{{ t('当前项目') }}</a-radio-button>
            <a-radio-button :value="false">{{ t('手动上传') }}</a-radio-button>
          </a-radio-group>
          <p v-if="mismatch">{{ t('此网站已关联其他项目，请先切换项目或调整关联。') }}</p>
        </div>
        <div v-if="useProject && project" class="project-source">
          <strong>{{ project.name }}</strong>
          <small>{{ project.root }}{{ project.frontend ? '/'+project.frontend : '' }}</small>
          <label>{{ t('部署环境') }}
            <a-select v-model:value="environment" :options="Object.entries(environments).map(([value,label])=>({value,label}))"/>
          </label>
          <a-radio-group v-model:value="projectMode">
            <a-radio-button value="prebuilt">{{ t('直接发布产物') }}</a-radio-button>
            <a-radio-button value="source" :disabled="profile.output==='.'">{{ t('构建源码') }}</a-radio-button>
          </a-radio-group>
          <div v-if="projectMode==='source'">
            <code>{{ profile.manager }} {{ profile.install==='auto'?t('自动安装'):profile.install }} → {{ profile.manager }} run {{ profile.script }}</code>
            <p v-if="profile.envFile">{{ t('环境文件') }} · {{ profile.envFile }}</p>
            <small>{{ t('将在本机临时副本中运行项目脚本，仅构建可信项目。') }}</small>
          </div>
          <div>{{ t('产物目录') }} · <code>{{ profile.output }}</code></div>
          <small>{{ t('发布成功后自动关联项目与网站。可在项目管理中修改环境配置。') }}</small>
        </div>
        <div v-else class="upload-section">
          <div class="field-label"><span>{{ t('网站文件') }}<FieldHint :text="t('构建产物通过 SFTP 上传至服务器。')" /></span><small>{{ t('支持 ZIP、静态文件或完整项目文件夹，最大 500MB') }}</small></div>
          <div
            class="upload-dropzone"
            :class="{ dragging, ready: files.length }"
            tabindex="0"
            role="button"
            :aria-label="t('选择网站文件')"
            @click="fileInput?.click()"
            @keydown.enter="fileInput?.click()"
            @keydown.space.prevent="fileInput?.click()"
            @dragenter.prevent="dragging = true"
            @dragover.prevent
            @dragleave.prevent="dragging = false"
            @drop.prevent="onDrop"
          >
            <span class="upload-visual"><FileZipOutlined v-if="files.length === 1 && files[0].name.toLowerCase().endsWith('.zip')" /><CloudUploadOutlined v-else /></span>
            <strong>{{ files.length ? t('已选择 {0} 个文件', files.length) : t('拖放文件到这里，或点击选择') }}</strong>
            <small>{{ files.length ? t('{0} · 点击可重新选择', formatBytes(totalSize)) : t('ZIP 项目会在本机隔离环境中自动构建') }}</small>
            <input ref="fileInput" hidden type="file" multiple accept=".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.webp,.svg,.ico" @change="onFilesSelected" />
          </div>
          <div class="folder-row">
            <span><FolderOpenOutlined /><span><strong>{{ t('也可以选择项目文件夹') }}</strong><small>{{ t('自动保留文件夹内的目录结构') }}</small></span></span>
            <a-button @click="folderInput?.click()">{{ t('选择文件夹') }}</a-button>
            <input ref="folderInput" hidden type="file" webkitdirectory multiple @change="onFilesSelected" />
          </div>
          <ul v-if="files.length" class="file-preview" :aria-label="t('已选择文件')">
            <li v-for="file in files.slice(0, 4)" :key="artifactPath(file)"><CodeOutlined /><span>{{ artifactPath(file) }}</span><small>{{ formatBytes(file.size) }}</small></li>
            <li v-if="files.length > 4" class="more-files">{{ t('还有 {0} 个文件', files.length - 4) }}</li>
          </ul>
        </div>

        </div>
        <aside class="publish-options glass-panel">
          <h2>{{ t('发布设置') }}</h2>
          <dl class="publish-facts">
            <div><dt>{{ t('目标服务器') }}</dt><dd>{{ server.name || server.ip }}</dd></div>
            <div><dt>{{ isCreate ? t('参考网站') : t('更新网站') }}</dt><dd>{{ selectedService ? serviceName(selectedService) : t('默认静态网站') }}</dd></div>
            <div><dt>{{ t('访问端口') }}<FieldHint text="Nginx listen" /></dt><dd>{{ isCreate ? customPort ?? suggestion?.port ?? t('自动分配') : publishedPort }}</dd></div>
            <div><dt>{{ t('网站目录') }}<FieldHint text="Nginx root" /></dt><dd>{{ targetRoot || t('根据名称生成') }}</dd></div>
          </dl>
        <div v-if="isCreate && (preparing || suggestion)" class="auto-config" aria-live="polite">
          <LoadingOutlined v-if="preparing" spin />
          <CheckCircleFilled v-else />
          <div>
            <strong>{{ preparing ? t('正在生成安全配置…') : t('自动配置已就绪') }}</strong>
            <span v-if="suggestion">
              {{ suggestion.renamed ? t('检测到同名目录，已自动添加随机码。') : t('目录名称可用。') }}
              {{ suggestion.firewallEnabled ? t('已确认 {0} 允许该端口。', suggestion.firewallKind) : t('网站配置中未发现重复端口。') }}
            </span>
          </div>
        </div>

        <section class="build-options">
          <button type="button" @click="toggleAdvanced"><span><SettingOutlined /><span><strong>{{ t('构建高级选项') }}</strong><small>{{ t('默认自动识别，一般无需修改') }}</small></span></span><i>{{ advancedOpen ? t('收起') : t('展开') }}</i></button>
          <div v-if="advancedOpen" class="build-options-body">
            <label for="deployment-port"><span><strong>{{ isCreate ? t('自定义端口') : t('更新端口') }}<FieldHint text="Nginx listen" /></strong><small>{{ isCreate ? t('留空自动分配，范围 1–65535；发布前检查占用和防火墙。') : t('沿用原网站端口，更新时不可自定义。') }}</small></span><a-input-number v-if="isCreate" id="deployment-port" v-model:value="customPort" :min="1" :max="65535" :precision="0" :status="customPortValid ? undefined : 'error'" :placeholder="t('自动分配')" @blur="prepareSuggestion" /><a-input-number v-else id="deployment-port" :value="selectedService?.listenPort" disabled /></label>
            <p v-if="isCreate && !customPortValid" class="field-error" role="alert">{{ t('端口需为 1–65535 的整数。') }}</p>
            <label v-if="!useProject"><span><strong>{{ t('发布方式') }}<FieldHint :text="t('源码构建会执行 npm，直接发布只传输构建产物。')" /></strong><small>{{ t('选择源码构建或直接发布已有文件。') }}</small></span><a-radio-group v-model:value="buildMode"><a-radio-button value="auto">{{ t('自动识别') }}</a-radio-button><a-radio-button value="source">{{ t('构建源码') }}</a-radio-button><a-radio-button value="prebuilt">{{ t('直接发布产物') }}</a-radio-button></a-radio-group></label>
            <label v-if="npmCache"><span><strong>{{ t('依赖缓存') }}<FieldHint :text="t('npm 本地下载缓存')" /></strong><small>{{ npmCache ? t('{0} · {1} 个文件', formatBytes(npmCache.sizeBytes), npmCache.fileCount) : t('正在读取缓存状态') }}</small></span><a-button danger :loading="cacheBusy" @click="clearBuildCache"><DeleteOutlined />{{ t('清理缓存') }}</a-button></label>
          </div>
        </section>

        <div class="publish-summary">
          <span class="summary-icon"><SafetyCertificateOutlined /></span>
          <div><strong>{{ isCreate ? t('创建独立网站') : t('将清空网站目录并替换全部文件') }}</strong><small>{{ isCreate ? (selectedService ? t('沿用参考网站配置') : t('使用默认网站配置')) : t('保留原有网站配置，请确认已备份文件') }}</small></div>
          <a-button
            type="primary"
            size="large"
            :loading="busy || preparing"
            :disabled="(!useProject && !files.length) || (isCreate && (!siteNameValid || !customPortValid))"
            @click="deploy"
          >{{ isCreate ? t('创建并发布') : t('开始更新') }}</a-button>
        </div>
        </aside>
      </div>
    </template>

    <section v-else-if="phase === 'deploying'" class="progress-card glass-panel" aria-live="polite">
      <span class="eyebrow">{{ t('发布中') }}</span>
      <h1>{{ isCreate ? t('正在创建网站') : t('正在更新网站') }}</h1>
      <p>{{ isCreate ? t('发布端口') : t('更新端口') }}: {{ publishedPort }}{{ t('。请保持窗口开启，文件将在校验完成后一次性发布。') }}</p>
      <a-button danger :loading="cancelling" class="cancel-deployment" @click="cancelDeployment"><StopOutlined />{{ t('取消任务') }}</a-button>
      <div class="progress-number"><strong>{{ overallPercent }}</strong><span>%</span></div>
      <a-progress :percent="overallPercent" :show-info="false" :status="deploymentError ? 'exception' : 'active'" />
      <ol class="stage-list">
        <li v-for="stageName in stageOrder" :key="stageName" :class="stageStates[stageName]">
          <span class="stage-dot"><CheckCircleFilled v-if="stageStates[stageName] === 'done'" /><LoadingOutlined v-else-if="stageStates[stageName] === 'running'" spin /><i v-else></i></span>
          <span><strong>{{ stageLabels[stageName] }}</strong><small>{{ stageMessages[stageName] }}</small></span>
        </li>
      </ol>
      <a-alert v-if="deploymentError" type="error" show-icon :message="deploymentError">
        <template #action><a-button danger @click="retry">{{ t('返回修改') }}</a-button></template>
      </a-alert>
      <section class="task-terminal" :aria-label="t('CMD 任务详情')">
        <header>
          <div><span class="terminal-lights" aria-hidden="true"><i></i><i></i><i></i></span><span><strong>{{ t('CMD · 任务详情') }}</strong><small>{{ currentCommand }} · {{ formatDuration(taskElapsed) }}</small></span></div>
          <div><a-button v-if="!terminalPinned" type="text" size="small" @click="scrollToLatest">{{ t('回到最新') }}</a-button><a-button type="text" size="small" :disabled="!logs.length" @click="copyTaskDetails"><CopyOutlined />{{ t('复制') }}</a-button></div>
        </header>
        <div ref="terminalRef" class="task-terminal-output" role="log" aria-live="polite" @scroll="onTerminalScroll">
          <p v-if="!logs.length" class="terminal-placeholder"><span>{{ t('C:\\任务>') }}</span> {{ t('正在等待任务输出…') }}</p>
          <p v-for="(line, index) in logs" :key="index" :class="`terminal-${line.kind}`"><span v-if="line.kind === 'command'">$ </span>{{ line.text }}</p>
        </div>
      </section>
    </section>

    <section v-else class="success-card glass-panel" aria-labelledby="success-title">
      <span class="success-orbit"><CheckCircleFilled /></span>
      <span class="eyebrow">{{ t('发布完成') }}</span>
      <h1 id="success-title">{{ isCreate ? t('网站创建成功') : t('网站更新成功') }}</h1>
      <p>{{ isCreate ? t('新网站配置已通过检查并生效。') : t('新文件已发布，网站设置保持不变。') }}</p>
      <dl class="success-details">
        <div><dt>{{ t('服务器') }}</dt><dd>{{ server.name || server.ip }}</dd></div>
        <div><dt>{{ t('网站') }}</dt><dd>{{ isCreate ? siteName : (selectedService && serviceName(selectedService)) }}</dd></div>
        <div><dt>{{ isCreate ? t('发布端口') : t('更新端口') }}<FieldHint text="Nginx listen" /></dt><dd>{{ publishedPort }}<template v-if="accessPort && accessPort!==publishedPort"> → {{ accessPort }}</template></dd></div>
        <div><dt>{{ t('发布目录') }}</dt><dd>{{ targetRoot }}</dd></div>
      </dl>
      <section class="website-access" :aria-label="t('网站访问链接')">
        <span class="website-access-icon" aria-hidden="true"><GlobalOutlined /></span>
        <div class="website-address">
          <small>{{ t('网站访问地址') }}<FieldHint :text="t('服务器 IP 与 Nginx listen 端口组成的访问链接')" /></small>
          <a :href="websiteURL" :title="websiteURL" @click.prevent="openWebsite">{{ websiteURL }}</a>
        </div>
        <a-tooltip :title="t('复制链接')">
          <a-button size="large" :aria-label="t('复制网站访问链接')" @click="copyWebsiteURL"><CopyOutlined /></a-button>
        </a-tooltip>
        <a-button class="website-open-button" type="primary" size="large" :loading="openingWebsite" @click="openWebsite">
          <ExportOutlined />{{ t('浏览器打开') }}
        </a-button>
      </section>
      <div class="success-actions"><a-button type="primary" @click="emit('finished')">{{ t('返回网站列表') }}</a-button></div>
    </section>
  </section>
</template>

<style scoped>
.source-switch p,.project-source small { color:var(--muted);line-height:1.6 }
.project-source { display:grid;gap:16px;overflow-wrap:anywhere;padding:20px;border-radius:20px;background:var(--surface-soft);border:1px solid var(--rim) }
.project-source label { display:flex;align-items:center;gap:12px }
.project-source .ant-select { min-width:150px }
</style>
