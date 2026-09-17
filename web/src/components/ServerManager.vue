<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CheckCircleFilled,
  DeleteOutlined,
  PlusOutlined,
  SafetyCertificateOutlined,
} from '@ant-design/icons-vue'
import { api, messageOf } from '../api'
import type { Server } from '../types'

const props = defineProps<{ open: boolean; servers: Server[]; connectedId?: number }>()
const emit = defineEmits<{
  'update:open': [value: boolean]
  connected: [server: Server]
  'servers-changed': []
}>()

const form = reactive({ name: '', ip: '', port: 22, username: 'root', password: '' })
const showAdd = ref(false)
const saving = ref(false)
const connectingId = ref<number>()
const validAddress = computed(() => isValidServerAddress(form.ip))
const canSave = computed(() => validAddress.value && form.port > 0 && form.port <= 65535 && !!form.username.trim() && !!form.password)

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

watch(() => props.open, open => {
  if (open && props.servers.length === 0) showAdd.value = true
})

async function createServer() {
  if (!canSave.value) {
    message.warning('请完整填写有效的服务器信息')
    return
  }
  saving.value = true
  try {
    const { data } = await api.post('/servers', form)
    Object.assign(form, { name: '', ip: '', port: 22, username: 'root', password: '' })
    showAdd.value = false
    emit('servers-changed')
    message.success('服务器已安全保存')
    await connect(data)
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    saving.value = false
  }
}

async function connect(server: Server) {
  connectingId.value = server.id
  try {
    const { data } = await api.post(`/servers/${server.id}/connect`)
    emit('connected', server)
    emit('update:open', false)
    if (data.syncError) message.warning(`已连接，但网站扫描失败：${data.syncError}`)
    else message.success(`已连接，并发现 ${data.syncedServices || 0} 个网站`)
  } catch (error) {
    message.error(messageOf(error))
  } finally {
    connectingId.value = undefined
  }
}

function remove(server: Server) {
  Modal.confirm({
    title: `删除“${server.name || server.ip}”？`,
    content: '只会删除本机保存的连接信息，不会影响远程服务器。',
    okText: '删除',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      await api.delete(`/servers/${server.id}`)
      emit('servers-changed')
      message.success('连接信息已删除')
    },
  })
}
</script>

<template>
  <a-drawer
    :open="open"
    title="连接网站服务器"
    placement="right"
    :width="480"
    class="server-drawer"
    @close="emit('update:open', false)"
  >
    <div class="drawer-intro">
      <SafetyCertificateOutlined />
      <p><strong>凭据仅保存在本机</strong><span>密码会加密保存，不会在界面中再次显示。</span></p>
    </div>

    <p class="connection-guide">已有连接直接点“连接”。第一次使用请填写地址、账号和密码；不清楚时可向服务器管理员索取。</p>
    <div v-if="servers.length" class="saved-servers">
      <div class="section-heading"><span>已保存的服务器</span><a-button type="link" @click="showAdd = !showAdd"><PlusOutlined />添加</a-button></div>
      <article v-for="server in servers" :key="server.id" class="server-item" :class="{ connected: connectedId === server.id }">
        <div class="server-avatar">{{ (server.name || server.ip).slice(0, 1).toUpperCase() }}</div>
        <div class="server-meta">
          <strong>{{ server.name || '未命名服务器' }} <CheckCircleFilled v-if="connectedId === server.id" /></strong>
          <span>{{ server.username }}@{{ server.ip }}:{{ server.port }}</span>
        </div>
        <a-button v-if="connectedId !== server.id" type="primary" ghost :loading="connectingId === server.id" @click="connect(server)">连接</a-button>
        <span v-else class="connected-label">已连接</span>
        <a-button type="text" danger aria-label="删除服务器" @click="remove(server)"><DeleteOutlined /></a-button>
      </article>
    </div>

    <a-form v-if="showAdd || !servers.length" layout="vertical" class="server-form" @submit.prevent="createServer">
      <div class="section-heading"><span>{{ servers.length ? '添加另一台服务器' : '添加第一台服务器' }}</span></div>

      <a-form-item label="服务器地址" :validate-status="form.ip && !validAddress ? 'error' : ''" :help="form.ip && !validAddress ? '请输入有效的 IP、域名或 http(s) 链接' : ''" extra="支持 192.168.1.10、server.example.com 或 https://server.example.com">
        <a-input v-model:value="form.ip" inputmode="url" autocapitalize="none" :spellcheck="false" placeholder="IP、域名或链接" />
      </a-form-item>
      <a-form-item label="登录账号" extra="使用管理员提供的账号"><a-input v-model:value="form.username" autocomplete="username" /></a-form-item>
      <a-form-item label="登录密码" extra="保存后将加密，界面不会回显">
        <a-input-password v-model:value="form.password" autocomplete="current-password" placeholder="输入服务器密码" />
      </a-form-item>
      <details class="connection-options">
        <summary>其他选项（通常不用修改）</summary>
        <a-form-item label="连接端口" extra="默认 22；只有管理员提供了其他端口时才需要修改。"><a-input-number v-model:value="form.port" :min="1" :max="65535" /></a-form-item>
        <a-form-item label="备注名称（可选）"><a-input v-model:value="form.name" placeholder="例如：公司网站服务器" /></a-form-item>
      </details>
      <a-button type="primary" html-type="submit" block size="large" :disabled="!canSave" :loading="saving">保存并连接</a-button>
    </a-form>
  </a-drawer>
</template>
