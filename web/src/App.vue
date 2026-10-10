<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { theme as antTheme, message } from 'ant-design-vue'
import {
  CloudServerOutlined,
  CodeOutlined,
  AudioOutlined,
  QrcodeOutlined,
  PlusOutlined,
  RocketOutlined,
  SafetyCertificateOutlined,
  SyncOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from './api'
import DeployWizard from './components/DeployWizard.vue'
import DeveloperAuth from './components/DeveloperAuth.vue'
import DeveloperConsole from './components/DeveloperConsole.vue'
import ServerManager from './components/ServerManager.vue'
import MediaTranscriber from './components/MediaTranscriber.vue'
import QrcodePreview from './components/QrcodePreview.vue'
import LocalizationTool from './components/LocalizationTool.vue'
import type { Server } from './types'

type Operation = 'create' | 'replace'

const servers = ref<Server[]>([])
const selectedServer = ref<Server>()
const operation = ref<Operation>()
const serverManagerOpen = ref(false)
const pendingOperation = ref<Operation>()
const loadingServers = ref(false)
const developerAuthOpen = ref(false)
const developerConfigured = ref(false)
const developerUnlocked = ref(false)
const developerConsoleOpen = ref(false)
const mediaOpen = ref(false)
const qrcodeOpen = ref(false)
const localizationOpen = ref(false)

const themeConfig = {
  algorithm: antTheme.darkAlgorithm,
  token: {
    colorPrimary: '#8b7cff',
    colorInfo: '#8b7cff',
    colorSuccess: '#5ee6a8',
    colorWarning: '#ffc76a',
    colorError: '#ff7b8b',
    colorBgBase: '#080a12',
    colorTextBase: '#f7f7fb',
    borderRadius: 14,
    borderRadiusLG: 20,
    fontFamily: "Inter, 'PingFang SC', 'Microsoft YaHei', system-ui, sans-serif",
    fontSize: 14,
    controlHeight: 44,
  },
}

const serverLabel = computed(() => selectedServer.value
  ? selectedServer.value.name || selectedServer.value.ip
  : '尚未连接服务器')

async function loadServers() {
  loadingServers.value = true
  try {
    servers.value = (await api.get('/servers')).data
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    loadingServers.value = false
  }
}

function start(mode: Operation) {
  if (!selectedServer.value) {
    pendingOperation.value = mode
    serverManagerOpen.value = true
    return
  }
  operation.value = mode
}

function onConnected(server: Server) {
  selectedServer.value = server
  if (pendingOperation.value) {
    operation.value = pendingOperation.value
    pendingOperation.value = undefined
  }
}

async function disconnect() {
  if (!selectedServer.value) return
  try {
    await api.delete(`/servers/${selectedServer.value.id}/connect`)
  } catch {
    // The remote session may already be gone; reset the local UI either way.
  }
  selectedServer.value = undefined
  operation.value = undefined
  message.success('已断开服务器')
}

async function restoreDeveloperSession() {
  if (!sessionStorage.getItem('adminToken')) return
  try {
    await api.get('/admin/verify')
    developerUnlocked.value = true
  } catch {
    sessionStorage.removeItem('adminToken')
  }
}

async function openDeveloperEntry() {
  if (developerUnlocked.value) {
    openDeveloperConsole()
    return
  }
  try {
    developerConfigured.value = (await api.get('/admin/status')).data.configured
    developerAuthOpen.value = true
  } catch (error) {
    message.error(messageOf(error))
  }
}

function openDeveloperConsole() {
  operation.value = undefined
  developerConsoleOpen.value = true
}

function goHome() {
  mediaOpen.value = false
  qrcodeOpen.value = false
  localizationOpen.value = false
  if (developerConsoleOpen.value) {
    message.info('请使用开发者页面内的“返回首页”，以检查未保存修改')
    return
  }
  operation.value = undefined
}

function onDeveloperAuthenticated() {
  developerUnlocked.value = true
}

function openServerManager() {
  serverManagerOpen.value = true
}

onMounted(() => {
  loadServers()
  restoreDeveloperSession()
})
</script>

<template>
  <a-config-provider :theme="themeConfig">
    <div class="app-shell">
      <div class="ambient ambient-one" aria-hidden="true"></div>
      <div class="ambient ambient-two" aria-hidden="true"></div>

      <header class="topbar glass-panel">
        <button class="brand-button" aria-label="返回首页" @click="goHome">
          <span class="brand-mark"><RocketOutlined /></span>
          <span><strong>Zero DevOps</strong><small>简单好用的工作工具箱</small></span>
        </button>
        <div v-if="!mediaOpen && !qrcodeOpen && !localizationOpen" class="server-control">
          <span class="connection-dot" :class="{ online: selectedServer }" aria-hidden="true"></span>
          <div><small>{{ selectedServer ? '网站发布服务器' : '网站发布设置' }}</small><strong>{{ serverLabel }}</strong></div>
          <a-button type="text" :loading="loadingServers" @click="openServerManager">
            <CloudServerOutlined />{{ selectedServer ? '切换' : '管理服务器' }}
          </a-button>
        </div>
      </header>

      <main id="main-content">
        <MediaTranscriber v-if="mediaOpen" @back="mediaOpen = false" />
        <QrcodePreview v-else-if="qrcodeOpen" @back="qrcodeOpen = false" />
        <LocalizationTool v-else-if="localizationOpen" @back="localizationOpen = false" />
        <DeveloperConsole
          v-else-if="developerConsoleOpen"
          :server="selectedServer"
          @back="developerConsoleOpen = false"
          @connect="openServerManager"
          @disconnect="disconnect"
        />

        <DeployWizard
          v-else-if="operation && selectedServer"
          :key="`${selectedServer.id}-${operation}`"
          :mode="operation"
          :server="selectedServer"
          @back="operation = undefined"
          @finished="operation = undefined"
        />

        <section v-else class="home-view" aria-labelledby="home-title">
          <div class="hero-copy">
            <span class="eyebrow"><SafetyCertificateOutlined /> 简单操作 · 安心使用</span>
            <h1 id="home-title">今天想完成什么？</h1>
            <p>按用途找到工具，跟着页面提示完成。不懂技术也能轻松上手。</p>
          </div>
          <section class="home-category" aria-labelledby="file-tools-title">
            <div class="category-heading"><div><h2 id="file-tools-title">音视频与文字</h2><p>处理录音、视频，整理可以直接使用的文字。</p></div><span class="category-note">在本机使用</span></div>
            <div class="action-grid file-tools-grid">
              <button class="action-card update-card" @click="mediaOpen = true">
                <span class="action-icon"><AudioOutlined /></span>
                <span class="action-copy"><small>录音 / 视频 → 文字</small><strong>音视频转文字</strong><span>选择文件，边识别边看文字，完成后复制或下载。</span></span>
                <span class="action-arrow" aria-hidden="true">→</span>
              </button>
            </div>
          </section>
          <section class="home-category" aria-labelledby="page-tools-title">
            <div class="category-heading"><div><h2 id="page-tools-title">页面工具</h2><p>生成二维码，实时调整样式和预览效果。</p></div><span class="category-note">在本机使用</span></div>
            <div class="action-grid file-tools-grid">
                            <button class="action-card update-card" @click="localizationOpen = true">
                <span class="action-icon"><CodeOutlined /></span>
                <span class="action-copy"><small>JSON ↔ Excel / CSV</small><strong>多语言导入导出</strong><span>扫描语言目录，勾选导出表格，导入后复制嵌套或平铺 JSON。</span></span>
                <span class="action-arrow" aria-hidden="true">→</span>
              </button>
              <button class="action-card update-card" @click="qrcodeOpen = true">
                <span class="action-icon"><QrcodeOutlined /></span>
                <span class="action-copy"><small>文字 / 链接 → 二维码</small><strong>二维码预览</strong><span>调整颜色、尺寸和纠错等级，添加文字标签或图片。</span></span>
                <span class="action-arrow" aria-hidden="true">→</span>
              </button>
            </div>
          </section>
          <section class="home-category" aria-labelledby="website-tools-title">
            <div class="category-heading"><div><h2 id="website-tools-title">网站发布</h2><p>把准备好的网站文件发布到服务器，或更新已有网站。</p></div><span class="category-note">需要网站服务器</span></div>
            <div class="action-grid">
              <button class="action-card create-card" @click="start('create')">
                <span class="action-icon"><PlusOutlined /></span>
                <span class="action-copy"><small>第一次发布</small><strong>新建网站</strong><span>选择一个参考网站，再上传文件。配置由系统完成。</span></span>
                <span class="action-arrow" aria-hidden="true">→</span>
              </button>
              <button class="action-card update-card" @click="start('replace')">
                <span class="action-icon"><SyncOutlined /></span>
                <span class="action-copy"><small>已有网站换内容</small><strong>更新网站</strong><span>选择要更新的网站，上传新的文件即可。</span></span>
                <span class="action-arrow" aria-hidden="true">→</span>
              </button>
            </div>
          </section>
          <p class="home-guidance">不知道从哪开始？点击你想完成的事情，页面会一步步带你操作。</p>
        </section>
      </main>

      <footer class="app-footer">
        <span>ZERO DEVOPS SHELL</span>
        <div class="footer-actions">
          <button class="developer-entry-button" @click="openDeveloperEntry"><CodeOutlined />{{ developerUnlocked ? '开发者配置' : '开发者模式' }}</button>
          <button v-if="selectedServer && !developerConsoleOpen" @click="disconnect">断开当前连接</button>
          <span v-else-if="developerConsoleOpen">开发者配置页面</span>
          <span v-else>本地凭据加密保存</span>
        </div>
      </footer>

      <ServerManager
        v-model:open="serverManagerOpen"
        :servers="servers"
        :connected-id="selectedServer?.id"
        @connected="onConnected"
        @servers-changed="loadServers"
      />
      <DeveloperAuth
        v-model:open="developerAuthOpen"
        :configured="developerConfigured"
        @authenticated="onDeveloperAuthenticated"
      />
    </div>
  </a-config-provider>
</template>
