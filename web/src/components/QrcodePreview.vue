<script setup lang="ts">
defineEmits<{ back: [] }>()
const previewUrl = `${import.meta.env.BASE_URL}tools/qrcode/index.html`
</script>
<template>
  <section class="qrcode-workspace" aria-labelledby="qrcode-title">
    <div class="workspace-heading">
      <div><h1 id="qrcode-title">二维码预览</h1><p>修改参数即可实时预览，内容与图片不上传服务器。</p></div>
      <a-button @click="$emit('back')">返回首页</a-button>
    </div>
    <iframe :src="previewUrl" title="二维码生成工具与实时预览" class="qrcode-frame" />
  </section>
</template>
<style scoped>
.qrcode-workspace { width: min(1440px, calc(100% - 48px)); min-width: 0; margin: 24px auto 48px; }
.workspace-heading { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 20px; }
.workspace-heading p { color: #b6b4cc; }
.qrcode-frame { display: block; width: 100%; height: max(760px, calc(100dvh - 260px)); border: 1px solid #343047; border-radius: 20px; background: #fff; }
@media (max-width: 640px) { .qrcode-workspace { width: calc(100% - 28px); } .workspace-heading { align-items: flex-start; flex-direction: column; } }
</style>
