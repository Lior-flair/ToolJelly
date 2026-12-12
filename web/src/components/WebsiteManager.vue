<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { message } from 'ant-design-vue'
import { ArrowLeftOutlined, PlusOutlined, ReloadOutlined, SearchOutlined, ExportOutlined, CopyOutlined, GlobalOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import type { NginxBlock, Server } from '../types'
import { siteNameOf, siteURL } from '../sites'
import DeployWizard from './DeployWizard.vue'
import FieldHint from './FieldHint.vue'

const columns = [
  ['网站名称', 'Nginx server 配置块，优先显示页面标题，其次使用目录名。'],
  ['访问地址', '按服务器 IP 和 listen 端口生成。若 server_name 绑定域名，请使用实际域名访问。'],
  ['端口', 'Nginx listen，网站监听的端口。'],
  ['网站目录', 'Nginx root，更新时会替换此目录下的全部文件。'],
] as const
const props = defineProps<{ server: Server }>()
const sites = shallowRef<NginxBlock[]>([])
const query = ref('')
const loading = ref(false)
const failure = ref('')
const selected = shallowRef<NginxBlock>()
const wizard = ref<InstanceType<typeof DeployWizard>>()
const busy = computed(() => !!wizard.value?.busy)


const action = shallowRef<{ mode: 'create' | 'replace'; site?: NginxBlock; title: string }>()
const title = computed(() => action.value?.title)
defineExpose({ busy, title, close })
let listScroll = 0
const url = (site: NginxBlock) => siteURL(props.server, site.listenPort, site.raw)
const filtered = computed(() => sites.value.filter(site =>
  [siteNameOf(site), site.rootPath, url(site), site.listenPort].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())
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
  action.value = { mode, site, title: mode === 'replace' ? '更新网站' : site ? '基于此网站新建' : '新建网站' }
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
  if (busy.value) return message.info('请先完成或取消发布')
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
    message.success('访问地址已复制')
  } catch { message.info('请选中地址手动复制') }
}
</script>

<template>
  <section>
    <template v-if="!action">
    <header class="workspace-heading">
      <div><h1>网站管理</h1><p>{{ server.name || server.ip }} · {{ sites.length }} 个网站</p></div>
      <a-button type="primary" :disabled="loading || !!failure" @click="open('create')"><PlusOutlined /> 新建网站</a-button>
    </header>
    <div class="glass-panel inventory">
      <div class="toolbar">
        <a-input v-model:value="query" placeholder="搜索网站名称、地址、端口或目录" allow-clear aria-label="搜索网站">
          <template #prefix><SearchOutlined /></template>
        </a-input>
        <a-button :loading="loading" @click="refresh"><ReloadOutlined /> 刷新</a-button>
      </div>
      <a-skeleton v-if="loading" active :paragraph="{ rows: 5 }" />
      <a-alert v-else-if="failure" type="error" show-icon message="读取网站列表失败" :description="failure" />
      <a-empty v-else-if="!filtered.length" :description="sites.length ? '没有匹配的网站' : '暂无网站，可直接新建第一个网站'">
        <a-button v-if="sites.length" @click="query = ''">清空搜索</a-button>
        <a-button v-else type="primary" @click="open('create')">新建第一个网站</a-button>
      </a-empty>
      <div v-else class="rows">
        <table>
          <thead><tr>
            <th v-for="[title, hint] in columns" :key="title">{{ title }}<FieldHint :text="hint" /></th>
            <th>操作</th>
          </tr></thead>
          <tbody>
            <tr v-for="site in filtered" :key="site.file + ':' + site.index" :class="{ active: selected === site }" @click="toggle(site)">
              <td><span class="mobile-label">{{ columns[0][0] }}<FieldHint :text="columns[0][1]" /></span><button class="choose" :disabled="!site.rootPath || site.listenPort <= 0" :aria-pressed="selected === site">
                <i></i><GlobalOutlined />{{ siteNameOf(site) }}
              </button></td>
              <td v-for="(value,i) in [url(site) || '未配置', site.listenPort || '—', site.rootPath || '无网站目录，仅可查看']" :key="i">
                <span class="mobile-label">{{ columns[i+1][0] }}<FieldHint :text="columns[i+1][1]" /></span>
                {{ value }}
              </td>
              <td><div v-if="url(site)" class="links" @click.stop>
                <a-button type="text" aria-label="复制地址" title="复制地址" @click="copy(site)"><CopyOutlined /></a-button>
                <a-button type="link" @click="visit(site)">访问 <ExportOutlined /></a-button>
              </div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <footer v-if="filtered.length && !loading" class="selection">
        <span v-if="selected">已选择 <strong>{{ siteNameOf(selected) }}</strong> · {{ selected.listenPort }}</span>
        <span v-else>选择网站可更新内容或沿用其配置新建，也可以直接新建。</span>
        <template v-if="selected">
          <a-button type="text" @click="selected = undefined">取消选择</a-button>
          <a-button @click="open('create', selected)">基于此网站新建</a-button>
          <a-button type="primary" @click="open('replace', selected)">更新网站</a-button>
        </template>
      </footer>
    </div>
    </template>
    <div v-else class="publish-page">
      <button class="return-sites" :disabled="busy" @click="close"><ArrowLeftOutlined /> 返回网站列表</button>
      <header v-if="wizard?.phase === 'form' || !wizard" class="workspace-heading">
        <div><h1 id="publish-heading" tabindex="-1">{{ action.title }}</h1>
          <p>{{ server.name || server.ip }} · {{ action.site ? siteNameOf(action.site) + '　:' + action.site.listenPort : '使用默认静态网站配置' }}</p>
        </div>
      </header>
      <DeployWizard ref="wizard" :server="server" :mode="action.mode" :service="action.site"
        @published="published" @finished="close" />
    </div>
  </section>
</template>

<style scoped>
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
