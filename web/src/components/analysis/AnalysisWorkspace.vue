<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { CheckCircleFilled, DatabaseOutlined, PlusOutlined, SaveOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'

type Project = { id: number; name: string; key: string; stack: string }
type Template = { id: number; projectId?: number; name: string; scene: string; config: string; version: number }
type ParsedRoute = { externalId: string; parentExternalId: string; name: string; path: string; componentKey: string; permissions: string[]; enabled: boolean }
type Preview = { routes: ParsedRoute[]; globalPermissions: string[]; roles: string[]; warnings: string[] }
type Snapshot = { id: number; sourceType: string; scope: string; roleLabel: string; routeCount: number; permissionCount: number; isCurrent: boolean; createdAt: string }

const defaultConfig = JSON.stringify({
  routeListPath: 'data.menus',
  globalPermissionPaths: ['data.permissions', 'data.user.permissions'],
  rolePaths: ['data.user.roles', 'data.roles'],
  fields: {
    routeId: ['id', 'routeId', 'menuId'], name: ['name', 'title', 'meta.title'], path: ['path', 'url', 'routePath'],
    component: ['component', 'componentPath', 'view'], permissions: ['permissions', 'permission', 'perms', 'meta.permission'],
    enabled: ['enabled', 'visible', 'status'], redirect: ['redirect'], children: ['children', 'routes', 'items'],
  },
  permissionSeparator: ',', defaults: { enabled: true },
}, null, 2)

const projects = ref<Project[]>([])
const templates = ref<Template[]>([])
const snapshots = ref<Snapshot[]>([])
const selectedProjectId = ref<number>()
const selectedTemplateId = ref<number>()
const projectDraft = reactive({ name: '', key: '', stack: 'vue' })
const templateName = ref('通用后台响应')
const scene = ref('login_response')
const scope = ref('role_scoped')
const roleLabel = ref('')
const configText = ref(defaultConfig)
const payloadText = ref('')
const preview = ref<Preview>()
const busy = ref(false)
const templateMissing = ref(false)

const selectedProject = computed(() => projects.value.find(item => item.id === selectedProjectId.value))
const projectTemplates = computed(() => templates.value.filter(item => !item.projectId || item.projectId === selectedProjectId.value))

function parseJSON(text: string, label: string) {
  try { return JSON.parse(text) }
  catch { throw new Error(`${label}不是有效 JSON`) }
}

async function loadProjects() {
  projects.value = (await api.get('/analysis/projects')).data
  if (!selectedProjectId.value && projects.value[0]) selectedProjectId.value = projects.value[0].id
  await loadProjectData()
}

async function loadProjectData() {
  if (!selectedProjectId.value) return
  const [templateResponse, snapshotResponse] = await Promise.all([
    api.get('/analysis/templates', { params: { projectId: selectedProjectId.value } }),
    api.get(`/analysis/projects/${selectedProjectId.value}/route-snapshots`),
  ])
  templates.value = templateResponse.data
  snapshots.value = snapshotResponse.data
}

async function selectProject(id: number) {
  selectedProjectId.value = id
  selectedTemplateId.value = undefined
  preview.value = undefined
  await loadProjectData()
}

async function createProject() {
  if (!projectDraft.name.trim() || !/^[a-z][a-z0-9-]{1,63}$/.test(projectDraft.key)) {
    message.warning('请填写项目名称和小写英文项目标识')
    return
  }
  try {
    const { data } = await api.post('/analysis/projects', projectDraft)
    Object.assign(projectDraft, { name: '', key: '', stack: 'vue' })
    await loadProjects()
    await selectProject(data.id)
    message.success('分析项目已创建')
  } catch (error) { message.error(messageOf(error)) }
}

function chooseTemplate(template: Template) {
  selectedTemplateId.value = template.id
  templateName.value = template.name
  scene.value = template.scene
  configText.value = JSON.stringify(JSON.parse(template.config), null, 2)
  preview.value = undefined
  templateMissing.value = false
}

async function saveTemplate() {
  if (!selectedProjectId.value) throw new Error('请先选择项目')
  const config = parseJSON(configText.value, '模板配置')
  const body = { projectId: selectedProjectId.value, name: templateName.value.trim(), scene: scene.value, config }
  if (!body.name) throw new Error('请输入模板名称')
  if (selectedTemplateId.value) {
    await api.put(`/analysis/templates/${selectedTemplateId.value}`, body)
  } else {
    selectedTemplateId.value = (await api.post('/analysis/templates', body)).data.id
  }
  await loadProjectData()
  message.success('模板已保存')
  return selectedTemplateId.value
}

async function previewImport() {
  if (!selectedProjectId.value || !payloadText.value.trim()) { message.warning('请选择项目并粘贴响应 JSON'); return }
  busy.value = true
  templateMissing.value = false
  try {
    const body = {
      templateId: selectedTemplateId.value || 0,
      config: selectedTemplateId.value ? undefined : parseJSON(configText.value, '模板配置'),
      payload: parseJSON(payloadText.value, '响应内容'), sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value,
    }
    preview.value = (await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/preview`, body)).data
    message.success(`成功解析 ${preview.value?.routes.length || 0} 条路由`)
  } catch (error) {
    const detail = messageOf(error)
    templateMissing.value = /not found|no routes|create or adjust|路径|模板/i.test(detail)
    message.error(detail)
  } finally { busy.value = false }
}

async function commitImport() {
  if (!selectedProjectId.value || !preview.value) return
  busy.value = true
  try {
    const templateId = await saveTemplate()
    await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/commit`, {
      templateId, payload: parseJSON(payloadText.value, '响应内容'), sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value,
    })
    payloadText.value = ''
    preview.value = undefined
    await loadProjectData()
    message.success('路由和权限快照已生效，原始响应未保存')
  } catch (error) { message.error(messageOf(error)) }
  finally { busy.value = false }
}

function resetTemplate() {
  selectedTemplateId.value = undefined
  templateName.value = '新解析模板'
  configText.value = defaultConfig
  preview.value = undefined
  templateMissing.value = false
}

function removeProject(project: Project) {
  Modal.confirm({ title: `删除“${project.name}”？`, content: '该项目的模板、路由快照和标准化结果会一起删除。', okText: '删除', okType: 'danger', cancelText: '取消', async onOk() {
    await api.delete(`/analysis/projects/${project.id}`); selectedProjectId.value = undefined; await loadProjects(); message.success('项目已删除')
  }})
}

onMounted(() => loadProjects().catch(error => message.error(messageOf(error))))
</script>

<template>
  <section class="analysis-workspace">
    <aside class="analysis-projects">
      <header><div><small>ANALYSIS PROJECTS</small><strong>分析项目</strong></div></header>
      <button v-for="project in projects" :key="project.id" :class="{ active: selectedProjectId === project.id }" @click="selectProject(project.id)">
        <span><DatabaseOutlined /></span><span><strong>{{ project.name }}</strong><small>{{ project.key }} · {{ project.stack }}</small></span><i @click.stop="removeProject(project)">×</i>
      </button>
      <a-empty v-if="!projects.length" description="先创建第一个分析项目" />
      <form class="analysis-project-form" @submit.prevent="createProject">
        <a-input v-model:value="projectDraft.name" placeholder="项目名称" />
        <a-input v-model:value="projectDraft.key" placeholder="英文标识，例如 admin-web" />
        <a-button type="primary" html-type="submit" block><PlusOutlined />新建项目</a-button>
      </form>
    </aside>

    <main v-if="selectedProject" class="analysis-main">
      <header class="analysis-heading"><div><small>ROUTE & PERMISSION IMPORT</small><h2>{{ selectedProject.name }}</h2><p>粘贴登录响应或路由响应，通过通用模板提取路由和权限；原始响应不会保存。</p></div><span v-if="snapshots[0]"><CheckCircleFilled />当前 {{ snapshots[0].routeCount }} 条路由</span></header>

      <div class="analysis-grid">
        <section class="analysis-panel">
          <header><div><strong>1. 解析模板</strong><small>选择已有模板，或使用通用配置新增</small></div><a-button @click="resetTemplate"><PlusOutlined />新增模板</a-button></header>
          <div class="template-chips"><button v-for="item in projectTemplates" :key="item.id" :class="{ active: selectedTemplateId === item.id }" @click="chooseTemplate(item)">{{ item.name }}<small>v{{ item.version }}</small></button></div>
          <label><span>模板名称</span><a-input v-model:value="templateName" /></label>
          <div class="analysis-pair"><label><span>响应场景</span><select v-model="scene"><option value="login_response">登录响应</option><option value="route_response">路由响应</option></select></label><label><span>数据范围</span><select v-model="scope"><option value="role_scoped">当前角色可见</option><option value="full">全量配置</option></select></label></div>
          <label><span>角色说明（可选）</span><a-input v-model:value="roleLabel" placeholder="例如：admin" /></label>
          <label><span>模板 JSON</span><a-textarea v-model:value="configText" :rows="13" class="analysis-code-input" spellcheck="false" /></label>
          <a-button block @click="saveTemplate().catch(error => message.error(messageOf(error)))"><SaveOutlined />保存模板</a-button>
        </section>

        <section class="analysis-panel">
          <header><div><strong>2. 响应 JSON</strong><small>支持登录响应或独立路由/权限响应</small></div></header>
          <a-alert v-if="templateMissing" type="warning" show-icon message="当前 JSON 没有匹配的模板" description="请点击“新增模板”，调整路由列表路径和字段映射后重新预览。" />
          <label><span>粘贴响应内容</span><a-textarea v-model:value="payloadText" :rows="20" class="analysis-code-input" placeholder="在此粘贴 JSON；Token 和用户信息不会保存" spellcheck="false" /></label>
          <a-button type="primary" size="large" block :loading="busy" @click="previewImport"><SearchOutlined />解析并预览</a-button>
        </section>
      </div>

      <section v-if="preview" class="analysis-preview">
        <header><div><strong>3. 标准化预览</strong><small>{{ preview.routes.length }} 条路由 · {{ preview.globalPermissions.length }} 个全局权限 · 角色 {{ preview.roles.join(', ') || '未识别' }}</small></div><a-button type="primary" size="large" :loading="busy" @click="commitImport">确认并生成快照</a-button></header>
        <a-alert v-if="preview.warnings.length" type="warning" show-icon :message="`${preview.warnings.length} 条解析警告`" :description="preview.warnings.slice(0, 3).join('；')" />
        <div class="route-preview-table"><div class="route-preview-head"><span>路由</span><span>组件</span><span>权限</span><span>状态</span></div><div v-for="route in preview.routes" :key="`${route.externalId}-${route.path}`"><span><strong>{{ route.name || '未命名' }}</strong><small>{{ route.path }}</small></span><code>{{ route.componentKey || '—' }}</code><span>{{ route.permissions.join(', ') || '—' }}</span><i :class="{ enabled: route.enabled }">{{ route.enabled ? '启用' : '禁用' }}</i></div></div>
      </section>

      <section v-if="snapshots.length" class="analysis-snapshots"><header><strong>导入快照</strong><small>失败解析不会覆盖当前生效版本</small></header><div><article v-for="snapshot in snapshots" :key="snapshot.id"><span :class="{ current: snapshot.isCurrent }">{{ snapshot.isCurrent ? '当前' : '历史' }}</span><strong>{{ snapshot.routeCount }} 条路由</strong><small>{{ snapshot.sourceType }} · {{ snapshot.roleLabel || snapshot.scope }} · {{ new Date(snapshot.createdAt).toLocaleString() }}</small></article></div></section>
    </main>
    <main v-else class="analysis-empty"><DatabaseOutlined /><h2>创建分析项目后开始</h2><p>项目与服务器相互独立，无需连接 SSH。</p></main>
  </section>
</template>
