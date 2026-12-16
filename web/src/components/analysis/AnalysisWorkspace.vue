<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { message } from 'ant-design-vue'
import { SearchOutlined, ReloadOutlined, PlusOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'
import { t } from '../../i18n'
import SourceScanPanel from './SourceScanPanel.vue'
import MenuImport from './MenuImport.vue'
import type { MenuSource } from './menuSource'
import { matchMenus, menuNames, type Menu, type MenuIndex, type Match } from './menus'

type Project = { id: number; name: string }
type Row = {
  menu?: Match
  originalTitle?: string
  path: string; method: string; page: string; title: string; route: string
  event: string; label: string; handler: string; symbol: string
  file: string; line: number; callFile?: string; callLine?: number; chain: string[]
  confidence: 'confirmed' | 'inferred' | 'unknown'; indirect: boolean
}
type Lookup = Omit<MenuIndex,'rows'> & { scan: { completedAt: string; warningCount: number }; rows: Row[] }

const projects = ref<Project[]>([])
const project = ref<number>()
const name = ref('')
const creating = ref(false)
const scanning = ref(false)
const loading = ref(true)
const failed = ref(false)
const refresh = ref(false)
const lookup = shallowRef<Lookup>()
const query = ref('')
const detail = ref<Row>()
const limit = ref(40)
const filter = ref<{ key: 'page' | 'path'; row: Row }>()
const locked = computed(() => scanning.value || creating.value || loading.value)
const modal = ref(false)
const importing = ref(false)
function applyMenus(menus: Menu[], source?: MenuSource) {
  if (lookup.value) lookup.value = {...lookup.value,menus,menuSource:source || lookup.value.menuSource}
  importing.value = false
  filter.value = undefined
}
const indexed = computed<Row[]>(() => {
  const index = lookup.value
  if (!index?.menus?.length) return index?.rows || []
  const resolve = menuNames(index,matchMenus(index,index.menus))
  return index.rows.flatMap<Row>(row => {
    const menus = resolve(row.page)
    if (!menus.length) return [row]
    return menus.map(menu => ({
      ...row, menu, originalTitle:row.title, title:menu.title, route:menu.path || row.route,
      indirect:row.indirect || row.page !== menu.file,
      confidence:row.confidence === 'unknown' ? 'unknown' : menu.status === 'guess' || row.page !== menu.file ? 'inferred' : row.confidence,
    }))
  })
})
const options = computed(() => projects.value.map(p => ({ label: p.name, value: p.id })))

async function load() {
  loading.value = true
  failed.value = false
  lookup.value = undefined
  query.value = ''
  filter.value = detail.value = undefined
  refresh.value = false
  try {
    if (!project.value) {
      projects.value = (await api.get('/analysis/projects')).data || []
      const last = Number(sessionStorage.getItem('analysis-project'))
      project.value = projects.value.find(p => p.id === last)?.id ?? projects.value[0]?.id
    }
    if (project.value) {
      sessionStorage.setItem('analysis-project', String(project.value))
      const response = await api.get('/analysis/projects/' + project.value + '/lookup')
      if (response.status === 200) lookup.value = response.data
    }
  } catch (error) {
    failed.value = true
    message.error(messageOf(error))
  } finally { loading.value = false }
}
async function create() {
  if (!name.value.trim() || locked.value) return
  creating.value = true
  try {
    const { data } = await api.post('/analysis/projects', { name: name.value.trim(), key: 'web-' + Date.now() })
    projects.value.unshift(data)
    project.value = data.id
    modal.value = false
    name.value = ''
    await load()
  } catch (error) { message.error(messageOf(error)) }
  finally { creating.value = false }
}
onMounted(load)

function buttonLabel(label: string) {
  const key = label.match(/^\{\{\s*\$?t\(\s*['"]([^'"]+)['"]\s*\)\s*\}\}$/)?.[1]
  if (!key) return label
  const actions: Record<string, string> = {
    reset: t('重置'), submit: t('提交'), inquire: t('查询'), search: t('查询'),
    close: t('关闭'), closeRefresh: t('关闭并刷新'), cancel: t('取消'), add: t('新增'),
    delete: t('删除'), save: t('保存'), exportLst: t('导出'), export: t('导出'),
  }
  const suffix = key.split('.').pop() || key
  return Object.hasOwn(actions, suffix) ? actions[suffix] : key
}
function trigger(r: Row) {
  const events: Record<string, string> = {
    load: t('页面加载'), click: t('点击'), submit: t('提交'), change: t('值变化'), search: t('查询'), open: t('打开'),
  }
  return [events[r.event] || t('待确认'), buttonLabel(r.label)].filter(Boolean).join(' ')
}
function purpose(r: Row) {
  const action: Record<string, string> = {
    GET: t('获取'), POST: t('提交'), PUT: t('更新'), PATCH: t('更新'), DELETE: t('删除'),
  }
  const parts = r.path.split('/').filter(p => p && !p.includes('{'))
  const resource = parts.at(-2) || ''
  const last = parts.at(-1) || r.symbol
  const kinds: Record<string, string> = {
    list: t('列表'), page: t('列表'), detail: t('详情'), options: t('选项'), tree: t('树形数据'),
  }
  const kind = kinds[last.toLowerCase()]
  const subject = kind ? [resource, kind].filter(Boolean).join(' ')
    : resource && /^(remove|delete|create|add|update|save)$/i.test(last) ? resource : last
  return [buttonLabel(r.label) || action[r.method] || r.method, subject].filter(Boolean).join(' ')
}
function confidence(r: Row) {
  return { confirmed: t('已确认'), inferred: t('推断'), unknown: t('待确认') }[r.confidence]
}
function endpoint(r: Row) { return r.method + ' ' + r.path }
function narrow(key: 'page' | 'path', row: Row) {
  query.value = ''
  filter.value = { key, row }
  detail.value = undefined
}
function matchesPath(path: string, q: string) {
  if (!path.includes('{') || !q.includes('/')) return false
  const parts = path.toLowerCase().split('/').filter(Boolean)
  const input = q.split('/').filter(Boolean).slice(-parts.length)
  return parts.length === input.length && parts.every((p, i) => p === input[i] || /^\{[^}]+\}$/.test(p))
}
const rows = computed(() => {
  const q = query.value.trim().toLowerCase().replace(/^https?:\/\/[^/]+/, '').split(/[?#]/)[0]
  const f = filter.value
  return indexed.value.filter(r => {
    if (f) return f.key === 'page' ? (r.menu?.file || r.page) === (f.row.menu?.file || f.row.page) && r.menu?.title === f.row.menu?.title && r.menu?.path === f.row.menu?.path : endpoint(r) === endpoint(f.row)
    return !q || [endpoint(r), r.title, r.originalTitle || '', r.menu?.component || '', r.page, r.route, r.label, r.symbol, r.handler, trigger(r), purpose(r), ...r.chain]
      .some(value => value.toLowerCase().includes(q)) || matchesPath(r.path, q)
  })
})
const counts = computed(() => t('{0} 个接口 · {1} 个页面 · {2} 条记录',
  new Set(rows.value.map(endpoint)).size, new Set(rows.value.map(r => r.menu?.file || r.page).filter(Boolean)).size, rows.value.length))
watch(rows, () => { limit.value = 40 })
</script>

<template>
  <div class="lookup">
    <div class="toolbar">
      <a-select v-if="projects.length" v-model:value="project" :options="options" :disabled="locked"
        :aria-label="t('选择项目')" style="width:190px" @change="load" />
      <a-input v-if="lookup" v-model:value="query" allow-clear size="large" class="search"
        :placeholder="t('搜索接口地址、页面、路由或按钮名称')" @change="filter = undefined">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <a-button v-if="projects.length" :disabled="locked" @click="modal = true"><PlusOutlined />{{ t('新建项目') }}</a-button>
      <a-button v-if="lookup" :disabled="locked" @click="importing = true">{{ t('导入菜单') }}</a-button>
      <a-button v-if="lookup" :disabled="locked" @click="refresh = !refresh"><ReloadOutlined />{{ t('刷新索引') }}</a-button>
    </div>
    <a-skeleton v-if="loading" active />
    <a-button v-else-if="failed" @click="load">{{ t('重试') }}</a-button>
    <div v-else-if="!project" class="intro">
      <h3>{{ t('新建项目') }}</h3>
      <a-input v-model:value="name" :placeholder="t('项目名称')" :maxlength="80" @press-enter="create" />
      <a-button type="primary" :loading="creating" :disabled="!name.trim()" @click="create">{{ t('下一步') }}</a-button>
    </div>
    <div v-else-if="!lookup || refresh" class="setup">
      <div><strong>{{ lookup ? t('重新选择该项目的源码') : t('扫描源码，建立查询索引') }}</strong>
        <small>{{ t('目录只读，不上传、不复制源码，不执行项目脚本。ZIP 最大 500 MB。') }}</small>
      </div>
      <SourceScanPanel :key="project" :project-id="project" @busy="scanning = $event" @completed="load" />
    </div>
    <template v-if="lookup && !scanning">
      <div class="summary">
        <a-button v-if="filter" size="small" @click="filter = undefined">
          {{ filter.key === 'page' ? filter.row.title : endpoint(filter.row) }} ×
        </a-button>
        <strong>{{ counts }}</strong>
        <small>{{ t('索引更新于') }} {{ new Date(lookup.scan.completedAt).toLocaleString() }}
          <span v-if="lookup.scan.warningCount">{{ t(' · {0} 条扫描警告', lookup.scan.warningCount) }}</span>
        </small>
      </div>
      <a-empty v-if="!rows.length" :description="t('当前分析范围内未发现引用')" />
      <template v-else>
        <div class="results">
          <div class="row headings"><span>{{ t('页面') }}</span><span>{{ t('接口') }}</span><span>{{ t('用途推断') }}</span><span>{{ t('触发时机') }}</span><span>{{ t('调用关系') }}</span></div>
          <div v-for="(r,i) in rows.slice(0, limit)" :key="i" class="row">
            <div>
              <button v-if="r.page" @click="narrow('page', r)">{{ r.title }}</button>
              <span v-else>{{ t('未关联页面') }}</span>
              <small>{{ r.route || r.page }}</small>
              <small v-if="r.menu && r.menu.file !== r.page">{{ r.originalTitle }}</small>
            </div>
            <button @click="narrow('path', r)"><b>{{ r.method }}</b> {{ r.path }}</button>
            <span>{{ purpose(r) }}</span>
            <span>{{ trigger(r) }}</span>
            <div><span :class="r.confidence">{{ confidence(r) }}</span>
              <small v-if="r.page">{{ r.indirect ? t('间接调用') : t('直接调用') }}</small></div>
            <button @click="detail = r">{{ t('详情') }} ›</button>
          </div>
        </div>
        <a-button v-if="rows.length > limit" @click="limit += 40">{{ t('加载更多') }}</a-button>
      </template>
    </template>
    <MenuImport v-if="importing && lookup && project" :index="lookup" :project="project" @close="importing = false" @applied="applyMenus" />
    <a-modal v-model:open="modal" :title="t('新建项目')" :confirm-loading="creating" :ok-button-props="{ disabled: !name.trim() }" @ok="create">
      <a-input v-model:value="name" :placeholder="t('项目名称')" :maxlength="80" @press-enter="create" />
    </a-modal>
    <a-drawer :open="!!detail" :title="t('调用详情')" width="min(460px, 95vw)" @close="detail = undefined">
      <div v-if="detail" class="detail">
        <h3>{{ detail.title || t('未关联页面') }}</h3>
        <small>{{ detail.route }}</small>
        <div v-if="detail.menu">
          <small>{{ t('菜单匹配') }} · {{ detail.menu.status === 'guess' || detail.menu.file !== detail.page ? t('推断') : detail.menu.status === 'manual' ? t('手动') : t('已确认') }}</small>
          <code>{{ detail.menu.file }}</code>
        </div>
        <button @click="narrow('path', detail)">{{ endpoint(detail) }}</button>
        <small>{{ t('用途推断') }}</small>{{ purpose(detail) }}
        <small>{{ t('触发时机') }}</small>{{ trigger(detail) }}
        <small>{{ t('调用关系') }}</small>{{ confidence(detail) }}
        <p>{{ t('可信度仅表示页面与接口的关联。用途和触发时机由源码推断。') }}</p>
        <details><summary>{{ t('源码定位') }}</summary>
          <div v-for="(file,i) in [...detail.chain].reverse()" :key="file" class="location">
            <small>{{ i === detail.chain.length - 1 ? t('接口定义') : i === 0 ? t('页面') : t('依赖文件') }}</small>
            <code>{{ file }}{{ i === detail.chain.length - 1 ? ':' + detail.line : file === detail.callFile && detail.callLine ? ':' + detail.callLine : '' }}</code>
          </div>
          <p>{{ [...new Set([detail.handler, detail.symbol].filter(name => name && !/^(if|for|while|switch|catch|with|do|return)$/.test(name)))].join(' → ') }}</p>
        </details>
      </div>
    </a-drawer>
  </div>
</template>

<style scoped>
.lookup,.intro,.detail { display:grid; gap:18px; min-width:0; color:var(--text); overflow-wrap:anywhere }
.lookup { grid-template-columns:minmax(0,1fr); background:var(--surface); padding:22px; border:1px solid var(--border); border-radius:16px }
.toolbar,.summary,.setup { display:flex; align-items:center; gap:12px; flex-wrap:wrap }
.summary,.setup { justify-content:space-between }
.intro { margin:32px auto; width:min(360px,100%); text-align:center }
.setup { padding:24px 0 }
.search { flex:1 1 280px }
.results { overflow:auto }
.row { display:grid; grid-template-columns:1.1fr 1.7fr 1fr 1fr .65fr 52px; min-width:720px; gap:16px; align-items:center; border-top:1px solid var(--border); padding:16px 12px }
.row:hover,.headings { background:var(--surface-soft) }
small,.headings,.detail p { color:var(--muted); font-size:13px }
small { display:block; margin-top:4px }
button:not(.ant-btn) { border:0; background:none; padding:0; cursor:pointer; color:var(--accent); text-align:left; overflow-wrap:anywhere }
button:hover:not(.ant-btn) { text-decoration:underline }
b { color:var(--accent-2); font:600 12px monospace }
.confirmed { color:var(--success) }
.unknown { color:var(--muted) }
.detail { gap:10px }
.detail summary { cursor:pointer; font-weight:600 }
.location { padding:12px 0; border-bottom:1px solid var(--border); user-select:text }
</style>
