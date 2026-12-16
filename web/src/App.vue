<script setup lang="ts">
import appIcon from '../../assets/app.ico'
import zhCN from 'ant-design-vue/es/locale/zh_CN'
import enUS from 'ant-design-vue/es/locale/en_US'
import { locale, toggleLanguage, t } from './i18n'
import { observeActions } from './activity'
import ActivityPage from './components/ActivityPage.vue'
import WindowFrame from './WindowFrame.vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watchEffect } from 'vue'
import { theme as antTheme, message } from 'ant-design-vue'
import {
  CloudServerOutlined, FolderOpenOutlined, MenuFoldOutlined, MenuUnfoldOutlined,
  CodeOutlined, FileSearchOutlined,
  AudioOutlined,
  QrcodeOutlined,
  GlobalOutlined,
  AppstoreOutlined, TranslationOutlined, ArrowRightOutlined, DatabaseOutlined,
  SafetyCertificateOutlined, HistoryOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from './api'
import WebsiteManager from './components/WebsiteManager.vue'
import AnalysisWorkspace from './components/analysis/AnalysisWorkspace.vue'
import DeveloperConsole from './components/DeveloperConsole.vue'
import ServerManager from './components/ServerManager.vue'
import MediaTranscriber from './components/MediaTranscriber.vue'
import QrcodePreview from './components/QrcodePreview.vue'
import LocalizationTool from './components/LocalizationTool.vue'
import ResourcePicker from './components/ResourcePicker.vue'
import ProjectManager from './components/ProjectManager.vue'
import { kinds, environments, type Project } from './resources'
import type { Server } from './types'


const collapsed = ref(false)
const ready = ref(false)
const projectId = ref(0)
const projects = ref<Project[]>([])
const project = computed(()=>projects.value.find(p=>p.id===projectId.value))
const projectManager = ref<InstanceType<typeof ProjectManager>>()
const serverManager = ref<InstanceType<typeof ServerManager>>()
const analysis = ref<InstanceType<typeof AnalysisWorkspace>>()
const disconnecting = ref(false)
const taskBusy=ref(false)
const resourceBusy = computed(()=>!!(taskBusy.value || developer.value?.pending || developer.value?.dirty || wizard.value?.busy || wizard.value?.title || analysis.value?.locked || serverManager.value?.working || disconnecting.value))
const projectItems = computed(()=>projects.value.map((p,i)=>({
  id:p.id, name:p.name, hint:[kinds.value[p.kind],p.root].filter(Boolean).join(' · '),
  group:i<3 && p.lastUsed ? t('最近使用') : kinds.value[p.kind],
})))
const serverItems = computed(()=>[...servers.value].sort((a,b)=>(b.lastConnected||'').localeCompare(a.lastConnected||'')).map((s,i)=>({
  id:s.id,name:s.name||s.ip,hint:s.username+'@'+s.ip+':'+s.port,
  group:i===0 && s.lastConnected ? t('上次连接') : environments.value[s.environment]||t('其他'),
})))
let writes = Promise.resolve()
function persist(patch:{collapsed?:boolean;projectId?:number}) {
  writes = writes.then(async()=>{await api.put('/workspace',patch)}).catch(e=>{message.error(messageOf(e))})
}
function toggleRail() {
  collapsed.value=!collapsed.value
  persist({collapsed:collapsed.value})
}
function selectProject(id:number) {
  if(resourceBusy.value) return
  projectId.value=id
  if(project.value) {
    project.value.lastUsed=new Date().toISOString()
    projects.value=[project.value,...projects.value.filter(p=>p.id!==id)]
  }
  persist({projectId:id})
}
async function loadProjects(select?:number) {
  try {
    const {data}=await api.get<Project[]>('/analysis/projects')
    projects.value=(data||[]).map(p=>({...p,kind:p.kind||'frontend'})).sort((a,b)=>(b.lastUsed||'').localeCompare(a.lastUsed||''))
    if(select) selectProject(select)
    else if(!project.value) projectId.value=0
  } catch(e){message.error(messageOf(e))}
}
async function openResources(next:'projects'|'servers',add=false){
  navigate(next)
  await nextTick()
  if(page.value===next && add){
    if(next==='projects') projectManager.value?.add()
    else serverManager.value?.add()
  }
}
function connect(id:number){
  const server=servers.value.find(s=>s.id===id)
  if(server && !resourceBusy.value) serverManager.value?.connect(server)
}

const servers = ref<Server[]>([])
const selectedServer = ref<Server>()
const serverManagerOpen = ref(false)
let serverLoad = 0
const loadingServers = ref(false)

const tools = computed(() => ([
  { key: 'analysis', title: t('前端源码分析'), icon: FileSearchOutlined, hint: t('扫描源码，查看页面、路由与接口的关联') },
  { key: 'media', title: t('音视频转文字'), icon: AudioOutlined, hint: t('识别音轨，复制或下载转写文本') },
  { key: 'locale', title: t('多语言导入导出'), icon: TranslationOutlined, hint: t('在 JSON 与 Excel、CSV 之间转换') },
  { key: 'qr', title: t('二维码预览'), icon: QrcodeOutlined, hint: t('自定义配色、文字和图标，导出 PNG') },
] as const))
const release = computed(() => ([
  { key: 'sites', title: t('网站管理'), icon: GlobalOutlined },

] as const))
const compactLabels = computed<Record<string,string>>(()=>({
  home:t('工作台'),projects:t('项目'),servers:t('服务器'),sites:t('网站'),
  analysis:t('源码分析'),media:t('转文字'),locale:t('多语言'),qr:t('二维码'),
  dev:t('开发'),activity:t('日志'),
}))
const groups = computed(() => ([
  { name: t('概览'), items: [{ key: 'home', title: t('工作台'), icon: AppstoreOutlined }] },
  { name:t('资源管理'), items:[{key:'projects',title:t('项目管理'),icon:FolderOpenOutlined},{key:'servers',title:t('服务器管理'),icon:CloudServerOutlined}] },
  { name: t('网站发布'), items: release.value },
  { name: t('本地工具'), items: tools.value },
  { name: t('开发'), items: [{ key: 'dev', title: t('开发者模式'), icon: CodeOutlined },{key:'activity',title:t('操作日志'),icon:HistoryOutlined}] },
] as const))
type Page = typeof groups.value[number]['items'][number]['key']
function resetScroll() {
  document.querySelector('.app-shell')?.scrollTo(0, 0)
  document.getElementById('main-content')?.scrollTo(0, 0)
}
const page = ref<Page>(location.pathname === '/tools/qrcode/index.html' ? 'qr' : 'home')
const stopLogging=observeActions(()=>page.value)
onUnmounted(stopLogging)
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
  if (taskBusy.value || analysis.value?.locked || serverManager.value?.working || disconnecting.value) return message.info(t('正在处理，请稍候'))
  page.value = next
  resetScroll()
}

