<script setup lang="ts">
import { serverText } from '../../serverText'
import { t, locale } from '../../i18n'
import { onMounted, ref, shallowRef } from 'vue'
import { message } from 'ant-design-vue'
import { CheckCircleFilled, FolderOpenOutlined, CodeOutlined, LoadingOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'


type Scan = { id: number; status: string; fileCount: number; pageCount: number; endpointCount: number; usageCount: number; warningCount: number; createdAt: string }
type UnresolvedRoute = { id: number; externalId: string; path: string; name: string; componentKey: string }
type UnresolvedPage = { id: number; path: string }
type Event = { type: string; stage: string; status: string; message?: string; current?: number; total?: number; path?: string }
const props = defineProps<{ projectId: number }>()
const archive = shallowRef<File>()
const emit = defineEmits<{ completed: [] }>()
const local = ref(false)
const fileInput = ref<HTMLInputElement>()
const busy = ref(false)
defineExpose({ runScan, busy, archive })
const uploadPercent = ref(0)
const events = ref<Event[]>([])
const scans = ref<Scan[]>([])
const unresolvedRoutes = ref<UnresolvedRoute[]>([])
const unresolvedPages = ref<UnresolvedPage[]>([])
const selectedRouteId = ref<number>()
const selectedPageId = ref<number>()
const unionRouteCount = ref(0)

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
}
async function loadScans() {
  const [scanResponse, unresolvedResponse, unionResponse] = await Promise.all([
    api.get(`/analysis/projects/${props.projectId}/scans`), api.get(`/analysis/projects/${props.projectId}/unresolved`), api.get(`/analysis/projects/${props.projectId}/routes/union`),
  ])
  scans.value = scanResponse.data; unresolvedRoutes.value = unresolvedResponse.data.routes || []; unresolvedPages.value = unresolvedResponse.data.pages || []; unionRouteCount.value = unionResponse.data.length
}

async function createManualMapping() {
  const route = unresolvedRoutes.value.find(item => item.id === selectedRouteId.value)
  const page = unresolvedPages.value.find(item => item.id === selectedPageId.value)
  if (!route || !page) { message.warning(t('请选择一个待关联路由和页面')); return }
  await api.post(`/analysis/projects/${props.projectId}/page-route-mappings`, { pageKey: page.path, routeExternalId: route.externalId, routePath: route.path })
  selectedRouteId.value = undefined; selectedPageId.value = undefined; await loadScans(); message.success(t('人工映射已保存，后续扫描不会覆盖'))
}

function consume(text: string, state: { offset: number }, final = false) {
  const lines = text.slice(state.offset).split('\n')
  if (!final) lines.pop()
  state.offset += lines.reduce((sum, line) => sum + line.length + 1, 0)
  for (const line of lines) if (line.trim()) events.value.push(JSON.parse(line))
}

async function runScan(directory = false) {
  if (busy.value) return
  const file = archive.value
  if (!directory && !file) return
  local.value = directory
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
    const response = await api.post(`/analysis/projects/${props.projectId}/scans`, directory ? { local: true } : { uploadId }, { timeout: 30 * 60_000, responseType: 'text', transformResponse: [value => value], onDownloadProgress: progress => {
      const xhr = progress.event?.currentTarget as XMLHttpRequest | undefined
      if (xhr?.responseText) consume(xhr.responseText, stream)
    } })
    if (response.status === 204) return
    consume(String(response.data || ''), stream, true)
    if (events.value.some(event => event.status === 'error')) throw new Error(events.value.find(event => event.status === 'error')?.message || t('源码扫描失败'))
    if (!events.value.some(event => event.stage === 'complete' && event.status === 'done')) throw new Error(t('扫描中断，请重试'))
    archive.value = undefined; emit('completed'); await loadScans(); message.success(t('源码扫描完成'))
  } catch (error) {
    if (uploadId) { try { await api.delete(`/analysis/projects/${props.projectId}/scans/uploads/${uploadId}`) } catch {} }
    message.error(messageOf(error))
  } finally { busy.value = false }
}

