<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api, messageOf } from './api'
import ServerList from './components/ServerList.vue'
import NginxDashboard from './components/NginxDashboard.vue'
import DeploymentForm from './components/DeploymentForm.vue'
import type { Server } from './types'

const selected = ref<Server>()
const active = ref('servers')
const refreshKey = ref(0)
const token = ref(sessionStorage.getItem('adminToken') || '')
const { locale, t } = useI18n()

function selectServer(server: Server) {
  selected.value = server
  active.value = 'nginx'
}
function saveToken() {
  sessionStorage.setItem('adminToken', token.value)
}
function changeLocale(value: string) {
  locale.value = value
  localStorage.setItem('locale', value)
}
async function disconnect() {
  if (!selected.value) return
  try {
    await api.delete(`/servers/${selected.value.id}/connect`)
    selected.value = undefined
    active.value = 'servers'
    ElMessage.success(t('server.disconnected'))
  } catch (error) { ElMessage.error(messageOf(error)) }
}
</script>

<template>
  <el-container class="shell">
    <el-aside width="224px">
      <div class="brand"><span class="brand-mark">Z</span><span>Zero DevOps</span></div>
      <el-menu v-model:default-active="active" @select="active = $event">
        <el-menu-item index="servers">{{ $t('nav.servers') }}</el-menu-item>
        <el-menu-item index="nginx" :disabled="!selected">{{ $t('nav.nginx') }}</el-menu-item>
        <el-menu-item index="deploy" :disabled="!selected">{{ $t('nav.deploy') }}</el-menu-item>
      </el-menu>
      <div class="aside-footer">
        <small>{{ $t('nav.adminToken') }}</small>
        <el-input v-model="token" type="password" show-password :placeholder="$t('nav.optional')" @change="saveToken" />
        <small>{{ $t('language') }}</small>
        <el-select :model-value="locale" @change="changeLocale"><el-option label="English" value="en" /><el-option label="中文" value="zh" /></el-select>
      </div>
    </el-aside>
    <el-container>
      <el-header>
        <div>
          <strong>{{ active === 'servers' ? $t('server.title') : selected?.ip }}</strong>
          <span v-if="selected" class="muted"> {{ selected.username }} · {{ selected.port }}</span>
        </div>
        <div v-if="selected" class="actions">
          <el-tag type="success" effect="plain">{{ $t('nav.selected') }}</el-tag>
          <el-button type="danger" plain size="small" @click="disconnect">{{ $t('nav.disconnect') }}</el-button>
        </div>
      </el-header>
      <el-main>
        <ServerList v-if="active === 'servers'" @select="selectServer" />
        <NginxDashboard v-else-if="active === 'nginx' && selected" :server="selected" :key="refreshKey" @deploy="active = 'deploy'" />
        <DeploymentForm v-else-if="active === 'deploy' && selected" :server="selected" @deployed="refreshKey++; active = 'nginx'" />
      </el-main>
    </el-container>
  </el-container>
</template>