watchEffect(() => {
  document.documentElement.lang = locale.value
  document.querySelector('meta[name="description"]')?.setAttribute('content', t('网站发布、开发者配置与本地工具'))
  document.title = t('工具冻') + ' · ' + (current.value?.title || t('工作台'))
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

async function loadServers() {
  const request=++serverLoad
  loadingServers.value = true
  try {
    const {data}=await api.get<Server[]>('/servers')
    if(request!==serverLoad) return
    servers.value=data
    const live=servers.value.find(s=>s.connected)
    if (live?.id!==selectedServer.value?.id && !developer.value?.dirty && !wizard.value?.busy) selectedServer.value=live
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    if(request===serverLoad) loadingServers.value = false
  }
}

function onConnected(server: Server) {
  selectedServer.value=server
  loadServers()
}

function onServerUpdated(id: number, server?: Server) {
  if (selectedServer.value?.id !== id) return
  selectedServer.value = server
  if (!server && page.value === 'sites') page.value = 'home'
}

async function disconnect() {
  if (!selectedServer.value || resourceBusy.value) return
  disconnecting.value=true
  try {
    await api.delete(`/servers/${selectedServer.value.id}/connect`)
  } catch(e){message.error(messageOf(e));return} finally {disconnecting.value=false}
  selectedServer.value = undefined
  loadServers()
  if (page.value === 'sites') page.value = 'home'
  message.success(t('已断开服务器'))
}

function openServerManager() {
  navigate('servers')
}

function refreshConnection(){
  if(!resourceBusy.value && !loadingServers.value) loadServers()
}
onUnmounted(()=>window.removeEventListener('focus',refreshConnection))
onMounted(async () => {
  loadServers()
  window.addEventListener('focus',refreshConnection)
  try {const {data}=await api.get('/workspace'); collapsed.value=data.collapsed;projectId.value=data.projectId}
  catch(e){message.error(messageOf(e))}
  await loadProjects()
  ready.value=true
})
</script>

<template>
  <a-config-provider :locale="locale === 'zh-CN' ? zhCN : enUS" :theme="themeConfig">
    <WindowFrame />
    <div class="app-shell" :class="{ collapsed, home: page === 'home' }">
      <aside class="rail">
        <div class="rail-top"><button class="wordmark" @click="navigate('home')">
          <img :src="appIcon" width="32" height="32" alt="" draggable="false" />
          {{ t('工具冻') }}
        </button>
        <button class="rail-toggle" :disabled="!ready" :aria-expanded="!collapsed" :title="collapsed?t('展开侧栏'):t('收起侧栏')" @click="toggleRail"><MenuUnfoldOutlined v-if="collapsed"/><MenuFoldOutlined v-else/></button></div>
        <nav :aria-label="t('主要功能')">
          <section v-for="group in groups" :key="group.name">
            <small>{{ group.name }}</small>
            <button v-for="item in group.items" :key="item.key" :title="item.title" :aria-label="item.title" :aria-current="page === item.key ? 'page' : undefined" @click="navigate(item.key)">
              <component :is="item.icon" /><span class="nav-label">{{ collapsed ? compactLabels[item.key] || item.title : item.title }}</span>
            </button>
          </section>
        </nav>
        <footer><SafetyCertificateOutlined /> {{ t('本地凭据加密保存') }}</footer>
      </aside>
      <div class="desk">
        <header class="command-bar">
          <span>{{ t('工具冻') }}　/　<b>{{ page === 'dev' ? t('开发者工作台') : current?.title }}</b><template v-if="wizard?.title">　/　{{ wizard.title }}</template></span>
          <div class="bar-actions">
          <button type="button" class="theme-switch language-switch" :aria-label="locale === 'zh-CN' ? 'Switch to English' : '切换到中文'" @click="toggleLanguage">{{ locale === 'zh-CN' ? 'EN' : '中' }}</button>
          <button class="theme-switch" :title="dark ? t('切换到亮色') : t('切换到暗色')" :aria-label="dark ? t('切换到亮色') : t('切换到暗色')" @click="toggleTheme">
            <svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <g v-if="dark"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></g>
              <path v-else d="M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"/>
            </svg>
          </button>
          <ResourcePicker :items="projectItems" :current="projectId" :disabled="!ready || resourceBusy" @select="selectProject" @clear="selectProject(0)" @manage="openResources('projects')" @add="openResources('projects',true)"/>
          <ResourcePicker server :items="serverItems" :current="selectedServer?.id" :loading="loadingServers || !!serverManager?.connectingId" :disabled="resourceBusy" @select="connect" @clear="disconnect" @manage="openServerManager" @add="openResources('servers',true)"/>
          </div>
        </header>
        <main id="main-content">
          <ServerManager ref="serverManager" :visible="page==='servers'" v-model:open="serverManagerOpen" :servers="servers"
            :connected-id="selectedServer?.id" @connected="onConnected" @updated="onServerUpdated" @servers-changed="loadServers" @disconnect="disconnect"/>
          <ProjectManager :server="selectedServer" @busy="taskBusy=$event" v-if="page==='projects'" ref="projectManager" :projects="projects" :current="projectId" @refresh="loadProjects" @select="selectProject"/>
          <a-empty v-else-if="page==='sites' && !selectedServer" :description="t('尚未连接服务器')"><a-button @click="openServerManager">{{ t('选择服务器') }}</a-button></a-empty>
          <ActivityPage @busy="taskBusy=$event" v-else-if="page==='activity'" :pages="groups.flatMap(g=>[...g.items])" :server="selectedServer" :projects="projects"/>
          <MediaTranscriber v-else-if="page === 'media'" />
          <QrcodePreview v-else-if="page === 'qr'" :dark="dark" />
          <LocalizationTool v-else-if="page === 'locale'" />
          <section v-else-if="page === 'analysis'">
            <header class="workspace-heading">
              <div><h1>{{ t('前端源码分析') }}</h1><p>{{ t('搜索接口或页面，查看使用场景和源码位置。') }}</p></div>
            </header>
            <a-empty v-if="!project || (project.root && !project.valid) || (project.kind!=='frontend' && !project.frontend)" :description="!project?t('选择项目'):!project.valid?t('目录失效'):t('请配置前端子目录')">
              <a-button @click="navigate('projects')">{{ t('项目管理') }}</a-button>
            </a-empty>
            <AnalysisWorkspace v-else ref="analysis" :key="project.id" :selected="project" />
          </section>
          <DeveloperConsole v-else-if="page === 'dev'" ref="developer" :key="selectedServer?.id" :server="selectedServer"
            @connect="openServerManager" @disconnect="disconnect" />
          <WebsiteManager v-else-if="page === 'sites' && selectedServer" ref="wizard" :project="project" :projects="projects" :key="selectedServer.id" :server="selectedServer" />
          <section v-else-if="page==='home'" class="overview">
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

    </div>
  </a-config-provider>
</template>
