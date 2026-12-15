<script setup lang="ts">
import { t } from '../i18n'
import { computed, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { LockOutlined, SafetyCertificateOutlined } from '@ant-design/icons-vue'
import { api, messageOf } from '../api'

const props = defineProps<{ open: boolean; configured: boolean; analysis: boolean }>()
const emit = defineEmits<{ 'update:open': [value: boolean]; authenticated: [] }>()

const password = ref('')
const confirmation = ref('')
const submitting = ref(false)
const errorText = ref('')
const canSubmit = computed(() => password.value.length >= 8 && (props.configured || password.value === confirmation.value))

watch(() => props.open, open => {
  if (!open) return
  password.value = ''
  confirmation.value = ''
  errorText.value = ''
})

async function submit() {
  if (!canSubmit.value || submitting.value) return
  submitting.value = true
  errorText.value = ''
  try {
    const endpoint = props.configured ? '/admin/login' : '/admin/setup'
    const { data } = await api.post(endpoint, { password: password.value })
    sessionStorage.setItem('adminToken', data.token)
    emit('authenticated')
    emit('update:open', false)
    message.success(props.configured ? t('开发者模式已解锁') : t('开发者密码已设置'))
  } catch (error) {
    errorText.value = props.configured ? t('密码不正确，请重新输入') : messageOf(error)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <a-modal
    :open="open"
    :title="configured ? t('验证开发者身份') : t('设置开发者密码')"
    :confirm-loading="submitting"
    :ok-button-props="{ disabled: !canSubmit }"
    :ok-text="analysis ? t('进入源码分析') : configured ? t('解锁开发者模式') : t('设置并解锁')"
    :cancel-text="t('取消')"
    class="developer-auth-modal"
    @ok="submit"
    @cancel="emit('update:open', false)"
  >
    <div class="developer-auth-intro">
      <span><SafetyCertificateOutlined /></span>
      <p v-if="analysis"><strong>{{ t('前端源码分析') }}</strong><small>{{ t('无需连接服务器。分析项目与开发者工作台共用密码，验证后将同时解锁。') }}</small></p>
      <p v-else><strong>{{ t('敏感配置受密码保护') }}</strong><small>{{ t('开发者模式可以修改 Nginx 配置并重载服务，请谨慎操作。') }}</small></p>
    </div>
    <form class="developer-auth-form" @submit.prevent="submit">
      <label for="developer-password">{{ configured ? t('开发者密码') : t('设置密码') }}</label>
      <a-input-password
        id="developer-password"
        v-model:value="password"
        size="large"
        :autocomplete="configured ? 'current-password' : 'new-password'"
        :placeholder="t('至少 8 位字符')"
      >
        <template #prefix><LockOutlined /></template>
      </a-input-password>
      <template v-if="!configured">
        <label for="developer-password-confirm">{{ t('确认密码') }}</label>
        <a-input-password
          id="developer-password-confirm"
          v-model:value="confirmation"
          size="large"
          autocomplete="new-password"
          :placeholder="t('再次输入密码')"
          :status="confirmation && password !== confirmation ? 'error' : ''"
        />
        <small v-if="confirmation && password !== confirmation" class="developer-auth-error">{{ t('两次输入的密码不一致') }}</small>
      </template>
      <small v-if="errorText" class="developer-auth-error" role="alert">{{ errorText }}</small>
      <button type="submit" class="sr-only" :disabled="!canSubmit">{{ t('提交') }}</button>
    </form>
  </a-modal>
</template>
