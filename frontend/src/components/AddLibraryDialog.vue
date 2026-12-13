<script setup lang="ts">
import { ref } from 'vue'
import { api, type Library } from '../api'
import { errorText, t } from '../i18n'
import Icon from './Icon.vue'

const emit = defineEmits<{ (e: 'close'): void; (e: 'added', library: Library): void }>()

const name = ref('')
const path = ref('')
const loading = ref(false)
const error = ref('')

async function submit() {
  if (loading.value) return
  const target = path.value.trim()
  if (!target) {
    error.value = t('errors.PATH_REQUIRED')
    return
  }
  loading.value = true
  error.value = ''
  try {
    const res = await api<{ library: Library; warning?: string }>('/api/libraries', {
      method: 'POST',
      body: JSON.stringify({ name: name.value.trim(), path: target }),
    })
    emit('added', res.library)
  } catch (e) {
    error.value = errorText(e, 'addLib.failed')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="modal-mask" @click.self="emit('close')">
    <div class="modal">
      <div class="modal-head">
        <div>
          <h3>{{ t('addLib.title') }}</h3>
          <div class="sub">{{ t('addLib.subtitle') }}</div>
        </div>
        <button class="close" :aria-label="t('common.close')" @click="emit('close')">
          <Icon name="close" :size="18" />
        </button>
      </div>

      <form class="login-form" @submit.prevent="submit">
        <div class="field">
          <label for="lib-path">{{ t('addLib.path') }}</label>
          <input
            id="lib-path"
            v-model="path"
            class="input"
            :placeholder="t('addLib.pathPlaceholder')"
            autocomplete="off"
            required
          />
          <div class="page-sub">{{ t('addLib.pathHint') }}</div>
        </div>

        <div class="field">
          <label for="lib-name">{{ t('addLib.name') }}</label>
          <input
            id="lib-name"
            v-model="name"
            class="input"
            :placeholder="t('addLib.namePlaceholder')"
            maxlength="100"
          />
        </div>

        <div v-if="error" class="alert error">
          <Icon name="alert" :size="15" />
          <span>{{ error }}</span>
        </div>

        <div class="alert info">
          <Icon name="alert" :size="15" />
          <span>{{ t('addLib.note') }}</span>
        </div>

        <div class="modal-foot" style="margin-top: 4px">
          <button type="button" class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
          <button type="submit" class="btn btn-primary" :disabled="loading">
            {{ loading ? t('addLib.submitting') : t('addLib.submit') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
