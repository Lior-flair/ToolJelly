<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { api, messageOf } from '../../api'
import { t } from '../../i18n'
import MenuLogin from './MenuLogin.vue'
import type { MenuSource } from './menuSource'
import { matchMenus, menuTitle, mergeMenus, pageFiles, parseMenus, type Menu, type MenuIndex } from './menus'

const props = defineProps<{ index: MenuIndex; project: number }>()
const emit = defineEmits<{ applied: [menus: Menu[], source?: MenuSource]; close: [] }>()
const mode = ref('login')
const sample = JSON.stringify({data:[{menuName:'Admin',path:'/admin',children:[{meta:{title:'Users'},path:'users',component:'admin/Users'}]}]},null,2)
const busy = ref(false)
const source = ref<MenuSource>()
const raw = ref('')
function receive(text:string, location?: MenuSource) {
  raw.value = text
  source.value = location
}
watch(mode, () => { receive(''); busy.value = false })
const input = ref<HTMLInputElement>()
const merge = ref(false)
const saving = ref(false)
const overrides = ref<Record<number,string>>({})
const fields = ref({ title: '', path: '', component: '', children: '' })
const limit = ref(40)
const advanced = ref(false)
const search = ref('')
const files = computed(() => pageFiles(props.index).map(value => ({ label:value, value })))
const parsed = computed(() => {
  if (!raw.value.trim()) return { menus: props.index.menus, error: '' }
  try {
    const items = parseMenus(raw.value,props.index.hints,fields.value)
    if (!items.length) return { menus: [], error: t('没有识别到菜单，请检查响应或展开高级配置。') }
    return { menus: merge.value ? mergeMenus(props.index.menus,items) : items, error: '' }
  } catch { return { menus: [], error: t('JSON 格式有误，请粘贴完整响应。') } }
})
watch(parsed, () => { overrides.value = {}; limit.value = 40; search.value = '' })
const menus = computed(() => parsed.value.menus.map((m,i) =>
  overrides.value[i] !== undefined ? {...m,override:overrides.value[i]} : m))
const matches = computed(() => matchMenus(props.index,menus.value))
const preview = computed(() => {
  return matches.value.map((m,i) => ({
    ...m,i, display: menuTitle(m.title,props.index.hints),
  })).filter(m => [m.display,m.path,m.component,m.file].join(' ').toLowerCase().includes(search.value.trim().toLowerCase()))
})
const summary = computed(() => {
  const all = matches.value
  const guessed = all.filter(m => m.status === 'guess').length
  const missing = all.filter(m => !m.file).length
  return t('共 {0} 项 · 匹配 {1} · 推断 {2} · 待确认 {3}',all.length,all.length-guessed-missing,guessed,missing)
})
async function choose() {
  const file = input.value?.files?.[0]
  if (!file || !input.value) return
  input.value.value = ''
  try {
    if(file.size>10*1024*1024) return message.warning(t('菜单文件不能超过 10 MB'))
    const text = await file.text()
    if (mode.value === 'manual') receive(text)
  } catch (e) { message.error(messageOf(e)) }
}
async function apply() {
  if (busy.value || saving.value || !menus.value.length) return
  const value = menus.value
  saving.value = true
  try {
    const origin = source.value
    await api.put('/analysis/projects/' + props.project + '/menus',{menus:value,source:origin})
    emit('applied',value,origin)
    message.success(t('菜单已应用'))
  } catch (e) { message.error(messageOf(e)) }
  finally { saving.value = false }
}
</script>

