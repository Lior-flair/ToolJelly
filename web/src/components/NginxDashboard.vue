<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api, messageOf } from '../api'
import type { NginxBlock, NginxConfigFile, Server } from '../types'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ server: Server; adminValid: boolean }>()
const { t } = useI18n()
defineEmits<{ deploy: [] }>()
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
const sortByPort = (a: NginxBlock, b: NginxBlock) => a.listenPort - b.listenPort
const sortByRoot = (a: NginxBlock, b: NginxBlock) => (a.rootPath || '').localeCompare(b.rootPath || '')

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
    editingTitle.value = undefined
    await load()
  } catch (e) { ElMessage.error(messageOf(e)) }
}
async function saveRoot() {
  if (!editing.value) return
  try {
    const { data } = await api.put(`/servers/${props.server.id}/nginx/root`, { file: editing.value.file, index: editing.value.index, oldRoot: editing.value.rootPath, newRoot: newRoot.value })
    ElMessage.success(t('nginx.updated'))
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
      ElMessage.success(t('nginx.checkPassed'))
    } else {
      ElMessage.error(t('nginx.checkFailed'))
    }
  } catch (error) { ElMessage.error(messageOf(error)) }
  finally { checking.value = false }
}
async function reloadConfig() {
  if (!checkToken.value) return
  reloading.value = true
  try {
    const { data } = await api.post(`/servers/${props.server.id}/nginx/reload`, { token: checkToken.value })
    feedback.value = { testOutput: feedback.value?.testOutput || '', reloadOutput: data.output || t('nginx.reloadComplete') }
    checkToken.value = ''
    ElMessage.success(t('nginx.reloadComplete'))
    await load()
  } catch (error: any) {
    checkToken.value = ''
    ElMessage.error(messageOf(error))
  } finally { reloading.value = false }
}
onMounted(load)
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
    <div class="page-title">
      <div><h1>{{ $t('nginx.title') }}</h1><p>{{ $t('nginx.subtitle', { ip: server.ip }) }}</p></div>
      <div class="actions">
        <el-button :loading="checking" @click="checkConfig">{{ $t('nginx.check') }}</el-button>
        <el-button type="success" :disabled="!checkToken" :loading="reloading" @click="reloadConfig">{{ $t('nginx.reloadConfig') }}</el-button>
        <el-button type="primary" @click="$emit('deploy')">{{ $t('nginx.newService') }}</el-button>
      </div>
    </div>
    <el-tabs v-model="activeTab" class="nginx-tabs">
      <el-tab-pane :label="$t('nginx.serviceList')" name="services">
    <el-table :data="blocks" v-loading="loading" :empty-text="$t('nginx.empty')">
      <el-table-column :label="$t('nginx.projectTitle')" min-width="180">
        <template #default="{ row }">
          <div v-if="row.htmlProject" class="project-title-cell">
            <span>{{ row.projectTitle || $t('nginx.untitledProject') }}</span>
            <el-button v-if="row.titlePath" text type="primary" @click="editTitle(row)">{{ $t('common.edit') }}</el-button>
          </div>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column prop="listenPort" :label="$t('nginx.port')" width="120" sortable :sort-method="sortByPort" />
      <el-table-column prop="rootPath" :label="$t('nginx.root')" sortable :sort-method="sortByRoot"><template #default="{ row }"><code>{{ row.rootPath || '—' }}</code></template></el-table-column>
      <el-table-column :label="$t('nginx.proxy')" width="150"><template #default="{ row }"><el-tag :type="row.hasProxy ? 'success' : 'info'">{{ row.hasProxy ? $t('nginx.enabled') : $t('common.none') }}</el-tag></template></el-table-column>
      <el-table-column :label="$t('common.actions')" width="230" align="right"><template #default="{ row }"><el-button text @click="code = row">{{ $t('nginx.config') }}</el-button><el-button type="primary" plain @click="edit(row)">{{ $t('nginx.editRoot') }}</el-button></template></el-table-column>
    </el-table>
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
    <el-dialog :model-value="!!feedback" :title="$t('nginx.validationResult')" width="680px" @close="feedback = undefined">
      <h4>nginx -t</h4><pre class="command-output">{{ feedback?.testOutput || '—' }}</pre>
      <h4>nginx -s reload</h4><pre class="command-output">{{ feedback?.reloadOutput || $t('nginx.reloadBlocked') }}</pre>
    </el-dialog>
  </section>
</template>
