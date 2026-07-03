<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type UploadRequestOptions } from 'element-plus'
import { api, messageOf } from '../api'
import type { Server } from '../types'
import { useI18n } from 'vue-i18n'

const emit = defineEmits<{ select: [server: Server] }>()
const { t } = useI18n()
const servers = ref<Server[]>([])
const loading = ref(false)
const dialog = ref(false)
const form = reactive({ ip: '', port: 22, username: 'root', password: '' })

async function load() {
  loading.value = true
  try { servers.value = (await api.get('/servers')).data } catch (e) { ElMessage.error(messageOf(e)) }
  finally { loading.value = false }
}
async function add() {
  try {
    await api.post('/servers', form)
    dialog.value = false
    Object.assign(form, { ip: '', port: 22, username: 'root', password: '' })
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
    <div class="page-title">
      <div><h1>{{ $t('server.title') }}</h1><p>{{ $t('server.subtitle') }}</p></div>
      <div class="actions">
        <el-upload :show-file-list="false" accept=".xlsx" :http-request="importExcel"><el-button>{{ $t('server.import') }}</el-button></el-upload>
        <el-button tag="a" href="/api/servers/export">{{ $t('server.export') }}</el-button>
        <el-button type="primary" @click="dialog = true">{{ $t('server.add') }}</el-button>
      </div>
    </div>
    <el-table :data="servers" v-loading="loading" :empty-text="$t('server.empty')">
      <el-table-column prop="ip" :label="$t('server.ip')" />
      <el-table-column prop="port" :label="$t('server.port')" width="120" />
      <el-table-column prop="username" :label="$t('server.user')" />
      <el-table-column :label="$t('common.actions')" width="240" align="right">
        <template #default="{ row }">
          <el-button type="primary" plain @click="connect(row)">{{ $t('server.connect') }}</el-button>
          <el-button type="danger" text @click="remove(row)">{{ $t('common.remove') }}</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-dialog v-model="dialog" :title="$t('server.add')" width="440px">
      <el-form label-position="top" @submit.prevent="add">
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
