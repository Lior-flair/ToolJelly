<script setup lang="ts">
import { computed, ref } from 'vue'
import { defaultProfile, environments, type BuildProfile } from '../resources'
import { t } from '../i18n'

const props = defineProps<{profiles:Record<string, BuildProfile>}>()
const env = ref('production')
const profile = computed(() => props.profiles[env.value])
function add(){
  props.profiles[env.value] = defaultProfile()
}
function reset(){
  delete props.profiles[env.value]
}
</script>

<template>
  <div class="profiles">
    <small>{{ t('已配置环境') }} · {{ Object.keys(profiles).map(key=>environments[key]).join(' / ') || '—' }}</small>
    <div class="res-tools">
      <a-select v-model:value="env" style="min-width:145px" :options="Object.entries(environments).map(([value,label])=>({value,label}))"/>
      <a-button v-if="!profile" @click="add">{{ t('添加环境配置') }}</a-button>
      <a-button v-else @click="reset">{{ t('恢复默认') }}</a-button>
    </div>
    <p v-if="!profile">{{ t('默认使用 npm 自动安装依赖，执行 npm run build，发布 dist 目录。') }}</p>
    <template v-else>
      <div class="pair">
        <a-form-item :label="t('包管理器')">
          <a-select v-model:value="profile.manager" :options="['npm','pnpm','yarn'].map(value=>({value}))" @change="profile.install='auto'"/>
        </a-form-item>
        <a-form-item :label="t('安装依赖')">
          <a-select v-model:value="profile.install" :options="[{value:'auto',label:t('自动识别')},{value:'install',label:'install'},...(profile.manager==='npm'?[{value:'ci',label:'ci'}]:[])]"/>
        </a-form-item>
      </div>
      <a-form-item :label="t('构建脚本')" :extra="t('填写 package.json 中的脚本名，例如 build:test。')">
        <a-input v-model:value="profile.script" :addon-before="profile.manager+' run'" placeholder="build"/>
      </a-form-item>
      <a-form-item :label="t('产物目录')" :extra="t('相对前端目录，须包含 index.html。纯静态网站可填 . 直接发布。')">
        <a-input v-model:value="profile.output" placeholder="dist"/>
      </a-form-item>
      <a-form-item :label="t('环境文件')" :extra="t('仅复制指定的 .env 文件，保留原文件名。请确保构建脚本会加载它。')">
        <a-input v-model:value="profile.envFile" placeholder=".env.production"/>
      </a-form-item>
    </template>
  </div>
</template>
<style scoped>
.profiles {background:var(--surface-soft);border:1px solid var(--line);padding:14px;border-radius:16px;margin-bottom:18px}
small {color:var(--muted)}
.pair {display:grid;grid-template-columns:1fr 1fr;gap:14px}
p {color:var(--muted);font-size:13px}
</style>