<script setup lang="ts">
import { t } from '../i18n'
import { computed, reactive, ref, shallowRef, watch, watchEffect } from 'vue'
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { defaults, draw, encode } from '../qrcode'

const props = defineProps<{ dark: boolean }>()
function palette() {
  const style = getComputedStyle(document.documentElement)
  return {
    fill: style.getPropertyValue('--text').trim(),
    background: style.getPropertyValue('--surface-strong').trim(),
    color: style.getPropertyValue('--accent').trim(),
  }
}
const s = reactive({ ...defaults, ...palette() })
watch(() => props.dark, () => Object.assign(s, palette()), { flush: 'post' })
const canvas = ref<HTMLCanvasElement>()
const image = shallowRef<HTMLImageElement>()
const imageName = ref('')
const picker = ref<HTMLInputElement>()
const imageError = ref('')
const error = ref('')
const result = shallowRef<ReturnType<typeof draw>>()
const base = import.meta.env.BASE_URL + 'tools/qrcode/'
const ranges = computed(() => ([
  ['version', t('最低版本'), 1, 10, 1, ''],
  ['quiet', t('留白'), 0, 4, 1, t(' 格')],
  ['radius', t('圆角'), 0, 50, 10, '%'],
] as const))
const positions = computed(() => ([['scale',t('标识大小')],['x',t('水平位置')],['y',t('垂直位置')]] as const))
const modes = computed(() => ([t('普通'),t('文字 · 横条'),t('文字 · 方框'),t('图片 · 横条'),t('图片 · 方框')]))
const matrix = computed(() => {
  try { return encode(s.text, s.level, s.version) }
  catch (e) { return e instanceof Error ? e : new Error(t('无法生成二维码')) }
})

let revision = 0
async function loadImage(file?: File) {
  imageName.value = file?.name || ''
  const id = ++revision
  const url = file ? URL.createObjectURL(file) : base + 'dummy.png'
  imageError.value = ''
  image.value = undefined
  try {
    const img = new Image()
    img.src = url
    await img.decode()
    if (revision !== id) return
    image.value = img
    if (file) s.mode = 4
  } catch {
    if (revision === id) imageError.value = t('图片无法读取，请重新选择')
  } finally {
    if (file) URL.revokeObjectURL(url)
  }
}
function reset() {
  Object.assign(s, defaults, palette())
  if (picker.value) picker.value.value = ''
  loadImage()
}
loadImage()
watchEffect(() => {
  if (!canvas.value) return
  try {
    if (matrix.value instanceof Error) throw matrix.value
    result.value = draw(canvas.value, matrix.value, s, image.value)
    error.value = ''
  } catch (e) {
    result.value = undefined
    error.value = e instanceof Error ? e.message : t('请检查二维码参数')
  }
}, { flush: 'post' })
</script>

