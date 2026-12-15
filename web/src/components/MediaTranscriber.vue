<script setup lang="ts">
import { serverText } from '../serverText'
import { t, locale } from '../i18n'
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import { FolderAddOutlined, ReloadOutlined, CloudUploadOutlined, FileTextOutlined, CheckCircleFilled } from '@ant-design/icons-vue'
import { api, messageOf } from '../api'

type Task = { id: number; filename: string; size: number; language: string; model: string; status: string; progress: number; duration: number; recognizedSeconds: number; text: string; error: string; createdAt: string; updatedAt?: string }
const file = ref<File>()
const fileInput = ref<HTMLInputElement>()
const language = ref('auto')
const model = ref('base')
const checking = ref(false)
const canInstall = ref(false)
const environmentDir = ref('')
const install = ref({ running: false, stage: '', directory: '', error: '' })
const starting = ref(false)
const installing = computed(() => starting.value || install.value.running)
let environmentTimer: ReturnType<typeof setTimeout> | undefined
const ready = ref(false)
const missing = ref<string[]>([])
const error = ref('')
const uploading = ref(false)
const pendingTask = ref<Task>()
const tasks = ref<Task[]>([])
const selectedId = ref<number>()
const detail = ref<Task>()
const editableText = ref('')
const displayText = ref('')
const resultPanel = ref<HTMLElement>()
const liveText = ref<HTMLElement>()
const loadingRecord = ref(false)
const cancelling = ref(false)
const dragActive = ref(false)
let uploadController: AbortController | undefined
let pollTimer: ReturnType<typeof setTimeout> | undefined
let typingTimer: ReturnType<typeof setInterval> | undefined
let disposed = false
let reducedMotion = false
let detailRequest = 0
const active = (task?: Task) => !!task && ['uploading', 'preparing', 'recognizing'].includes(task.status)
const busy = computed(() => uploading.value || active(detail.value) || tasks.value.some(active))
const records = computed(() => pendingTask.value ? [pendingTask.value, ...tasks.value] : tasks.value)
const selectedTask = computed(() => selectedId.value === 0 ? pendingTask.value : detail.value)
const languageOptions = computed(() => ([
  { value: 'auto', label: t('自动识别（推荐）') }, { value: 'zh', label: t('中文') },
  { value: 'en', label: t('英语') }, { value: 'ja', label: t('日语') }, { value: 'ko', label: t('韩语') },
]))
const modelOptions = computed(() => ([
  { value: 'base', label: t('标准提取（推荐）') }, { value: 'tiny', label: t('快速提取 · 适合清晰录音') },
  { value: 'small', label: t('精细提取 · 较慢') }, { value: 'medium', label: t('更精细提取 · 耗时较长') },
]))
const statusLabel = computed<Record<string, string>>(() => ({ uploading: t('正在上传'), preparing: t('正在准备'), recognizing: t('正在提取'), done: t('提取完成'), cancelled: t('已停止'), error: t('未完成') }))
const statusDescription = computed(() => {
  const task = selectedTask.value
  if (!task) return ''
  if (task.status === 'uploading') return t('文件正在传到本机处理程序，上传完成后自动开始识别。')
  if (task.status === 'preparing') return t('正在读取文件并准备识别。首次使用此提取方式时，可能需要下载资源。')
  if (task.status === 'recognizing') return task.duration > 0
    ? t('已识别 {0} / 共 {1}，文字会陆续出现在下方。', durationLabel(task.recognizedSeconds), durationLabel(task.duration))
    : t('已识别到 {0}，文字会陆续出现在下方。', durationLabel(task.recognizedSeconds))
  if (task.status === 'done') return task.text ? t('可以检查并修改文字，然后复制或下载。') : t('没有识别到讲话内容。请确认文件中有清晰的人声。')
  return serverText(task.error) || t('已保留识别出的文字。可以重新选择文件再试一次。')
})

function durationLabel(seconds: number) {
  const rounded = Math.floor(seconds || 0)
  return t('{0}分{1}秒', Math.floor(rounded / 60), String(rounded % 60).padStart(2, '0'))
}
function fileSize(size: number) { return `${(size / 1024 / 1024).toFixed(1)} MB` }
function dateLabel(date: string) { return new Date(date).toLocaleString(locale.value, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }) }

