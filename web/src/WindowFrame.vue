<script setup lang="ts">
import appIcon from '../../assets/app.ico'
import { t } from './i18n'
import { onMounted, onUnmounted, ref } from 'vue'

const control = (window as Window & { zdsWindow?: (action: string) => Promise<boolean> }).zdsWindow
const maximized = ref(false)
let press: { x: number; y: number; id: number } | undefined
function startPress(event: PointerEvent) {
  if (!event.isPrimary || event.button !== 0) return
  press = { x: event.screenX, y: event.screenY, id: event.pointerId }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}
function movePress(event: PointerEvent) {
  if (!press || event.pointerId !== press.id || !(event.buttons & 1)) return
  // Let clicks reach the double-click handler without starting a native move loop.
  if (Math.hypot(event.screenX - press.x, event.screenY - press.y) < 4) return
  press = undefined
  ;(event.currentTarget as HTMLElement).releasePointerCapture(event.pointerId)
  void control?.('drag')
}
function endPress(event: PointerEvent) {
  if (event.pointerId === press?.id) press = undefined
}
async function sync() {
  if (control) maximized.value = await control('state')
}
onMounted(() => {
  if (!control) return
  document.documentElement.classList.add('native-frame')
  window.addEventListener('resize', sync)
  sync()
})
onUnmounted(() => {
  document.documentElement.classList.remove('native-frame')
  window.removeEventListener('resize', sync)
})
</script>

<template>
  <template v-if="control">
    <header class="title-strip">
      <div class="drag" @pointerdown="startPress" @pointermove="movePress"
        @pointerup="endPress" @pointercancel="endPress" @lostpointercapture="endPress"
        @dblclick.left="control('toggle')">
        <img :src="appIcon" class="frame-logo" width="26" height="26" :alt="t('工具冻')" draggable="false" />
      </div>
      <button :title="t('最小化')" :aria-label="t('最小化')" @click="control('minimize')"><svg><path d="M2 7h10"/></svg></button>
      <button :title="maximized ? t('还原') : t('最大化')" :aria-label="maximized ? t('还原') : t('最大化')" @click="control('toggle')">
        <svg><path :d="maximized ? 'M4 4V2h8v8h-2M2 4h8v8H2z' : 'M2 2h10v10H2z'"/></svg>
      </button>
      <button class="close" :title="t('关闭')" :aria-label="t('关闭')" @click="control('close')"><svg><path d="M2 2l10 10M12 2L2 12"/></svg></button>
    </header>
    <div class="frame-rim" v-if="!maximized">
      <i v-for="edge in ['n','s','e','w','ne','nw','se','sw']" :key="edge" :class="edge" :style="{cursor:edge+'-resize'}" @mousedown.left.prevent="control(edge)"/>
    </div>
  </template>
</template>

<style scoped>
.title-strip,.frame-rim {position:fixed;inset:0;z-index:10000}
.title-strip {height:38px;display:flex;align-items:center;user-select:none;background:var(--surface);backdrop-filter:blur(24px);border-bottom:1px solid var(--line)}
.drag {flex:1;height:100%;display:flex;align-items:center;gap:9px;padding-left:16px;color:var(--muted);font:600 12px "Segoe UI",sans-serif;touch-action:none}
button {height:100%;width:46px;display:grid;place-items:center;border:none;background:transparent;color:var(--text);transition:background .14s}
button svg {width:14px;height:14px;stroke:currentColor;fill:none;stroke-width:1.2}
button:hover {background:var(--selected)}
.close:hover {background:#ce3046;color:white}
.frame-rim {pointer-events:none;box-shadow:inset 0 0 0 1px var(--border-strong)}
i {position:absolute;pointer-events:auto;width:10px;height:10px}
.n,.s {left:0;width:100%;height:5px}
.e,.w {top:0;height:100%;width:5px}
.n,.nw,.ne {top:0}
.s,.sw,.se {bottom:0}
.w,.nw,.sw {left:0}
.e,.ne,.se {right:0}
</style>