<template>
  <a-modal open centered wrap-class-name="jelly-dialog" :body-style="{maxHeight:'68dvh',overflowY:'auto',paddingRight:'8px'}" :title="t('导入菜单')" :width="760" :ok-text="t('应用菜单')" :cancel-text="t('取消')"
    :confirm-loading="saving" :ok-button-props="{disabled: busy || !menus.length || (!raw.trim() && !Object.keys(overrides).length)}" @ok="apply" @cancel="!saving && emit('close')">
    <div class="menu-import">
      <a-radio-group v-model:value="mode" :disabled="saving" option-type="button"
        :options="[{label:t('登录获取'),value:'login'},{label:t('手动导入'),value:'manual'}]" />
      <MenuLogin v-if="mode === 'login'" :hints="index.hints.login" :saved="index.menuSource"
        @result="receive" @busy="busy = $event" />
      <template v-else>
      <div class="line">
        <span>{{ t('粘贴菜单接口响应，或选择本地 JSON 文件。') }}</span>
        <a-button @click="input?.click()">{{ t('选择 JSON') }}</a-button>
        <input hidden ref="input" type="file" accept=".json,application/json" @change="choose" />
      </div>
      <details>
        <summary>{{ t('JSON 示例与字段说明') }}</summary>
        <small>{{ t('支持嵌套数组、平铺的 id / parentId 和外层 data。可在高级配置指定字段路径，例如 meta.title。') }}</small>
        <pre>{{ sample }}</pre>
      </details>
      <a-textarea v-model:value="raw" :rows="3" :placeholder="t('粘贴菜单 JSON，自动预览匹配结果')" />
      </template>
      <small v-if="!index.hints.patterns">{{ t('旧索引仅支持基础匹配。刷新索引后可识别菜单生成规则和语言包。') }}</small>
      <a-checkbox v-if="index.menus.length && raw.trim()" v-model:checked="merge">{{ t('合并已有菜单（不勾选将替换）') }}</a-checkbox>
      <a-alert v-if="parsed.error" type="warning" :message="parsed.error" />
      <template v-if="matches.length && !busy">
        <small v-if="!raw.trim()">{{ t('当前已保存的菜单') }}</small>
        <div class="line"><strong>{{ summary }}</strong>
          <a-input v-model:value="search" allow-clear style="width:200px" :placeholder="t('筛选菜单或文件')" />
        </div>
      </template>
      <details @toggle="advanced = ($event.target as HTMLDetailsElement).open">
        <summary>{{ mode === 'login' ? t('修正菜单匹配') : t('高级配置') }}</summary>
        <small>{{ t('留空自动识别。可指定字段名，或在预览中修正页面。') }}</small>
        <div class="fields">
          <a-input v-model:value="fields.title" :placeholder="t('名称字段')" />
          <a-input v-model:value="fields.path" :placeholder="t('路由字段')" />
          <a-input v-model:value="fields.component" :placeholder="t('组件字段')" />
          <a-input v-model:value="fields.children" :placeholder="t('子菜单字段')" />
        </div>
      </details>
      <div v-if="matches.length && !busy" class="preview">
        <div v-for="m in preview.slice(0,limit)" :key="m.i" class="mapping">
          <div>{{ m.display }}<small>{{ m.path || m.component }}</small></div>
          <a-select v-if="advanced" show-search allow-clear :value="m.override || undefined" :options="files"
            :placeholder="m.file || t('选择页面文件')" :dropdown-match-select-width="false"
            @change="(v: string) => overrides[m.i] = v || ''" />
          <code v-else>{{ m.file || m.component || '—' }}</code>
          <span :class="m.status">{{ m.status === 'manual' ? t('手动') : m.status === 'exact' ? t('已确认') : m.status === 'guess' ? t('推断') : t('待确认') }}</span>
        </div>
        <a-button v-if="preview.length > limit" @click="limit += 40">{{ t('加载更多') }}</a-button>
      </div>
    </div>
  </a-modal>
</template>

<style scoped>
.menu-import { display:grid; gap:12px; padding-top:8px; grid-template-columns:minmax(0,1fr) }
.line,.fields { display:flex; gap:8px; align-items:center; justify-content:space-between; flex-wrap:wrap }
.fields>* { flex:1 1 125px }
.preview { max-height:34vh; overflow:auto }
.mapping { display:grid; grid-template-columns:minmax(0,1fr) minmax(0,1.25fr) 58px; gap:12px; padding:12px 0; border-top:1px solid var(--border); align-items:center; overflow-wrap:anywhere }
small,code { display:block; color:var(--muted); font-size:12px }
small { margin:4px 0 }
summary { cursor:pointer; color:var(--muted) }
.exact,.manual { color:var(--success) }
.missing { color:var(--danger) }
</style>
