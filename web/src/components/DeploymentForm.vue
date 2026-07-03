<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import { api, messageOf } from '../api'
import type { NginxBlock, Server } from '../types'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ server: Server }>()
const emit = defineEmits<{ deployed: [] }>()
const { t } = useI18n()
const form = reactive({ mode: 'create', port: 80, root: '/var/www/app', proxies: [{ path: '/api/', target: 'http://127.0.0.1:3000' }] })
const files = ref<UploadFile[]>([])
const folderFiles = ref<File[]>([])
const folderInput = ref<HTMLInputElement>()
const subFilesOnly = ref(true)
type FileProgress = { path: string; size: number; percent: number; remotePercent: number; status: 'wait' | 'uploading' | 'success' | 'error' }
const fileProgress = ref<FileProgress[]>([])
const busy = ref(false)
const services = ref<NginxBlock[]>([])
const selectedService = ref('')
const previewSelection = ref('')
const previewService = computed(() => services.value.find(service => serviceKey(service) === previewSelection.value))
const progressVisible = ref(false)
const uploadPercent = ref(0)
const remotePercent = ref(0)
const stageStatus = reactive<Record<string, 'wait' | 'process' | 'success' | 'error'>>({})
const stageMessage = reactive<Record<string, string>>({})
const uploadKind = ref<'folder' | 'zip' | 'files'>('files')
const progressStages = computed(() => uploadKind.value === 'zip'
  ? ['upload', 'remote_upload', 'unzip', 'build', 'publish']
  : ['upload', 'remote_upload', 'publish'])
const scanLoading = ref(false)
function addProxy() { form.proxies.push({ path: '/', target: '' }) }
function removeProxy(index: number) { form.proxies.splice(index, 1) }

