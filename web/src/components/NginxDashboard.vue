<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api, messageOf } from '../api'
import type { NginxBlock, NginxConfigFile, Server } from '../types'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ server: Server; adminValid: boolean }>()
const { t } = useI18n()
const emit = defineEmits<{ deploy: []; activity: [text: string, tone?: 'ok' | 'error' | 'info'] }>()
const blocks = ref<NginxBlock[]>([])
const files = ref<NginxConfigFile[]>([])
const loading = ref(false)
const activeTab = ref('services')
const code = ref<NginxBlock>()
const editing = ref<NginxBlock>()
const newRoot = ref('')
const editingTitle = ref<NginxBlock>()
const newTitle = ref('')
const selectedFile = ref<NginxConfigFile>()
const draft = ref('')
const feedback = ref<{ testOutput: string; reloadOutput: string }>()
const checkToken = ref('')
const checking = ref(false)
const reloading = ref(false)
const tokenExpiresAt = ref(0)
const now = ref(Date.now())
const timer = window.setInterval(() => now.value = Date.now(), 1000)
const tokenCountdown = computed(() => {
  const seconds = Math.max(0, Math.ceil((tokenExpiresAt.value - now.value) / 1000))
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
})
const canReload = computed(() => !!checkToken.value && tokenExpiresAt.value > now.value)
function preview(block: NginxBlock) {
  window.open(`http://${props.server.ip}:${block.listenPort}`, '_blank', 'noopener,noreferrer')
}

async function load() {
  loading.value = true
  try {
    const blockResponse = await api.get(`/servers/${props.server.id}/nginx`)
    blocks.value = blockResponse.data
    if (props.adminValid) await loadFiles()
  }
  catch (e) { ElMessage.error(messageOf(e)) } finally { loading.value = false }
}
async function loadFiles() {
  const fileResponse = await api.get(`/servers/${props.server.id}/nginx/files`)
  files.value = fileResponse.data
  if (selectedFile.value) selectFile(files.value.find(file => file.path === selectedFile.value?.path) || files.value[0])
}
function edit(block: NginxBlock) { editing.value = block; newRoot.value = block.rootPath }
function editTitle(block: NginxBlock) { editingTitle.value = block; newTitle.value = block.projectTitle || '' }
async function saveTitle() {
  if (!editingTitle.value?.titlePath) return
  try {
    await api.put(`/servers/${props.server.id}/nginx/title`, {
      file: editingTitle.value.file,
      index: editingTitle.value.index,
      titlePath: editingTitle.value.titlePath,
      oldTitle: editingTitle.value.projectTitle || '',
      newTitle: newTitle.value,
    })
    ElMessage.success(t('nginx.titleUpdated'))
    emit('activity', `${t('nginx.titleUpdated')}: ${newTitle.value}`)
    editingTitle.value = undefined
    await load()
  } catch (e) { ElMessage.error(messageOf(e)) }
}
async function saveRoot() {
  if (!editing.value) return
  try {
    const { data } = await api.put(`/servers/${props.server.id}/nginx/root`, { file: editing.value.file, index: editing.value.index, oldRoot: editing.value.rootPath, newRoot: newRoot.value })
    ElMessage.success(t('nginx.updated'))
    emit('activity', `${t('nginx.updated')}: ${newRoot.value}`, 'info')
    checkToken.value = ''
    editing.value = undefined
    await load()
  } catch (e) { ElMessage.error(messageOf(e)) }
}
function selectFile(file?: NginxConfigFile) {
  selectedFile.value = file
  draft.value = file?.content || ''
}
function resetFile() {
  draft.value = selectedFile.value?.content || ''
}
async function saveFile() {
  if (!selectedFile.value) return
  try {
    const { data } = await api.put(`/servers/${props.server.id}/nginx/files`, { path: selectedFile.value.path, content: draft.value })
    checkToken.value = ''
    ElMessage.success(t('nginx.fileSaved'))
    await load()
  } catch (error: any) {
    if (error?.response?.data?.testOutput) feedback.value = error.response.data
    ElMessage.error(messageOf(error))
  }
}
async function checkConfig() {
  checking.value = true
  checkToken.value = ''
  try {
    const { data } = await api.post(`/servers/${props.server.id}/nginx/check`)
    feedback.value = { testOutput: data.output, reloadOutput: '' }
    if (data.success) {
      checkToken.value = data.token
      tokenExpiresAt.value = Date.now() + 5 * 60_000
      ElMessage.success(t('nginx.checkPassed'))
      emit('activity', `${t('nginx.checkPassed')}: ${data.output || 'configuration is valid'}`)
    } else {
      ElMessage.error(t('nginx.checkFailed'))
    }
  } catch (error) { ElMessage.error(messageOf(error)) }
  finally { checking.value = false }
}
async function reloadConfig() {
  if (!canReload.value) return
  reloading.value = true
  try {
    const { data } = await api.post(`/servers/${props.server.id}/nginx/reload`, { token: checkToken.value })
    feedback.value = { testOutput: feedback.value?.testOutput || '', reloadOutput: data.output || t('nginx.reloadComplete') }
    checkToken.value = ''
    ElMessage.success(t('nginx.reloadComplete'))
    emit('activity', t('nginx.reloadComplete'))
    await load()
  } catch (error: any) {
    checkToken.value = ''
    ElMessage.error(messageOf(error))
  } finally { reloading.value = false }
}
onMounted(load)
onUnmounted(() => window.clearInterval(timer))
watch(() => props.adminValid, async valid => {
  if (!valid) {
    if (activeTab.value === 'files') activeTab.value = 'services'
    files.value = []
    selectedFile.value = undefined
    return
  }
  try { await loadFiles() } catch (e) { ElMessage.error(messageOf(e)) }
})
</script>

