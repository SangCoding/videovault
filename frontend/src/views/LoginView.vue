<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { login } from '../session'
import { api, type Health } from '../api'
import { errorText, i18n, setLocale, t } from '../i18n'
import Icon from '../components/Icon.vue'
import BrandMark from '../components/BrandMark.vue'

const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')
const version = ref('')
const buildTime = typeof __BUILD_TIME__ !== 'undefined' ? __BUILD_TIME__ : ''

onMounted(async () => {
  try {
    const health = await api<Health>('/api/healthz')
    version.value = health.version || ''
  } catch {
    /* 服务不可用时版本留空 */
  }
})

async function submit() {
  if (loading.value) return
  error.value = ''
  loading.value = true
  try {
    await login(username.value.trim(), password.value)
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    await router.replace(redirect)
  } catch (e) {
    error.value = errorText(e, 'login.failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-card">
    <div class="login-lang">
      <button class="btn btn-ghost btn-sm" @click="setLocale(i18n.locale === 'zh' ? 'en' : 'zh')">
        {{ i18n.locale === 'zh' ? 'EN' : '中文' }}
      </button>
    </div>

    <div class="brand">
      <BrandMark class="mark" :size="32" />
      <span>
        <b>影仓</b>
        <small>VIDEO VAULT</small>
      </span>
    </div>

    <h1>{{ t('login.title') }}</h1>
    <p>{{ t('login.subtitle') }}</p>

    <form class="login-form" @submit.prevent="submit">
      <div class="field">
        <label for="username">{{ t('login.username') }}</label>
        <input
          id="username"
          v-model="username"
          class="input"
          autocomplete="username"
          :placeholder="t('login.username')"
          required
        />
      </div>
      <div class="field">
        <label for="password">{{ t('login.password') }}</label>
        <input
          id="password"
          v-model="password"
          class="input"
          type="password"
          autocomplete="current-password"
          :placeholder="t('login.password')"
          required
        />
      </div>

      <div v-if="error" class="alert error">
        <Icon name="alert" :size="15" />
        <span>{{ error }}</span>
      </div>

      <button class="btn btn-primary" style="height: 42px" type="submit" :disabled="loading">
        {{ loading ? t('login.submitting') : t('login.submit') }}
      </button>
    </form>

    <div class="login-version">
      <span class="mono">v{{ version || '1.0.0-dev' }}</span>
      <span v-if="buildTime"> · {{ buildTime.slice(0, 16).replace('T', ' ') }}</span>
    </div>

    <div class="login-foot">{{ t('login.hint') }}</div>
  </div>
</template>
