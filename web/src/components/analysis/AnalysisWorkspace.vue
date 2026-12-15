<script setup lang="ts">
import { serverText } from '../../serverText'
import { t, locale, translate } from '../../i18n'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { CheckCircleFilled, CodeOutlined, CopyOutlined, DatabaseOutlined, DeleteOutlined, DownloadOutlined, PlusOutlined, SaveOutlined, SearchOutlined, StarFilled, StarOutlined, UploadOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../../api'
import { inferTemplateFromTypeScript, type TypeScriptSuggestion } from './tsTemplateParser'
import SourceScanPanel from './SourceScanPanel.vue'
import APIExplorer from './APIExplorer.vue'

const scanPanel = ref<InstanceType<typeof SourceScanPanel>>()
const scanRevision = ref(0)
type Project = { id: number; name: string; key: string; stack: string; defaultTemplateId?: number; allowedHosts?: string }
type Template = { id: number; projectId?: number; name: string; scene: string; config: string; version: number }
type ParsedRoute = { externalId: string; parentExternalId: string; name: string; path: string; componentKey: string; permissions: string[]; enabled: boolean }
type Preview = { suggestion?: { routeListPath: string }; routes: ParsedRoute[]; globalPermissions: string[]; roles: string[]; warnings: string[]; matchedTemplateId?: number }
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
const templateName = ref(t('通用后台响应'))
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
const typeScriptRoutePath = ref('')
const typeScriptSuggestion = ref<TypeScriptSuggestion>()
const typeScriptBusy = ref(false)
const templateImportInput = ref<HTMLInputElement>()
const snapshotDiff = ref<{ addedRoutes: string[]; removedRoutes: string[]; changedRoutes: string[]; addedPermissions: string[]; removedPermissions: string[] }>()
const snapshotDiffOpen = ref(false)
const manualTemplateDraft = ref(false)
const importMode = ref<'json' | 'online'>('json')
const onlineURL = ref('')
const onlineMethod = ref<'GET' | 'POST'>('GET')
const onlineHeaders = ref('{}')
const onlineBody = ref('')
const allowedHostsText = ref('')

const selectedProject = computed(() => projects.value.find(item => item.id === selectedProjectId.value))
const projectTemplates = computed(() => templates.value.filter(item => !item.projectId || item.projectId === selectedProjectId.value))

const templateSearch = ref('')
const savedFields = ref('')
const selectedTemplate = computed(() => projectTemplates.value.find(t => t.id === selectedTemplateId.value))
const templateOptions = computed(() => {
  const term = templateSearch.value.trim()
  const options: { value: number | string; label: string }[] = projectTemplates.value.map(item => ({
    value: item.id,
    label: [item.name, item.projectId ? t('项目') : t('全局'), item.scene === 'login_response' ? t('登录响应') : t('路由响应'), 'v' + item.version,
      item.id === selectedProject.value?.defaultTemplateId ? t('默认') : ''].filter(Boolean).join(' · '),
  })).filter(t => t.label.toLowerCase().includes(term.toLowerCase()))
  if (!term) options.unshift({ value: 0, label: t('自动匹配（默认 → 项目 → 全局）') })
  if (!options.length) options.push({ value: 'create:' + term, label: t('＋ 新增「{0}」', term) })
  return options
})

function selectTemplate(id: number | string) {
  templateSearch.value = ''
  if (typeof id === 'string') return resetTemplate(id.slice(7))
  if (!id) return autoMatch()
  const item = projectTemplates.value.find(t => t.id === id)
  if (item) chooseTemplate(item)
}

function autoMatch() {
  resetTemplate(t('通用后台响应'))
  manualTemplateDraft.value = false
}

function currentFields() {
  return JSON.stringify([templateName.value.trim(), scene.value, templateConfig()])
}

watch([templateForm, templateName, scene, importMode, payloadText, onlineURL, onlineMethod, onlineHeaders, onlineBody], () => {
  preview.value = undefined
}, { flush: 'sync' })

watch(locale, (_, previous) => {
  if (!selectedTemplateId.value && !manualTemplateDraft.value && templateName.value === translate(previous, '通用后台响应') && currentFields() === savedFields.value) {
    const result = preview.value
    templateName.value = t('通用后台响应')
    savedFields.value = currentFields()
    preview.value = result
  }
})

function parseJSON(text: string, label: string) {
  try { return JSON.parse(text) }
  catch { throw new Error(t('{0}不是有效 JSON', label)) }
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

async function analyzeTypeScript(root = typeScriptRoot.value, routePath = typeScriptRoutePath.value) {
  typeScriptBusy.value = true
  try {
    typeScriptSuggestion.value = await inferTemplateFromTypeScript(typeScriptSource.value, root, routePath)
    typeScriptRoot.value = typeScriptSuggestion.value.rootType
    typeScriptRoutePath.value = typeScriptSuggestion.value.routeListPath
  } catch (error) { message.error(messageOf(error)) }
  finally { typeScriptBusy.value = false }
}

function applyTypeScriptSuggestion() {
  const suggestion = typeScriptSuggestion.value
  if (!suggestion) return
  resetTemplate(suggestion.rootType || t('新解析模板'))
  const fields = suggestion.fields
  Object.assign(templateForm, {
    routeListPath: suggestion.routeListPath,
    globalPermissionPaths: suggestion.globalPermissionPaths.join(', '), rolePaths: suggestion.rolePaths.join(', '),
    routeId: fields.routeId.join(', '), name: fields.name.join(', '), path: fields.path.join(', '),
    component: fields.component.join(', '), permissions: fields.permissions.join(', '), enabled: fields.enabled.join(', '),
    redirect: fields.redirect.join(', '), children: fields.children.join(', '),
  })
  typeScriptOpen.value = false
  manualTemplateDraft.value = true
  message.success(t('已将 TypeScript 推断结果填入模板，请使用真实 JSON 预览确认'))
}

async function loadProjects() {
  projects.value = (await api.get('/analysis/projects')).data
  if (!selectedProjectId.value && projects.value[0]) selectedProjectId.value = projects.value[0].id
  const project = projects.value.find(item => item.id === selectedProjectId.value)
  try { allowedHostsText.value = JSON.parse(project?.allowedHosts || '[]').join(', ') } catch { allowedHostsText.value = '' }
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
  autoMatch()
  preview.value = undefined
  const project = projects.value.find(item => item.id === id)
  try { allowedHostsText.value = JSON.parse(project?.allowedHosts || '[]').join(', ') } catch { allowedHostsText.value = '' }
  await loadProjectData()
}

async function saveAllowedHosts() {
  if (!selectedProjectId.value) return
  const hosts = candidates(allowedHostsText.value)
  await api.put(`/analysis/projects/${selectedProjectId.value}/allowed-hosts`, { hosts })
  await loadProjects(); message.success(t('在线请求主机白名单已保存'))
}

async function createProject() {
  if (!projectDraft.name.trim() || !/^[a-z][a-z0-9-]{1,63}$/.test(projectDraft.key)) {
    message.warning(t('请填写项目名称和小写英文项目标识'))
    return
  }
  try {
    const { data } = await api.post('/analysis/projects', projectDraft)
    Object.assign(projectDraft, { name: '', key: '', stack: 'vue' })
    await loadProjects()
    await selectProject(data.id)
    message.success(t('分析项目已创建'))
  } catch (error) { message.error(messageOf(error)) }
}

function chooseTemplate(template: Template) {
  selectedTemplateId.value = template.id
  templateName.value = template.name
  scene.value = template.scene
  templateSearch.value = ''
  loadTemplateConfig(template.config)
  savedFields.value = currentFields()
  preview.value = undefined
  templateMissing.value = false
  manualTemplateDraft.value = false
}

async function saveTemplate() {
  if (!selectedProjectId.value) throw new Error(t('请先选择项目'))
  const config = templateConfig()
  const body = { projectId: selectedProjectId.value, name: templateName.value.trim(), scene: scene.value, config }
  if (!body.name) throw new Error(t('请输入模板名称'))
  if (selectedTemplateId.value && savedFields.value === currentFields()) return selectedTemplateId.value
  if (selectedTemplateId.value && selectedTemplate.value?.projectId) {
    await api.put(`/analysis/templates/${selectedTemplateId.value}`, body)
  } else {
    selectedTemplateId.value = (await api.post('/analysis/templates', body)).data.id
  }
  await loadProjectData()
  savedFields.value = currentFields()
  manualTemplateDraft.value = false
  message.success(t('模板已保存'))
  if (templateMissing.value && payloadText.value.trim()) await previewImport()
  return selectedTemplateId.value
}

async function copyTemplate() {
  if (!selectedTemplateId.value || !selectedProjectId.value) return
  const { data } = await api.post(`/analysis/templates/${selectedTemplateId.value}/copy`, { projectId: selectedProjectId.value, name: t('{0} - 副本', templateName.value) })
  await loadProjectData(); chooseTemplate(data); message.success(t('模板副本已创建'))
}

async function setDefaultTemplate() {
  if (!selectedTemplateId.value || !selectedProjectId.value) return
  await api.put(`/analysis/projects/${selectedProjectId.value}/default-template`, { templateId: selectedTemplateId.value })
  await loadProjects(); message.success(t('已设为项目默认模板'))
}

function deleteTemplate() {
  const item = selectedTemplate.value
  if (!item?.projectId) return
  Modal.confirm({
    title: t('删除模板「{0}」？', item.name),
    content: t('已被路由快照引用的模板无法删除。'), okText: t('删除'), okType: 'danger', cancelText: t('取消'),
    async onOk() {
      try {
        await api.delete('/analysis/templates/' + item.id)
        autoMatch()
        await loadProjects()
        message.success(t('模板已删除'))
      } catch (error) {
        const detail = messageOf(error)
        message.error(detail.includes('used by route snapshots') ? t('该模板已被路由快照引用，无法删除') : detail)
      }
    },
  })
}

async function exportTemplate() {
  if (!selectedTemplateId.value) return
  const { data } = await api.get(`/analysis/templates/${selectedTemplateId.value}/export`)
  const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }))
  const link = document.createElement('a'); link.href = url; link.download = `${templateName.value || 'route-template'}.json`; link.click(); URL.revokeObjectURL(url)
}

