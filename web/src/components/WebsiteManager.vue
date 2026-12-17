<script setup lang="ts">
import { t } from '../i18n'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { message } from 'ant-design-vue'
import { ArrowLeftOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, ExportOutlined, CopyOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import { canPublish, environments, type Project, type SiteBinding } from '../resources'
import type { NginxBlock, Server } from '../types'
import { siteNameOf, siteURL } from '../sites'
import DeployWizard from './DeployWizard.vue'
import FieldHint from './FieldHint.vue'

const columns = computed(() => ([
  [t('网站名称'), t('Nginx server 配置块，优先显示页面标题，其次使用目录名。')],
  [t('访问地址'), t('按服务器 IP 和 listen 端口生成。若 server_name 绑定域名，请使用实际域名访问。')],
  [t('端口'), t('Nginx listen，网站监听的端口。')],
  [t('网站目录'), t('Nginx root，更新时会替换此目录下的全部文件。')],
] as const))
const props = defineProps<{ server: Server; project?: Project; projects: Project[] }>()
const sites = shallowRef<NginxBlock[]>([])
const query = ref('')
const loading = ref(false)
const failure = ref('')
const selected = shallowRef<NginxBlock>()
const bindings = ref<SiteBinding[]>([])
const linking = ref(false)
const savingLink = ref(false)
const linkEnv = ref('other')
function binding(site?: NginxBlock) {
  return site && bindings.value.find(b => b.port === site.listenPort && b.root === site.rootPath)
}
function linkLabel(site:NginxBlock) {
  const link = binding(site)
  if (!link) return ''
  const name = props.projects.find(p=>p.id===link.projectId)?.name
  return (name || '—')+' · '+environments.value[link.environment]
}
function editLink(){
  linkEnv.value = binding(selected.value)?.environment || props.server.environment || 'other'
  linking.value = true
}
async function saveLink(unlink=false) {
  const site = selected.value
  if (!site || savingLink.value || (!unlink && !canPublish(props.project))) return
  savingLink.value = true
  try {
    await api.put('/servers/'+props.server.id+'/bindings',{
      projectId: unlink ? 0 : props.project?.id, environment:linkEnv.value,
      root:site.rootPath, port:site.listenPort,
    })
    linking.value=false
    await refresh()
  } catch(e) { message.error(messageOf(e)) }
  finally { savingLink.value=false }
}
const wizard = ref<InstanceType<typeof DeployWizard>>()
const busy = computed(() => !!wizard.value?.busy)


const action = shallowRef<{ mode: 'create' | 'replace'; site?: NginxBlock }>()
const title = computed(() => !action.value ? undefined : action.value.mode === 'replace' ? t('更新网站') : action.value.site ? t('基于此网站新建') : t('新建网站'))
defineExpose({ busy, title, close })
let listScroll = 0
const url = (site: NginxBlock) => siteURL(props.server, site.hostPort ?? site.listenPort, site.raw)
const filtered = computed(() => sites.value.filter(site =>
  [siteNameOf(site), site.rootPath, linkLabel(site), url(site), site.listenPort].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())
))
watch(filtered, rows => {
  if (selected.value && !rows.includes(selected.value)) selected.value = undefined
})

async function refresh() {
  if (loading.value) return
  loading.value = true
  selected.value = undefined
  failure.value = ''
  try {
    const { data } = await api.get<NginxBlock[] | null>('/servers/' + props.server.id + '/nginx')
    bindings.value = (await api.get<SiteBinding[]>('/servers/'+props.server.id+'/bindings')).data || []
    sites.value = [...(data ?? [])].sort((a,b) => a.listenPort - b.listenPort)
  } catch (err) {
    sites.value = []
    failure.value = messageOf(err)
  } finally { loading.value = false }
}
onMounted(() => {
  refresh()
  window.addEventListener('popstate', onHistory)
})
onUnmounted(() => {
  window.removeEventListener('popstate', onHistory)
  if (history.state?.publish) history.replaceState(null, '', location.pathname + location.search)
})