async function addEnvironment() {
  if (installing.value || busy.value || checking.value) return
  starting.value = true
  error.value = ''
  try {
    await api.post('/media/install', null, { headers: { 'X-ZDS-Media': 'install' } })
    if (!disposed) await checkEnvironment()
  } catch (e) { error.value = messageOf(e) }
  finally { starting.value = false }
}

async function checkEnvironment() {
  clearTimeout(environmentTimer)
  checking.value = !install.value.running
  try {
    const { data } = await api.get('/media/status')
    if (disposed) return
    ready.value = data.ready
    missing.value = data.missing ?? []
    environmentDir.value = data.directory || ''
    canInstall.value = !!data.canInstall
    install.value = data.install ?? { running: false, stage: '', directory: '', error: '' }
    error.value = ''
  } catch (e) { ready.value = false; error.value = messageOf(e) }
  finally {
    checking.value = false
    if (!disposed && install.value.running) environmentTimer = setTimeout(checkEnvironment, 1500)
  }
}
function chooseFile(value?: File) {
  if (!value || busy.value) return
  if (!/\.(mp3|mp4|wav|m4a|aac|flac|ogg|opus|wma|mkv|mov|avi|webm|mpeg|mpg|m4v|wmv|3gp|aiff|aif)$/i.test(value.name)) {
    message.error(t('请选择音频或视频文件，例如 MP3、MP4、WAV。')); return
  }
  if (value.size === 0 || value.size > 500 * 1024 * 1024) { message.error(t('请选择非空且不超过 500 MB 的文件')); return }
  file.value = value
  error.value = ''
}
function dropped(event: DragEvent) { dragActive.value = false; chooseFile(event.dataTransfer?.files[0]) }