async function submit() {
  const selectedFiles = folderFiles.value.length ? folderFiles.value : files.value.flatMap(file => file.raw ? [file.raw] : [])
  if (!selectedFiles.length) { ElMessage.warning(t('deploy.chooseFile')); return }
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

    if (folderFiles.value.length) {
      const { data } = await api.post(`/servers/${props.server.id}/deploy/uploads`)
      const uploadId = data.uploadId as string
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
        } catch (error) {
          item.status = 'error'
          stageStatus.upload = 'error'
          throw error
        }
      }
      uploadPercent.value = 100
      stageStatus.upload = 'success'
      body.append('uploadId', uploadId)
    } else {
      selectedFiles.forEach(file => {
        body.append('files', file)
        body.append('paths', file.name)
      })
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
          }
          continue
        }
        stageStatus[event.stage] = event.status === 'running' ? 'process' : event.status === 'done' ? 'success' : 'error'
        stageMessage[event.stage] = event.message || ''
        if (event.status === 'error') streamError = event.message || t('deploy.transferFailed')
      }
    }
    const response = await api.post(`/servers/${props.server.id}/deploy`, body, {
      timeout: 30 * 60_000,
      responseType: 'text',
      transformResponse: [(value) => value],
      onUploadProgress: event => {
        if (folderFiles.value.length) return
        uploadPercent.value = event.total ? Math.round(event.loaded * 100 / event.total) : 0
        if (uploadPercent.value >= 100) stageStatus.upload = 'success'
      },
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
      ElMessage.success(t('deploy.replaceComplete'))
    }
  } catch (e) { ElMessage.error(messageOf(e)) } finally { busy.value = false }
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
const formatLocalProgress = (value: number) => `${t('deploy.localShort')} ${value}%`
const formatRemoteProgress = (value: number) => `${t('deploy.remoteShort')} ${value}%`
async function scanLatest() {
  scanLoading.value = true
  try {
    const blocks: NginxBlock[] = (await api.get(`/servers/${props.server.id}/nginx`)).data
    services.value = blocks.filter(block => !!block.rootPath)
    if (services.value.length) previewSelection.value = serviceKey(services.value.at(-1)!)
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
  <section class="narrow">
    <div class="page-title"><div><h1>{{ $t('deploy.title') }}</h1><p>{{ $t('deploy.subtitle') }}</p></div></div>
    <el-card v-if="form.mode === 'create'" class="service-preview" shadow="never" v-loading="scanLoading">
      <template #header><div><strong>{{ $t('deploy.preview') }}</strong><small>{{ $t('deploy.previewHint') }}</small></div></template>
      <template v-if="services.length">
        <el-select v-model="previewSelection" filterable :placeholder="$t('deploy.selectReference')" style="width: 100%; margin-bottom: 16px">
          <el-option v-for="service in services" :key="serviceKey(service)" :value="serviceKey(service)" :label="`:${service.listenPort} — ${service.rootPath}`" />
        </el-select>
      <div v-if="previewService" class="preview-grid">
        <div><small>{{ $t('nginx.port') }}</small><strong>{{ previewService.listenPort }}</strong></div>
        <div><small>{{ $t('nginx.root') }}</small><code>{{ previewService.rootPath || '—' }}</code></div>
        <div><small>{{ $t('nginx.proxy') }}</small><el-tag :type="previewService.hasProxy ? 'success' : 'info'">{{ previewService.hasProxy ? $t('deploy.proxyOn') : $t('deploy.proxyOff') }}</el-tag></div>
      </div>
      </template>
      <el-empty v-else :description="$t('deploy.noPreview')" :image-size="44" />
    </el-card>
    <el-card shadow="never">
      <el-form label-position="top">
        <el-form-item :label="$t('deploy.operation')"><el-segmented v-model="form.mode" :options="[{ label: $t('deploy.create'), value: 'create' }, { label: $t('deploy.replace'), value: 'replace' }]" /></el-form-item>
        <el-form-item v-if="form.mode === 'replace'" :label="$t('deploy.existingService')" required>
          <el-select v-model="selectedService" filterable :placeholder="$t('deploy.selectExisting')" style="width: 100%" @change="chooseService">
            <el-option v-for="service in services" :key="serviceKey(service)" :value="serviceKey(service)" :label="`:${service.listenPort} — ${service.rootPath}`">
              <div class="service-option"><strong>:{{ service.listenPort }}</strong><code>{{ service.rootPath }}</code></div>
            </el-option>
          </el-select>
        </el-form-item>
        <div class="form-row">
          <el-form-item :label="$t('deploy.listenPort')"><el-input-number v-model="form.port" :disabled="form.mode === 'replace'" :min="1" :max="65535" /></el-form-item>
          <el-form-item :label="$t('deploy.root')"><el-input v-model="form.root" :disabled="form.mode === 'replace'" placeholder="/var/www/app" /></el-form-item>
        </div>
        <template v-if="form.mode === 'create'">
          <div class="section-label"><span>{{ $t('deploy.proxies') }}</span><el-button text type="primary" @click="addProxy">{{ $t('deploy.addRule') }}</el-button></div>
          <div v-for="(rule, index) in form.proxies" :key="index" class="proxy-row">
            <el-input v-model="rule.path" placeholder="/api/" /><el-input v-model="rule.target" placeholder="http://127.0.0.1:3000" />
            <el-button text type="danger" @click="removeProxy(index)">{{ $t('common.remove') }}</el-button>
          </div>
        </template>
        <el-form-item :label="$t('deploy.artifacts')">
          <el-upload v-model:file-list="files" drag multiple :auto-upload="false" accept=".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico" @change="selectRegularFiles">
            <div>{{ $t('deploy.drop') }}</div><small>{{ form.mode === 'replace' ? $t('deploy.zipAutoDeploy') : $t('deploy.zipHint') }}</small>
          </el-upload>
          <div class="folder-picker">
            <div><span>{{ folderFiles.length ? $t('deploy.folderSelected', { count: folderFiles.length }) : $t('deploy.orFolder') }}</span>
              <el-checkbox v-if="folderFiles.length" v-model="subFilesOnly">{{ $t('deploy.subFilesOnly') }}</el-checkbox>
            </div>
            <el-button @click="folderInput?.click()">{{ $t('deploy.chooseFolder') }}</el-button>
            <input ref="folderInput" type="file" webkitdirectory multiple hidden @change="selectFolder" />
          </div>
        </el-form-item>
        <el-button type="primary" size="large" :loading="busy" @click="submit">{{ form.mode === 'create' ? $t('deploy.createDeploy') : $t('deploy.replaceBuild') }}</el-button>
        <section v-if="progressVisible" class="inline-progress">
          <div class="progress-heading"><strong>{{ $t('deploy.localProgress') }}</strong><span>{{ uploadPercent }}%</span></div>
          <el-progress :percentage="uploadPercent" :status="stageStatus.upload === 'error' ? 'exception' : stageStatus.upload === 'success' ? 'success' : undefined" />
          <div class="progress-heading remote-heading"><strong>{{ $t('deploy.remoteProgress') }}</strong><span>{{ remotePercent }}%</span></div>
          <el-progress :percentage="remotePercent" :status="stageStatus.remote_upload === 'error' ? 'exception' : stageStatus.remote_upload === 'success' ? 'success' : undefined" />
          <div v-if="fileProgress.length" class="file-progress-list">
            <div v-for="item in fileProgress" :key="item.path" class="file-progress-row">
              <div><span :title="item.path">{{ item.path }}</span><small>{{ (item.size / 1024).toFixed(1) }} KB</small></div>
              <div class="dual-progress">
                <el-progress :percentage="item.percent" :format="formatLocalProgress" :status="item.status === 'error' ? 'exception' : item.status === 'success' ? 'success' : undefined" />
                <el-progress :percentage="item.remotePercent" :format="formatRemoteProgress" />
              </div>
            </div>
          </div>
          <el-steps direction="vertical" :active="progressStages.filter(stage => stageStatus[stage] === 'success').length" finish-status="success" process-status="process">
            <el-step v-for="stage in progressStages" :key="stage" :status="stageStatus[stage]" :title="$t(`deploy.stage.${stage}`)" :description="stageMessage[stage]" />
          </el-steps>
          <el-button v-if="!busy" @click="progressVisible = false">{{ $t('deploy.close') }}</el-button>
        </section>
      </el-form>
    </el-card>
  </section>
</template>
