<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import {
  ArrowLeftOutlined,
  CheckCircleFilled,
  CloudUploadOutlined,
  CodeOutlined,
  CopyOutlined,
  ExportOutlined,
  FileZipOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  LoadingOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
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
  stage: string
  status: 'running' | 'done' | 'error'
  message?: string
  path?: string
  loaded?: number
  total?: number
}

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
const logs = ref<string[]>([])
const deploymentError = ref('')
const openingWebsite = ref(false)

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
  if (!isCreate.value || !selectedService.value || !siteNameValid.value) return undefined
  preparing.value = true
  try {
    const { data } = await api.post(`/servers/${props.server.id}/deploy/suggest`, {
      referencePort: selectedService.value.listenPort,
      referenceRoot: selectedService.value.rootPath,
      siteName: siteName.value,
    })
    suggestion.value = data
    return data as Suggestion
  } catch (error) {
    suggestion.value = undefined
    message.error(messageOf(error))
    return undefined
  } finally {
    preparing.value = false
  }
}

function uploadStagedFile(serverId: number, uploadId: string, file: File, path: string, onProgress: (loaded: number) => void) {
  return new Promise<void>((resolve, reject) => {
    const body = new FormData()
    body.append('path', path)
    body.append('file', file)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/servers/${serverId}/deploy/uploads/${uploadId}/files`)
    xhr.upload.onprogress = event => onProgress(event.loaded)
    xhr.onerror = () => reject(new Error('本地文件上传失败，请检查连接后重试'))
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
  if (stage === 'remote_upload' && event?.loaded !== undefined && event.total) within = Math.min(0.95, event.loaded / event.total)
  overallPercent.value = Math.min(99, Math.round((index + within) * segment))
}

function consumeDeployStream(text: string, state: { consumed: number; streamError: string }, final = false) {
  const available = text.slice(state.consumed)
  const lines = available.split('\n')
  if (!final) lines.pop()
  state.consumed += lines.reduce((total, line) => total + line.length + 1, 0)
  for (const line of lines) {
    if (!line.trim()) continue
    const event = JSON.parse(line) as DeployEvent
    if (event.stage === 'remote_file') {
      updateOverall('remote_upload', 'running', event)
      continue
    }
    const status: StageState = event.status === 'done' ? 'done' : event.status
    stageStates.value[event.stage] = status
    stageMessages.value[event.stage] = event.message || ''
    if (event.message) logs.value.push(event.message)
    updateOverall(event.stage, status, event)
    if (event.status === 'error') state.streamError = event.message || '发布任务失败'
  }
}

async function deploy() {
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
  phase.value = 'deploying'
  deploymentError.value = ''
  logs.value = []
  uploadPercent.value = 0
  overallPercent.value = 0
  stageStates.value = Object.fromEntries(stageOrder.value.map(stage => [stage, 'wait']))
  stageMessages.value = {}
  stageStates.value.upload = 'running'

  try {
    const { data } = await api.post(`/servers/${props.server.id}/deploy/uploads`)
    const uploadId = data.uploadId as string
    const total = Math.max(1, totalSize.value)
    let completed = 0
    for (const file of files.value) {
      await uploadStagedFile(props.server.id, uploadId, file, artifactPath(file), loaded => {
        uploadPercent.value = Math.round((completed + Math.min(file.size, loaded)) * 100 / total)
        overallPercent.value = Math.round(uploadPercent.value / stageOrder.value.length)
      })
      completed += file.size
    }
    uploadPercent.value = 100
    stageStates.value.upload = 'done'

    const body = new FormData()
    body.append('mode', props.mode)
    body.append('uploadId', uploadId)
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
    deploymentError.value = messageOf(error)
    message.error(deploymentError.value)
  } finally {
    busy.value = false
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
        <span class="eyebrow">{{ isCreate ? 'CREATE A WEBSITE' : 'UPDATE A WEBSITE' }}</span>
        <h1 id="wizard-title">{{ isCreate ? '新建网站' : '更新网站' }}</h1>
        <p>{{ step === 0
          ? (isCreate ? '先选择一个配置相似的网站，系统会以它为模板。' : '选择需要替换构建产物的网站。')
          : (isCreate ? '给网站起个英文名，再选择项目文件。' : '选择新的构建产物，原网站配置不会改变。')
        }}</p>
      </header>

      <a-steps :current="step" size="small" class="flow-steps" :items="[
        { title: isCreate ? '选择模板' : '选择网站' },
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
        <a-empty v-else-if="!filteredServices.length" description="没有找到可用网站。请确认服务器已有带 root 配置的 Nginx 网站。" />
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
              <span class="site-port">端口 {{ service.listenPort }}</span>
            </span>
            <span v-if="service.hasProxy" class="site-tag">含接口转发</span>
            <CheckCircleFilled class="site-check" />
            <span class="site-path" :title="service.rootPath"><FolderOpenOutlined /><span>{{ service.rootPath }}</span></span>
          </button>
        </div>

        <div class="wizard-actions">
          <span>{{ selectedService ? `已选择：${serviceName(selectedService)}` : '请选择一个网站继续' }}</span>
          <a-button type="primary" size="large" :disabled="!selectedService" @click="nextStep">继续</a-button>
        </div>
      </div>

      <div v-else class="wizard-card glass-panel setup-card">
        <div v-if="isCreate" class="name-section">
          <label for="site-name"><span>网站英文名称</span><small>将用于生成服务器目录</small></label>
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
          <p v-else class="field-hint">无需填写端口和保存路径，系统会自动生成并检查。</p>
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

        <div class="publish-summary">
          <span class="summary-icon"><SafetyCertificateOutlined /></span>
          <div><strong>{{ isCreate ? '将复制模板配置并发布新网站' : '只替换网站文件' }}</strong><small>{{ isCreate ? `模板：${selectedService && serviceName(selectedService)}` : 'Nginx 配置、端口和服务状态均保持不变' }}</small></div>
          <a-button
            type="primary"
            size="large"
            :loading="busy || preparing"
            :disabled="!files.length || (isCreate && !siteNameValid)"
            @click="deploy"
          >{{ isCreate ? '创建并发布' : '开始更新' }}</a-button>
        </div>
      </div>
    </template>

    <section v-else-if="phase === 'deploying'" class="progress-card glass-panel" aria-live="polite">
      <span class="eyebrow">DEPLOYMENT IN PROGRESS</span>
      <h1>{{ isCreate ? '正在创建网站' : '正在更新网站' }}</h1>
      <p>请保持窗口开启，文件将在校验完成后一次性发布。</p>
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
      <a-collapse v-if="logs.length" ghost class="log-collapse">
        <a-collapse-panel key="logs" header="查看任务详情"><pre>{{ logs.join('\n') }}</pre></a-collapse-panel>
      </a-collapse>
    </section>

    <section v-else class="success-card glass-panel" aria-labelledby="success-title">
      <span class="success-orbit"><CheckCircleFilled /></span>
      <span class="eyebrow">DEPLOYMENT COMPLETE</span>
      <h1 id="success-title">{{ isCreate ? '网站创建成功' : '网站更新成功' }}</h1>
      <p>{{ isCreate ? '新网站配置已通过检查并生效。' : '新的构建产物已发布，网站配置保持不变。' }}</p>
      <dl class="success-details">
        <div><dt>服务器</dt><dd>{{ server.name || server.ip }}</dd></div>
        <div><dt>网站</dt><dd>{{ isCreate ? siteName : (selectedService && serviceName(selectedService)) }}</dd></div>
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
      <div class="success-actions"><a-button @click="emit('finished')">返回首页</a-button><a-button type="primary" @click="phase = 'form'; step = 0; files = []; siteName = ''; suggestion = undefined">继续发布</a-button></div>
    </section>
  </section>
</template>