function toggle(site: NginxBlock) {
  if (!site.rootPath || site.listenPort <= 0) return
  selected.value = selected.value === site ? undefined : site
}
function open(mode: 'create' | 'replace', site?: NginxBlock) {
  if (mode === 'replace' && !site) return
  listScroll = window.scrollY
  history.pushState({ publish: true, server: props.server.id, mode, file: site?.file, index: site?.index }, '', '#/sites/' + (mode === 'replace' ? 'update' : site ? 'clone' : 'create'))
  showForm(mode, site)
}
function showForm(mode: 'create' | 'replace', site?: NginxBlock) {
  action.value = { mode, site }
  nextTick(() => { window.scrollTo(0,0); document.getElementById('publish-heading')?.focus() })
}
function onHistory(event: PopStateEvent) {
  if (busy.value) {
    if (!event.state?.publish) history.forward()
    return
  }
  const route = event.state
  if (route?.publish && route.server === props.server.id) {
    const site = sites.value.find(item => item.file === route.file && item.index === route.index)
    if ((route.file || route.mode === 'replace') && !site) return history.back()
    showForm(route.mode, site)
    return
  }
  action.value = undefined
  nextTick(() => window.scrollTo(0, listScroll))
}
function close() {
  if (busy.value) return message.info(t('请先完成或取消发布'))
  if (!action.value) return
  history.back()
}
function published() {
  query.value = ''
  refresh()
}
async function visit(site: NginxBlock) {
  try { await api.post('/system/open-url', { url: url(site) }) }
  catch { window.open(url(site), '_blank', 'noopener,noreferrer') }
}
async function copy(site: NginxBlock) {
  try {
    await navigator.clipboard.writeText(url(site))
    message.success(t('访问地址已复制'))
  } catch { message.info(t('请选中地址手动复制')) }
}
</script>

