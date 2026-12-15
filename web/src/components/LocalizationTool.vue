<script setup lang="ts">
import { serverText } from '../serverText'
import { t } from '../i18n'
import { computed, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { api, messageOf } from '../api'
import { scanLanguageFiles, type LanguageSource } from '../localization'

const tab = ref('export')
const files = ref<File[]>([])
const directoryName = ref('')
const layout = ref<'files' | 'folders'>('files')
const sourceMode = ref('nested')
const languages = ref<LanguageSource[]>([])
const selected = ref<string[]>([])
const errors = ref<string[]>([])
const scanning = ref(false)
const exporting = ref(false)
const importing = ref(false)
const importFile = ref<File>()
const importMode = ref('nested')
const results = ref<Record<string, string>>({})
const importError = ref('')
const format = ref('xlsx')
let scanVersion = 0
let importVersion = 0
const keyCount = computed(() => new Set(languages.value.filter(l => selected.value.includes(l.name)).flatMap(l => Object.keys(l.values))).size)
async function scan() {
  const version = ++scanVersion
  scanning.value = true
  languages.value = []; selected.value = []; errors.value = []
  try {
    const result = await scanLanguageFiles(files.value, layout.value, sourceMode.value === 'nested')
    if (version !== scanVersion) return
    languages.value = result.languages
    selected.value = result.languages.map(l => l.name)
    errors.value = result.errors
  } finally { if (version === scanVersion) scanning.value = false }
}
function chooseDirectory(event: Event) {
  const input = event.target as HTMLInputElement
  files.value = Array.from(input.files || [])
  directoryName.value = files.value[0]?.webkitRelativePath.split('/')[0] || ''
  void scan()
  input.value = ''
}
watch([layout, sourceMode], () => { if (files.value.length) void scan() })
async function exportTable() {
  exporting.value = true
  try {
    const values = Object.fromEntries(languages.value.filter(l => selected.value.includes(l.name)).map(l => [l.name, l.values]))
    const response = await api.post('/localization/export', { languages: selected.value, values, format: format.value }, { responseType: 'blob' })
    const url = URL.createObjectURL(response.data)
    const link = document.createElement('a')
    link.href = url; link.download = `translations.${format.value}`; link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
    message.success(t('已导出多语言表格'))
  } catch (error) {
    const data = (error as { response?: { data?: unknown } }).response?.data
    if (data instanceof Blob) {
      try { message.error(serverText(JSON.parse(await data.text()).error)); return } catch { /* Fall back to request error. */ }
    }
    message.error(messageOf(error))
  } finally { exporting.value = false }
}
function chooseImport(event: Event) {
  importFile.value = (event.target as HTMLInputElement).files?.[0]
  ;(event.target as HTMLInputElement).value = ''
}
async function convert() {
  const version = ++importVersion
  results.value = {}; importError.value = ''
  if (!importFile.value) return
  importing.value = true
  try {
    const form = new FormData()
    form.append('file', importFile.value); form.append('mode', importMode.value)
    const response = await api.post('/localization/import', form)
    if (version === importVersion) results.value = response.data.languages
  } catch (error) { if (version === importVersion) importError.value = messageOf(error) }
  finally { if (version === importVersion) importing.value = false }
}
watch([importFile, importMode], () => { ++importVersion; importing.value = false; results.value = {}; importError.value = '' })
async function copy(content: string) {
  try { await navigator.clipboard.writeText(content); message.success(t('已复制 JSON')) }
  catch { message.error(t('复制失败，请选中下方 JSON 手动复制')) }
}
</script>

<template>
  <section class="localization-workspace" aria-labelledby="localization-title">
    <div class="workspace-heading">
      <div><h1 id="localization-title">{{ t('多语言导入导出') }}</h1><p>{{ t('语言 JSON 与 Excel / CSV 互转，按语言整理翻译内容。') }}</p></div>
    </div>
    <a-tabs v-model:activeKey="tab">
      <a-tab-pane key="export" :tab="t('导出表格')">
        <div class="glass-panel tool-panel">
          <h2>{{ t('1. 选择语言目录') }}</h2>
          <p>{{ t('选择包含 en.json、zh-CN.json 或 en/、zh-CN/ 的目录，只扫描 JSON 文件。') }}</p>
          <div class="controls">
            <label class="file-button">{{ t('选择目录') }}<input type="file" webkitdirectory multiple @change="chooseDirectory" /></label>
            <span class="selected-file">{{ directoryName || t('尚未选择目录') }}</span>
          </div>
          <div class="field"><span id="layout-label">{{ t('目录结构') }}</span><a-radio-group v-model:value="layout" aria-labelledby="layout-label"><a-radio-button value="files">{{ t('语言文件：en.json') }}</a-radio-button><a-radio-button value="folders">{{ t('语言文件夹：en/common.json') }}</a-radio-button></a-radio-group></div>
          <div class="field"><span id="source-label">{{ t('源 JSON key') }}</span><a-radio-group v-model:value="sourceMode" aria-labelledby="source-label"><a-radio-button value="nested">{{ t('嵌套') }}</a-radio-button><a-radio-button value="flat">{{ t('平铺') }}</a-radio-button></a-radio-group></div>
          <p class="hint">{{ t('嵌套 key 使用点号连接，如 common.save。文件夹模式下 en/common.json 的 save 导出为 common.save。请选择直接包含语言文件夹的父目录。') }}</p>
          <a-spin v-if="scanning" :tip="t('正在扫描语言文件…')" />
          <div v-if="errors.length" role="alert" class="scan-errors"><strong>{{ t('以下文件无法处理，请修正后重新选择目录：') }}</strong><p v-for="error in errors" :key="error">{{ error }}</p></div>
          <h2 class="export-section-title">{{ t('2. 勾选语言并导出') }}</h2>
          <div v-if="languages.length" class="language-list">
            <div class="controls"><a-button size="small" @click="selected = languages.map(l => l.name)">{{ t('全选') }}</a-button><a-button size="small" @click="selected = []">{{ t('清空选择') }}</a-button></div>
            <a-checkbox-group v-model:value="selected">
              <div v-for="language in languages" :key="language.name" class="language-row">
                <a-checkbox :value="language.name">{{ language.name }}</a-checkbox>
                <span>{{ Object.keys(language.values).length }} {{ t('个 key ·') }} {{ language.paths.length }} {{ t('个文件') }}</span>
                <small>{{ language.paths.join('、') }}</small>
              </div>
            </a-checkbox-group>
          </div>
          <a-empty v-else-if="!scanning" :description="directoryName ? t('未找到语言 JSON，请检查目录结构选项') : t('选择目录后显示可导出的语言')" />
          <div class="controls export-controls">
            <a-radio-group v-model:value="format" :aria-label="t('导出格式')"><a-radio-button value="xlsx">Excel (.xlsx)</a-radio-button><a-radio-button value="csv">CSV (.csv)</a-radio-button></a-radio-group>
            <a-button type="primary" :loading="exporting" :disabled="scanning || !selected.length || !keyCount || !!errors.length" @click="exportTable">{{ t('导出') }} {{ selected.length }} {{ t('种语言 /') }} {{ keyCount }} {{ t('个 key') }}</a-button>
          </div>
          <p class="hint">{{ t('表头：') }}{{ ['key', ...selected].join(',') }}{{ t('。包含所有所选语言的 key，缺失翻译留空。Excel 单元格按文本写入；CSV 使用 UTF-8 编码。') }}</p>
        </div>
      </a-tab-pane>
      <a-tab-pane key="import" :tab="t('导入并复制 JSON')">
        <div class="glass-panel tool-panel">
          <h2>{{ t('1. 选择 Excel 或 CSV') }}</h2>
          <p>{{ t('第一行为 key,en,zh-CN,...。每个语言列生成一份 JSON；Excel 读取第一个工作表。') }}</p>
          <div class="controls"><label class="file-button">{{ t('选择文件') }}<input type="file" accept=".xlsx,.xlsm,.csv" @change="chooseImport" /></label><span class="selected-file">{{ importFile?.name || t('尚未选择文件') }}</span></div>
          <div class="field"><span id="mode-label">{{ t('生成 JSON 的 key 结构') }}</span><a-radio-group v-model:value="importMode" aria-labelledby="mode-label"><a-radio-button value="nested">{{ t('嵌套 key') }}</a-radio-button><a-radio-button value="flat">{{ t('平铺 key') }}</a-radio-button></a-radio-group></div>
          <p class="hint">{{ importMode === 'nested' ? t('common.save → { "common": { "save": "保存" } }') : t('common.save → { "common.save": "保存" }') }}{{ t('。翻译按字符串保留，空白单元格生成空字符串。') }}</p>
          <a-button type="primary" :loading="importing" :disabled="!importFile" @click="convert">{{ t('识别并生成 JSON') }}</a-button>
          <a-alert v-if="importError" type="error" show-icon :message="importError" class="import-error" />
        </div>
        <div v-if="Object.keys(results).length" class="results">
          <div class="results-heading"><h2>{{ t('2. 复制语言 JSON') }}</h2><span>{{ Object.keys(results).length }} {{ t('种语言') }}</span></div>
          <div class="results-grid">
          <article v-for="(content, language) in results" :key="language" class="glass-panel tool-panel">
            <div class="result-heading"><h3>{{ language }}.json</h3><a-button @click="copy(content)">{{ t('复制 JSON') }}</a-button></div>
            <textarea :value="content" readonly spellcheck="false" :aria-label="t('{0} JSON 内容', language)" />
          </article>
          </div>
        </div>
      </a-tab-pane>
    </a-tabs>
  </section>
</template>

<style scoped>
.localization-workspace {
  width: min(1180px, calc(100% - 48px));
  min-width: 0;
  margin: 0 auto;
  padding: 32px 0 48px;
}
.workspace-heading, .result-heading, .results-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.workspace-heading { margin-bottom: 24px; }
.workspace-heading > div { min-width: 0; }
.workspace-heading h1 { margin: 0 0 8px; font-size: clamp(24px, 3vw, 32px); line-height: 1.3; letter-spacing: -.025em; }
.workspace-heading p { margin: 0; }
.workspace-heading > .ant-btn { flex-shrink: 0; }
p, .language-row span, .language-row small { color: var(--muted); }
p { line-height: 1.8; }
.localization-workspace :deep(.ant-tabs-nav) { margin-bottom: 24px; }
.localization-workspace :deep(.ant-tabs-tab) { padding: 12px 4px; }
.localization-workspace :deep(.ant-tabs-content-holder) { min-width: 0; }
.tool-panel { min-width: 0; padding: 28px; border-radius: 20px; }
h2 { font-size: 18px; font-weight: 600; line-height: 1.5; margin: 0 0 10px; }
h3 { margin: 0; font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
.tool-panel > p { margin: 0 0 20px; }
.controls { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; min-width: 0; }
.selected-file { min-width: 0; overflow-wrap: anywhere; font-size: 13px; color: var(--muted); }
.field { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; margin-top: 24px; }
.field > span { min-width: 156px; color: var(--text); font-size: 13px; }
.field :deep(.ant-radio-group) { display: flex; flex-wrap: wrap; row-gap: 8px; }
.file-button { display: inline-flex; flex-shrink: 0; align-items: center; position: relative; min-height: 44px; padding: 9px 20px; border: 1px solid rgba(var(--tint),.6); border-radius: 12px; color: var(--success); background: rgba(var(--tint),.07); cursor: pointer; transition: background 150ms ease, border-color 150ms ease; }
.file-button:hover { background: rgba(var(--tint),.16); border-color: #65dec0; }
.file-button:focus-within { outline: 2px solid #65dec0; outline-offset: 3px; }
.file-button input { position: absolute; inset: 0; opacity: 0; width: 100%; cursor: pointer; }
.tool-panel > .hint { font-size: 13px; line-height: 1.8; margin: 16px 0 24px; overflow-wrap: anywhere; }
.tool-panel > .hint:last-child { margin-bottom: 0; }
.export-section-title { padding-top: 24px; margin-top: 24px; border-top: 1px solid var(--border); }
.language-list { margin: 20px 0; }
.language-list :deep(.ant-checkbox-group) { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-top: 16px; }
.language-row { display: flex; min-width: 0; align-items: center; flex-wrap: wrap; gap: 8px 12px; padding: 16px; border: 1px solid var(--border); border-radius: 12px; background: rgba(255,255,255,.02); }
.language-row span { font-size: 12px; }
.language-row small { width: 100%; font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; }
.export-controls { margin-top: 24px; padding-top: 20px; border-top: 1px solid var(--border); }
.scan-errors { padding: 16px; background: var(--inset); border-radius: 12px; margin: 20px 0; overflow-wrap: anywhere; }
.scan-errors p { color: var(--danger); margin-bottom: 8px; }
.import-error { margin-top: 20px; }
.results { margin-top: 28px; }
.results-heading { margin-bottom: 16px; }
.results-heading h2 { margin: 0; }
.results-heading > span { flex-shrink: 0; color: var(--muted); font-size: 13px; }
.results-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
.results-grid > :only-child { grid-column: 1 / -1; }
.results-grid .tool-panel { padding: 20px; }
.result-heading { margin-bottom: 16px; }
.result-heading > .ant-btn { flex-shrink: 0; }
textarea { display: block; width: 100%; height: 400px; min-height: 240px; resize: vertical; background: var(--inset); color: var(--text); border: 1px solid var(--border-strong); border-radius: 12px; padding: 16px; font: 13px/1.8 Consolas, monospace; tab-size: 2; scrollbar-width: thin; scrollbar-color: #49425e #101618; }
textarea:focus-visible { outline: 2px solid #65dec0; outline-offset: 2px; }
@media (max-width: 900px) {
  .results-grid { grid-template-columns: 1fr; }
}
@media (max-width: 760px) {
  .localization-workspace { width: calc(100% - 28px); padding-top: 24px; }
  .tool-panel { padding: 20px; }
  .workspace-heading { align-items: flex-start; }
  .workspace-heading p { font-size: 13px; }
  .field { align-items: flex-start; flex-direction: column; gap: 10px; }
  .language-list :deep(.ant-checkbox-group) { grid-template-columns: 1fr; }
}
@media (max-width: 480px) {
  .workspace-heading { flex-direction: column; }
  .tool-panel, .results-grid .tool-panel { padding: 16px; border-radius: 16px; }
  .export-controls { align-items: stretch; flex-direction: column; }
  .export-controls > .ant-btn { width: 100%; }
  textarea { height: 320px; padding: 12px; font-size: 12px; }
}
</style>
