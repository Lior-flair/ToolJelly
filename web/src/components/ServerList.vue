<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type UploadRequestOptions } from 'element-plus'
import { api, messageOf } from '../api'
import type { Server } from '../types'
import { useI18n } from 'vue-i18n'

const emit = defineEmits<{ select: [server: Server]; activity: [text: string, tone?: 'ok' | 'error' | 'info'] }>()
const { t } = useI18n()
const servers = ref<Server[]>([])
const loading = ref(false)
const dialog = ref(false)
const form = reactive({ name: '', ip: '', port: 22, username: 'root', password: '' })

async function load() {
  loading.value = true
  try { servers.value = (await api.get('/servers')).data } catch (e) { ElMessage.error(messageOf(e)) }
  finally { loading.value = false }
}
async function add() {
  try {
    const label = form.name || form.ip
    await api.post('/servers', form)
    dialog.value = false
    Object.assign(form, { name: '', ip: '', port: 22, username: 'root', password: '' })
    emit('activity', `${t('server.saved')}: ${label}`)
    ElMessage.success(t('server.saved'))
    await load()
  } catch (e) { ElMessage.error(messageOf(e)) }
}
async function connect(server: Server) {
  try {
    const { data } = await api.post(`/servers/${server.id}/connect`)
    if (data.syncError) ElMessage.warning(`${t('server.connected')}; ${t('server.syncFailed')}: ${data.syncError}`)
    else ElMessage.success(t('server.connectedSynced', { count: data.syncedServices || 0 }))
    emit('select', server)
  }
  catch (e) { ElMessage.error(messageOf(e)) }
}
async function remove(server: Server) {
  await ElMessageBox.confirm(t('server.confirmRemove', { ip: server.ip }))
  try { await api.delete(`/servers/${server.id}`); ElMessage.success(t('server.removed')); await load() }
  catch (e) { ElMessage.error(messageOf(e)) }
}
async function importExcel(options: UploadRequestOptions) {
  const body = new FormData()
  body.append('file', options.file)
  try {
    const { data } = await api.post('/servers/import', body)
    ElMessage.success(t('server.importResult', data))
    options.onSuccess(data)
    await load()
  } catch (e) { ElMessage.error(messageOf(e)) }
}
onMounted(load)
</script>

<template>
  <section>
    <div class="page-title editorial-title">
      <div><h1>{{ $t('server.title') }}</h1><p>{{ $t('server.subtitle') }}</p></div>
      <div class="actions">
        <el-upload :show-file-list="false" accept=".xlsx" :http-request="importExcel"><el-button>{{ $t('server.import') }}</el-button></el-upload>
        <el-button tag="a" href="/api/servers/export">{{ $t('server.export') }}</el-button>
        <el-button type="primary" @click="dialog = true">{{ $t('server.add') }}</el-button>
      </div>
    </div>
    <div class="server-grid" v-loading="loading">
      <article v-for="server in servers" :key="server.id" class="server-card">
        <header><div><span class="status-dot"></span><small>{{ $t('server.ready') }}</small></div><span>#{{ String(server.id).padStart(3, '0') }}</span></header>
        <div class="server-card-body">
          <h2>{{ server.name || server.ip }}</h2>
          <code>{{ server.ip }}:{{ server.port }}</code>
          <dl><div><dt>{{ $t('server.user') }}</dt><dd>{{ server.username }}</dd></div><div><dt>{{ $t('server.created') }}</dt><dd>{{ new Date(server.createdAt).toLocaleDateString() }}</dd></div></dl>
        </div>
        <footer><el-button type="primary" @click="connect(server)">{{ $t('server.connect') }}</el-button><el-button type="danger" text @click="remove(server)">{{ $t('common.remove') }}</el-button></footer>
      </article>
      <button class="server-add-card" @click="dialog = true"><span>＋</span><strong>{{ $t('server.add') }}</strong><small>{{ $t('server.addHint') }}</small></button>
      <div v-if="!servers.length && !loading" class="empty-state">{{ $t('server.empty') }}</div>
    </div>
    <el-dialog v-model="dialog" :title="$t('server.add')" width="440px">
      <el-form label-position="top" @submit.prevent="add">
        <el-form-item :label="$t('server.name')"><el-input v-model="form.name" placeholder="PROD-MAIN" /></el-form-item>
        <el-form-item :label="$t('server.ip')"><el-input v-model="form.ip" placeholder="192.168.1.10" /></el-form-item>
        <div class="form-row">
          <el-form-item :label="$t('server.port')"><el-input-number v-model="form.port" :min="1" :max="65535" /></el-form-item>
          <el-form-item :label="$t('server.user')"><el-input v-model="form.username" /></el-form-item>
        </div>
        <el-form-item :label="$t('server.password')"><el-input v-model="form.password" type="password" show-password /></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialog = false">{{ $t('common.cancel') }}</el-button><el-button type="primary" @click="add">{{ $t('server.add') }}</el-button></template>
    </el-dialog>
  </section>
</template>
