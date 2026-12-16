<script setup lang="ts">
import { serverText } from '../../serverText'
import { t } from '../../i18n'
import { ref, shallowRef } from 'vue'
import { message } from 'ant-design-vue'
import { api, messageOf } from '../../api'


type Event = { type: string; stage: string; status: string; message?: string; current?: number; total?: number; path?: string }
const props = defineProps<{ projectId: number; saved: boolean }>()
const archive = shallowRef<File>()
const emit = defineEmits<{ completed: []; busy: [value: boolean] }>()
const local = ref(false)
const fileInput = ref<HTMLInputElement>()
const busy = ref(false)
const uploadPercent = ref(0)
const events = ref<Event[]>([])
function selectZip(event: globalThis.Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!/\.zip$/i.test(file.name) || file.size > 500 * 1024 ** 2) {
    message.warning(t('请选择不超过 500 MB 的 ZIP 文件'))
    return
  }
  archive.value = file
  void runScan()
}

function consume(text: string, state: { offset: number }, final = false) {
  const lines = text.slice(state.offset).split('\n')
  if (!final) lines.pop()
  state.offset += lines.reduce((sum, line) => sum + line.length + 1, 0)
  for (const line of lines) if (line.trim()) events.value.push(JSON.parse(line))
}

async function runScan(directory = false, saved = false) {
  if (busy.value) return
  const file = archive.value
  if (!directory && !file) return
  local.value = directory && !saved
  emit('busy', true)
  busy.value = true; uploadPercent.value = 0; events.value = []
  let uploadId = ''
  try {
    if (!directory && file) {
      uploadId = (await api.post(`/analysis/projects/${props.projectId}/scans/uploads`)).data.uploadId
      const body = new FormData()
      body.append('path', file.name)
      body.append('file', file)
      await api.post(`/analysis/projects/${props.projectId}/scans/uploads/${uploadId}/files`, body, {
        timeout: 10 * 60_000,
        onUploadProgress: progress => { uploadPercent.value = Math.floor((progress.progress || 0) * 100) },
      })
      uploadPercent.value = 100
    }
    const stream = { offset: 0 }
    const response = await api.post(`/analysis/projects/${props.projectId}/scans`, directory ? { local: true, saved } : { uploadId }, { timeout: 30 * 60_000, responseType: 'text', transformResponse: [value => value], onDownloadProgress: progress => {
      const xhr = progress.event?.currentTarget as XMLHttpRequest | undefined
      if (xhr?.responseText) consume(xhr.responseText, stream)
    } })
    if (response.status === 204) return
    // Once the scan stream starts the backend owns cleanup, including failed scans.
    uploadId = ''
    consume(String(response.data || ''), stream, true)
    const failure = events.value.find(event => event.status === 'error')
    if (failure) {
      if (failure.message === 'zip: not a valid zip file') throw new Error(t('无法读取 ZIP，请检查文件是否损坏后重试。'))
      throw new Error(failure.message || t('源码扫描失败'))
    }
    if (!events.value.some(event => event.stage === 'complete' && event.status === 'done')) throw new Error(t('扫描中断，请重试'))
    archive.value = undefined; emit('completed'); message.success(t('源码扫描完成'))
  } catch (error) {
    if (uploadId) { try { await api.delete(`/analysis/projects/${props.projectId}/scans/uploads/${uploadId}`) } catch {} }
    message.error(messageOf(error))
  } finally { busy.value = false; emit('busy', false) }
}

</script>


<template>
  <div class="picker">
    <span v-if="busy" role="status">{{ serverText(events.at(-1)?.message) || (local ? t('请选择本机目录…') : saved && !archive ? t('扫描当前项目') : uploadPercent + '%') }}</span>
    <a-button :disabled="busy" @click="fileInput?.click()">{{ t('选择 ZIP') }}</a-button>
    <a-button v-if="saved" type="primary" :loading="busy" @click="runScan(true,true)">{{ t('扫描当前项目') }}</a-button>
    <a-button :disabled="busy" @click="runScan(true)">{{ t('选择目录并扫描') }}</a-button>
    <input ref="fileInput" hidden type="file" accept=".zip" @change="selectZip" />
  </div>
</template>
<style scoped>
.picker { display:flex; flex-wrap:wrap; align-items:center; gap:10px; justify-content:flex-end }
</style>
