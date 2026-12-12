<script setup lang="ts">
import { QuestionCircleOutlined } from '@ant-design/icons-vue'
defineProps<{ text: string }>()
</script>

<template>
  <a-tooltip :title="text" :trigger="['hover', 'focus', 'click']">
    <QuestionCircleOutlined class="field-help" tabindex="0" role="button" :aria-label="text"
      @click.stop.prevent @keydown.enter.stop @keydown.space.stop />
  </a-tooltip>
</template>

<style scoped>
.field-help { margin-inline: 5px; font-size: 13px; color: var(--quiet); cursor: help; vertical-align: -1px }
.field-help:hover,.field-help:focus { color:var(--accent) }
</style>