<template>
  <section>
    <template v-if="!action">
    <header class="workspace-heading">
      <div><h1>{{ t('网站管理') }}</h1><p>{{ server.name || server.ip }} · {{ t('网站数：{0}', sites.length) }}</p></div>
      <a-button type="primary" :disabled="loading || !!failure" @click="open('create')"><PlusOutlined /> {{ t('新建网站') }}</a-button>
    </header>
    <div class="glass-panel inventory">
      <div class="toolbar">
        <a-input v-model:value="query" :placeholder="t('搜索网站名称、地址、端口或目录')" allow-clear :aria-label="t('搜索网站')">
          <template #prefix><SearchOutlined /></template>
        </a-input>
        <a-button :loading="loading" @click="refresh"><ReloadOutlined /> {{ t('刷新') }}</a-button>
      </div>
      <a-skeleton v-if="loading" active :paragraph="{ rows: 5 }" />
      <a-alert v-else-if="failure" type="error" show-icon :message="t('读取网站列表失败')" :description="failure" />
      <a-empty v-else-if="!filtered.length" :description="sites.length ? t('没有匹配的网站') : t('暂无网站，可直接新建第一个网站')">
        <a-button v-if="sites.length" @click="query = ''">{{ t('清空搜索') }}</a-button>
        <a-button v-else type="primary" @click="open('create')">{{ t('新建第一个网站') }}</a-button>
      </a-empty>
      <div v-else class="rows">
        <table>
          <thead><tr>
            <th v-for="[title, hint] in columns" :key="title">{{ title }}<FieldHint :text="hint" /></th>
            <th>{{ t('操作') }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="site in filtered" :key="site.file + ':' + site.index" :class="{ active: selected === site }" @click="toggle(site)">
              <td><span class="mobile-label">{{ columns[0][0] }}<FieldHint :text="columns[0][1]" /></span><button class="choose" :disabled="!site.rootPath || site.listenPort <= 0" :aria-pressed="selected === site">
                <i></i><GlobalOutlined />{{ siteNameOf(site) }}
              </button><small v-if="site.container" class="site-project">Docker · {{ site.container }}{{ site.readOnly ? ' · '+t('仅查看') : '' }}</small><small v-if="binding(site)" class="site-project">{{ linkLabel(site) }}</small></td>
              <td v-for="(value,i) in [url(site) || t('未配置'), site.listenPort || '—', site.rootPath || t('无网站目录，仅可查看')]" :key="i">
                <span class="mobile-label">{{ columns[i+1][0] }}<FieldHint :text="columns[i+1][1]" /></span>
                {{ value }}
              </td>
              <td><div v-if="url(site)" class="links" @click.stop>
                <a-button type="text" :aria-label="t('复制地址')" :title="t('复制地址')" @click="copy(site)"><CopyOutlined /></a-button>
                <a-button type="link" @click="visit(site)">{{ t('访问') }} <ExportOutlined /></a-button>
              </div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <footer v-if="filtered.length && !loading" class="selection">
        <span v-if="selected">{{ t('已选择') }} <strong>{{ siteNameOf(selected) }}</strong> · {{ selected.listenPort }}</span>
        <span v-else>{{ t('选择网站可更新内容或沿用其配置新建，也可以直接新建。') }}</span>
        <template v-if="selected">
          <a-button @click="editLink">{{ t('项目关联') }}</a-button>
          <a-button type="text" @click="selected = undefined">{{ t('取消选择') }}</a-button>
          <a-button @click="open('create', selected)">{{ t('基于此网站新建') }}</a-button>
          <a-button type="primary" :disabled="selected.readOnly" @click="open('replace', selected)">{{ t('更新网站') }}</a-button>
        </template>
      </footer>
    </div>
    <a-modal v-model:open="linking" :title="t('项目关联')" :mask-closable="!savingLink">
      <p>{{ server.name || server.ip }} · {{ selected?.listenPort }} · {{ selected?.rootPath }}</p>
      <p v-if="selected && binding(selected)">{{ t('已关联') }} · {{ linkLabel(selected) }}</p>
      <template v-if="canPublish(project)">
        <p>{{ t('当前项目') }} · {{ project?.name }}</p>
        <a-select v-model:value="linkEnv" style="width:100%" :options="Object.entries(environments).map(([value,label])=>({value,label}))"/>
      </template>
      <p v-else>{{ t('请先选择可发布的前端项目') }}</p>
      <template #footer>
        <a-button v-if="binding(selected)" danger :disabled="savingLink" @click="saveLink(true)">{{ t('解除关联') }}</a-button>
        <a-button :disabled="savingLink" @click="linking=false">{{ t('取消') }}</a-button>
        <a-button type="primary" :loading="savingLink" :disabled="!canPublish(project)" @click="saveLink()">{{ t('关联当前项目') }}</a-button>
      </template>
    </a-modal>
    </template>
    <div v-else class="publish-page">
      <button class="return-sites" :disabled="busy" @click="close"><ArrowLeftOutlined /> {{ t('返回网站列表') }}</button>
      <header v-if="wizard?.phase === 'form' || !wizard" class="workspace-heading">
        <div><h1 id="publish-heading" tabindex="-1">{{ title }}</h1>
          <p>{{ server.name || server.ip }} · {{ action.site ? siteNameOf(action.site) + '　:' + action.site.listenPort : t('使用默认静态网站配置') }}</p>
        </div>
      </header>
      <DeployWizard ref="wizard" :project="project" :binding="action.mode==='replace'?binding(action.site):undefined" :server="server" :mode="action.mode" :service="action.site"
        @published="published" @finished="close" />
    </div>
  </section>
</template>

<style scoped>
.site-project {display:block;color:var(--accent);padding-left:24px;margin-top:5px}
.toolbar,.selection,.links,.choose {display:flex;align-items:center;gap:10px}
.toolbar,.selection {padding:18px 20px;flex-wrap:wrap}
.toolbar .ant-input-affix-wrapper {max-width:410px;flex:1}
.inventory :is(.ant-empty,.ant-skeleton,.ant-alert) {margin:32px auto;width:90%}
.rows {overflow-x:auto}
table {width:100%;border-collapse:collapse;font-size:13px;text-align:left}
th,td {border-block:1px solid var(--line);padding:14px 16px;overflow-wrap:anywhere;min-width:84px}
th {background: var(--inset);color:var(--muted);font-weight:500;white-space:nowrap}
td:first-child,td:nth-child(2),td:nth-child(4) {min-width:155px}
td:nth-child(4) {font-family:Consolas,monospace;color:var(--muted)}
td:last-child {width:120px}
tbody tr {cursor:pointer}
tbody tr:hover {background: var(--inset)}
tbody tr.active {background:var(--selected)}
.choose {border:none;padding:0;background:none;color:inherit;cursor:pointer;text-align:left;font-size:14px}
.choose:disabled {opacity:.65;cursor:default}
.choose i {width:15px;height:15px;flex:none;border-radius:50%;border:1px solid var(--quiet)}
.active .choose i {border:4px solid var(--accent)}
.choose .anticon {color:var(--accent)}
.links {gap:2px}
.links .ant-btn {padding:0 6px}
.selection {position:sticky;bottom:0;background:var(--shelf);backdrop-filter:blur(25px);border-radius:0 0 var(--radius) var(--radius);box-shadow:0 -1px var(--line);color:var(--muted)}
.selection>span {margin-right:auto}
.selection strong {color:var(--accent)}
@media(max-width:760px){.selection>span {width:100%}.selection,.toolbar{padding:12px}.selection .ant-btn{padding-inline:7px}}
.mobile-label {display:none}
@media(max-width:760px){
  .rows {overflow:visible}
  table,tbody {display:block}
  thead {display:none}
  tr {display:grid;padding:12px 16px;gap:8px;border-top:1px solid var(--line)}
  tbody tr td:nth-child(n) {display:flex;gap:6px;align-items:center;width:auto;min-width:0;padding:0;border:0;font-family:inherit}
  .mobile-label {display:inline-flex;align-items:center;flex:none;min-width:80px;font-size:12px;color:var(--quiet)}
  .links {margin-left:auto}
  .selection {gap:4px}
}
</style>
