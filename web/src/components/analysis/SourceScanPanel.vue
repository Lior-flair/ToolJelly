<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { CheckCircleFilled, CloudUploadOutlined, CodeOutlined, LoadingOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'

type Scan = { id: number; status: string; fileCount: number; pageCount: number; endpointCount: number; usageCount: number; warningCount: number; createdAt: string }
type UnresolvedRoute = { id: number; externalId: string; path: string; name: string; componentKey: string }
type UnresolvedPage = { id: number; path: string }
type Event = { type: string; stage: string; status: string; message?: string; current?: number; total?: number; path?: string }
const props = defineProps<{ projectId: number }>()
const files = ref<File[]>([])
const fileInput = ref<HTMLInputElement>()
const folderInput = ref<HTMLInputElement>()
const busy = ref(false)
const uploadPercent = ref(0)
const events = ref<Event[]>([])
const scans = ref<Scan[]>([])
const unresolvedRoutes = ref<UnresolvedRoute[]>([])
const unresolvedPages = ref<UnresolvedPage[]>([])
const selectedRouteId = ref<number>()
const selectedPageId = ref<number>()
const unionRouteCount = ref(0)

function artifactPath(file: File) {
  const value = file.webkitRelativePath || file.name
  const parts = value.split('/')
  return parts.length > 1 ? parts.slice(1).join('/') : parts[0]
}
function selectFiles(event: globalThis.Event) { files.value = Array.from((event.target as HTMLInputElement).files || []) }
async function loadScans() {
  const [scanResponse, unresolvedResponse, unionResponse] = await Promise.all([
    api.get(`/analysis/projects/${props.projectId}/scans`), api.get(`/analysis/projects/${props.projectId}/unresolved`), api.get(`/analysis/projects/${props.projectId}/routes/union`),
  ])
  scans.value = scanResponse.data; unresolvedRoutes.value = unresolvedResponse.data.routes || []; unresolvedPages.value = unresolvedResponse.data.pages || []; unionRouteCount.value = unionResponse.data.length
}

async function createManualMapping() {
  const route = unresolvedRoutes.value.find(item => item.id === selectedRouteId.value)
  const page = unresolvedPages.value.find(item => item.id === selectedPageId.value)
  if (!route || !page) { message.warning('请选择一个待关联路由和页面'); return }
  await api.post(`/analysis/projects/${props.projectId}/page-route-mappings`, { pageKey: page.path, routeExternalId: route.externalId, routePath: route.path })
  selectedRouteId.value = undefined; selectedPageId.value = undefined; await loadScans(); message.success('人工映射已保存，后续扫描不会覆盖')
}

function consume(text: string, state: { offset: number }, final = false) {
  const lines = text.slice(state.offset).split('\n')
  if (!final) lines.pop()
  state.offset += lines.reduce((sum, line) => sum + line.length + 1, 0)
  for (const line of lines) if (line.trim()) events.value.push(JSON.parse(line))
}

async function runScan() {
  if (!files.value.length) { message.warning('请选择源码 ZIP 或项目文件夹'); return }
  busy.value = true; uploadPercent.value = 0; events.value = []
  let uploadId = ''
  try {
    uploadId = (await api.post(`/analysis/projects/${props.projectId}/scans/uploads`)).data.uploadId
    const total = Math.max(1, files.value.reduce((sum, file) => sum + file.size, 0)); let completed = 0
    for (const file of files.value) {
      const body = new FormData(); body.append('path', artifactPath(file)); body.append('file', file)
      await api.post(`/analysis/projects/${props.projectId}/scans/uploads/${uploadId}/files`, body, { timeout: 10 * 60_000, onUploadProgress: progress => { uploadPercent.value = Math.round((completed + Math.min(file.size, progress.loaded)) * 100 / total) } })
      completed += file.size
    }
    uploadPercent.value = 100
    const stream = { offset: 0 }
    const response = await api.post(`/analysis/projects/${props.projectId}/scans`, { uploadId }, { timeout: 30 * 60_000, responseType: 'text', transformResponse: [value => value], onDownloadProgress: progress => {
      const xhr = progress.event?.currentTarget as XMLHttpRequest | undefined
      if (xhr?.responseText) consume(xhr.responseText, stream)
    } })
    consume(String(response.data || ''), stream, true)
    if (events.value.some(event => event.status === 'error')) throw new Error(events.value.find(event => event.status === 'error')?.message || '源码扫描失败')
    files.value = []; await loadScans(); message.success('源码扫描完成，临时源码已删除')
  } catch (error) {
    if (uploadId) { try { await api.delete(`/analysis/projects/${props.projectId}/scans/uploads/${uploadId}`) } catch {} }
    message.error(messageOf(error))
  } finally { busy.value = false }
}

watch(() => props.projectId, () => { files.value = []; events.value = []; loadScans().catch(() => {}) })
onMounted(() => loadScans().catch(error => message.error(messageOf(error))))
</script>

<template>
  <details class="source-scan-panel">
    <summary><span><CodeOutlined /><span><strong>源码静态扫描</strong><small>上传后只读解析 API、页面、依赖、本地路由和注释，任务结束自动删除源码</small></span></span><span v-if="scans[0]"><CheckCircleFilled />最近发现 {{ scans[0].endpointCount }} 个接口</span></summary>
    <div class="source-scan-body">
      <div class="source-scan-picker"><CloudUploadOutlined /><span><strong>{{ files.length ? `已选择 ${files.length} 个文件` : '选择源码 ZIP 或完整项目文件夹' }}</strong><small>不会执行 npm install、构建脚本或项目插件，最大 500 MB</small></span><a-button @click="fileInput?.click()">选择 ZIP</a-button><a-button @click="folderInput?.click()">选择文件夹</a-button><input ref="fileInput" hidden type="file" accept=".zip" @change="selectFiles" /><input ref="folderInput" hidden type="file" webkitdirectory multiple @change="selectFiles" /></div>
      <a-progress v-if="busy" :percent="uploadPercent" :show-info="uploadPercent < 100" />
      <div v-if="events.length" class="scan-events"><p v-for="(event, index) in events.slice(-8)" :key="index" :class="event.status"><LoadingOutlined v-if="event.status === 'running'" spin /><CheckCircleFilled v-else-if="event.status === 'done'" /><span>{{ event.message || `${event.current || 0}/${event.total || 0} ${event.path || ''}` }}</span></p></div>
      <div class="source-scan-actions"><span>{{ files.length ? '扫描结果只保存关系、哈希、路径、行号和受限表达式' : '请选择待分析项目' }}</span><a-button type="primary" :loading="busy" :disabled="!files.length" @click="runScan">上传并开始扫描</a-button></div>
      <div v-if="scans.length" class="scan-history"><article v-for="scan in scans.slice(0, 5)" :key="scan.id"><span :class="scan.status">{{ scan.status === 'complete' ? '完成' : scan.status }}</span><strong>{{ scan.fileCount }} 文件 · {{ scan.pageCount }} 页面 · {{ scan.endpointCount }} 接口 · {{ scan.usageCount }} 调用</strong><small>{{ new Date(scan.createdAt).toLocaleString() }} · {{ scan.warningCount }} 警告</small></article></div>
      <section v-if="unresolvedRoutes.length || unresolvedPages.length" class="manual-route-mapping"><header><div><strong>待关联页面与路由</strong><small>{{ unresolvedRoutes.length }} 条路由、{{ unresolvedPages.length }} 个页面待确认 · 多角色并集 {{ unionRouteCount }} 条</small></div></header><div><a-select v-model:value="selectedRouteId" show-search placeholder="选择远程路由" :options="unresolvedRoutes.map(route => ({ value: route.id, label: `${route.name || '未命名'} · ${route.path}` }))" /><a-select v-model:value="selectedPageId" show-search placeholder="选择源码页面" :options="unresolvedPages.map(page => ({ value: page.id, label: page.path }))" /><a-button type="primary" @click="createManualMapping">建立人工映射</a-button></div><p>人工映射使用独立来源标记，重新扫描或自动匹配时会保留。</p></section>
    </div>
  </details>
</template>
