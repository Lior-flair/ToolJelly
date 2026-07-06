<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import { api, messageOf } from '../api'
import type { NginxBlock, Server } from '../types'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ server: Server; adminValid: boolean }>()
const emit = defineEmits<{ deployed: [] }>()
const { t } = useI18n()
const form = reactive({ mode: 'create', port: 80, root: '/var/www/app', proxies: [{ path: '/api/', target: 'http://127.0.0.1:3000' }] })
const files = ref<UploadFile[]>([])
const folderFiles = ref<File[]>([])
const folderInput = ref<HTMLInputElement>()
const subFilesOnly = ref(true)
type FileProgress = { path: string; size: number; percent: number; remotePercent: number; status: 'wait' | 'uploading' | 'success' | 'error' }
type DeploymentLog = { id: string; time: string; message: string; status: 'running' | 'success' | 'error' | 'info' }
const fileProgress = ref<FileProgress[]>([])
const deploymentLogs = ref<DeploymentLog[]>([])
const busy = ref(false)
const services = ref<NginxBlock[]>([])
const referenceServiceKey = ref('')
const sourceService = ref<NginxBlock>()
const sortedServices = computed(() => [...services.value].sort((a, b) => a.listenPort - b.listenPort))
const referenceService = computed(() => services.value.find(service => serviceKey(service) === referenceServiceKey.value))
const selectedService = ref('')
const serviceQuery = ref('')
const showProxy = ref(false)
const filteredServices = computed(() => {
  const query = serviceQuery.value.trim().toLowerCase()
  if (!query) return services.value
  return services.value.filter(service => `${service.projectTitle || ''} ${service.listenPort} ${service.rootPath}`.toLowerCase().includes(query))
})
const progressVisible = ref(false)
const deploymentComplete = ref(false)
const deploymentFailed = ref(false)
const uploadPercent = ref(0)
const remotePercent = ref(0)
const stageStatus = reactive<Record<string, 'wait' | 'process' | 'success' | 'error'>>({})
const stageMessage = reactive<Record<string, string>>({})
const uploadKind = ref<'folder' | 'zip' | 'files'>('files')
const progressStages = computed(() => {
  const stages = uploadKind.value === 'zip'
    ? ['upload', 'unzip', 'build', 'remote_upload', 'publish']
    : ['upload', 'remote_upload', 'publish']
  return form.mode === 'create' ? [...stages, 'nginx'] : stages
})
const overallPercent = computed(() => {
  if (stageStatus.complete === 'success') return 100
  if (form.mode === 'create' && stageStatus.nginx === 'process') return 97
  if (form.mode === 'create' && stageStatus.nginx === 'success') return 99
  if (uploadKind.value !== 'zip') {
    if (stageStatus.publish === 'process') return 95
    if (stageStatus.publish === 'success') return 99
    if (stageStatus.remote_upload === 'process' || stageStatus.remote_upload === 'success') return 35 + Math.round(remotePercent.value * .55)
    return Math.round(uploadPercent.value * .35)
  }
  if (stageStatus.publish === 'process') return 95
  if (stageStatus.publish === 'success') return 99
  if (stageStatus.remote_upload === 'process' || stageStatus.remote_upload === 'success') return 65 + Math.round(remotePercent.value * .30)
  if (stageStatus.build === 'process') return 45
  if (stageStatus.build === 'success') return 65
  if (stageStatus.unzip === 'process') return 25
  if (stageStatus.unzip === 'success') return 35
  return Math.round(uploadPercent.value * .20)
})
const activeStage = computed(() => progressStages.value.find(stage => stageStatus[stage] === 'process') || progressStages.value.find(stage => stageStatus[stage] === 'wait') || 'publish')
const scanLoading = ref(false)
function addProxy() { form.proxies.push({ path: '/', target: '' }) }
function removeProxy(index: number) { form.proxies.splice(index, 1) }
function logTime() { return new Date().toLocaleTimeString([], { hour12: false }) }
function addDeploymentLog(message: string, status: DeploymentLog['status'] = 'info', id = `${Date.now()}-${deploymentLogs.value.length}`) {
  deploymentLogs.value.push({ id, time: logTime(), message, status })
}
function updateDeploymentLog(id: string, message: string, status: DeploymentLog['status']) {
  const existing = deploymentLogs.value.find(log => log.id === id)
  if (existing) Object.assign(existing, { time: logTime(), message, status })
  else addDeploymentLog(message, status, id)
}

