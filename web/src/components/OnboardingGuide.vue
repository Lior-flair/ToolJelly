<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; completed: [] }>()
const { t } = useI18n()

const steps = computed(() => [
  { target: '.brand', placement: 'right', title: t('guide.welcome.title'), description: t('guide.welcome.text') },
  { target: '.menu-servers', placement: 'right', title: t('guide.server.title'), description: `${t('guide.server.text')}\n\n${t('guide.server.tip')}` },
  { target: '.workspace-main .page-title', placement: 'bottom', title: t('guide.connect.title'), description: `${t('guide.connect.text')}\n\n${t('guide.connect.tip')}` },
  { target: '.menu-nginx', placement: 'right', title: t('guide.services.title'), description: `${t('guide.services.text')}\n\n${t('guide.services.tip')}` },
  { target: '.menu-deploy', placement: 'right', title: t('guide.deploy.title'), description: `${t('guide.deploy.text')}\n\n${t('guide.deploy.tip')}` },
  { target: '.admin-guide-area', placement: 'right', title: t('guide.admin.title'), description: `${t('guide.admin.text')}\n\n${t('guide.admin.tip')}` },
  { target: '.language-guide-area', placement: 'right', title: t('guide.settings.title'), description: `${t('guide.settings.text')}\n\n${t('guide.settings.tip')}` },
  { target: '.workspace-main .page-title', placement: 'bottom', title: t('guide.safety.title'), description: `${t('guide.safety.text')}\n\n${t('guide.safety.tip')}` },
])

function finish() {
  emit('update:modelValue', false)
  emit('completed')
}
</script>

<template>
  <el-tour :model-value="modelValue" :mask="{ color: 'rgba(10, 18, 32, .68)' }"
    :next-button-props="{ children: $t('guide.next') }"
    :prev-button-props="{ children: $t('guide.previous') }"
    :finish-button-props="{ children: $t('guide.finish') }"
    @update:model-value="$emit('update:modelValue', $event)"
    @close="finish" @finish="finish">
    <el-tour-step v-for="step in steps" :key="step.target" :target="step.target"
      :placement="step.placement" :title="step.title">
      <div class="tour-description">{{ step.description }}</div>
    </el-tour-step>
  </el-tour>
</template>