async function importTemplate(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file || !selectedProjectId.value) return
  try {
    const bundle = JSON.parse(await file.text())
    const { data } = await api.post('/analysis/templates/import', bundle, { params: { projectId: selectedProjectId.value } })
    await loadProjectData(); chooseTemplate(data); message.success(t('模板已导入'))
  } catch (error) { message.error(messageOf(error)) }
  finally { (event.target as HTMLInputElement).value = '' }
}

async function previewImport(infer = false) {
  if (busy.value && infer) return
  if (!selectedProjectId.value || (importMode.value === 'json' && !payloadText.value.trim()) || (importMode.value === 'online' && !onlineURL.value.trim())) { message.warning(t('请选择项目并填写数据来源')); return }
  busy.value = true
  templateMissing.value = false
  try {
    preview.value = undefined
    const draft = manualTemplateDraft.value || currentFields() !== savedFields.value
    const body = {
      infer, templateId: draft ? 0 : selectedTemplateId.value || 0,
      config: draft ? templateConfig() : undefined,
      payload: importMode.value === 'json' ? parseJSON(payloadText.value, t('响应内容')) : undefined, sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value,
    }
    if (importMode.value === 'online') {
      preview.value = (await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/fetch`, {
        url: onlineURL.value, method: onlineMethod.value, headers: parseJSON(onlineHeaders.value || '{}', 'Header'),
        body: onlineMethod.value === 'POST' && onlineBody.value.trim() ? parseJSON(onlineBody.value, t('请求 Body')) : undefined,
        infer, templateId: body.templateId, config: body.config, sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value,
      })).data
    } else {
      preview.value = (await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/preview`, body)).data
    }
    const result = preview.value
    if (result) {
      result.warnings ??= []
      result.globalPermissions ??= []
      result.roles ??= []
      result.routes.forEach(route => { route.permissions ??= [] })
    }
    if (infer && result?.suggestion) {
      const previousScene = scene.value
      const path = result.suggestion.routeListPath
      resetTemplate((selectedProject.value?.name || t('项目')) + ' · ' + (path || t('根数组')))
      scene.value = previousScene
      loadTemplateConfig(JSON.stringify(result.suggestion))
      preview.value = result
      message.success(t('已生成模板草稿并解析 ') + result.routes.length + t(' 条路由，请确认后保存'))
      return
    }
    if (preview.value?.matchedTemplateId && !selectedTemplateId.value) {
      const matched = templates.value.find(item => item.id === preview.value?.matchedTemplateId)
      if (matched) {
        chooseTemplate(matched)
        preview.value = result
      }
    }
    message.success(t('成功解析 {0} 条路由', preview.value?.routes.length || 0))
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
    if (importMode.value === 'online') {
      await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/fetch`, {
        url: onlineURL.value, method: onlineMethod.value, headers: parseJSON(onlineHeaders.value || '{}', 'Header'),
        body: onlineMethod.value === 'POST' && onlineBody.value.trim() ? parseJSON(onlineBody.value, t('请求 Body')) : undefined,
        templateId, sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value, commit: true,
      })
    } else {
      await api.post(`/analysis/projects/${selectedProjectId.value}/route-imports/commit`, {
        templateId, payload: parseJSON(payloadText.value, t('响应内容')), sourceType: scene.value, scope: scope.value, roleLabel: roleLabel.value,
      })
    }
    payloadText.value = ''
    preview.value = undefined
    await loadProjectData()
    message.success(t('路由和权限快照已生效，原始响应未保存'))
  } catch (error) { message.error(messageOf(error)) }
  finally { busy.value = false }
}

function resetTemplate(name = '') {
  templateSearch.value = ''
  scene.value = 'login_response'
  selectedTemplateId.value = undefined
  templateName.value = name
  Object.assign(templateForm, createDefaultTemplateForm())
  preview.value = undefined
  templateMissing.value = false
  manualTemplateDraft.value = true
  savedFields.value = currentFields()
}

function removeProject(project: Project) {
  Modal.confirm({ title: t('删除“{0}”？', project.name), content: t('该项目的模板、路由快照和标准化结果会一起删除。'), okText: t('删除'), okType: 'danger', cancelText: t('取消'), async onOk() {
    await api.delete(`/analysis/projects/${project.id}`); selectedProjectId.value = undefined; autoMatch(); await loadProjects(); message.success(t('项目已删除'))
  }})
}

async function activateSnapshot(snapshot: Snapshot) {
  if (!selectedProjectId.value || snapshot.isCurrent) return
  await api.post(`/analysis/projects/${selectedProjectId.value}/route-snapshots/${snapshot.id}/activate`)
  await loadProjectData(); message.success(t('历史快照已激活'))
}

async function compareSnapshot(snapshot: Snapshot) {
  if (!selectedProjectId.value) return
  snapshotDiff.value = (await api.get(`/analysis/projects/${selectedProjectId.value}/route-snapshots/${snapshot.id}/diff`)).data
  snapshotDiffOpen.value = true
}

async function removeSnapshot(snapshot: Snapshot) {
  if (!selectedProjectId.value || snapshot.isCurrent) return
  await api.delete(`/analysis/projects/${selectedProjectId.value}/route-snapshots/${snapshot.id}`)
  await loadProjectData(); message.success(t('历史快照已删除'))
}

savedFields.value = currentFields()
onMounted(() => loadProjects().catch(error => message.error(messageOf(error))))
</script>

<template>
  <section class="analysis-workspace">
    <aside class="analysis-projects">
      <header><div><small>{{ t('分析项目') }}</small><strong>{{ t('分析项目') }}</strong></div></header>
      <button v-for="project in projects" :key="project.id" :class="{ active: selectedProjectId === project.id }" @click="selectProject(project.id)">
        <span><DatabaseOutlined /></span><span><strong>{{ project.name }}</strong><small>{{ project.key }} · {{ project.stack }}</small></span><i @click.stop="removeProject(project)">×</i>
      </button>
      <a-empty v-if="!projects.length" :description="t('先创建第一个分析项目')" />
      <form class="analysis-project-form" @submit.prevent="createProject">
        <a-input v-model:value="projectDraft.name" :placeholder="t('项目名称')" />
        <a-input v-model:value="projectDraft.key" :placeholder="t('英文标识，例如 admin-web')" />
        <a-button type="primary" html-type="submit" block><PlusOutlined />{{ t('新建项目') }}</a-button>
      </form>
    </aside>

    <main v-if="selectedProject" class="analysis-main">
      <header class="analysis-heading"><div><small>{{ t('路由与权限导入') }}</small><h2>{{ selectedProject.name }}</h2><p>{{ t('粘贴登录响应或路由响应，通过通用模板提取路由和权限；原始响应不会保存。') }}</p></div><span v-if="snapshots[0]"><CheckCircleFilled />{{ t('当前') }} {{ snapshots[0].routeCount }} {{ t('条路由') }}</span></header>

      <SourceScanPanel :key="selectedProject.id" ref="scanPanel" :project-id="selectedProject.id" @completed="scanRevision++" />
      <APIExplorer :project-id="selectedProject.id" :revision="scanRevision"
        :pending="!!scanPanel?.archive" :busy="!!scanPanel?.busy"
        @scan="scanPanel?.runScan()" />

      <div class="analysis-grid">
        <section class="analysis-panel">
          <header><div><strong>{{ t('1. 解析模板') }}</strong><small>{{ t('定义如何从登录或菜单响应中提取路由、组件、角色和权限。仅扫描源码时可跳过。') }}</small></div></header>
          <div class="template-actions">
            <a-select class="template-picker" show-search :filter-option="false" :options="templateOptions"
              :value="selectedTemplateId ?? (manualTemplateDraft ? undefined : 0)" :search-value="templateSearch"
              :placeholder="templateName || t('新模板草稿')" @search="templateSearch = $event" @select="selectTemplate"
              @dropdown-visible-change="(open: boolean) => { if (!open) templateSearch = '' }" />
            <a-button type="primary" :loading="busy" @click="previewImport(true)"><CodeOutlined />{{ t('从 JSON 生成') }}</a-button>
            <a-button :title="t('导入模板 JSON 文件')" @click="templateImportInput?.click()"><UploadOutlined />{{ t('导入') }}</a-button>
            <a-button @click="resetTemplate()"><PlusOutlined />{{ t('新增') }}</a-button>
            <input ref="templateImportInput" hidden type="file" accept="application/json,.json" @change="importTemplate" />
          </div>
          <small>{{ t('共') }} {{ projectTemplates.length }} {{ t('个模板 · 搜索无匹配时可新增 ·') }} <a-button type="link" size="small" @click="typeScriptOpen = true">{{ t('从 TypeScript 生成') }}</a-button></small>
          <label><span>{{ t('模板名称') }}</span><a-input v-model:value="templateName" :placeholder="t('请输入模板名称')" /></label>
          <div class="analysis-pair"><label><span>{{ t('响应场景') }}</span><select v-model="scene"><option value="login_response">{{ t('登录响应') }}</option><option value="route_response">{{ t('路由响应') }}</option></select></label><label><span>{{ t('数据范围') }}</span><select v-model="scope"><option value="role_scoped">{{ t('当前角色可见') }}</option><option value="full">{{ t('全量配置') }}</option></select></label></div>
          <label><span>{{ t('角色说明（可选）') }}</span><a-input v-model:value="roleLabel" :placeholder="t('例如：admin')" /></label>
          <div class="template-config">
            <div class="template-config-title"><strong>{{ t('字段映射配置') }}</strong><small>{{ t('多个候选字段请用英文逗号分隔，系统会按从左到右的顺序匹配。') }}</small></div>
            <div class="template-config-table">
              <div class="template-config-head"><span>{{ t('配置项') }}</span><span>{{ t('字段路径 / 候选字段') }}</span></div>
              <label><span><strong>{{ t('路由列表路径') }}</strong><small>{{ t('从响应根节点找到路由数组，例如 data.menus；根节点就是数组时留空。') }}</small></span><a-input v-model:value="templateForm.routeListPath" placeholder="data.menus" /></label>
              <label><span><strong>{{ t('子路由字段') }}<i>{{ t('必填') }}</i></strong><small>{{ t('递归读取子菜单或子路由的字段名称。') }}</small></span><a-input v-model:value="templateForm.children" placeholder="children, routes, items" /></label>
              <label><span><strong>{{ t('路由地址') }}<i>{{ t('必填') }}</i></strong><small>{{ t('页面访问地址，是判断有效路由的必要字段。') }}</small></span><a-input v-model:value="templateForm.path" placeholder="path, url, routePath" /></label>
              <label><span><strong>{{ t('路由 ID') }}</strong><small>{{ t('路由的稳定唯一标识；没有时自动使用路由地址。') }}</small></span><a-input v-model:value="templateForm.routeId" placeholder="id, routeId, menuId" /></label>
              <label><span><strong>{{ t('显示名称') }}</strong><small>{{ t('菜单或页面名称，可读取嵌套字段，例如 meta.title。') }}</small></span><a-input v-model:value="templateForm.name" placeholder="name, title, meta.title" /></label>
              <label><span><strong>{{ t('页面组件') }}</strong><small>{{ t('用于后续将远程路由关联到源码页面。') }}</small></span><a-input v-model:value="templateForm.component" placeholder="component, componentPath, view" /></label>
              <label><span><strong>{{ t('权限字段') }}</strong><small>{{ t('路由节点上的权限码，支持字符串或数组。') }}</small></span><a-input v-model:value="templateForm.permissions" placeholder="permissions, permission, perms" /></label>
              <label><span><strong>{{ t('启用状态') }}</strong><small>{{ t('用于识别隐藏、停用或没有展示的路由。') }}</small></span><a-input v-model:value="templateForm.enabled" placeholder="enabled, visible, status" /></label>
              <label><span><strong>{{ t('跳转地址') }}</strong><small>{{ t('路由重定向字段，不需要时可以留空。') }}</small></span><a-input v-model:value="templateForm.redirect" placeholder="redirect" /></label>
              <label><span><strong>{{ t('全局权限路径') }}</strong><small>{{ t('响应中独立于路由树的权限集合路径。') }}</small></span><a-input v-model:value="templateForm.globalPermissionPaths" placeholder="data.permissions, data.user.permissions" /></label>
              <label><span><strong>{{ t('角色路径') }}</strong><small>{{ t('当前登录用户或响应中的角色集合路径。') }}</small></span><a-input v-model:value="templateForm.rolePaths" placeholder="data.user.roles, data.roles" /></label>
              <label><span><strong>{{ t('权限分隔符') }}</strong><small>{{ t('权限为字符串时使用的分隔符，默认英文逗号。') }}</small></span><a-input v-model:value="templateForm.permissionSeparator" class="template-separator" placeholder="," /></label>
              <label><span><strong>{{ t('默认启用状态') }}</strong><small>{{ t('响应没有状态字段时，是否默认视为启用。') }}</small></span><a-switch v-model:checked="templateForm.defaultEnabled" :checked-children="t('启用')" :un-checked-children="t('禁用')" /></label>
            </div>
          </div>
          <div class="template-operations"><a-button type="primary" @click="saveTemplate().catch(error => message.error(messageOf(error)))"><SaveOutlined />{{ selectedTemplate ? (selectedTemplate.projectId ? t('保存修改') : t('另存为项目模板')) : t('保存新模板') }}</a-button><a-button :disabled="!selectedTemplateId" @click="setDefaultTemplate"><StarFilled v-if="selectedProject?.defaultTemplateId === selectedTemplateId" /><StarOutlined v-else />{{ t('设为默认') }}</a-button><a-button :disabled="!selectedTemplateId" @click="copyTemplate"><CopyOutlined />{{ t('复制') }}</a-button><a-button :disabled="!selectedTemplateId" @click="exportTemplate"><DownloadOutlined />{{ t('导出') }}</a-button><a-button danger :disabled="!selectedTemplate?.projectId" @click="deleteTemplate"><DeleteOutlined />{{ t('删除') }}</a-button></div>
        </section>

        <section class="analysis-panel">
          <header><div><strong>{{ t('2. 数据来源') }}</strong><small>{{ t('提供实际登录或菜单响应，预览解析结果，确认后保存路由快照') }}</small></div><a-radio-group v-model:value="importMode" button-style="solid"><a-radio-button value="json">{{ t('手工 JSON') }}</a-radio-button><a-radio-button value="online">{{ t('在线请求') }}</a-radio-button></a-radio-group></header>
          <a-alert v-if="templateMissing" type="warning" show-icon :message="t('当前 JSON 没有匹配的模板')" :description="t('可根据当前响应自动生成模板，或手动新增。')"><template #action><a-button @click="resetTemplate()">{{ t('新增模板') }}</a-button></template></a-alert>
          <template v-if="importMode === 'json'"><label><span>{{ t('粘贴响应内容') }}</span><a-textarea v-model:value="payloadText" :rows="20" class="analysis-code-input" :placeholder="t('在此粘贴 JSON；Token 和用户信息不会保存')" spellcheck="false" /></label></template>
          <div v-else class="online-route-form">
            <a-alert type="info" show-icon :message="t('敏感数据仅用于当次请求')" :description="t('Header、Cookie、Token、请求 Body 和原始响应不会写入数据库或日志。确认快照时会重新请求一次。')" />
            <label><span>{{ t('允许访问的主机') }}</span><small>{{ t('项目级白名单，填写域名或域名:端口，多个用英文逗号分隔。') }}</small><div><a-input v-model:value="allowedHostsText" placeholder="api.example.com, 10.0.0.8:8080" /><a-button @click="saveAllowedHosts">{{ t('保存白名单') }}</a-button></div></label>
            <div class="online-url-row"><a-select v-model:value="onlineMethod" :options="[{ value: 'GET' }, { value: 'POST' }]" /><a-input v-model:value="onlineURL" placeholder="https://api.example.com/menu/routes" /></div>
            <label><span>{{ t('请求头 JSON') }}</span><a-textarea v-model:value="onlineHeaders" :rows="6" class="analysis-code-input" placeholder='{"Authorization":"Bearer ..."}' spellcheck="false" /></label>
            <label v-if="onlineMethod === 'POST'"><span>{{ t('请求 Body JSON（可选）') }}</span><a-textarea v-model:value="onlineBody" :rows="5" class="analysis-code-input" placeholder='{"tenantId":1001}' spellcheck="false" /></label>
          </div>
          <a-button size="large" block :loading="busy" @click="previewImport(true)"><CodeOutlined />{{ t('根据当前响应生成模板并预览') }}</a-button>
          <a-button type="primary" size="large" block :loading="busy" @click="previewImport()"><SearchOutlined />{{ t('解析并预览') }}</a-button>
        </section>
      </div>

      <section v-if="preview" class="analysis-preview">
        <header><div><strong>{{ t('3. 标准化预览') }}</strong><small>{{ preview.routes.length }} {{ t('条路由 ·') }} {{ preview.globalPermissions.length }} {{ t('个全局权限 · 角色') }} {{ preview.roles.join(', ') || t('未识别') }}</small></div><a-button type="primary" size="large" :loading="busy" @click="commitImport">{{ t('确认并生成快照') }}</a-button></header>
        <a-alert v-if="preview.warnings.length" type="warning" show-icon :message="t('{0} 条解析警告', preview.warnings.length)" :description="preview.warnings.slice(0, 3).map(serverText).join(locale === 'en-US' ? '; ' : '；')" />
        <div class="route-preview-table"><div class="route-preview-head"><span>{{ t('路由') }}</span><span>{{ t('组件') }}</span><span>{{ t('权限') }}</span><span>{{ t('状态') }}</span></div><div v-for="route in preview.routes" :key="`${route.externalId}-${route.path}`"><span><strong>{{ route.name || t('未命名') }}</strong><small>{{ route.path }}</small></span><code>{{ route.componentKey || '—' }}</code><span>{{ route.permissions.join(', ') || '—' }}</span><i :class="{ enabled: route.enabled }">{{ route.enabled ? t('启用') : t('禁用') }}</i></div></div>
      </section>

      <section v-if="snapshots.length" class="analysis-snapshots"><header><strong>{{ t('导入快照') }}</strong><small>{{ t('可比较差异或恢复历史快照；当前版本不能删除') }}</small></header><div><article v-for="snapshot in snapshots" :key="snapshot.id"><span :class="{ current: snapshot.isCurrent }">{{ snapshot.isCurrent ? t('当前') : t('历史') }}</span><strong>{{ snapshot.routeCount }} {{ t('条路由 ·') }} {{ snapshot.permissionCount }} {{ t('个权限') }}</strong><small>{{ snapshot.sourceType === 'login_response' ? t('登录响应') : t('路由响应') }} · {{ snapshot.roleLabel || (snapshot.scope === 'full' ? t('全量') : t('当前角色')) }} · {{ new Date(snapshot.createdAt).toLocaleString(locale) }}</small><div><a-button size="small" @click="compareSnapshot(snapshot)">{{ t('查看差异') }}</a-button><a-button v-if="!snapshot.isCurrent" size="small" @click="activateSnapshot(snapshot)">{{ t('激活') }}</a-button><a-button v-if="!snapshot.isCurrent" size="small" danger @click="removeSnapshot(snapshot)">{{ t('删除') }}</a-button></div></article></div></section>
    </main>
    <main v-else class="analysis-empty"><DatabaseOutlined /><h2>{{ t('创建分析项目后开始') }}</h2><p>{{ t('项目与服务器相互独立，无需连接 SSH。') }}</p></main>

    <a-modal v-model:open="typeScriptOpen" :title="t('从 TypeScript 类型生成模板')" :width="820" :footer="null" class="typescript-template-modal" destroy-on-close>
      <p class="typescript-intro">{{ t('粘贴响应类型和路由实体定义，系统只解析语法树，不会执行代码。生成内容是字段建议，仍需使用真实 JSON 预览确认。') }}</p>
      <label class="typescript-source"><span>{{ t('TypeScript 类型定义') }}</span><a-textarea v-model:value="typeScriptSource" :rows="14" class="analysis-code-input" spellcheck="false" placeholder="interface LoginResponse { data: { menus: MenuItem[] } }&#10;interface MenuItem { path: string; children?: MenuItem[] }" /></label>
      <div class="typescript-toolbar">
        <label v-if="typeScriptSuggestion"><span>{{ t('根响应类型') }}</span><a-select v-model:value="typeScriptRoot" :options="typeScriptSuggestion.typeNames.map(name => ({ label: name, value: name }))" style="min-width: 220px" @change="analyzeTypeScript(String($event))" /></label>
        <label v-if="typeScriptSuggestion?.routeCandidates.length"><span>{{ t('路由数组候选') }}</span><a-select v-model:value="typeScriptRoutePath" :options="typeScriptSuggestion.routeCandidates.map(item => ({ label: t('{0}（评分 {1}）', item.path, item.score), value: item.path }))" style="min-width: 250px" @change="analyzeTypeScript(typeScriptRoot, String($event))" /></label>
        <a-button type="primary" :loading="typeScriptBusy" @click="analyzeTypeScript()"><SearchOutlined />{{ t('分析类型') }}</a-button>
      </div>
      <section v-if="typeScriptSuggestion" class="typescript-result">
        <header><div><strong>{{ t('模板建议') }}</strong><small>{{ t('根类型') }} {{ typeScriptSuggestion.rootType }} {{ t('· 路由数组') }} {{ typeScriptSuggestion.routeListPath }}</small></div><span>{{ typeScriptSuggestion.confidence }}{{ t('% 置信度') }}</span></header>
        <a-alert v-if="typeScriptSuggestion.warnings.length" type="warning" show-icon :message="t('{0} 项需要确认', typeScriptSuggestion.warnings.length)" :description="typeScriptSuggestion.warnings.join('；')" />
        <div class="typescript-mappings"><span><small>{{ t('路由地址') }}</small>{{ typeScriptSuggestion.fields.path.join(', ') || t('未识别') }}</span><span><small>{{ t('子路由') }}</small>{{ typeScriptSuggestion.fields.children.join(', ') || t('未识别') }}</span><span><small>{{ t('组件') }}</small>{{ typeScriptSuggestion.fields.component.join(', ') || t('未识别') }}</span><span><small>{{ t('权限') }}</small>{{ typeScriptSuggestion.fields.permissions.join(', ') || t('未识别') }}</span></div>
        <a-button type="primary" size="large" block @click="applyTypeScriptSuggestion">{{ t('确认并填入模板表格') }}</a-button>
      </section>
    </a-modal>
    <a-modal v-model:open="snapshotDiffOpen" :title="t('路由快照差异')" :footer="null" class="typescript-template-modal">
      <div v-if="snapshotDiff" class="snapshot-diff-grid"><section><strong>{{ t('新增路由') }}</strong><span v-for="item in snapshotDiff.addedRoutes" :key="item">+ {{ item }}</span><small v-if="!snapshotDiff.addedRoutes.length">{{ t('无') }}</small></section><section><strong>{{ t('删除路由') }}</strong><span v-for="item in snapshotDiff.removedRoutes" :key="item">- {{ item }}</span><small v-if="!snapshotDiff.removedRoutes.length">{{ t('无') }}</small></section><section><strong>{{ t('变更路由') }}</strong><span v-for="item in snapshotDiff.changedRoutes" :key="item">~ {{ item }}</span><small v-if="!snapshotDiff.changedRoutes.length">{{ t('无') }}</small></section><section><strong>{{ t('权限变化') }}</strong><span v-for="item in snapshotDiff.addedPermissions" :key="`+${item}`">+ {{ item }}</span><span v-for="item in snapshotDiff.removedPermissions" :key="`-${item}`">- {{ item }}</span><small v-if="!snapshotDiff.addedPermissions.length && !snapshotDiff.removedPermissions.length">{{ t('无') }}</small></section></div>
    </a-modal>
  </section>
</template>
