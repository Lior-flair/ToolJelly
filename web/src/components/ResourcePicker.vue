<script setup lang="ts">
import { computed, ref } from 'vue'
import { DownOutlined, FolderOpenOutlined, CheckOutlined } from '@ant-design/icons-vue'
import { t } from '../i18n'
type Item = {id:number; name:string; hint:string; group:string}
const props = defineProps<{items:Item[]; current?:number; server?:boolean; disabled?:boolean; loading?:boolean}>()
defineEmits<{select:[id:number]; clear:[]; manage:[]; add:[]}>()
const open = ref(false)
const query = ref('')
const active = computed(() => props.items.find(i=>i.id===props.current))
const label = computed(() => {
  if (props.loading) return t('读取中…')
  if (active.value) return active.value.name
  if (!props.server) return t('选择项目')
  const last = props.items[0]
  return last?.group === t('上次连接') ? last.name + ' · ' + t('未连接') : t('选择服务器')
})
const groups = computed(() => {
  const result = new Map<string,Item[]>()
  for (const item of props.items) {
    if (!(item.name+' '+item.hint).toLowerCase().includes(query.value.trim().toLowerCase())) continue
    if (!result.has(item.group)) result.set(item.group,[])
    result.get(item.group)!.push(item)
  }
  return Array.from(result)
})
</script>

<template>
  <a-popover v-model:open="open" trigger="click" placement="bottomRight" overlay-class-name="resource-pop" @open-change="query=''">
    <button class="server-switch" :disabled="disabled" :title="active?.hint">
      <i v-if="server" :class="{ live:active }"/><FolderOpenOutlined v-else/>
      <span class="pick-name">{{ label }}</span>
      <DownOutlined/>
    </button>
    <template #content>
      <div class="pick-menu" @keydown.esc="open=false">
        <a-input v-model:value="query" allow-clear :placeholder="server?t('搜索名称或地址'):t('搜索项目或路径')"/>
        <div class="pick-scroll">
          <template v-for="[group, rows] in groups" :key="group">
            <small>{{ group }}</small>
            <button v-for="item in rows" :key="item.id" :disabled="disabled" @click="open=false; $emit('select',item.id)">
              <span>{{ item.name }}<small>{{ item.hint }}</small></span><CheckOutlined v-if="item.id===current"/>
            </button>
          </template>
          <small v-if="!groups.length">{{ t('暂无匹配记录') }}</small>
        </div>
        <button v-if="current" :disabled="disabled" @click="open=false;$emit('clear')">{{ server?t('断开连接'):t('取消选择') }}</button>
        <button @click="open=false;$emit('add')">＋ {{ server?t('新增服务器'):t('新增项目') }}</button>
        <button @click="open=false;$emit('manage')">{{ server?t('服务器管理'):t('项目管理') }} →</button>
      </div>
    </template>
  </a-popover>
</template>