<template>
  <section>
    <header class="workspace-heading">
      <div><h1>{{ t('二维码预览') }}</h1><p>{{ t('切换主题会同步更新二维码配色，内容与图片仅在本机处理。') }}</p></div>
      <a-button @click="reset"><ReloadOutlined /> {{ t('重置') }}</a-button>
    </header>
    <div class="studio">
      <section class="control">
        <h2>{{ t('二维码设置') }}</h2>
        <label>{{ t('渲染方式') }}<select v-model="s.render"><option>canvas</option><option>image</option><option>div</option></select></label>
        <label>{{ t('尺寸') }} <output>{{ s.size }} px</output><input v-model.number="s.size" type="range" min="100" max="1000" step="50"></label>
        <label>{{ t('前景色') }}<input v-model="s.fill" type="color"></label>
        <label>{{ t('背景色') }}<input v-model="s.background" type="color"></label>
        <label>{{ t('内容') }}<textarea id="payload" v-model="s.text" rows="3" :placeholder="t('文字或链接')"></textarea></label>
        <label>{{ t('纠错等级') }}<select v-model="s.level"><option value="L">{{ t('L · 低 (7%)') }}</option><option value="M">{{ t('M · 中 (15%)') }}</option><option value="Q">{{ t('Q · 较高 (25%)') }}</option><option value="H">{{ t('H · 高 (30%)') }}</option></select></label>
        <label v-for="[key,name,min,max,step,suffix] in ranges" :key="key">
          {{ name }}<output>{{ s[key] }}{{ suffix }}</output>
          <input v-model.number="s[key]" type="range" :min="min" :max="max" :step="step">
        </label>
      </section>
      <div class="preview">
        <div class="paper">
          <canvas v-show="result && s.render === 'canvas'" ref="canvas" :aria-label="t('二维码')"></canvas>
          <img v-if="result && s.render === 'image'" :src="result.png" :alt="t('二维码')">
          <div v-if="result && s.render === 'div'" role="img" :aria-label="t('二维码')" :style="{width:s.size+'px',height:s.size+'px',background:s.background}">
            <div v-for="(cell,i) in result.cells" :key="i" :style="{...cell,width:result.unit+'px',height:result.unit+'px',background:s.fill}"></div>
          </div>
          <span v-if="error" role="status">{{ error }}</span>
        </div>
        <div class="actions">
          <span>{{ s.size }} × {{ s.size }} px</span>
          <a-button type="primary" :disabled="!result" :href="result?.png" download="qrcode.png"><DownloadOutlined /> {{ t('下载 PNG') }}</a-button>
        </div>
        <p v-if="s.render === 'div'">{{ t('DIV 模式仅显示方形色块，不含圆角和标识。') }}</p>
        <p v-else-if="dark">{{ t('部分扫码工具无法识别深底浅色码，使用前请试扫。') }}</p>
        <p v-else-if="s.mode">{{ t('标识会遮挡部分码点，请扫码确认后再使用。') }}</p>
      </div>
      <section class="control">
        <h2>{{ t('文字与图片') }}</h2>
        <label>{{ t('标识模式') }}<select v-model="s.mode"><option v-for="(name,i) in modes" :key="i" :value="i">{{ name }}</option></select></label>
        <label v-for="[key,name] in positions" :key="key">
          {{ name }}<output>{{ s[key] }}%</output>
          <input v-model.number="s[key]" type="range" min="0" :max="key==='scale'?40:100">
        </label>
        <label>{{ t('文字标签') }}<input v-model="s.label" type="text"></label>
        <label>{{ t('字体') }}<input v-model="s.font" type="text"></label>
        <label>{{ t('文字颜色') }}<input v-model="s.color" type="color"></label>
        <div class="qr-image-picker">{{ t('图片') }}<a-button :title="imageName" @click="picker?.click()">{{ imageName || t('选择文件') }}</a-button><input ref="picker" hidden type="file" accept="image/png,image/jpeg,image/webp,image/gif" @change="loadImage(picker?.files?.[0])"></div>
        <span v-if="imageError" role="alert">{{ imageError }}</span>
      </section>
    </div>
  </section>
</template>

<style scoped>
.studio {display:grid;grid-template-columns:206px minmax(0,1fr) 206px;align-items:start;gap:18px;padding:16px;border-radius:var(--radius);border:1px solid var(--rim);background:repeating-conic-gradient(rgba(var(--tint),.06) 0 25%,transparent 0 50%) 0 0/36px 36px,var(--surface-soft);color:var(--text)}
.control,.actions,.preview p,.paper span {background:var(--surface);border:1px solid var(--rim);backdrop-filter:blur(24px) saturate(150%);border-radius:18px;box-shadow:var(--shadow)}
.control {padding:14px;min-width:0}
h2 {font-size:15px;margin:0;padding-bottom:10px;border-bottom:1px solid var(--border);color:var(--text)}
label {display:block;font-size:12px;color:var(--muted);margin-top:10px}
output {float:right;font:12px monospace}
input,textarea,select {display:block;margin-top:4px;padding:3px 5px;width:100%;border:1px solid var(--border-strong);border-radius:8px;background:var(--inset);color:var(--text);font:13px/1.4 Consolas,monospace;min-height:26px}
textarea {resize:vertical;overflow-wrap:anywhere}
input[type=range],input[type=color],select {cursor:pointer;accent-color:var(--accent)}
option {background:var(--surface-strong);color:var(--text)}
input[type=range] {height:18px;min-height:0;padding:0}
input[type=color] {padding:0 2px;height:28px}
.qr-image-picker .ant-btn {width:100%;overflow:hidden;text-overflow:ellipsis}
input::file-selector-button {color:var(--accent);border:0;border-radius:12px;background:var(--selected);cursor:pointer;padding:4px 7px}
.preview {min-width:0;position:sticky;top:18px;text-align:center}
.paper {display:grid;overflow:auto;padding:12px;min-height:100px;align-items:center}
.paper>* {display:block;position:relative;margin:auto;box-shadow:0 5px 18px #04193824;border-radius:8px}
.paper canvas,.paper img {max-width:100%;height:auto}
.paper div div {position:absolute}
.paper span,.preview p {padding:10px;font-size:13px}
.actions {display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px;padding:10px 14px;margin:8px auto;width:min(100%,400px);font:13px monospace}
.preview p {width:fit-content;margin:10px auto}
@media(max-width:1140px){.studio{grid-template-columns:180px minmax(0,1fr) 180px;gap:8px;padding:10px}.control{padding:10px}}
@media(max-width:820px){.studio{grid-template-columns:repeat(2,minmax(0,1fr))}.preview{position:static;grid-column:1/-1;grid-row:1}.paper canvas,.paper img{max-width:min(100%,270px)}}
@media(max-width:360px){.studio{grid-template-columns:minmax(0,1fr)}}
</style>
