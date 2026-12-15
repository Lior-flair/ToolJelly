<script setup lang="ts">
import { serverText } from '../serverText'
import { t } from '../i18n'
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CheckCircleFilled,
  DeleteOutlined, EditOutlined, ArrowLeftOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons-vue'
import axios from 'axios'
import { api, messageOf } from '../api'
import type { Server } from '../types'

const props = defineProps<{ open: boolean; servers: Server[]; connectedId?: number }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  connected: [server: Server]
  updated: [id: number, server?: Server]
  'servers-changed': []
}>()

const blank = () => ({ name: '', ip: '', port: 22, username: 'root', password: '' })
const form = reactive(blank())
const editing = ref<Server>()
const authError = ref('')
const passwordField = ref<{ focus: () => void }>()
const showAdd = ref(false)
const saving = ref(false)
const connectingId = ref<number>()
const validAddress = computed(() => isValidServerAddress(form.ip))
const working = computed(() => saving.value || connectingId.value != null)
const requiresPassword = computed(() => !editing.value || !!authError.value || form.ip.trim() !== editing.value.ip || form.port !== editing.value.port)
const canSave = computed(() => validAddress.value && form.port > 0 && form.port <= 65535 && !!form.username.trim() && Number.isInteger(form.port) && (!requiresPassword.value || !!form.password))

function isValidServerAddress(value: string) {
  let address = value.trim()
  if (!address) return false
  if (address.includes('://')) {
    try {
      const parsed = new URL(address)
      if (!['http:', 'https:', 'ssh:'].includes(parsed.protocol) || parsed.username || parsed.password) return false
      address = parsed.hostname
    } catch {
      return false
    }
  }
  address = address.replace(/^\[|\]$/g, '').replace(/\.$/, '')
  if (/^[0-9a-f:]+$/i.test(address) && address.includes(':')) return true
  if (/^\d+(?:\.\d+){3}$/.test(address)) return address.split('.').every(part => Number(part) <= 255)
  return address.length <= 253 && address.split('.').every(label => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(label))
}

function resetForm() {
  editing.value = undefined
  authError.value = ''
  showAdd.value = false
  Object.assign(form, blank())
}
watch(() => props.open, resetForm)

function edit(server: Server, reason = '') {
  editing.value = server
  authError.value = reason
  const { name, ip, port, username } = server
  Object.assign(form, { name, ip, port, username, password: '' })
  if (reason) nextTick(() => passwordField.value?.focus())
}

function showFailure(error: unknown, server?: Server) {
  const code = axios.isAxiosError(error) && error.response?.data?.code
  if (server && (code === 'ssh_auth_failed' || code === 'credential_unavailable')) {
    edit(server, messageOf(error))
  } else {
    message.error(messageOf(error))
  }
}

function connected(server: Server, data: { syncError?: string; syncedServices?: number }) {
  emit('connected', server)
  emit('update:open', false)
  if (data.syncError) message.warning(t('已连接，但网站扫描失败：') + serverText(data.syncError))
  else message.success(t('连接成功，发现网站数：{0}', data.syncedServices || 0))
}

async function saveServer() {
  if (!canSave.value || working.value) return
  const server = editing.value
  const retry = !!authError.value
  saving.value = true
  try {
    if (server) {
      const { data } = await api.put('/servers/' + server.id, form, { params: retry ? { connect: true } : undefined })
      emit('servers-changed')
      if (retry) connected(data.server, data)
      else {
        emit('updated', server.id, data.disconnected ? undefined : data.server)
        message.success(data.disconnected && props.connectedId === server.id ? t('修改已保存，请重新连接') : t('服务器信息已保存'))
      }
      resetForm()
    } else {
      const { data } = await api.post('/servers', form)
      emit('servers-changed')
      resetForm()
      await connect(data)
    }
  } catch (error) {
    showFailure(error, server ? { ...server, username: form.username } : undefined)
  } finally {
    saving.value = false
  }
}

async function connect(server: Server) {
  if (connectingId.value != null) return
  connectingId.value = server.id
  try {
    const { data } = await api.post('/servers/' + server.id + '/connect')
    connected(data.server ?? server, data)
  } catch (error) {
    showFailure(error, server)
  } finally {
    connectingId.value = undefined
  }
}

function remove(server: Server) {
  Modal.confirm({
    title: t('删除“{0}”？', server.name || server.ip),
    content: t('只会删除本机保存的连接信息，不会影响远程服务器。'),
    okText: t('删除'),
    okType: 'danger',
    cancelText: t('取消'),
    async onOk() {
      await api.delete(`/servers/${server.id}`)
      emit('servers-changed')
      emit('updated', server.id)
      message.success(t('连接信息已删除'))
    },
  })
}
</script>