async function loadDetail(id: number, reset = false) {
  const request = ++detailRequest
  if (reset) { displayText.value = ''; detail.value = undefined; loadingRecord.value = true }
  try {
    const { data } = await api.get<Task>(`/media/tasks/${id}`)
    if (disposed || selectedId.value !== id || request !== detailRequest) return
    const previous = detail.value
    detail.value = data
    if (!previous || previous.id !== data.id || previous.text !== data.text) editableText.value = data.text
  } catch (e) { if (!disposed && selectedId.value === id) error.value = messageOf(e) }
  finally { if (request === detailRequest) loadingRecord.value = false }
}
async function refreshRecords() {
  try {
    const { data } = await api.get<Task[]>('/media/tasks')
    if (disposed) return
    tasks.value = data
    if (selectedId.value === undefined && data.length) selectedId.value = data[0]!.id
    if (selectedId.value && !loadingRecord.value) {
      const record = data.find(task => task.id === selectedId.value)
      if (!detail.value || detail.value.id !== selectedId.value || record?.updatedAt !== detail.value.updatedAt) await loadDetail(selectedId.value)
    }
  } catch (e) { if (!disposed) error.value = messageOf(e) }
}
async function poll() {
  await refreshRecords()
  if (!disposed) pollTimer = setTimeout(poll, 1500)
}
async function selectRecord(task: Task) {
  if (selectedId.value === task.id) return
  selectedId.value = task.id
  error.value = ''
  if (task.id) await loadDetail(task.id, true)
  else { ++detailRequest; loadingRecord.value = false; displayText.value = '' }
}
async function transcribe() {
  if (!file.value || busy.value || installing.value || !ready.value) return
  uploading.value = true
  editableText.value = ''
  error.value = ''
  selectedId.value = 0
  ++detailRequest
  loadingRecord.value = false
  displayText.value = ''
  pendingTask.value = { id: 0, filename: file.value.name, size: file.value.size, language: language.value, model: model.value, status: 'uploading', progress: 0, duration: 0, recognizedSeconds: 0, text: '', error: '', createdAt: new Date().toISOString() }
  await nextTick()
  resultPanel.value?.scrollIntoView({ behavior: reducedMotion ? 'instant' : 'smooth', block: 'start' })
  uploadController = new AbortController()
  const form = new FormData()
  form.append('file', file.value)
  form.append('language', language.value)
  form.append('model', model.value)
  try {
    const { data } = await api.post<Task>('/media/transcribe?async=true', form, {
      timeout: 10 * 60 * 1000,
      signal: uploadController.signal,
      onUploadProgress: (event) => { if (event.total && pendingTask.value) pendingTask.value.progress = Math.round(event.loaded * 100 / event.total) },
    })
    tasks.value.unshift(data)
    pendingTask.value = undefined
    selectedId.value = data.id
    detail.value = data
    editableText.value = ''
  } catch (e) {
    if (pendingTask.value) {
      pendingTask.value.status = uploadController.signal.aborted ? 'cancelled' : 'error'
      pendingTask.value.error = uploadController.signal.aborted ? t('已停止上传') : messageOf(e)
    }
  } finally { uploading.value = false; uploadController = undefined }
}
async function cancelTask() {
  const task = selectedTask.value
  if (!task) return
  if (task.id === 0) { uploadController?.abort(); return }
  cancelling.value = true
  try { await api.post(`/media/tasks/${task.id}/cancel`); await refreshRecords() }
  catch (e) { error.value = messageOf(e) }
  finally { cancelling.value = false }
}
async function copyText() {
  try { await navigator.clipboard.writeText(editableText.value); message.success(t('文字已复制')) }
  catch { message.error(t('复制失败，请选中文字手动复制')) }
}
function downloadText() {
  const url = URL.createObjectURL(new Blob(['\uFEFF' + editableText.value], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = (selectedTask.value?.filename || t('提取结果')).replace(/\.[^.]+$/, '') + '.txt'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
onMounted(() => {
  checkEnvironment()
  poll()
  reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  typingTimer = setInterval(() => {
    const target = selectedTask.value?.text || ''
    if (reducedMotion || !target.startsWith(displayText.value)) { displayText.value = target; return }
    const remaining = Array.from(target.slice(displayText.value.length))
    if (remaining.length) {
      const pinned = liveText.value && liveText.value.scrollHeight - liveText.value.scrollTop - liveText.value.clientHeight < 40
      displayText.value += remaining.slice(0, Math.max(2, Math.ceil(remaining.length / 20))).join('')
      if (pinned) nextTick(() => { if (liveText.value) liveText.value.scrollTop = liveText.value.scrollHeight })
    }
  }, 30)
})
onUnmounted(() => { disposed = true; clearTimeout(environmentTimer); if (pollTimer) clearTimeout(pollTimer); if (typingTimer) clearInterval(typingTimer) })
</script>

<template>
  <section class="media-page" aria-labelledby="media-title">
    <header class="media-heading">
      <div><h1 id="media-title">{{ t('音视频转文字') }}</h1><p>{{ t('选一个录音或视频，文字会在识别时陆续显示。完成后可复制或下载。') }}</p></div>
      <span class="media-privacy"><CheckCircleFilled /> {{ t('文件在本机处理') }}</span>
    </header>
    <a-alert v-if="error" type="error" :message="error" show-icon closable @close="error = ''" />
    <div class="media-layout">
      <div class="media-left">
        <section class="media-panel environment" aria-labelledby="env-title">
          <div class="media-panel-heading">
            <h2 id="env-title">{{ t('本地环境') }}</h2>
            <span class="environment-pill" :class="{ ready: ready && !installing }" role="status">{{ installing ? t('准备中') : checking ? t('检查中') : ready ? t('已就绪') : t('待安装') }}</span>
          </div>
          <p v-if="installing" aria-live="polite">{{ serverText(install.stage) || t('正在打开目录选择器…') }}</p>
          <p v-else-if="ready">{{ environmentDir ? t('已启用独立环境') : t('已使用系统环境') }} · Whisper + FFmpeg</p>
          <p v-else-if="!checking">{{ t('缺少') }} {{ missing.join('、') || t('转写组件') }}</p>
          <code v-if="environmentDir">{{ t('当前环境 ·') }} {{ environmentDir }}</code>
          <code v-if="install.directory && (install.running || install.error)">{{ t('安装目录 ·') }} {{ install.directory }}</code>
          <a-alert v-if="install.error" type="error" :message="serverText(install.error)" show-icon />
          <small v-if="installing">{{ t('安装期间可以切换页面，请保持应用开启。') }}</small>
          <small v-else-if="canInstall">{{ t('选择目录并确认后，自动在新子目录中联网安装 Python、Whisper 和 FFmpeg。请预留数 GB 空间，首次转写时再下载模型。') }}</small>
          <small v-else-if="!checking">{{ t('自动安装支持 Windows x64。其他系统请在本机安装 Whisper、FFmpeg 并加入 PATH。') }}</small>
          <div class="environment-actions">
            <a-button v-if="canInstall" :type="ready ? 'default' : 'primary'" :loading="installing" :disabled="busy || checking" @click="addEnvironment"><FolderAddOutlined />{{ t('添加本机环境') }}</a-button>
            <a-button :loading="checking" :disabled="installing" @click="checkEnvironment"><ReloadOutlined />{{ t('重新检查') }}</a-button>
          </div>
        </section>
        <section class="media-panel" aria-labelledby="media-upload-title">
          <div class="media-panel-heading"><h2 id="media-upload-title"><span class="step-dot">1</span> {{ t('选择文件') }}</h2></div>
          <button class="media-dropzone" :class="{ dragging: dragActive, chosen: file }" :disabled="busy" @click="fileInput?.click()" @dragover.prevent="dragActive = true" @dragleave="dragActive = false" @drop.prevent="dropped">
            <CloudUploadOutlined /><strong>{{ file ? file.name : t('点击选择，或拖入音视频文件') }}</strong><span>{{ file ? t('{0} · 点击可更换', fileSize(file.size)) : t('支持 MP3、MP4、WAV 等常见格式') }}</span><small>{{ t('每个文件不超过 500 MB') }}</small>
          </button>
          <input ref="fileInput" type="file" hidden accept=".mp3,.mp4,.wav,.m4a,.aac,.flac,.ogg,.opus,.wma,.mkv,.mov,.avi,.webm,.mpeg,.mpg,.m4v,.wmv,.3gp,.aiff,.aif" @change="chooseFile(($event.target as HTMLInputElement).files?.[0])" />
          <div class="media-options">
            <div><label for="media-language">{{ t('文件中的语言') }}</label><a-select id="media-language" v-model:value="language" :disabled="busy" :options="languageOptions" /><small>{{ t('不确定时保持“自动识别”即可。') }}</small></div>
            <div><label for="media-model">{{ t('提取方式') }}</label><a-select id="media-model" v-model:value="model" :disabled="busy" :options="modelOptions" /><small>{{ t('日常录音用“标准提取”；声音复杂时可选精细提取。') }}</small></div>
          </div>
          <a-button class="media-start" type="primary" size="large" :disabled="!file || !ready || checking || busy || installing" @click="transcribe">{{ busy ? t('已有文件正在提取') : t('开始提取文字') }}</a-button>
          <p class="media-hint">{{ busy ? t('你可以返回首页，提取仍会在后台继续。') : t('无需其他设置。提取的是讲话内容，不是视频画面上的文字。') }}</p>
        </section>
        <section class="media-panel media-records" aria-labelledby="media-record-title">
          <div class="media-panel-heading"><h2 id="media-record-title">{{ t('提取记录') }}</h2><small>{{ records.length }} {{ t('条') }}</small></div>
          <p v-if="!records.length" class="media-empty">{{ t('开始提取后，记录会立即出现在这里。') }}</p>
          <button v-for="task in records" :key="task.id" class="media-record" :class="{ selected: selectedId === task.id }" @click="selectRecord(task)">
            <FileTextOutlined /><span><strong>{{ task.filename }}</strong><small>{{ dateLabel(task.createdAt) }} · {{ fileSize(task.size) }}</small></span><span class="record-state" :class="task.status">{{ statusLabel[task.status] }}{{ active(task) && task.progress > 0 ? ` ${task.progress}%` : '' }}</span>
          </button>
          <p v-if="records.length" class="media-hint">{{ t('记录保存在本机，点击可查看结果。文字编辑只影响本次复制和下载。') }}</p>
        </section>
      </div>
      <section ref="resultPanel" class="media-panel media-result" aria-labelledby="media-result-title">
        <div class="media-panel-heading"><h2 id="media-result-title"><span class="step-dot">2</span> {{ t('查看文字') }}</h2><span v-if="selectedTask" class="record-state" :class="selectedTask.status">{{ statusLabel[selectedTask.status] }}</span></div>
        <template v-if="selectedTask">
          <h3 class="result-filename">{{ selectedTask.filename }}</h3><small class="media-hint">{{ dateLabel(selectedTask.createdAt) }} · {{ fileSize(selectedTask.size) }}</small>
          <p class="media-hint" role="status">{{ statusDescription }}</p>
          <a-progress v-if="active(selectedTask)" :percent="selectedTask.progress" :show-info="selectedTask.status !== 'preparing' && (selectedTask.status === 'uploading' || selectedTask.duration > 0)" status="active" />
          <div v-if="active(selectedTask)" ref="liveText" class="media-live-text" :aria-label="t('正在提取的文字')"><template v-if="displayText">{{ displayText }}<span class="typing-cursor" aria-hidden="true">▍</span></template><span v-else class="media-placeholder">{{ selectedTask.status === 'uploading' ? t('上传后将自动开始识别。') : t('正在认真听，第一段文字识别完成后会显示在这里…') }}</span></div>
          <a-textarea v-else v-model:value="editableText" class="media-result-editor" :rows="16" :aria-label="t('提取文字，可编辑')" :placeholder="t('没有识别到讲话内容')" />
          <div class="media-result-actions">
            <a-button v-if="active(selectedTask)" :loading="cancelling" @click="cancelTask">{{ t('停止提取') }}</a-button>
            <template v-else><a-button :disabled="!editableText" @click="copyText">{{ t('复制文字') }}</a-button><a-button type="primary" :disabled="!editableText" @click="downloadText">{{ t('下载文字文件') }}</a-button></template>
          </div>
          <small v-if="active(selectedTask)" class="media-hint">{{ t('每识别出一段讲话，文字就会逐步显示。较长文件需要更多时间。') }}</small>
        </template>
        <div v-else class="media-result-empty"><FileTextOutlined /><h3>{{ loadingRecord ? t('正在读取记录…') : t('文字会显示在这里') }}</h3><p>{{ t('选择文件 → 开始提取 → 复制或下载') }}</p><small>{{ t('返回首页也能继续提取，记录会为你保留。') }}</small></div>
      </section>
    </div>
  </section>
</template>

<style scoped>
.media-page { width: min(1200px, calc(100% - 48px)); margin: 24px auto 48px; }
.media-heading { display: flex; justify-content: space-between; align-items: center; gap: 20px; margin: 26px 0 32px; }
.media-heading h1 { margin: 12px 0; font-size: clamp(30px, 4vw, 44px); letter-spacing: -.035em; }
.media-heading p { margin: 0; color: var(--muted); line-height: 1.8; }
.media-privacy { display: flex; gap: 8px; flex-shrink: 0; padding: 10px 14px; border-radius: 30px; color: var(--success); background: rgba(94,230,168,.07); font-size: 13px; }
.media-layout { display: grid; grid-template-columns: minmax(0, .9fr) minmax(0, 1.2fr); gap: 24px; margin-top: 20px; align-items: start; }
.media-left { display: grid; gap: 20px; min-width: 0; }
.media-panel { border: 1px solid var(--border); border-radius: 22px; padding: 26px; background: rgba(18,21,35,.85); min-width: 0; }
.media-panel-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 22px; }
.media-panel-heading h2 { display: flex; align-items: center; gap: 10px; font-size: 18px; margin: 0; }
.step-dot { display: grid; place-items: center; width: 28px; height: 28px; background: rgba(var(--tint),.16); color: var(--success); border-radius: 9px; font-size: 14px; }
.environment-pill { font-size: 12px; color: var(--warning); }
.environment-pill.ready { color: var(--success); }
.media-dropzone { display: flex; flex-direction: column; align-items: center; gap: 12px; width: 100%; padding: 30px 18px; border: 1px dashed #646080; border-radius: 16px; background: rgba(var(--tint),.05); color: var(--text); cursor: pointer; text-align: center; }
.media-dropzone:hover, .media-dropzone.dragging { border-color: #65dec0; background: rgba(var(--tint),.12); }
.media-dropzone:disabled { cursor: default; opacity: .65; }
.media-dropzone > .anticon { font-size: 34px; color: var(--success); }
.media-dropzone strong { max-width: 100%; overflow-wrap: anywhere; font-size: 15px; }
.media-dropzone span, .media-dropzone small { color: var(--muted); font-size: 12px; }
.media-options { display: grid; gap: 20px; margin: 26px 0; }
.media-options > div { display: grid; gap: 9px; }
.media-options label { font-weight: 600; font-size: 14px; }
.media-options .ant-select { width: 100%; }
.media-options small, .media-hint, .media-panel-heading small { color: var(--muted); font-size: 12px; line-height: 1.8; }
.media-start { width: 100%; }
.media-hint { margin: 12px 0; }
.environment { display:grid; gap:10px; overflow-wrap:anywhere }
.environment .media-panel-heading,.environment p { margin:0 }
.environment small,.environment code { font-size:12px; color:var(--muted); line-height:1.75 }
.environment-actions { display:flex; flex-wrap:wrap; gap:10px; margin-top:4px }
.media-records { max-height: 460px; overflow: auto; }
.media-record { display: flex; width: 100%; align-items: center; gap: 12px; padding: 14px 10px; margin: 6px 0; color: var(--text); border: 1px solid transparent; border-radius: 12px; background: transparent; text-align: left; cursor: pointer; }
.media-record:hover { background: rgba(255,255,255,.04); }
.media-record.selected { border-color: rgba(var(--tint),.4); background: rgba(var(--tint),.08); }
.media-record > .anticon { font-size: 20px; color: var(--success); }
.media-record > span:nth-child(2) { display: grid; flex: 1; min-width: 0; gap: 5px; }
.media-record strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.media-record small { color: var(--muted); font-size: 11px; }
.record-state { color: var(--muted); font-size: 12px; flex-shrink: 0; }
.record-state.done { color: var(--success); }
.record-state.recognizing, .record-state.preparing, .record-state.uploading { color: var(--success); }
.record-state.error { color: var(--danger); }
.media-result { min-height: 620px; }
.result-filename { font-size: 15px; overflow-wrap: anywhere; margin: 0; }
.media-live-text { min-height: 380px; max-height: 650px; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; padding: 20px; line-height: 2; background: var(--inset); border: 1px solid var(--border); border-radius: 12px; margin: 18px 0; }
.media-placeholder { color: var(--muted); font-size: 13px; }
.typing-cursor { color: var(--success); animation: blink 1s step-end infinite; }
@keyframes blink { 50% { opacity: 0; } }
.media-result-editor { margin-top: 16px; line-height: 1.9; }
.media-result-actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 20px; }
.media-result-empty { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 10px; min-height: 450px; color: var(--muted); text-align: center; }
.media-result-empty > .anticon { font-size: 44px; color: var(--muted); margin-bottom: 8px; }
.media-result-empty h3 { font-size: 17px; color: var(--text); margin: 0; }
.media-result-empty p, .media-result-empty small { line-height: 1.8; font-size: 12px; }
.media-empty { color: var(--muted); font-size: 13px; }
@media (prefers-reduced-motion: reduce) { .typing-cursor { animation: none; } }
@media (max-width: 900px) { .media-layout { grid-template-columns: 1fr; } .media-heading { flex-wrap: wrap; } .media-result { min-height: 420px; } }
@media (max-width: 600px) { .media-page { width: calc(100% - 28px); } .media-panel { padding: 20px; } .media-record { flex-wrap: wrap; } }
</style>