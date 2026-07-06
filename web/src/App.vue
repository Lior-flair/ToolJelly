<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api, messageOf } from './api'
import ServerList from './components/ServerList.vue'
import NginxDashboard from './components/NginxDashboard.vue'
import DeploymentForm from './components/DeploymentForm.vue'
import OnboardingGuide from './components/OnboardingGuide.vue'
import type { Server } from './types'

const selected = ref<Server>()
const active = ref('servers')
const refreshKey = ref(0)
const adminPassword = ref('')
const adminConfigured = ref(false)
const adminValid = ref(false)
const adminChecking = ref(false)
const guideVisible = ref(false)
let loginTimer: ReturnType<typeof setTimeout> | undefined
let authRequestVersion = 0
const { locale, t } = useI18n()

function selectServer(server: Server) {
  selected.value = server
  active.value = 'nginx'
}
function onPasswordInput() {
  authRequestVersion++
  adminValid.value = false
  if (loginTimer) clearTimeout(loginTimer)
  if (adminConfigured.value && adminPassword.value) loginTimer = setTimeout(loginAdmin, 500)
}
async function loadAdminStatus() {
  try {
    const { data } = await api.get('/admin/status')
    adminConfigured.value = !!data.configured
    if (adminConfigured.value && sessionStorage.getItem('adminToken')) await verifyAdmin()
    else {
      sessionStorage.removeItem('adminToken')
      adminValid.value = false
    }
  } catch (error) { ElMessage.error(messageOf(error)) }
}
async function setupAdmin() {
  if (adminPassword.value.length < 8) {
    ElMessage.warning(t('nav.passwordLength'))
    return
  }
  adminChecking.value = true
  try {
    const { data } = await api.post('/admin/setup', { password: adminPassword.value })
    sessionStorage.setItem('adminToken', data.token)
    adminPassword.value = ''
    adminConfigured.value = true
    adminValid.value = true
    ElMessage.success(t('nav.adminCreated'))
  } catch (error) { ElMessage.error(messageOf(error)) }
  finally { adminChecking.value = false }
}
async function loginAdmin() {
  if (!adminPassword.value) return
  const requestVersion = ++authRequestVersion
  adminChecking.value = true
  try {
    const { data } = await api.post('/admin/source-token', { password: adminPassword.value })
    if (requestVersion !== authRequestVersion) return
    sessionStorage.setItem('adminToken', data.token)
    adminPassword.value = ''
    adminValid.value = true
    ElMessage.success(t('nav.loginSuccess'))
  } catch {
    if (requestVersion === authRequestVersion) adminValid.value = false
  } finally {
    if (requestVersion === authRequestVersion) adminChecking.value = false
  }
}
async function logoutAdmin() {
  try { await api.post('/admin/logout') } catch { /* Session may already be expired. */ }
  sessionStorage.removeItem('adminToken')
  adminPassword.value = ''
  adminValid.value = false
}
async function verifyAdmin() {
  const requestVersion = ++authRequestVersion
  adminChecking.value = true
  try {
    await api.get('/admin/verify')
    if (requestVersion === authRequestVersion) adminValid.value = true
  } catch {
    if (requestVersion === authRequestVersion) adminValid.value = false
  } finally {
    if (requestVersion === authRequestVersion) adminChecking.value = false
  }
}
function changeLocale(value: string) {
  locale.value = value
  localStorage.setItem('locale', value)
}
async function initialize() {
  await loadAdminStatus()
  if (localStorage.getItem('onboardingCompleted') !== '1') guideVisible.value = true
}
function completeGuide() {
  localStorage.setItem('onboardingCompleted', '1')
}
async function openGuide() {
  active.value = 'servers'
  await nextTick()
  guideVisible.value = true
}
onMounted(initialize)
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
        <el-menu-item class="menu-servers" index="servers">{{ $t('nav.servers') }}</el-menu-item>
        <el-menu-item class="menu-nginx" index="nginx" :disabled="!selected">{{ $t('nav.nginx') }}</el-menu-item>
        <el-menu-item class="menu-deploy" index="deploy" :disabled="!selected">{{ $t('nav.deploy') }}</el-menu-item>
      </el-menu>
      <div class="aside-footer">
        <div class="admin-guide-area">
          <small>{{ adminConfigured ? $t('nav.adminPassword') : $t('nav.createAdminPassword') }}</small>
          <el-input v-if="!adminValid" v-model="adminPassword" type="password" show-password
            :placeholder="adminConfigured ? $t('nav.enterPassword') : $t('nav.minimumPassword')"
            @input="onPasswordInput" @keyup.enter="adminConfigured ? loginAdmin() : setupAdmin()" />
          <el-button v-if="!adminConfigured" type="primary" size="small" :loading="adminChecking" @click="setupAdmin">{{ $t('nav.createAdmin') }}</el-button>
          <el-button v-else-if="adminValid" size="small" @click="logoutAdmin">{{ $t('nav.logout') }}</el-button>
          <div class="admin-status">
            <span v-if="adminChecking">{{ $t('nav.checkingPassword') }}</span>
            <span v-else :class="{ valid: adminValid, invalid: !adminValid }">{{ adminValid ? $t('nav.adminLoggedIn') : (adminConfigured ? $t('nav.loginRequired') : $t('nav.setupRequired')) }}</span>
          </div>
        </div>
        <el-button class="guide-button" plain size="small" @click="openGuide">{{ $t('guide.open') }}</el-button>
        <div class="language-guide-area">
          <small>{{ $t('language') }}</small>
          <el-select :model-value="locale" @change="changeLocale"><el-option label="English" value="en" /><el-option label="中文" value="zh" /></el-select>
        </div>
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
      <el-main class="workspace-main">
        <ServerList v-if="active === 'servers'" @select="selectServer" />
        <NginxDashboard v-else-if="active === 'nginx' && selected" :server="selected" :admin-valid="adminValid" :key="refreshKey" @deploy="active = 'deploy'" />
        <DeploymentForm v-else-if="active === 'deploy' && selected" :server="selected" @deployed="refreshKey++; active = 'nginx'" />
      </el-main>
    </el-container>
    <OnboardingGuide v-model="guideVisible" @completed="completeGuide" />
  </el-container>
</template>
