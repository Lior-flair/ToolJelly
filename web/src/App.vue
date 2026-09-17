<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { theme as antTheme, message } from 'ant-design-vue'
import {
  CloudServerOutlined,
  CodeOutlined,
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
  if (mediaOpen.value) return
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
          <span><strong>Zero DevOps</strong><small>网站发布助手</small></span>
        </button>
        <div class="server-control">
          <span class="connection-dot" :class="{ online: selectedServer }" aria-hidden="true"></span>
          <div><small>{{ selectedServer ? '当前服务器' : '开始前需要连接' }}</small><strong>{{ serverLabel }}</strong></div>
          <a-button type="text" :loading="loadingServers" @click="openServerManager">
            <CloudServerOutlined />{{ selectedServer ? '切换' : '连接' }}
          </a-button>
        </div>
      </header>

      <main id="main-content">
        <MediaTranscriber v-if="mediaOpen" @back="mediaOpen = false" />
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
            <span class="eyebrow"><SafetyCertificateOutlined /> 安全发布 · 自动配置</span>
            <h1 id="home-title">今天想做什么？</h1>
            <p>不用填写端口或服务器目录。选择一个网站，剩下的交给系统。</p>
          </div>

          <div class="action-grid">
            <button class="action-card update-card" @click="mediaOpen = true">
              <span class="action-icon"><CodeOutlined /></span>
              <span class="action-copy">
                <small>MEDIA TO TEXT</small>
                <strong>音视频转文字</strong>
                <span>上传音频或视频，提取讲话内容并导出文字</span>
              </span>
              <span class="action-arrow" aria-hidden="true">→</span>
            </button>
            <button class="action-card create-card" @click="start('create')">
              <span class="action-icon"><PlusOutlined /></span>
              <span class="action-copy">
                <small>CREATE A WEBSITE</small>
                <strong>新建网站</strong>
                <span>参考现有网站，自动生成安全配置</span>
              </span>
              <span class="action-arrow" aria-hidden="true">→</span>
            </button>

            <button class="action-card update-card" @click="start('replace')">
              <span class="action-icon"><SyncOutlined /></span>
              <span class="action-copy">
                <small>UPDATE A WEBSITE</small>
                <strong>更新网站</strong>
                <span>只替换构建产物，不修改运行配置</span>
              </span>
              <span class="action-arrow" aria-hidden="true">→</span>
            </button>
          </div>

          <div class="promise-row" aria-label="发布保障">
            <span><i>01</i> 自动寻找可用端口</span>
            <span><i>02</i> 自动避免目录重名</span>
            <span><i>03</i> 发布前完整校验</span>
          </div>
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
