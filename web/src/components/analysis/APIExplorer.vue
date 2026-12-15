<script setup lang="ts">
import { t, locale } from '../../i18n'
import { onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { ApiOutlined, FileTextOutlined, LinkOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'

const props = defineProps<{ projectId: number; revision: number; pending: boolean; busy: boolean }>()
const emit = defineEmits<{ scan: [] }>()
function search() {
  if (props.busy || loading.value) return
  if (props.pending) emit('scan')
  else load()
}
type Mode = 'apis' | 'pages' | 'routes'
const mode = ref<Mode>('apis')
const query = ref('')
const method = ref('')
const status = ref('')
const rows = ref<any[]>([])
const summary = ref<any>()
const detail = ref<any>()
const loading = ref(false)

async function load() {
  loading.value = true; detail.value = undefined
  try {
    const params: Record<string, string | number> = { projectId: props.projectId }
    if (query.value) params[mode.value === 'apis' ? 'path' : 'query'] = query.value
    if (method.value && mode.value === 'apis') params.method = method.value
    if (status.value && mode.value === 'apis') params.status = status.value
    const [list, impact] = await Promise.all([api.get(`/analysis/${mode.value}`, { params }), api.get(`/analysis/projects/${props.projectId}/impact-summary`)])
    rows.value = list.data; summary.value = impact.data
  } catch (error) { message.error(messageOf(error)) }
  finally { loading.value = false }
}

async function openDetail(row: any) {
  try {
    if (mode.value === 'apis') detail.value = (await api.get(`/analysis/apis/${row.id}/usages`, { params: status.value ? { status: status.value } : {} })).data
    else if (mode.value === 'pages') detail.value = (await api.get(`/analysis/pages/${row.id}/apis`)).data
    else detail.value = (await api.get(`/analysis/routes/${row.id}/pages`)).data
  } catch (error) { message.error(messageOf(error)) }
}

watch(() => props.projectId, load)
watch(mode, load)
watch(() => props.revision, load)
onMounted(load)
</script>

<template>
  <details class="api-explorer" open>
    <summary><span><ApiOutlined /><span><strong>{{ t('接口影响查询') }}</strong><small>{{ t('接口、页面和路由双向查询，展示最短依赖链与源码证据') }}</small></span></span><span v-if="summary?.ready">{{ summary.endpoints }} {{ t('接口 ·') }} {{ summary.pages }} {{ t('页面 ·') }} {{ summary.routeLinks }} {{ t('路由关联 ·') }} {{ new Date(summary.scannedAt).toLocaleString(locale) }}</span></summary>
    <div class="api-explorer-body">
      <div class="api-explorer-tabs"><button :class="{ active: mode === 'apis' }" @click="mode = 'apis'"><ApiOutlined />{{ t('接口') }}</button><button :class="{ active: mode === 'pages' }" @click="mode = 'pages'"><FileTextOutlined />{{ t('页面') }}</button><button :class="{ active: mode === 'routes' }" @click="mode = 'routes'"><LinkOutlined />{{ t('路由') }}</button></div>
      <div class="api-search-row"><a-input v-model:value="query" allow-clear :placeholder="mode === 'apis' ? t('输入接口路径，例如 /api/users') : mode === 'pages' ? t('输入页面文件路径') : t('输入路由、名称或组件')" @press-enter="search"><template #prefix><SearchOutlined /></template></a-input><a-select v-if="mode === 'apis'" v-model:value="method" allow-clear :placeholder="t('方法')" :options="['GET','POST','PUT','PATCH','DELETE'].map(value => ({ value }))" /><a-select v-if="mode === 'apis'" v-model:value="status" allow-clear :placeholder="t('状态')" :options="[{value:'active',label:t('有效')},{value:'conditional',label:t('条件调用')},{value:'commented',label:t('注释')},{value:'unresolved',label:t('动态未解析')}]" /><a-button type="primary" :loading="loading || busy" @click="search">{{ pending ? t('扫描并查询') : t('查询') }}</a-button></div>
      <a-alert v-if="busy || pending" type="info" show-icon
        :message="busy ? t('正在选择或扫描源码，完成后自动查询') : t('已选择 ZIP，点击「扫描并查询」即可查看结果')" />
      <a-alert v-else-if="!summary?.ready" type="info" show-icon :message="loading ? t('正在读取扫描结果…') : t('请先在「源码静态扫描」中选择本机目录或 ZIP')" />
      <div v-else class="api-explorer-layout">
        <div class="api-result-list">
          <a-empty v-if="!rows.length" :description="t('没有符合条件的结果')" />
          <button v-for="row in rows" :key="row.id" @click="openDetail(row)"><template v-if="mode === 'apis'"><i :class="`method-${row.method.toLowerCase()}`">{{ row.method }}</i><span><strong>{{ row.path }}</strong><small>{{ row.usageCount }} {{ t('处调用 ·') }} {{ row.directPageCount }} {{ t('个直接页面') }}{{ row.dynamic ? t(' · 动态路径') : '' }}</small></span></template><template v-else-if="mode === 'pages'"><FileTextOutlined /><span><strong>{{ row.path.split('/').pop() }}</strong><small>{{ row.path }}</small></span></template><template v-else><LinkOutlined /><span><strong>{{ row.name || row.path }}</strong><small>{{ row.path }} · {{ row.componentKey || t('未配置组件') }}</small></span></template></button>
        </div>
        <section class="api-impact-detail">
          <a-empty v-if="!detail" :description="t('选择一项查看调用证据和影响范围')" />
          <template v-else-if="mode === 'apis'"><header><strong>{{ detail.endpoint.method }} {{ detail.endpoint.path }}</strong><small>{{ detail.impacts.length }} {{ t('条页面影响证据') }}</small></header><a-empty v-if="!detail.impacts.length" :description="t('当前筛选状态下没有调用证据')" /><article v-for="(impact, index) in detail.impacts" :key="index"><div><span :class="`usage-${impact.usage.status}`">{{ ({ active: t('有效'), conditional: t('条件调用'), commented: t('注释'), unresolved: t('动态未解析') } as Record<string,string>)[impact.usage.status] || impact.usage.status }}</span><strong>{{ impact.page?.path || impact.usage.file }}</strong><small>{{ impact.usage.file }}:{{ impact.usage.line }} · {{ impact.usage.evidence }} {{ t('· 置信度') }} {{ Math.round(impact.usage.confidence * 100) }}%</small></div><code>{{ impact.chain.join(' → ') }}</code><p v-if="impact.routes.length">{{ t('路由：') }}{{ impact.routes.map((route:any) => route.path).join(', ') }}</p><p v-if="impact.conditions.length">{{ t('条件：') }}{{ impact.conditions.map((item:any) => `${item.kind}:${item.value}`).join(', ') }}</p></article></template>
          <template v-else-if="mode === 'pages'"><header><strong>{{ detail.page.path }}</strong><small>{{ detail.apis.length }} {{ t('个关联接口') }}</small></header><article v-for="(item, index) in detail.apis" :key="index"><div><span :class="`usage-${item.usage.status}`">{{ item.endpoint.method }}</span><strong>{{ item.endpoint.path }}</strong><small>{{ item.usage.file }}:{{ item.usage.line }} {{ t('· 置信度') }} {{ Math.round(item.usage.confidence * 100) }}%</small></div><code>{{ item.chain.join(' → ') }}</code></article></template>
          <template v-else><header><strong>{{ detail.route.path }}</strong><small>{{ detail.pages.length }} {{ t('个关联源码页面') }}</small></header><article v-for="(item, index) in detail.pages" :key="index"><div><span>{{ item.source === 'manual' ? t('手动') : item.source === 'auto' ? t('自动') : item.source }}</span><strong>{{ item.page.path }}</strong><small>{{ t('关联置信度') }} {{ Math.round(item.confidence * 100) }}%</small></div></article></template>
        </section>
      </div>
    </div>
  </details>
</template>
