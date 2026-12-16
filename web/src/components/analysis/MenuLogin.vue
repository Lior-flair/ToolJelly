<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { api, messageOf } from '../../api'
import { t } from '../../i18n'
import { address, getMenu, suggest, type LoginHints, type MenuSource } from './menuSource'

const props = defineProps<{ hints?: LoginHints; saved?: MenuSource | null }>()
const emit = defineEmits<{ result: [text: string, source?: MenuSource]; busy: [value: boolean] }>()
const hints:LoginHints = {
  environments:props.hints?.environments?.length ? props.hints.environments : [{name:''}],
  login:props.hints?.login || '', endpoints:props.hints?.endpoints || [],
}
const env = ref(Math.max(0,hints.environments.findIndex(item => {
  const candidate = suggest(hints,item)
  return props.saved && address(candidate.site) === props.saved.site &&
    address(candidate.endpoint,props.saved.site) === props.saved.endpoint
})))
const guess = computed(() => suggest(hints,hints.environments[env.value]))
const site = ref(props.saved?.site || guess.value.site)
const endpoint = ref(props.saved?.endpoint || guess.value.endpoint)
const method = ref<MenuSource['method']>(props.saved?.method || guess.value.method)
const loginURL = computed(() => address(site.value.trim()))
const menuURL = computed(() => address(endpoint.value.trim(),loginURL.value || undefined))
const expanded = ref(false)
const waiting = ref(false)
const reading = ref(false)
const error = ref('')
const received = ref(false)
const ready = computed(() => !!loginURL.value && !!menuURL.value)
const differentOrigin = computed(() => ready.value && new URL(menuURL.value).origin !== new URL(loginURL.value).origin)
let request: AbortController | undefined
let timer: number | undefined
let deadline = 0
let popup: Window | null = null

function stop() {
  window.clearTimeout(timer)
  window.removeEventListener('focus',returned)
  request?.abort()
  request = undefined
  popup = null
  waiting.value = reading.value = false
  emit('busy',false)
}
function reset() {
  stop()
  error.value = ''
  received.value = false
  emit('result','')
}
watch(env, () => {
  site.value = guess.value.site
  endpoint.value = guess.value.endpoint
  method.value = guess.value.method
  expanded.value = !endpoint.value
})
watch([site, endpoint, method], reset)
onBeforeUnmount(stop)

function returned() {
  if (waiting.value && !reading.value) void read(true)
}
function schedule() {
  window.clearTimeout(timer)
  timer = window.setTimeout(() => {
    if (Date.now() >= deadline) {
      stop()
      error.value = t('等待登录超时，可在登录后重新获取。')
    } else if (method.value === 'GET' || popup?.closed) void read(true)
    else schedule()
  },4000)
}

async function read(automatic = false) {
  if (!ready.value || reading.value) return
  if (!waiting.value) reset()
  window.clearTimeout(timer)
  const source = {site:loginURL.value,endpoint:menuURL.value,method:method.value}
  error.value = ''
  reading.value = true
  emit('busy',true)
  const current = request = new AbortController()
  const timeout = window.setTimeout(() => current.abort(),12000)
  try {
    const res = await getMenu(source,current.signal)
    if (current !== request) return
    if (res.status === 'ok') {
      received.value = true
      emit('result',res.text,source)
    } else if (res.status === 'login' && automatic && method.value === 'GET' && !popup?.closed) {
      reading.value = false
      schedule()
      return
    } else if (res.status === 'login') error.value = t('尚未登录或没有菜单权限，请登录后重试。')
    else if (res.status === 'http') error.value = t('菜单接口返回 HTTP {0}，请检查接口地址和请求方式。',res.code)
    else error.value = t('未收到有效的菜单 JSON，请检查接口或改用手动导入。')
  } catch {
    if (current !== request) return
    if (automatic && popup && !popup.closed && !document.hasFocus()) {
      reading.value = false
      schedule()
      return
    }
    error.value = t('未能读取菜单。请检查网络、跨域授权和登录状态，或改用手动导入。')
  } finally {
    window.clearTimeout(timeout)
    if (current === request && reading.value) stop()
  }
}

