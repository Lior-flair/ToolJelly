<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox, type UploadFile } from 'element-plus'
import { api, messageOf } from '../api'
import type { NginxBlock, Server } from '../types'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ server: Server }>()
const emit = defineEmits<{ deployed: [] }>()
const { t } = useI18n()
const form = reactive({ mode: 'create', port: 80, root: '/var/www/app', proxies: [{ path: '/api/', target: 'http://127.0.0.1:3000' }] })
const files = ref<UploadFile[]>([])
const busy = ref(false)
const services = ref<NginxBlock[]>([])
const selectedService = ref('')
const previewSelection = ref('')
const previewService = computed(() => services.value.find(service => serviceKey(service) === previewSelection.value))
const scanLoading = ref(false)
function addProxy() { form.proxies.push({ path: '/', target: '' }) }
function removeProxy(index: number) { form.proxies.splice(index, 1) }

async function submit() {
  if (!files.value.length) { ElMessage.warning(t('deploy.chooseFile')); return }
  busy.value = true
  try {
    if (form.mode === 'create') {
      const { data } = await api.post(`/servers/${props.server.id}/deploy/validate`, form)
      if (data.portInUse) throw new Error(t('deploy.duplicatePort'))
      if (data.pathState === 'nonempty') await ElMessageBox.confirm(t('deploy.existingFiles'), t('deploy.existingTitle'), { type: 'warning' })
      else if (data.pathState === 'file') throw new Error(t('deploy.rootFile'))
    }
    const body = new FormData()
    body.append('mode', form.mode); body.append('port', String(form.port)); body.append('root', form.root)
    if (form.mode === 'replace') {
      const service = services.value.find(item => serviceKey(item) === selectedService.value)
      if (!service) throw new Error(t('deploy.selectExistingRequired'))
      body.append('serviceFile', service.file)
      body.append('serviceIndex', String(service.index))
    }
    form.proxies.forEach(rule => { body.append('proxyPath', rule.path); body.append('proxyTarget', rule.target) })
    files.value.forEach(file => file.raw && body.append('files', file.raw))
    await api.post(`/servers/${props.server.id}/deploy`, body, { timeout: 30 * 60_000 })
    ElMessage.success(t('deploy.complete'))
    emit('deployed')
  } catch (e) { ElMessage.error(messageOf(e)) } finally { busy.value = false }
}
async function scanLatest() {
  scanLoading.value = true
  try {
    const blocks: NginxBlock[] = (await api.get(`/servers/${props.server.id}/nginx`)).data
    services.value = blocks.filter(block => !!block.rootPath)
    if (services.value.length) previewSelection.value = serviceKey(services.value.at(-1)!)
  } catch (error) {
    ElMessage.error(messageOf(error))
  } finally { scanLoading.value = false }
}
function serviceKey(service: NginxBlock) { return `${service.file}::${service.index}` }
function chooseService(value: string) {
  const service = services.value.find(item => serviceKey(item) === value)
  if (service) {
    form.port = service.listenPort
    form.root = service.rootPath
  }
}
onMounted(scanLatest)
</script>

<template>
  <section class="narrow">
    <div class="page-title"><div><h1>{{ $t('deploy.title') }}</h1><p>{{ $t('deploy.subtitle') }}</p></div></div>
    <el-card v-if="form.mode === 'create'" class="service-preview" shadow="never" v-loading="scanLoading">
      <template #header><div><strong>{{ $t('deploy.preview') }}</strong><small>{{ $t('deploy.previewHint') }}</small></div></template>
      <template v-if="services.length">
        <el-select v-model="previewSelection" :placeholder="$t('deploy.selectReference')" style="width: 100%; margin-bottom: 16px">
          <el-option v-for="service in services" :key="serviceKey(service)" :value="serviceKey(service)" :label="`:${service.listenPort} — ${service.rootPath}`" />
        </el-select>
      <div v-if="previewService" class="preview-grid">
        <div><small>{{ $t('nginx.port') }}</small><strong>{{ previewService.listenPort }}</strong></div>
        <div><small>{{ $t('nginx.root') }}</small><code>{{ previewService.rootPath || '—' }}</code></div>
        <div><small>{{ $t('nginx.proxy') }}</small><el-tag :type="previewService.hasProxy ? 'success' : 'info'">{{ previewService.hasProxy ? $t('deploy.proxyOn') : $t('deploy.proxyOff') }}</el-tag></div>
      </div>
      </template>
      <el-empty v-else :description="$t('deploy.noPreview')" :image-size="44" />
    </el-card>
    <el-card shadow="never">
      <el-form label-position="top">
        <el-form-item :label="$t('deploy.operation')"><el-segmented v-model="form.mode" :options="[{ label: $t('deploy.create'), value: 'create' }, { label: $t('deploy.replace'), value: 'replace' }]" /></el-form-item>
        <el-form-item v-if="form.mode === 'replace'" :label="$t('deploy.existingService')" required>
          <el-select v-model="selectedService" :placeholder="$t('deploy.selectExisting')" style="width: 100%" @change="chooseService">
            <el-option v-for="service in services" :key="serviceKey(service)" :value="serviceKey(service)" :label="`:${service.listenPort} — ${service.rootPath}`">
              <div class="service-option"><strong>:{{ service.listenPort }}</strong><code>{{ service.rootPath }}</code></div>
            </el-option>
          </el-select>
        </el-form-item>
        <div class="form-row">
          <el-form-item :label="$t('deploy.listenPort')"><el-input-number v-model="form.port" :disabled="form.mode === 'replace'" :min="1" :max="65535" /></el-form-item>
          <el-form-item :label="$t('deploy.root')"><el-input v-model="form.root" :disabled="form.mode === 'replace'" placeholder="/var/www/app" /></el-form-item>
        </div>
        <template v-if="form.mode === 'create'">
          <div class="section-label"><span>{{ $t('deploy.proxies') }}</span><el-button text type="primary" @click="addProxy">{{ $t('deploy.addRule') }}</el-button></div>
          <div v-for="(rule, index) in form.proxies" :key="index" class="proxy-row">
            <el-input v-model="rule.path" placeholder="/api/" /><el-input v-model="rule.target" placeholder="http://127.0.0.1:3000" />
            <el-button text type="danger" @click="removeProxy(index)">{{ $t('common.remove') }}</el-button>
          </div>
        </template>
        <el-form-item :label="$t('deploy.artifacts')">
          <el-upload v-model:file-list="files" drag multiple :auto-upload="false" accept=".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico">
            <div>{{ $t('deploy.drop') }}</div><small>{{ $t('deploy.zipHint') }}</small>
          </el-upload>
        </el-form-item>
        <el-button type="primary" size="large" :loading="busy" @click="submit">{{ form.mode === 'create' ? $t('deploy.createDeploy') : $t('deploy.replaceBuild') }}</el-button>
      </el-form>
    </el-card>
  </section>
</template>