<template>
  <a-drawer
    :open="open"
    :title="authError ? t('重新登录') : editing ? t('编辑服务器') : t('服务器管理')"
    :closable="!working" :mask-closable="!working" :keyboard="!working"
    placement="right"
    :width="480"
    class="server-drawer"
    @close="emit('update:open', false)"
  >
    <div v-if="!editing" class="drawer-intro">
      <SafetyCertificateOutlined />
      <p><strong>{{ t('凭据仅保存在本机') }}</strong><span>{{ t('密码会加密保存，不会在界面中再次显示。') }}</span></p>
    </div>

    <template v-if="!editing && !showAdd && servers.length">
    <p class="connection-guide">{{ t('选择服务器连接，或编辑地址、账号和密码。') }}</p>
    <div class="saved-servers">
      <div class="section-heading"><span>{{ t('已保存的服务器') }}</span><a-button type="link" :disabled="working" @click="showAdd = true"><PlusOutlined />{{ t('添加') }}</a-button></div>
      <article v-for="server in servers" :key="server.id" class="server-item" :class="{ connected: connectedId === server.id }">
        <div class="server-avatar">{{ (server.name || server.ip).slice(0, 1).toUpperCase() }}</div>
        <div class="server-meta">
          <strong>{{ server.name || t('未命名服务器') }} <CheckCircleFilled v-if="connectedId === server.id" /></strong>
          <span>{{ server.username }}@{{ server.ip }}:{{ server.port }}</span>
        </div>
        <a-button v-if="connectedId !== server.id" type="primary" ghost :disabled="working" :loading="connectingId === server.id" @click="connect(server)">{{ t('连接') }}</a-button>
        <span v-else class="connected-label">{{ t('已连接') }}</span>
        <a-button type="text" :disabled="working" :aria-label="t('编辑服务器')" :title="t('编辑服务器')" @click="edit(server)"><EditOutlined /></a-button>
        <a-button type="text" :disabled="working" danger :aria-label="t('删除服务器')" @click="remove(server)"><DeleteOutlined /></a-button>
      </article>
    </div>

    </template>
    <a-form v-else layout="vertical" class="server-form" :disabled="working" @submit.prevent="saveServer">
      <div class="section-heading">
        <span>{{ editing ? editing.name || editing.ip : t('添加服务器') }}</span>
        <a-button v-if="servers.length" type="link" @click="resetForm"><ArrowLeftOutlined />{{ t('返回列表') }}</a-button>
      </div>
      <a-alert v-if="authError" type="warning" show-icon :message="authError" :description="form.ip + ':' + form.port" />
      <a-form-item v-else :label="t('服务器地址')" :validate-status="form.ip && !validAddress ? 'error' : ''" :help="form.ip && !validAddress ? t('请输入有效的 IP、域名或 http(s) 链接') : ''" :extra="editing ? undefined : t('支持 192.168.1.10、server.example.com 或 https://server.example.com')">
        <a-input v-model:value="form.ip" inputmode="url" autocapitalize="none" :spellcheck="false" :placeholder="t('IP、域名或链接')" />
      </a-form-item>
      <a-form-item :label="t('登录账号')"><a-input v-model:value="form.username" autocomplete="username" /></a-form-item>
      <a-form-item :label="t('登录密码')" :extra="authError ? t('验证成功后会加密保存新的登录信息。') : requiresPassword ? t('新建或变更服务器地址、端口时需要输入密码。') : t('留空保留已保存的密码。')">
        <a-input-password ref="passwordField" v-model:value="form.password" autocomplete="current-password" :placeholder="requiresPassword ? t('请输入登录密码') : t('留空不修改密码')" />
      </a-form-item>
      <details v-if="!authError" class="connection-options" :open="!!editing">
        <summary>{{ t('端口和备注') }}</summary>
        <a-form-item :label="t('连接端口')" :extra="t('默认端口为 22')"><a-input-number v-model:value="form.port" :min="1" :max="65535" /></a-form-item>
        <a-form-item :label="t('备注名称（可选）')"><a-input v-model:value="form.name" :placeholder="t('例如：公司网站服务器')" /></a-form-item>
      </details>
      <a-button type="primary" html-type="submit" block size="large" :disabled="!canSave" :loading="saving">{{ authError ? t('验证并保存登录信息') : editing ? t('保存修改') : t('保存并连接') }}</a-button>
    </a-form>
  </a-drawer>
</template>

<style scoped>
.server-form :deep(.ant-form-item) {margin-bottom:16px}
.server-form :deep(.ant-input-password input:focus-visible) {outline:none!important}
.server-form button[type=submit] {position:sticky;bottom:0;z-index:1}
.server-item {gap:4px;padding:12px 8px}
.server-item .ant-btn-text {padding-inline:8px}
.server-meta {margin-inline:5px}
.server-form .ant-alert {margin-bottom:18px}
.section-heading>span {overflow-wrap:anywhere}
@media(max-width:440px){.server-avatar {display:none}.server-item {flex-wrap:wrap}.server-meta {flex-basis:100%}}
</style>