async function openPage() {
  if (!loginURL.value) return
  reset()
  const current = request = new AbortController()
  waiting.value = true
  emit('busy', true)
  try {
    const {data,status}=await api.post('/analysis/menu-window',{site:loginURL.value},{timeout:0,signal:current.signal})
    if (request!==current || status===204) return
    received.value=true
    emit('result',JSON.stringify(data))
  } catch(e) { if (!current.signal.aborted) error.value=messageOf(e) }
  finally { if(request===current) stop() }
}

function openLogin() {
  if (!ready.value) return
  reset()
  try {
    popup = window.open('about:blank','_blank')
    if (!popup) throw new Error()
    popup.opener = null
    popup.location.replace(loginURL.value)
  } catch {
    error.value = t('无法打开登录窗口，请允许弹窗后重试。')
    stop()
    return
  }
  waiting.value = true
  emit('busy',true)
  deadline = Date.now() + 180000
  window.addEventListener('focus',returned)
  schedule()
}
</script>

<template>
  <div class="login-menu">
    <div class="address">
      <a-select v-if="hints.environments.length > 1" v-model:value="env" :disabled="waiting || reading"
        :options="hints.environments.map((e,value) => ({value,label:e.name}))" style="min-width:120px" />
      <a-input v-model:value="site" :disabled="waiting || reading" :placeholder="t('系统登录地址，例如 https://example.com/login')" />
    </div>
    <small>{{ t('在独立窗口完成网页登录，展开导航，点击“读取页面菜单”。无需登录接口。') }}</small>
    <small>{{ t('没有链接的菜单可先逐项点击，页面路由变化后再读取。') }}</small>
    <div class="buttons">
      <a-button v-if="waiting || reading" @click="reset">{{ t('停止获取') }}</a-button>
      <a-button v-else type="primary" :disabled="!loginURL" @click="openPage">{{ t('打开登录页面') }}</a-button>
    </div>
    <details :open="expanded" @toggle="expanded = ($event.target as HTMLDetailsElement).open">
      <summary>{{ t('高级配置') }} · {{ t('菜单接口') }} · {{ method }} {{ menuURL || endpoint || t('请选择或填写接口地址') }}</summary>
      <div class="address">
        <a-select v-model:value="method" :disabled="waiting || reading" :options="[{value:'GET'},{value:'POST'}]" style="width:96px" />
        <a-input v-model:value="endpoint" :disabled="waiting || reading" :placeholder="t('菜单接口地址，如 /api/getRouters')" />
      </div>
      <a-select v-if="guess.choices.length" :disabled="waiting || reading" style="width:100%" :placeholder="t('从源码识别的接口中选择')"
        :value="undefined" :options="guess.choices.map((c,value) => ({value,label:c.method+' '+c.endpoint}))"
        @change="(v:number) => { endpoint=guess.choices[v].endpoint; method=guess.choices[v].method }" />
    <small v-if="(site && !loginURL) || (endpoint && loginURL && !menuURL)">{{ t('请使用目标系统的 HTTP 或 HTTPS 地址，不要包含凭据或查询参数。') }}</small>
    <small v-else-if="differentOrigin">{{ t('登录和菜单服务地址不同，请核对两个域名。') }}</small>


    <small v-else-if="waiting">{{ t('请在新窗口登录并返回此处，工具将自动获取菜单。') }}</small>
    <small v-else>{{ t('请核对地址，在目标系统登录。仅支持允许当前页面通过浏览器登录会话读取的菜单接口。') }}</small>
    <div class="buttons">
      <a-button v-if="waiting || reading" @click="reset">{{ t('停止获取') }}</a-button>
      <a-button v-else :disabled="!ready" @click="openLogin">{{ t('登录获取') }}</a-button>
      <a-button :disabled="!ready || waiting" :loading="reading" @click="read()">{{ t('已登录，获取菜单') }}</a-button>
    </div>
    </details>
    <a-alert v-if="error" type="warning" :message="error" />
    <small v-else-if="received">{{ t('已收到响应，请核对下方菜单后应用。') }}</small>
  </div>
</template>

<style scoped>
.login-menu { display:grid; gap:10px; min-width:0 }
.address,.buttons { display:flex; align-items:center; gap:8px }
summary { cursor:pointer; overflow-wrap:anywhere; font-size:13px }
details .address { margin:10px 0 }
small,summary { color:var(--muted) }
</style>
