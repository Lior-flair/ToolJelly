<script setup lang="ts">
import zhCN from 'ant-design-vue/es/locale/zh_CN'
import enUS from 'ant-design-vue/es/locale/en_US'
import { locale, toggleLanguage, t } from './i18n'
import WindowFrame from './WindowFrame.vue'
import { computed, onMounted, ref, watchEffect } from 'vue'
import { theme as antTheme, message } from 'ant-design-vue'
import {
  CloudServerOutlined,
  CodeOutlined, FileSearchOutlined,
  AudioOutlined,
  QrcodeOutlined,
  GlobalOutlined,
  AppstoreOutlined, TranslationOutlined, ArrowRightOutlined, DatabaseOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from './api'
import WebsiteManager from './components/WebsiteManager.vue'
import DeveloperAuth from './components/DeveloperAuth.vue'
import AnalysisWorkspace from './components/analysis/AnalysisWorkspace.vue'
import DeveloperConsole from './components/DeveloperConsole.vue'
import ServerManager from './components/ServerManager.vue'
import MediaTranscriber from './components/MediaTranscriber.vue'
import QrcodePreview from './components/QrcodePreview.vue'
import LocalizationTool from './components/LocalizationTool.vue'
import type { Server } from './types'


const servers = ref<Server[]>([])
const selectedServer = ref<Server>()
const serverManagerOpen = ref(false)
const loadingServers = ref(false)
const developerAuthOpen = ref(false)
const developerConfigured = ref(false)
const developerUnlocked = ref(false)

const authTarget = ref<'dev' | 'analysis'>('dev')
const tools = computed(() => ([
  { key: 'analysis', title: t('前端源码分析'), icon: FileSearchOutlined, hint: t('扫描源码，查看页面、路由与接口的关联') },
  { key: 'media', title: t('音视频转文字'), icon: AudioOutlined, hint: t('识别音轨，复制或下载转写文本') },
  { key: 'locale', title: t('多语言导入导出'), icon: TranslationOutlined, hint: t('在 JSON 与 Excel、CSV 之间转换') },
  { key: 'qr', title: t('二维码预览'), icon: QrcodeOutlined, hint: t('自定义配色、文字和图标，导出 PNG') },
] as const))
const release = computed(() => ([
  { key: 'sites', title: t('网站管理'), icon: GlobalOutlined },
  { key: 'servers', title: t('服务器管理'), icon: CloudServerOutlined },
] as const))
const groups = computed(() => ([
  { name: t('概览'), items: [{ key: 'home', title: t('工作台'), icon: AppstoreOutlined }] },
  { name: t('网站发布'), items: release.value },
  { name: t('本地工具'), items: tools.value },
  { name: t('开发'), items: [{ key: 'dev', title: t('开发者模式'), icon: CodeOutlined }] },
] as const))
type Page = typeof groups.value[number]['items'][number]['key']
function resetScroll() {
  document.querySelector('.app-shell')?.scrollTo(0, 0)
  document.getElementById('main-content')?.scrollTo(0, 0)
}
const page = ref<Page>(location.pathname === '/tools/qrcode/index.html' ? 'qr' : 'home')
const current = computed(() => groups.value.flatMap(g => [...g.items]).find(i => i.key === page.value))
const developer = ref<InstanceType<typeof DeveloperConsole>>()
const wizard = ref<InstanceType<typeof WebsiteManager>>()

function navigate(next: Page) {
  if (next === page.value) {
    if (next === 'sites') wizard.value?.close()
    return
  }
  if (developer.value?.pending) return message.info(t('正在处理配置，请稍候'))
  if (developer.value?.dirty) return message.warning(t('请先保存或重置配置'))
  if (wizard.value?.busy) return message.warning(t('请先完成或取消发布'))
  if (next === 'dev' || next === 'analysis') return openProtectedPage(next)
  if (next === 'servers' || (next === 'sites' && !selectedServer.value)) return openServerManager()
  page.value = next
  resetScroll()
}

watchEffect(() => {
  document.documentElement.lang = locale.value
  document.querySelector('meta[name="description"]')?.setAttribute('content', t('网站发布、开发者配置与本地工具'))
  document.title = 'Zero DevOps · ' + (current.value?.title || t('工作台'))
})
const dark = ref((localStorage.getItem('zero-theme') ?? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')) === 'dark')
function toggleTheme() {
  dark.value = !dark.value
  localStorage.setItem('zero-theme', dark.value ? 'dark' : 'light')
}
watchEffect(() => {
  document.documentElement.dataset.theme = dark.value ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark.value ? '#101626' : '#eaf2ff')
})
const themeConfig = computed(() => ({
  algorithm: dark.value ? antTheme.darkAlgorithm : antTheme.defaultAlgorithm,
  token: {
    colorPrimary: dark.value ? '#73baff' : '#0866df',
    colorInfo: dark.value ? '#73baff' : '#0866df',
    colorBgBase: dark.value ? '#101626' : '#ffffff',
    colorTextBase: dark.value ? '#f3f7ff' : '#14213b',
    borderRadius: 12,
    borderRadiusLG: 20,
    fontFamily: "Inter, 'PingFang SC', 'Microsoft YaHei', system-ui, sans-serif",
    fontSize: 14,
    controlHeight: 38,
  },
}))

const serverLabel = computed(() => selectedServer.value
  ? selectedServer.value.name || selectedServer.value.ip
  : t('尚未连接服务器'))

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

function onConnected(server: Server) {
  selectedServer.value = server
  if (page.value !== 'dev') {
    page.value = 'sites'
    resetScroll()
  }
}

function onServerUpdated(id: number, server?: Server) {
  if (selectedServer.value?.id !== id) return
  selectedServer.value = server
  if (!server && page.value === 'sites') page.value = 'home'
}

async function disconnect() {
  if (!selectedServer.value) return
  try {
    await api.delete(`/servers/${selectedServer.value.id}/connect`)
  } catch {
    // The remote session may already be gone; reset the local UI either way.
  }
  selectedServer.value = undefined
  if (page.value === 'sites') page.value = 'home'
  message.success(t('已断开服务器'))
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

async function openProtectedPage(target: 'dev' | 'analysis') {
  authTarget.value = target
  if (developerUnlocked.value) {
    showProtectedPage()
    return
  }
  try {
    developerConfigured.value = (await api.get('/admin/status')).data.configured
    developerAuthOpen.value = true
  } catch (error) {
    message.error(messageOf(error))
  }
}

function showProtectedPage() {
  page.value = authTarget.value
  resetScroll()
}

function onDeveloperAuthenticated() {
  developerUnlocked.value = true
  showProtectedPage()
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
  <a-config-provider :locale="locale === 'zh-CN' ? zhCN : enUS" :theme="themeConfig">
    <WindowFrame />
    <div class="app-shell" :class="{ home: page === 'home' }">
      <aside class="rail">
        <button class="wordmark" @click="navigate('home')">
          <svg width="32" height="32" viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" fill="currentColor" rx="9"/><path d="M8 9H24L9 23H24M8 16H24" stroke="white" stroke-width="3" fill="none"/></svg>
          Zero DevOps
        </button>
        <nav :aria-label="t('主要功能')">
          <section v-for="group in groups" :key="group.name">
            <small>{{ group.name }}</small>
            <button v-for="item in group.items" :key="item.key" :aria-current="page === item.key ? 'page' : undefined" @click="navigate(item.key)">
              <component :is="item.icon" />{{ item.key === 'dev' && developerUnlocked ? t('开发者工作台') : item.title }}
            </button>
          </section>
        </nav>
        <footer><SafetyCertificateOutlined /> {{ t('本地凭据加密保存') }}</footer>
      </aside>
      <div class="desk">
        <header class="command-bar">
          <span>Zero DevOps　/　<b>{{ page === 'dev' ? t('开发者工作台') : current?.title }}</b><template v-if="wizard?.title">　/　{{ wizard.title }}</template></span>
          <div class="bar-actions">
          <button type="button" class="theme-switch language-switch" :aria-label="locale === 'zh-CN' ? 'Switch to English' : '切换到中文'" @click="toggleLanguage">{{ locale === 'zh-CN' ? 'EN' : '中' }}</button>
          <button class="theme-switch" :title="dark ? t('切换到亮色') : t('切换到暗色')" :aria-label="dark ? t('切换到亮色') : t('切换到暗色')" @click="toggleTheme">
            <svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <g v-if="dark"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></g>
              <path v-else d="M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"/>
            </svg>
          </button>
          <div class="server-actions" v-if="!wizard?.title && page !== 'dev'">
            <button class="server-switch" @click="openServerManager"><i :class="{ live: selectedServer }"></i>{{ loadingServers ? t('读取中…') : serverLabel }} <CloudServerOutlined />{{ t('管理服务器') }}</button>
            <a-button v-if="selectedServer" type="text" @click="disconnect">{{ t('断开') }}</a-button>
          </div>
          </div>
        </header>
        <main id="main-content">
          <MediaTranscriber v-if="page === 'media'" />
          <QrcodePreview v-else-if="page === 'qr'" :dark="dark" />
          <LocalizationTool v-else-if="page === 'locale'" />
          <section v-else-if="page === 'analysis'">
            <header class="workspace-heading">
              <div><h1>{{ t('前端源码分析') }}</h1><p>{{ t('在本机扫描项目，查看页面、路由与接口的关联及变更影响。') }}</p></div>
            </header>
            <AnalysisWorkspace />
          </section>
          <DeveloperConsole v-else-if="page === 'dev'" ref="developer" :server="selectedServer"
            @connect="openServerManager" @disconnect="disconnect" />
          <WebsiteManager v-else-if="page === 'sites' && selectedServer" ref="wizard" :key="selectedServer.id" :server="selectedServer" />
          <section v-else class="overview">
            <h1>{{ t('工作台') }}</h1>
            <div class="launch">
              <div>
                <span class="overline"><DatabaseOutlined /> {{ t('网站发布') }}</span>
                <h2>{{ t('部署前端项目') }}</h2>
                <p>{{ t('连接服务器，查看网站列表、新建或更新网站。') }}</p>
                <div class="launch-actions">
                  <a-button v-for="item in release" :key="item.key" :type="item.key === 'sites' ? 'primary' : 'default'" @click="navigate(item.key)">
                    <component :is="item.icon" /> {{ item.title }}
                  </a-button>
                </div>
              </div>
              <svg viewBox="0 0 320 220" aria-hidden="true">
                <defs>
                  <linearGradient id="plate" x2="1" y2="1"><stop stop-color="#91d6ff"/><stop offset="1" stop-color="#3649b7"/></linearGradient>
                  <g id="layer" stroke-linejoin="round">
                    <path d="M58 60v14l102 50 102-50V60" fill="#243984"/>
                    <path d="M58 60l102-50 102 50-102 50z" fill="url(#plate)"/>
                    <path d="M160 110v14M80 78l19 9m7 3 5 2" stroke-width="2"/>
                  </g>
                </defs>
                <g fill="none" stroke="#78aeff"><path d="M96 170l-57 28H6M230 80l53-26h30M85 92L32 66H4M235 154l44 22h36" stroke-dasharray="4 4"/>
                  <use href="#layer" y="82"/><use href="#layer" y="46" stroke="#a4cbff"/><use href="#layer" y="10" stroke="#d8f4ff"/>
                  <path d="M141 60l-22 10 22 11m38-21 22 10-22 11m-6-29-26 36" stroke="#fff" stroke-width="5"/>
                </g>
              </svg>
            </div>
            <h2>{{ t('本地工具') }}</h2>
            <div class="tool-grid">
              <button v-for="tool in tools" :key="tool.key" @click="navigate(tool.key)">
                <component :is="tool.icon" /><ArrowRightOutlined />
                <strong>{{ tool.title }}</strong><span>{{ tool.hint }}</span>
              </button>
            </div>
            <button class="developer-shortcut" @click="navigate('dev')"><CodeOutlined /><span><strong>{{ t('开发者工作台') }}</strong>{{ t('管理网站配置、反向代理与服务重载') }}</span><ArrowRightOutlined /></button>
          </section>
        </main>
      </div>
      <ServerManager
        v-model:open="serverManagerOpen"
        :servers="servers"
        :connected-id="selectedServer?.id"
        @connected="onConnected"
        @updated="onServerUpdated"
        @servers-changed="loadServers"
      />
      <DeveloperAuth
        v-model:open="developerAuthOpen"
        :configured="developerConfigured"
        :analysis="authTarget === 'analysis'"
        @authenticated="onDeveloperAuthenticated"
      />
    </div>
  </a-config-provider>
</template>
