<script setup lang="ts">
import { ref } from 'vue'
import manualText from '../../../INSTRUCTION_MANUAL.md?raw'

const manualOpen = ref(false)
const manualReader = ref<HTMLElement>()

function escapeHTML(value: string) {
  return value.replace(/[&<>"']/g, character => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[character]!)
}
function inlineMarkdown(value: string) {
  return escapeHTML(value)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
}
function renderMarkdown(source: string) {
  const html: string[] = []
  const lines = source.replace(/\r\n/g, '\n').split('\n')
  let code: string[] | undefined
  let list: 'ul' | 'ol' | undefined
  let paragraph: string[] = []
  let headingIndex = 0
  const closeList = () => { if (list) html.push(`</${list}>`); list = undefined }
  const closeParagraph = () => {
    if (paragraph.length) html.push(`<p>${inlineMarkdown(paragraph.join(' '))}</p>`)
    paragraph = []
  }
  for (const line of lines) {
    if (line.startsWith('```')) {
      closeParagraph(); closeList()
      if (code) { html.push(`<pre><code>${escapeHTML(code.join('\n'))}</code></pre>`); code = undefined } else code = []
      continue
    }
    if (code) { code.push(line); continue }
    if (!line.trim()) { closeParagraph(); closeList(); continue }
    const heading = line.match(/^(#{1,4})\s+(.+)$/)
    if (heading) {
      closeParagraph(); closeList()
      const level = Math.min(4, heading[1].length)
      html.push(`<h${level} id="manual-section-${headingIndex++}">${inlineMarkdown(heading[2])}</h${level}>`)
      continue
    }
    if (line.startsWith('> ')) {
      closeParagraph(); closeList()
      html.push(`<blockquote>${inlineMarkdown(line.slice(2))}</blockquote>`)
      continue
    }
    const unordered = line.match(/^\s*-\s+(.+)$/)
    const ordered = line.match(/^\s*\d+\.\s+(.+)$/)
    if (unordered || ordered) {
      closeParagraph()
      const type = unordered ? 'ul' : 'ol'
      if (list !== type) { closeList(); list = type; html.push(`<${type}>`) }
      html.push(`<li>${inlineMarkdown((unordered || ordered)![1])}</li>`)
      continue
    }
    paragraph.push(line.trim())
  }
  closeParagraph(); closeList()
  if (code) html.push(`<pre><code>${escapeHTML(code.join('\n'))}</code></pre>`)
  return html.join('')
}
const manualHTML = renderMarkdown(manualText)
const manualOutline = manualText.split(/\r?\n/).flatMap(line => {
  const heading = line.match(/^(#{1,3})\s+(.+)$/)
  return heading ? [{ level: heading[1].length, title: heading[2] }] : []
}).map((item, index) => ({ ...item, id: `manual-section-${index}` }))

function openManual() {
  manualOpen.value = true
}
function scrollToSection(id: string) {
  manualReader.value?.querySelector<HTMLElement>(`#${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
</script>

<template>
  <section class="guide-page">
    <header class="page-title editorial-title">
      <div>
        <span class="eyebrow">START HERE / 00</span>
        <h1>{{ $t('guide.open') }}</h1>
        <p>{{ $t('guide.welcome.text') }}</p>
      </div>
      <span class="index-mark">ZDS—01</span>
    </header>

    <div class="guide-intro">
      <p class="guide-lead">{{ $t('guide.welcome.tip') }}</p>
      <div class="guide-principle">
        <span>NO COMMANDS REQUIRED</span>
        <strong>把网站运维变成可检查、可撤回、可重复的日常操作。</strong>
      </div>
    </div>

    <h2 class="section-heading"><span>01</span> 三步开始管理</h2>
    <div class="guide-steps">
      <article>
        <span class="step-no">01</span>
        <h3>添加并连接服务器</h3>
        <p>录入服务器名称、IP、SSH 端口和账号。连接成功后，系统会自动同步这台服务器上的 Nginx 网站。</p>
        <code>SERVER → ADD → CONNECT</code>
      </article>
      <article>
        <span class="step-no">02</span>
        <h3>一键部署</h3>
        <p>新建网站，或选择已有网站替换构建物。上传 ZIP、文件或整个文件夹，其余步骤由本机与远程任务协同完成。</p>
        <code>SELECT → UPLOAD → DEPLOY</code>
      </article>
      <article>
        <span class="step-no">03</span>
        <h3>安全配置双检保护</h3>
        <p>配置变更必须先通过 nginx -t 检查，才允许重新加载。静态文件更新不会误触服务配置。</p>
        <code>EDIT → CHECK → RELOAD</code>
      </article>
    </div>

    <h2 class="section-heading"><span>02</span> 常见任务操作手册</h2>
    <div class="manual-grid">
      <article><span>PLAYBOOK / 01</span><h3>更新已有网站</h3><p>进入部署，选择“仅替换构建产物”，选中目标网站后上传新的 ZIP 或静态文件。</p></article>
      <article><span>PLAYBOOK / 02</span><h3>修改首页标题与查看配置</h3><p>在 Nginx 服务卡片中直接修改 HTML 标题；点击“配置原文”查看对应 server block。</p></article>
      <article><span>PLAYBOOK / 03</span><h3>启用“源文件”编辑</h3><p>在左侧安全区创建或输入管理员密码。验证通过后，Nginx 页面会显示“源文件”标签。</p></article>
      <article><span>PLAYBOOK / 04</span><h3>服务器批量管理</h3><p>使用服务器页的 XLSX 导入与导出。连接密码始终以加密内容存储和迁移。</p></article>
    </div>
    <button class="manual-link" @click="openManual">查看完整操作手册 <span>INSTRUCTION_MANUAL.md ↗</span></button>

    <el-dialog v-model="manualOpen" :title="$t('guide.manualTitle')" width="min(920px, 92vw)" class="manual-dialog">
      <div class="manual-layout">
        <nav class="manual-outline" :aria-label="$t('guide.manualContents')">
          <strong>{{ $t('guide.manualContents') }}</strong>
          <button v-for="item in manualOutline" :key="item.id" :class="`level-${item.level}`" @click="scrollToSection(item.id)">{{ item.title }}</button>
        </nav>
        <article ref="manualReader" class="manual-reader" v-html="manualHTML"></article>
      </div>
    </el-dialog>
  </section>
</template>
