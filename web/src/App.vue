<script setup lang="ts">
import { onMounted, ref } from 'vue'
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
type Activity = { time: string; text: string; tone?: 'ok' | 'error' | 'info' }
const logs = ref<Activity[]>([])
const consoleOpen = ref(true)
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
  addLog(t('console.initialized'))
}
function addLog(text: string, tone: Activity['tone'] = 'ok') {
  logs.value.unshift({ time: new Date().toLocaleTimeString([], { hour12: false }), text, tone })
}
onMounted(initialize)
async function disconnect() {
  if (!selected.value) return
  try {
    await api.delete(`/servers/${selected.value.id}/connect`)
    addLog(t('console.disconnected', { server: selected.value.name || selected.value.ip }), 'info')
    selected.value = undefined
    active.value = 'servers'
    ElMessage.success(t('server.disconnected'))
  } catch (error) { ElMessage.error(messageOf(error)) }
}
</script>

<template>
  <div class="app-frame">
    <div class="os-bar"><span class="os-dots">● ● ●</span><span>ZERO DEVOPS SHELL / CONTROL WORKSPACE</span><div><button @click="changeLocale(locale === 'zh' ? 'en' : 'zh')">{{ locale === 'zh' ? 'EN' : '中文' }}</button><span>v0.1.0</span></div></div>
  <el-container class="shell">
    <el-aside width="256px">
      <div class="brand"><span class="brand-mark">Z</span><span>Zero DevOps<br><small>Shell Control</small></span></div>
      <el-menu v-model:default-active="active" @select="active = $event">
        <span class="nav-label">{{ $t('nav.workspace') }}</span>
        <el-menu-item class="menu-guide" index="guide"><span>00</span>{{ $t('guide.open') }}</el-menu-item>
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
        <div class="security-card"><small>{{ $t('nav.securityTitle') }}</small><strong>◈ {{ $t('nav.securityState') }}</strong><span>{{ $t('nav.securityHint') }}</span></div>
      </div>
    </el-aside>
    <el-container>
      <el-header>
        <div>
          <small class="session-label">{{ $t('nav.activeSession') }}</small>
          <strong>{{ selected ? `ssh ${selected.username}@${selected.ip}:${selected.port}` : active === 'guide' ? 'guide://getting-started' : 'local://server-registry' }}</strong>
        </div>
        <div v-if="selected" class="actions">
          <el-tag type="success" effect="plain">{{ $t('nav.selected') }}</el-tag>
          <el-button type="danger" plain size="small" @click="disconnect">{{ $t('nav.disconnect') }}</el-button>
        </div>
      </el-header>
      <el-main class="workspace-main">
        <OnboardingGuide v-if="active === 'guide'" />
        <ServerList v-else-if="active === 'servers'" @select="server => { addLog(t('console.connected', { server: server.name || server.ip, ip: server.ip })); selectServer(server) }" @activity="addLog" />
        <NginxDashboard v-else-if="active === 'nginx' && selected" :server="selected" :admin-valid="adminValid" :key="refreshKey" @deploy="active = 'deploy'" @activity="addLog" />
        <DeploymentForm v-else-if="active === 'deploy' && selected" :server="selected" :admin-valid="adminValid" @deployed="refreshKey++; active = 'nginx'; addLog(t('console.deployed'))" />
      </el-main>
    </el-container>
  </el-container>
  <section class="activity-console" :class="{ collapsed: !consoleOpen }">
    <header @click="consoleOpen = !consoleOpen"><strong><span>&gt;_</span> {{ $t('console.title') }}</strong><em>{{ $t('console.count', { count: logs.length }) }}</em><div><button @click.stop="logs = []">{{ $t('console.clear') }}</button><button @click.stop="consoleOpen = !consoleOpen">{{ consoleOpen ? '×' : '⌃' }}</button></div></header>
    <ol v-if="consoleOpen"><li v-for="(log, index) in logs" :key="`${log.time}-${index}`" :class="log.tone"><span>{{ logs.length - index }}.</span><code>[{{ log.time }}] {{ log.text }}</code></li></ol>
  </section>
  </div>
</template>