onMounted(() => loadScans().catch(error => message.error(messageOf(error))))
</script>

<template>
  <details class="source-scan-panel">
    <summary><span><CodeOutlined /><span><strong>{{ t('源码静态扫描') }}</strong><small>{{ t('直接读取本机目录，解析 API、页面、依赖、本地路由和注释') }}</small></span></span><span v-if="scans[0]"><CheckCircleFilled />{{ t('最近发现') }} {{ scans[0].endpointCount }} {{ t('个接口') }}</span></summary>
    <div class="source-scan-body">
      <div class="source-scan-picker">
        <FolderOpenOutlined />
        <span><strong>{{ busy && local ? (events.length ? t('正在本地扫描…') : t('请选择本机目录…')) : archive?.name || t('选择项目目录，确认后立即扫描') }}</strong>
          <small>{{ t('目录只读，不上传、不复制源码，不执行项目脚本。ZIP 最大 500 MB。') }}</small></span>
        <a-button :disabled="busy" @click="fileInput?.click()">{{ t('选择 ZIP') }}</a-button>
        <a-button type="primary" :disabled="busy" @click="runScan(true)">{{ t('选择目录并扫描') }}</a-button>
        <input ref="fileInput" hidden type="file" accept=".zip" @change="selectZip" />
      </div>
      <a-progress v-if="busy && !local" :percent="uploadPercent" :show-info="uploadPercent < 100" />
      <div v-if="events.length" class="scan-events"><p v-for="(event, index) in events.slice(-8)" :key="index" :class="event.status"><LoadingOutlined v-if="event.status === 'running'" spin /><CheckCircleFilled v-else-if="event.status === 'done'" /><span>{{ serverText(event.message) || `${event.current || 0}/${event.total || 0} ${event.path || ''}` }}</span></p></div>
      <div v-if="archive && !(busy && local)" class="source-scan-actions"><span>{{ t('ZIP 将在临时目录解压，扫描后清理') }}</span><a-button type="primary" :loading="busy" @click="runScan()">{{ t('扫描 ZIP') }}</a-button></div>
      <div v-if="scans.length" class="scan-history"><article v-for="scan in scans.slice(0, 5)" :key="scan.id"><span :class="scan.status">{{ scan.status === 'complete' ? t('完成') : scan.status === 'error' ? t('失败') : t('运行中') }}</span><strong>{{ scan.fileCount }} {{ t('文件 ·') }} {{ scan.pageCount }} {{ t('页面 ·') }} {{ scan.endpointCount }} {{ t('接口 ·') }} {{ scan.usageCount }} {{ t('调用') }}</strong><small>{{ new Date(scan.createdAt).toLocaleString(locale) }} · {{ scan.warningCount }} {{ t('警告') }}</small></article></div>
      <section v-if="unresolvedRoutes.length || unresolvedPages.length" class="manual-route-mapping"><header><div><strong>{{ t('待关联页面与路由') }}</strong><small>{{ unresolvedRoutes.length }} {{ t('条路由、') }}{{ unresolvedPages.length }} {{ t('个页面待确认 · 多角色并集') }} {{ unionRouteCount }} {{ t('条') }}</small></div></header><div><a-select v-model:value="selectedRouteId" show-search :placeholder="t('选择远程路由')" :options="unresolvedRoutes.map(route => ({ value: route.id, label: `${route.name || t('未命名')} · ${route.path}` }))" /><a-select v-model:value="selectedPageId" show-search :placeholder="t('选择源码页面')" :options="unresolvedPages.map(page => ({ value: page.id, label: page.path }))" /><a-button type="primary" @click="createManualMapping">{{ t('建立人工映射') }}</a-button></div><p>{{ t('人工映射使用独立来源标记，重新扫描或自动匹配时会保留。') }}</p></section>
    </div>
  </details>
</template>
