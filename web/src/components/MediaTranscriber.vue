<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import { api, messageOf } from '../api'

defineEmits<{ back: [] }>()
const file = ref<File>()
const language = ref('auto')
const model = ref('base')
const text = ref('')
const resultName = ref('')
const busy = ref(false)
const checking = ref(false)
const ready = ref(false)
const missing = ref<string[]>([])
const error = ref('')
const progress = ref(0)
let controller: AbortController | undefined

async function checkEnvironment() {
  checking.value = true
  try {
    const { data } = await api.get('/media/status')
    ready.value = data.ready
    missing.value = data.missing
    error.value = ''
  } catch (e) { error.value = messageOf(e) }
  finally { checking.value = false }
}

function selectFile(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0]
  text.value = ''
  resultName.value = ''
  error.value = ''
}

async function transcribe() {
  if (!file.value) return
  if (file.value.size === 0 || file.value.size > 500 * 1024 * 1024) {
    message.error('文件须非空且不超过 500 MB')
    return
  }
  busy.value = true
  text.value = ''
  error.value = ''
  progress.value = 0
  controller = new AbortController()
  const form = new FormData()
  form.append('file', file.value)
  form.append('language', language.value)
  form.append('model', model.value)
  try {
    const { data } = await api.post('/media/transcribe', form, {
      timeout: 2 * 60 * 60 * 1000 + 60_000,
      signal: controller.signal,
      onUploadProgress: (event) => {
        if (event.total) progress.value = Math.round(event.loaded * 100 / event.total)
      },
    })
    text.value = data.text
    resultName.value = data.filename
    if (!data.text) message.info('未识别到讲话内容')
    else message.success('文字提取完成')
  } catch (e) {
    error.value = controller.signal.aborted ? '转写已取消' : messageOf(e)
  } finally { busy.value = false; controller = undefined }
}

async function copyText() {
  try { await navigator.clipboard.writeText(text.value); message.success('已复制文字') }
  catch { message.error('复制失败，请选中文字手动复制') }
}

function downloadText() {
  const url = URL.createObjectURL(new Blob(['\uFEFF' + text.value], { type: 'text/plain;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = resultName.value.replace(/\.[^.]+$/, '') + '.txt'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

onMounted(checkEnvironment)
</script>

<template>
  <section class="media-workspace glass-panel" aria-labelledby="media-title">
    <a-button :disabled="busy" @click="$emit('back')">← 返回首页</a-button>
    <h1 id="media-title">音视频转文字</h1>
    <p>提取音频或视频中的讲话内容，支持 MP3、MP4、WAV、M4A、FLAC、MKV 等格式，最大 500 MB。</p>
    <p>本地识别，无需连接服务器。首次使用模型需要联网下载；长音视频和较大的模型耗时较长。</p>
    <a-alert v-if="!ready && !checking" type="warning" show-icon>
      <template #message>转写环境尚未就绪{{ missing.length ? `：缺少 ${missing.join('、')}` : '' }}</template>
      <template #description>
        安装 Python 后运行 <code>pip install -U openai-whisper</code>，并安装 FFmpeg。
        确认 whisper 和 ffmpeg 已加入 PATH，然后重启应用。
      </template>
    </a-alert>
    <div class="media-status">
      <span role="status">{{ checking ? '正在检查环境…' : ready ? '本地转写环境已就绪' : '需要安装转写依赖' }}</span>
      <a-button :loading="checking" :disabled="busy" @click="checkEnvironment">重新检查</a-button>
    </div>
    <div class="media-fields">
      <label for="media-file">音视频文件</label>
      <input id="media-file" type="file" accept=".mp3,.mp4,.wav,.m4a,.aac,.flac,.ogg,.opus,.wma,.mkv,.mov,.avi,.webm,.mpeg,.mpg,.m4v,.wmv,.3gp,.aiff,.aif" :disabled="busy" @change="selectFile" />
      <span v-if="file">{{ file.name }} · {{ (file.size / 1024 / 1024).toFixed(1) }} MB</span>
      <label for="media-language">讲话语言</label>
      <a-select id="media-language" v-model:value="language" :disabled="busy" :options="[
        { value: 'auto', label: '自动识别' }, { value: 'zh', label: '中文' },
        { value: 'en', label: '英语' }, { value: 'ja', label: '日语' }, { value: 'ko', label: '韩语' },
      ]" />
      <label for="media-model">识别模型</label>
      <a-select id="media-model" v-model:value="model" :disabled="busy" :options="[
        { value: 'tiny', label: 'Tiny · 更快' }, { value: 'base', label: 'Base · 默认' },
        { value: 'small', label: 'Small · 更准确' }, { value: 'medium', label: 'Medium · 更准确，耗时更长' },
      ]" />
    </div>
    <div class="media-actions">
      <a-button type="primary" :loading="busy" :disabled="!file || !ready || checking" @click="transcribe">开始提取文字</a-button>
      <a-button v-if="busy" @click="controller?.abort()">取消转写</a-button>
    </div>
    <p v-if="busy" role="status">{{ progress < 100 ? `正在上传 ${progress}%` : '正在识别讲话内容，请稍候…（首次使用可能正在下载模型）' }}</p>
    <a-alert v-if="error" type="error" :message="error" show-icon />
    <template v-if="resultName">
      <h2>提取结果</h2>
      <p>{{ resultName }}</p>
      <a-textarea v-model:value="text" :rows="14" aria-label="提取的文字，可编辑" placeholder="未识别到讲话内容" />
      <div class="media-actions">
        <a-button :disabled="!text" @click="copyText">复制文字</a-button>
        <a-button :disabled="!text" @click="downloadText">下载 TXT</a-button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.media-workspace { max-width: 960px; margin: 32px auto; padding: 32px; }
.media-workspace p { color: #b7bacb; line-height: 1.7; }
.media-status, .media-actions { display: flex; align-items: center; gap: 16px; margin: 20px 0; flex-wrap: wrap; }
.media-fields { display: grid; gap: 12px; max-width: 620px; margin: 24px 0; }
.media-fields label { font-weight: 600; }
.media-fields input { max-width: 100%; padding: 12px; border: 1px solid #454459; border-radius: 10px; }
@media (max-width: 600px) { .media-workspace { padding: 20px; margin: 16px 0; } }
</style>
