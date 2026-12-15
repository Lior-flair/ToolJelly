<script setup lang="ts">
import { t } from '../i18n'
import { computed, nextTick, ref } from 'vue'

const props = withDefaults(defineProps<{
  modelValue: string
  ariaLabel?: string
  minHeight?: string
}>(), {
  ariaLabel: t('Nginx 配置编辑器'),
  minHeight: '320px',
})
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const textarea = ref<HTMLTextAreaElement>()
const highlightLayer = ref<HTMLElement>()

function escapeHTML(value: string) {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
}

function commentStart(line: string) {
  let quote = ''
  let escaped = false
  for (let index = 0; index < line.length; index++) {
    const character = line[index]
    if (escaped) {
      escaped = false
      continue
    }
    if (character === '\\') {
      escaped = true
      continue
    }
    if (quote) {
      if (character === quote) quote = ''
      continue
    }
    if (character === '"' || character === "'") quote = character
    else if (character === '#') return index
  }
  return -1
}

const tokenRE = /https?:\/\/[^\s;]+|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\$[A-Za-z_][\w]*|\b\d+(?:\.\d+)?(?:ms|s|m|h|k|M|G)?\b|[{};]|[A-Za-z_][\w-]*/g

function highlightCode(code: string) {
  return code.split('\n').map(line => {
    const commentAt = commentStart(line)
    const source = commentAt >= 0 ? line.slice(0, commentAt) : line
    const comment = commentAt >= 0 ? line.slice(commentAt) : ''
    const firstToken = source.search(/\S/)
    let output = ''
    let cursor = 0
    for (const match of source.matchAll(tokenRE)) {
      const value = match[0]
      const index = match.index || 0
      output += escapeHTML(source.slice(cursor, index))
      let type = 'plain'
      if (index === firstToken && /^[A-Za-z_]/.test(value)) type = 'directive'
      else if (/^https?:\/\//.test(value)) type = 'url'
      else if (/^["']/.test(value)) type = 'string'
      else if (value.startsWith('$')) type = 'variable'
      else if (/^\d/.test(value)) type = 'number'
      else if (/^[{};]$/.test(value)) type = 'punctuation'
      output += type === 'plain' ? escapeHTML(value) : `<span class="syntax-${type}">${escapeHTML(value)}</span>`
      cursor = index + value.length
    }
    output += escapeHTML(source.slice(cursor))
    if (comment) output += `<span class="syntax-comment">${escapeHTML(comment)}</span>`
    return output || ' '
  }).join('\n')
}

const highlighted = computed(() => highlightCode(props.modelValue))

function syncScroll() {
  if (!textarea.value || !highlightLayer.value) return
  highlightLayer.value.scrollTop = textarea.value.scrollTop
  highlightLayer.value.scrollLeft = textarea.value.scrollLeft
}

function update(event: Event) {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value)
}

async function insertIndent(event: KeyboardEvent) {
  if (event.key !== 'Tab' || !textarea.value) return
  event.preventDefault()
  const target = textarea.value
  const start = target.selectionStart
  const end = target.selectionEnd
  const value = props.modelValue.slice(0, start) + '  ' + props.modelValue.slice(end)
  emit('update:modelValue', value)
  await nextTick()
  target.selectionStart = target.selectionEnd = start + 2
}
</script>

<template>
  <div class="nginx-code-editor" :style="{ minHeight }">
    <pre ref="highlightLayer" aria-hidden="true"><code v-html="highlighted"></code></pre>
    <textarea
      ref="textarea"
      :value="modelValue"
      :aria-label="ariaLabel"
      :spellcheck="false"
      autocapitalize="none"
      autocomplete="off"
      @input="update"
      @scroll="syncScroll"
      @keydown="insertIndent"
    ></textarea>
  </div>
</template>
