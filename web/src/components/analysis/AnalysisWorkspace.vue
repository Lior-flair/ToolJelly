<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { CheckCircleFilled, CodeOutlined, DatabaseOutlined, PlusOutlined, SaveOutlined, SearchOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'
import { inferTemplateFromTypeScript, type TypeScriptSuggestion } from './tsTemplateParser'

type Project = { id: number; name: string; key: string; stack: string }
type Template = { id: number; projectId?: number; name: string; scene: string; config: string; version: number }
type ParsedRoute = { externalId: string; parentExternalId: string; name: string; path: string; componentKey: string; permissions: string[]; enabled: boolean }
type Preview = { routes: ParsedRoute[]; globalPermissions: string[]; roles: string[]; warnings: string[] }
type Snapshot = { id: number; sourceType: string; scope: string; roleLabel: string; routeCount: number; permissionCount: number; isCurrent: boolean; createdAt: string }
type TemplateForm = {
  routeListPath: string; globalPermissionPaths: string; rolePaths: string; permissionSeparator: string; defaultEnabled: boolean
  routeId: string; name: string; path: string; component: string; permissions: string; enabled: string; redirect: string; children: string
}

const createDefaultTemplateForm = (): TemplateForm => ({
  routeListPath: 'data.menus', globalPermissionPaths: 'data.permissions, data.user.permissions', rolePaths: 'data.user.roles, data.roles',
  routeId: 'id, routeId, menuId', name: 'name, title, meta.title', path: 'path, url, routePath',
  component: 'component, componentPath, view', permissions: 'permissions, permission, perms, meta.permission',
  enabled: 'enabled, visible, status', redirect: 'redirect', children: 'children, routes, items', permissionSeparator: ',', defaultEnabled: true,
})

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
const templateForm = reactive<TemplateForm>(createDefaultTemplateForm())
const payloadText = ref('')
const preview = ref<Preview>()
const busy = ref(false)
const templateMissing = ref(false)
const typeScriptOpen = ref(false)
const typeScriptSource = ref('')
const typeScriptRoot = ref('')
const typeScriptSuggestion = ref<TypeScriptSuggestion>()
const typeScriptBusy = ref(false)

const selectedProject = computed(() => projects.value.find(item => item.id === selectedProjectId.value))
const projectTemplates = computed(() => templates.value.filter(item => !item.projectId || item.projectId === selectedProjectId.value))

function parseJSON(text: string, label: string) {
  try { return JSON.parse(text) }
  catch { throw new Error(`${label}不是有效 JSON`) }
}

function candidates(value: string) { return value.split(',').map(item => item.trim()).filter(Boolean) }

function templateConfig() {
  return {
    routeListPath: templateForm.routeListPath.trim(),
    globalPermissionPaths: candidates(templateForm.globalPermissionPaths), rolePaths: candidates(templateForm.rolePaths),
    fields: {
      routeId: candidates(templateForm.routeId), name: candidates(templateForm.name), path: candidates(templateForm.path),
      component: candidates(templateForm.component), permissions: candidates(templateForm.permissions), enabled: candidates(templateForm.enabled),
      redirect: candidates(templateForm.redirect), children: candidates(templateForm.children),
    },
    permissionSeparator: templateForm.permissionSeparator || ',', defaults: { enabled: templateForm.defaultEnabled },
  }
}

function loadTemplateConfig(configText: string) {
  const config = JSON.parse(configText)
  const fields = config.fields || {}
  Object.assign(templateForm, {
    routeListPath: config.routeListPath || '', globalPermissionPaths: (config.globalPermissionPaths || []).join(', '),
    rolePaths: (config.rolePaths || []).join(', '), permissionSeparator: config.permissionSeparator || ',',
    defaultEnabled: config.defaults?.enabled !== false,
    routeId: (fields.routeId || []).join(', '), name: (fields.name || []).join(', '), path: (fields.path || []).join(', '),
    component: (fields.component || []).join(', '), permissions: (fields.permissions || []).join(', '),
    enabled: (fields.enabled || []).join(', '), redirect: (fields.redirect || []).join(', '), children: (fields.children || []).join(', '),
  })
}

async function analyzeTypeScript(root = typeScriptRoot.value) {
  typeScriptBusy.value = true
  try {
    typeScriptSuggestion.value = await inferTemplateFromTypeScript(typeScriptSource.value, root)
    typeScriptRoot.value = typeScriptSuggestion.value.rootType
  } catch (error) { message.error(messageOf(error)) }
  finally { typeScriptBusy.value = false }
}

function applyTypeScriptSuggestion() {
  const suggestion = typeScriptSuggestion.value
  if (!suggestion) return
  const fields = suggestion.fields
  Object.assign(templateForm, {
    routeListPath: suggestion.routeListPath,
    globalPermissionPaths: suggestion.globalPermissionPaths.join(', '), rolePaths: suggestion.rolePaths.join(', '),
    routeId: fields.routeId.join(', '), name: fields.name.join(', '), path: fields.path.join(', '),
    component: fields.component.join(', '), permissions: fields.permissions.join(', '), enabled: fields.enabled.join(', '),
    redirect: fields.redirect.join(', '), children: fields.children.join(', '),
  })
  typeScriptOpen.value = false
  message.success('已将 TypeScript 推断结果填入模板，请使用真实 JSON 预览确认')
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
  loadTemplateConfig(template.config)
  preview.value = undefined
  templateMissing.value = false
}

async function saveTemplate() {
  if (!selectedProjectId.value) throw new Error('请先选择项目')
  const config = templateConfig()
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
      config: selectedTemplateId.value ? undefined : templateConfig(),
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
  Object.assign(templateForm, createDefaultTemplateForm())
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
          <header><div><strong>1. 解析模板</strong><small>选择已有模板，或使用通用配置新增</small></div><div class="template-actions"><a-button @click="typeScriptOpen = true"><CodeOutlined />从 TypeScript 生成</a-button><a-button @click="resetTemplate"><PlusOutlined />新增模板</a-button></div></header>
          <div class="template-chips"><button v-for="item in projectTemplates" :key="item.id" :class="{ active: selectedTemplateId === item.id }" @click="chooseTemplate(item)">{{ item.name }}<small>v{{ item.version }}</small></button></div>
          <label><span>模板名称</span><a-input v-model:value="templateName" /></label>
          <div class="analysis-pair"><label><span>响应场景</span><select v-model="scene"><option value="login_response">登录响应</option><option value="route_response">路由响应</option></select></label><label><span>数据范围</span><select v-model="scope"><option value="role_scoped">当前角色可见</option><option value="full">全量配置</option></select></label></div>
          <label><span>角色说明（可选）</span><a-input v-model:value="roleLabel" placeholder="例如：admin" /></label>
          <div class="template-config">
            <div class="template-config-title"><strong>字段映射配置</strong><small>多个候选字段请用英文逗号分隔，系统会按从左到右的顺序匹配。</small></div>
            <div class="template-config-table">
              <div class="template-config-head"><span>配置项</span><span>字段路径 / 候选字段</span></div>
              <label><span><strong>路由列表路径<i>必填</i></strong><small>从响应根节点找到路由数组，例如 data.menus；根节点就是数组时留空。</small></span><a-input v-model:value="templateForm.routeListPath" placeholder="data.menus" /></label>
              <label><span><strong>子路由字段<i>必填</i></strong><small>递归读取子菜单或子路由的字段名称。</small></span><a-input v-model:value="templateForm.children" placeholder="children, routes, items" /></label>
              <label><span><strong>路由地址<i>必填</i></strong><small>页面访问地址，是判断有效路由的必要字段。</small></span><a-input v-model:value="templateForm.path" placeholder="path, url, routePath" /></label>
              <label><span><strong>路由 ID</strong><small>路由的稳定唯一标识；没有时自动使用路由地址。</small></span><a-input v-model:value="templateForm.routeId" placeholder="id, routeId, menuId" /></label>
              <label><span><strong>显示名称</strong><small>菜单或页面名称，可读取嵌套字段，例如 meta.title。</small></span><a-input v-model:value="templateForm.name" placeholder="name, title, meta.title" /></label>
              <label><span><strong>页面组件</strong><small>用于后续将远程路由关联到源码页面。</small></span><a-input v-model:value="templateForm.component" placeholder="component, componentPath, view" /></label>
              <label><span><strong>权限字段</strong><small>路由节点上的权限码，支持字符串或数组。</small></span><a-input v-model:value="templateForm.permissions" placeholder="permissions, permission, perms" /></label>
              <label><span><strong>启用状态</strong><small>用于识别隐藏、停用或没有展示的路由。</small></span><a-input v-model:value="templateForm.enabled" placeholder="enabled, visible, status" /></label>
              <label><span><strong>跳转地址</strong><small>路由重定向字段，不需要时可以留空。</small></span><a-input v-model:value="templateForm.redirect" placeholder="redirect" /></label>
              <label><span><strong>全局权限路径</strong><small>响应中独立于路由树的权限集合路径。</small></span><a-input v-model:value="templateForm.globalPermissionPaths" placeholder="data.permissions, data.user.permissions" /></label>
              <label><span><strong>角色路径</strong><small>当前登录用户或响应中的角色集合路径。</small></span><a-input v-model:value="templateForm.rolePaths" placeholder="data.user.roles, data.roles" /></label>
              <label><span><strong>权限分隔符</strong><small>权限为字符串时使用的分隔符，默认英文逗号。</small></span><a-input v-model:value="templateForm.permissionSeparator" class="template-separator" placeholder="," /></label>
              <label><span><strong>默认启用状态</strong><small>响应没有状态字段时，是否默认视为启用。</small></span><a-switch v-model:checked="templateForm.defaultEnabled" checked-children="启用" un-checked-children="禁用" /></label>
            </div>
          </div>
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

    <a-modal v-model:open="typeScriptOpen" title="从 TypeScript 类型生成模板" :width="820" :footer="null" class="typescript-template-modal" destroy-on-close>
      <p class="typescript-intro">粘贴响应类型和路由实体定义，系统只解析语法树，不会执行代码。生成内容是字段建议，仍需使用真实 JSON 预览确认。</p>
      <label class="typescript-source"><span>TypeScript 类型定义</span><a-textarea v-model:value="typeScriptSource" :rows="14" class="analysis-code-input" spellcheck="false" placeholder="interface LoginResponse { data: { menus: MenuItem[] } }&#10;interface MenuItem { path: string; children?: MenuItem[] }" /></label>
      <div class="typescript-toolbar">
        <label v-if="typeScriptSuggestion"><span>根响应类型</span><a-select v-model:value="typeScriptRoot" :options="typeScriptSuggestion.typeNames.map(name => ({ label: name, value: name }))" style="min-width: 220px" @change="analyzeTypeScript(String($event))" /></label>
        <a-button type="primary" :loading="typeScriptBusy" @click="analyzeTypeScript()"><SearchOutlined />分析类型</a-button>
      </div>
      <section v-if="typeScriptSuggestion" class="typescript-result">
        <header><div><strong>模板建议</strong><small>根类型 {{ typeScriptSuggestion.rootType }} · 路由数组 {{ typeScriptSuggestion.routeListPath }}</small></div><span>{{ typeScriptSuggestion.confidence }}% 置信度</span></header>
        <a-alert v-if="typeScriptSuggestion.warnings.length" type="warning" show-icon :message="`${typeScriptSuggestion.warnings.length} 项需要确认`" :description="typeScriptSuggestion.warnings.join('；')" />
        <div class="typescript-mappings"><span><small>路由地址</small>{{ typeScriptSuggestion.fields.path.join(', ') || '未识别' }}</span><span><small>子路由</small>{{ typeScriptSuggestion.fields.children.join(', ') || '未识别' }}</span><span><small>组件</small>{{ typeScriptSuggestion.fields.component.join(', ') || '未识别' }}</span><span><small>权限</small>{{ typeScriptSuggestion.fields.permissions.join(', ') || '未识别' }}</span></div>
        <a-button type="primary" size="large" block @click="applyTypeScriptSuggestion">确认并填入模板表格</a-button>
      </section>
    </a-modal>
  </section>
</template>