async function submit() {
  const selectedFiles = folderFiles.value.length ? folderFiles.value : files.value.flatMap(file => file.raw ? [file.raw] : [])
  if (!selectedFiles.length) { ElMessage.warning(t('deploy.chooseFile')); return }
  if (form.mode === 'replace' && !services.value.some(item => serviceKey(item) === selectedService.value)) {
    ElMessage.warning(t('deploy.selectExistingRequired'))
    return
  }
  deploymentComplete.value = false
  deploymentFailed.value = false
  deploymentLogs.value = []
  addDeploymentLog(t(form.mode === 'create' ? 'deploy.logCreateInitialized' : 'deploy.logInitialized'), 'info')
  addDeploymentLog(t('deploy.logSelectedDetail', {
    files: selectedFiles.length,
    size: (selectedFiles.reduce((sum, file) => sum + file.size, 0) / 1024 / 1024).toFixed(2),
    root: form.root,
  }), 'info')
  busy.value = true
  try {
    if (form.mode === 'create') {
      const { data } = await api.post(`/servers/${props.server.id}/deploy/validate`, form)
      if (data.portInUse) throw new Error(t('deploy.duplicatePort'))
      if (data.pathState === 'nonempty') await ElMessageBox.confirm(t('deploy.existingFiles'), t('deploy.existingTitle'), { type: 'warning' })
      else if (data.pathState === 'file') throw new Error(t('deploy.rootFile'))
    }
    const body = new FormData()
    body.append('mode', form.mode); body.append('port', String(form.port)); body.append('root', form.root)
    if (form.mode === 'replace') {
      const service = services.value.find(item => serviceKey(item) === selectedService.value)
      if (!service) throw new Error(t('deploy.selectExistingRequired'))
      body.append('serviceFile', service.file)
      body.append('serviceIndex', String(service.index))
    }
    form.proxies.forEach(rule => { body.append('proxyPath', rule.path); body.append('proxyTarget', rule.target) })
    uploadKind.value = folderFiles.value.length ? 'folder' : (selectedFiles.some(file => file.name.toLowerCase().endsWith('.zip')) ? 'zip' : 'files')
    progressVisible.value = true
    uploadPercent.value = 0
    Object.keys(stageStatus).forEach(key => delete stageStatus[key])
    Object.keys(stageMessage).forEach(key => delete stageMessage[key])
    progressStages.value.forEach(stage => stageStatus[stage] = 'wait')
    stageStatus.upload = 'process'
    fileProgress.value = selectedFiles.map(file => ({ path: artifactPath(file), size: file.size, percent: 0, remotePercent: 0, status: 'wait' }))
    remotePercent.value = 0

    {
      const { data } = await api.post(`/servers/${props.server.id}/deploy/uploads`)
      const uploadId = data.uploadId as string
      addDeploymentLog(t('deploy.logSessionCreated', { id: uploadId.slice(0, 12) }), 'running')
      const totalBytes = Math.max(1, selectedFiles.reduce((sum, file) => sum + file.size, 0))
      let completedBytes = 0
      for (let index = 0; index < selectedFiles.length; index++) {
        const file = selectedFiles[index]
        const item = fileProgress.value[index]
        item.status = 'uploading'
        const fileBody = new FormData()
        fileBody.append('path', item.path)
        fileBody.append('file', file)
        try {
          await uploadStagedFileXHR(props.server.id, uploadId, fileBody, loadedBytes => {
              const loaded = Math.min(file.size, loadedBytes)
              item.percent = file.size ? Math.round(loaded * 100 / file.size) : 100
              uploadPercent.value = Math.round((completedBytes + loaded) * 100 / totalBytes)
          })
          completedBytes += file.size
          item.percent = 100
          item.status = 'success'
          addDeploymentLog(t('deploy.logLocalFileComplete', { path: item.path, size: (file.size / 1024).toFixed(1) }), 'success')
        } catch (error) {
          item.status = 'error'
          stageStatus.upload = 'error'
          throw error
        }
      }
      uploadPercent.value = 100
      stageStatus.upload = 'success'
      addDeploymentLog(t('deploy.logLocalUploadComplete', { count: selectedFiles.length, size: (totalBytes / 1024 / 1024).toFixed(2) }), 'success')
      body.append('uploadId', uploadId)
    }
    let consumed = 0
    let streamError = ''
    const consume = (text: string, final = false) => {
      const available = text.slice(consumed)
      const lines = available.split('\n')
      if (!final) lines.pop()
      consumed += lines.reduce((total, line) => total + line.length + 1, 0)
      for (const line of lines) {
        if (!line.trim()) continue
        const event = JSON.parse(line) as { stage: string; status: 'running' | 'done' | 'error'; message?: string; path?: string; loaded?: number; total?: number }
        if (event.stage === 'remote_file' && event.path) {
          const item = fileProgress.value.find(file => file.path === event.path)
          if (item && event.loaded !== undefined && event.total !== undefined) {
            item.remotePercent = event.total ? Math.min(100, Math.round(event.loaded * 100 / event.total)) : 100
            const total = Math.max(1, fileProgress.value.reduce((sum, file) => sum + file.size, 0))
            const remotelyLoaded = fileProgress.value.reduce((sum, file) => sum + file.size * file.remotePercent / 100, 0)
            remotePercent.value = Math.min(100, Math.round(remotelyLoaded * 100 / total))
            const filePercent = event.total ? Math.min(100, Math.round(event.loaded * 100 / event.total)) : 100
            updateDeploymentLog(`remote:${event.path}`, t('deploy.logRemoteFile', {
              path: event.path,
              percent: filePercent,
              loaded: (event.loaded / 1024).toFixed(1),
              total: (event.total / 1024).toFixed(1),
            }), filePercent >= 100 ? 'success' : 'running')
          }
          continue
        }
        stageStatus[event.stage] = event.status === 'running' ? 'process' : event.status === 'done' ? 'success' : 'error'
        stageMessage[event.stage] = event.message || ''
        addDeploymentLog(event.message || t(`deploy.stage.${event.stage}`), event.status === 'done' ? 'success' : event.status, `${event.stage}:${event.status}:${deploymentLogs.value.length}`)
        if (event.status === 'error') streamError = event.message || t('deploy.transferFailed')
      }
    }
    const response = await api.post(`/servers/${props.server.id}/deploy`, body, {
      timeout: 30 * 60_000,
      responseType: 'text',
      transformResponse: [(value) => value],
      onDownloadProgress: event => {
        const xhr = event.event?.currentTarget as XMLHttpRequest | undefined
        if (xhr?.responseText) consume(xhr.responseText)
      },
    })
    consume(String(response.data || ''), true)
    if (streamError) throw new Error(streamError)
    if (form.mode === 'create') {
      await ElMessageBox.alert(t('deploy.createCompleteMessage'), t('deploy.createCompleteTitle'), {
        type: 'success',
        confirmButtonText: t('deploy.returnToServices'),
      })
      emit('deployed')
    } else {
      deploymentComplete.value = true
    }
  } catch (e) {
    deploymentFailed.value = progressVisible.value
    addDeploymentLog(messageOf(e), 'error')
    ElMessage.error(messageOf(e))
  } finally { busy.value = false }
}
function returnToForm() {
  progressVisible.value = false
  deploymentComplete.value = false
  deploymentFailed.value = false
}
function selectFolder(event: Event) {
  const input = event.target as HTMLInputElement
  folderFiles.value = Array.from(input.files || [])
  if (folderFiles.value.length) files.value = []
}
function selectRegularFiles() {
  folderFiles.value = []
  if (folderInput.value) folderInput.value.value = ''
}
function artifactPath(file: File) {
  if (!folderFiles.value.length) return file.name
  const relative = file.webkitRelativePath || file.name
  if (!subFilesOnly.value) return relative
  const parts = relative.split('/')
  return parts.length > 1 ? parts.slice(1).join('/') : parts[0]
}
function uploadStagedFileXHR(serverId: number, uploadId: string, body: FormData, onProgress: (loaded: number) => void) {
  return new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/servers/${serverId}/deploy/uploads/${uploadId}/files`)
    const token = sessionStorage.getItem('adminToken')
    if (token) xhr.setRequestHeader('X-Admin-Token', token)
    xhr.upload.onprogress = event => onProgress(event.loaded)
    xhr.onerror = () => reject(new Error(t('deploy.transferFailed')))
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else {
        try { reject(new Error(JSON.parse(xhr.responseText).error || t('deploy.transferFailed'))) }
        catch { reject(new Error(t('deploy.transferFailed'))) }
      }
    }
    xhr.send(body)
  })
}
async function scanLatest() {
  scanLoading.value = true
  try {
    const blocks: NginxBlock[] = (await api.get(`/servers/${props.server.id}/nginx`)).data
    services.value = blocks.filter(block => !!block.rootPath)
  } catch (error) {
    ElMessage.error(messageOf(error))
  } finally { scanLoading.value = false }
}
function serviceKey(service: NginxBlock) { return `${service.file}::${service.index}` }
function chooseService(value: string) {
  const service = services.value.find(item => serviceKey(item) === value)
  if (service) {
    form.port = service.listenPort
    form.root = service.rootPath
  }
}
onMounted(scanLatest)
</script>

<template>
  <section class="deploy-page">
    <div class="page-title editorial-title"><div><h1>{{ $t('deploy.title') }}</h1><p>{{ $t('deploy.subtitle') }}</p></div></div>
    <div v-if="!progressVisible && !deploymentComplete" class="deploy-mode-tabs">
      <button :class="{ active: form.mode === 'create' }" @click="form.mode = 'create'">⊕ {{ $t('deploy.create') }}</button>
      <button :class="{ active: form.mode === 'replace' }" @click="form.mode = 'replace'">↻ {{ $t('deploy.replace') }}</button>
    </div>
    <section v-if="form.mode === 'replace' && deploymentComplete" class="deploy-complete">
      <div class="complete-icon">✓</div>
      <h2>{{ $t('deploy.completeTitle') }}</h2>
      <p>{{ $t('deploy.completeDescription', { root: form.root }) }}</p>
      <div class="complete-report">
        <span>{{ $t('deploy.completeReport') }}</span>
        <dl>
          <div><dt>{{ $t('deploy.targetHost') }}</dt><dd>{{ server.ip }}</dd></div>
          <div><dt>{{ $t('deploy.replaceMode') }}</dt><dd>{{ $t('deploy.staticReplace') }}</dd></div>
          <div><dt>{{ $t('deploy.finalStatus') }}</dt><dd>{{ $t('deploy.replaceComplete') }}</dd></div>
        </dl>
      </div>
      <div class="complete-actions">
        <el-button type="primary" @click="emit('deployed')">{{ $t('deploy.returnToServices') }}</el-button>
        <el-button @click="returnToForm">{{ $t('deploy.returnToDeploy') }}</el-button>
      </div>
    </section>
    <section v-else-if="progressVisible" class="deploy-engine">
      <header>
        <div><span class="engine-badge">DEPLOY ENGINE</span><strong><i></i>{{ $t('deploy.engineRunning') }}</strong><h2>{{ $t(form.mode === 'create' ? 'deploy.creating' : 'deploy.replacing') }}：<code>{{ form.root }}</code></h2></div>
        <div><span>{{ $t('deploy.progress') }}：<b>{{ overallPercent }}%</b></span><small>{{ (fileProgress.reduce((sum, item) => sum + item.size, 0) / 1024 / 1024).toFixed(1) }} MB</small></div>
      </header>
      <div class="engine-progress">
        <div><span>{{ $t('deploy.currentStage') }}：<b>{{ $t(`deploy.stage.${activeStage}`) }}</b></span><strong>{{ overallPercent }}%</strong></div>
        <el-progress :percentage="overallPercent" :show-text="false" :status="deploymentFailed ? 'exception' : undefined" />
        <small>{{ stageMessage[activeStage] || fileProgress.find(item => item.status === 'uploading')?.path || $t('deploy.preparing') }}</small>
      </div>
      <section class="engine-log">
        <h3>{{ $t('deploy.taskLog') }}</h3>
        <ol>
          <li v-for="(log, index) in deploymentLogs" :key="log.id" :class="log.status">
            <span>[{{ index + 1 }}]</span><code>[{{ log.time }}] {{ log.message }}</code>
          </li>
        </ol>
      </section>
      <p class="engine-tip">{{ $t('deploy.engineTip') }}</p>
      <el-button v-if="deploymentFailed && !busy" @click="returnToForm">{{ $t('deploy.returnToForm') }}</el-button>
    </section>
    <div v-else class="deploy-layout"><div class="deploy-primary">
    <el-card shadow="never" class="deploy-form-card">
      <el-form label-position="top">
        <section v-if="form.mode === 'create'" class="deploy-step">
          <header><h2>{{ $t('deploy.createStep1') }}</h2><p>{{ $t('deploy.createStep1Hint') }}</p></header>
          <div class="form-row">
            <el-form-item :label="$t('deploy.listenPort')"><el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" /></el-form-item>
            <el-form-item :label="$t('deploy.root')"><el-input v-model="form.root" placeholder="/var/www/app" /></el-form-item>
          </div>
          <label class="proxy-toggle"><el-checkbox v-model="showProxy" /> <strong>{{ $t('deploy.optionalProxy') }}</strong></label>
          <div v-if="showProxy" class="proxy-editor">
            <div class="section-label"><span>{{ $t('deploy.proxies') }}</span><el-button text @click="addProxy">{{ $t('deploy.addRule') }}</el-button></div>
            <div v-for="(rule, index) in form.proxies" :key="index" class="proxy-row"><el-input v-model="rule.path" placeholder="/api/" /><el-input v-model="rule.target" placeholder="http://127.0.0.1:3000" /><el-button text type="danger" @click="removeProxy(index)">{{ $t('common.remove') }}</el-button></div>
          </div>
        </section>
        <section v-else class="deploy-step">
          <header><h2>{{ $t('deploy.replaceStep1') }}</h2><p>{{ $t('deploy.replaceStep1Hint') }}</p></header>
          <el-input v-model="serviceQuery" class="service-search" :placeholder="$t('deploy.searchService')" prefix-icon="Search" />
          <div class="replace-service-list" v-loading="scanLoading">
            <label v-for="service in filteredServices" :key="serviceKey(service)" :class="{ selected: selectedService === serviceKey(service) }">
              <input v-model="selectedService" type="radio" :value="serviceKey(service)" @change="chooseService(serviceKey(service))" />
              <span><strong>{{ service.projectTitle || $t('nginx.untitledProject') }} <code>:{{ service.listenPort }}</code></strong><small>{{ $t('nginx.root') }}：<code>{{ service.rootPath }}</code></small></span>
            </label>
          </div>
        </section>
        <section class="deploy-step artifact-step">
          <header><h2>{{ $t('deploy.artifactStep') }}</h2><p>{{ $t('deploy.artifactStepHint') }}</p></header>
          <el-upload v-model:file-list="files" drag multiple :auto-upload="false" accept=".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico" @change="selectRegularFiles">
            <div class="upload-icon">⇧</div><strong>{{ $t('deploy.loadedFiles', { count: folderFiles.length || files.length }) }}</strong><small>{{ $t('deploy.uploadSupport') }}</small>
          </el-upload>
          <div class="folder-picker">
            <div><strong>{{ $t('deploy.folderExtract') }}</strong><small>{{ $t('deploy.folderExtractHint') }}</small></div>
            <el-checkbox v-model="subFilesOnly">{{ $t('deploy.enableFilter') }}</el-checkbox>
            <el-button @click="folderInput?.click()">{{ $t('deploy.chooseFolder') }}</el-button>
            <input ref="folderInput" type="file" webkitdirectory multiple hidden @change="selectFolder" />
          </div>
        </section>
        <div class="deploy-submit"><el-button type="primary" size="large" :loading="busy" @click="submit">▷ {{ form.mode === 'create' ? $t('deploy.createDeploy') : $t('deploy.replaceBuild') }}</el-button></div>
      </el-form>
    </el-card>
    </div>
    <aside class="deploy-notices">
      <article v-if="form.mode === 'create'" class="existing-nginx-panel">
        <h3>▦ {{ $t('deploy.existingNginx') }}</h3>
        <el-select v-model="referenceServiceKey" :placeholder="$t('deploy.selectReferenceService')" style="width: 100%">
          <el-option v-for="service in sortedServices" :key="serviceKey(service)" :value="serviceKey(service)" :label="`:${service.listenPort} — ${service.projectTitle || service.rootPath}`" />
        </el-select>
        <dl v-if="referenceService" class="reference-details">
          <div><dt>{{ $t('nginx.root') }}</dt><dd><code>{{ referenceService.rootPath || '—' }}</code></dd></div>
          <div><dt>{{ $t('nginx.port') }}</dt><dd><code>:{{ referenceService.listenPort }}</code></dd></div>
          <div><dt>{{ $t('nginx.projectTitle') }}</dt><dd>{{ referenceService.projectTitle || $t('nginx.untitledProject') }}</dd></div>
          <div><dt>{{ $t('deploy.sourceCode') }}</dt><dd>
            <el-button v-if="adminValid" size="small" @click="sourceService = referenceService">{{ $t('deploy.viewSource') }}</el-button>
            <span v-else class="source-locked">{{ $t('deploy.sourceLocked') }}</span>
          </dd></div>
        </dl>
        <p v-else class="reference-empty">{{ $t('deploy.referenceHint') }}</p>
      </article>
      <article><h3>♢ {{ $t('deploy.policyTitle') }}</h3><p>{{ $t('deploy.policyIntro') }}</p><ul><li>{{ $t('deploy.policyClean') }}</li><li>{{ $t('deploy.policyLock') }}</li><li>{{ $t('deploy.policyOutput') }}</li></ul></article>
      <article class="warning"><h3>△ {{ $t('deploy.warningTitle') }}</h3><p><b>{{ $t('deploy.warningReloadTitle') }}</b> {{ $t('deploy.warningReload') }}</p><p><b>{{ $t('deploy.warningReplaceTitle') }}</b> {{ $t('deploy.warningReplace') }}</p></article>
    </aside></div>
    <el-dialog :model-value="!!sourceService" :title="$t('deploy.nginxSourceTitle')" width="min(820px, 92vw)" @close="sourceService = undefined">
      <pre class="config-code">{{ sourceService?.raw }}</pre>
    </el-dialog>
  </section>
</template>
