<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; completed: [] }>()
const { t } = useI18n()
const current = ref(0)

const steps = computed(() => [
  { icon: '👋', title: t('guide.welcome.title'), text: t('guide.welcome.text'), tip: t('guide.welcome.tip') },
  { icon: '🖥️', title: t('guide.server.title'), text: t('guide.server.text'), tip: t('guide.server.tip') },
  { icon: '🔗', title: t('guide.connect.title'), text: t('guide.connect.text'), tip: t('guide.connect.tip') },
  { icon: '🗂️', title: t('guide.services.title'), text: t('guide.services.text'), tip: t('guide.services.tip') },
  { icon: '🚀', title: t('guide.deploy.title'), text: t('guide.deploy.text'), tip: t('guide.deploy.tip') },
  { icon: '🛡️', title: t('guide.safety.title'), text: t('guide.safety.text'), tip: t('guide.safety.tip') },
])

watch(() => props.modelValue, visible => {
  if (visible) current.value = 0
})

function close(completed = false) {
  emit('update:modelValue', false)
  if (completed) emit('completed')
}
</script>

<template>
  <el-dialog :model-value="modelValue" width="680px" class="onboarding-dialog"
    :close-on-click-modal="false" :title="$t('guide.dialogTitle')" @close="close()">
    <el-steps :active="current" finish-status="success" align-center>
      <el-step v-for="(_, index) in steps" :key="index" />
    </el-steps>
    <div class="guide-card">
      <div class="guide-icon">{{ steps[current].icon }}</div>
      <h2>{{ steps[current].title }}</h2>
      <p>{{ steps[current].text }}</p>
      <el-alert type="info" :closable="false" :title="steps[current].tip" show-icon />
    </div>
    <template #footer>
      <div class="guide-footer">
        <el-button text @click="close(true)">{{ $t('guide.skip') }}</el-button>
        <div>
          <el-button v-if="current > 0" @click="current--">{{ $t('guide.previous') }}</el-button>
          <el-button v-if="current < steps.length - 1" type="primary" @click="current++">{{ $t('guide.next') }}</el-button>
          <el-button v-else type="primary" @click="close(true)">{{ $t('guide.finish') }}</el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>