<template>
  <section>
    <div class="page-title editorial-title">
      <div><h1>{{ $t('nginx.title') }}</h1><p>{{ $t('nginx.subtitle', { ip: server.ip }) }}</p></div>
      <el-button type="primary" @click="emit('deploy')">{{ $t('nginx.newService') }}</el-button>
    </div>
    <section class="safety-check">
      <div><h3>ⓘ {{ $t('nginx.safetyTitle') }}</h3><p>{{ $t('nginx.safetyDescription') }}</p></div>
      <div class="safety-actions">
        <el-button :loading="checking" @click="checkConfig">▷ {{ $t('nginx.checkStep') }}</el-button>
        <el-button type="success" :disabled="!canReload" :loading="reloading" @click="reloadConfig">↻ {{ $t('nginx.reloadStep') }}</el-button>
      </div>
      <div v-if="feedback?.testOutput && canReload" class="safety-output">
        <header><span>{{ $t('nginx.feedbackConsole') }}</span><strong>◷ {{ $t('nginx.tokenCountdown', { time: tokenCountdown }) }}</strong></header>
        <pre>[{{ server.username }}@{{ server.ip }} ~]# nginx -t
{{ feedback.testOutput }}</pre>
      </div>
    </section>
    <el-tabs v-model="activeTab" class="nginx-tabs">
      <el-tab-pane :label="$t('nginx.serviceList')" name="services">
    <div class="nginx-service-table" v-loading="loading">
      <header><strong>{{ $t('nginx.listTitle', { count: blocks.length }) }}</strong><span>{{ $t('nginx.sortedByPort') }}</span></header>
      <div class="nginx-columns"><span>{{ $t('nginx.projectTitle') }}</span><span>{{ $t('nginx.port') }}</span><span>{{ $t('nginx.root') }}</span><span>{{ $t('nginx.proxy') }}</span><span>{{ $t('common.actions') }}</span></div>
      <article v-for="row in [...blocks].sort((a,b) => a.listenPort-b.listenPort)" :key="`${row.file}-${row.index}`">
        <div class="nginx-title-cell"><strong :class="{ muted: row.htmlProject && !row.projectTitle }">{{ row.htmlProject ? (row.projectTitle || $t('nginx.untitledProject')) : $t('nginx.genericService') }}</strong><button v-if="row.titlePath" @click="editTitle(row)">✎</button></div>
        <code>:{{ row.listenPort }}</code>
        <div class="nginx-root-cell"><code>{{ row.rootPath || '—' }}</code><button @click="edit(row)">✎</button></div>
        <span :class="{ 'proxy-enabled': row.hasProxy }">{{ row.hasProxy ? $t('nginx.proxyConfigured') : $t('nginx.directStatic') }}</span>
        <div class="nginx-row-actions"><el-button @click="code = row">&lt;&gt; {{ $t('nginx.config') }}</el-button><el-button type="primary" @click="preview(row)">{{ $t('nginx.preview') }} ↗</el-button></div>
      </article>
      <div v-if="!blocks.length && !loading" class="empty-state">{{ $t('nginx.empty') }}</div>
    </div>
      </el-tab-pane>
      <el-tab-pane v-if="adminValid" :label="$t('nginx.sourceFiles')" name="files">
        <div class="source-browser" v-loading="loading">
          <aside class="file-tree">
            <button v-for="file in files" :key="file.path" :class="{ active: selectedFile?.path === file.path }" @click="selectFile(file)">
              <span>{{ file.path.split('/').pop() }}</span><small>{{ file.path }}</small>
            </button>
          </aside>
          <div class="file-editor">
            <div class="editor-toolbar">
              <code>{{ selectedFile?.path || $t('nginx.selectFile') }}</code>
              <div class="actions"><el-button :disabled="!selectedFile" @click="resetFile">{{ $t('nginx.reset') }}</el-button><el-button type="primary" :disabled="!selectedFile || draft === selectedFile.content" @click="saveFile">{{ $t('nginx.save') }}</el-button></div>
            </div>
            <el-input v-model="draft" type="textarea" :rows="25" resize="none" :disabled="!selectedFile" />
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>
    <el-dialog :model-value="!!code" :title="$t('nginx.config')" width="720px" @close="code = undefined"><pre class="config-code">{{ code?.raw }}</pre></el-dialog>
    <el-dialog :model-value="!!editing" :title="$t('nginx.editTitle')" width="480px" @close="editing = undefined">
      <el-alert type="warning" :closable="false" :title="$t('nginx.editWarning')" />
      <el-form label-position="top"><el-form-item :label="$t('nginx.root')"><el-input v-model="newRoot" /></el-form-item></el-form>
      <template #footer><el-button @click="editing = undefined">{{ $t('common.cancel') }}</el-button><el-button type="primary" @click="saveRoot">{{ $t('nginx.validateSave') }}</el-button></template>
    </el-dialog>
    <el-dialog :model-value="!!editingTitle" :title="$t('nginx.editProjectTitle')" width="480px" @close="editingTitle = undefined">
      <el-form label-position="top">
        <el-form-item :label="$t('nginx.projectTitle')"><el-input v-model="newTitle" maxlength="512" show-word-limit /></el-form-item>
        <small class="muted">{{ editingTitle?.titlePath }}</small>
      </el-form>
      <template #footer><el-button @click="editingTitle = undefined">{{ $t('common.cancel') }}</el-button><el-button type="primary" @click="saveTitle">{{ $t('common.save') }}</el-button></template>
    </el-dialog>
  </section>
</template>
