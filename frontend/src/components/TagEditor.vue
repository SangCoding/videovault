<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type Tag, type Video } from '../api'
import { errorText, t } from '../i18n'
import Icon from './Icon.vue'

const props = defineProps<{ video: Video }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'saved'): void }>()

const tags = ref<Tag[]>([])
const selected = ref<number[]>([])
const loading = ref(true)
const saving = ref(false)
const creating = ref(false)
const newName = ref('')
const error = ref('')

async function load() {
  loading.value = true
  try {
    tags.value = await api<Tag[]>('/api/tags')
    selected.value = (props.video.tags ?? []).map((item) => item.id)
  } catch (e) {
    error.value = errorText(e, 'tagEditor.loadFailed')
  } finally {
    loading.value = false
  }
}

function toggle(id: number) {
  const idx = selected.value.indexOf(id)
  if (idx >= 0) selected.value.splice(idx, 1)
  else selected.value.push(id)
}

async function createTag() {
  const name = newName.value.trim()
  if (!name || creating.value) return
  creating.value = true
  error.value = ''
  try {
    const tag = await api<Tag>('/api/tags', {
      method: 'POST',
      body: JSON.stringify({ name }),
    })
    tags.value = [...tags.value, tag]
    selected.value = [...selected.value, tag.id]
    newName.value = ''
  } catch (e) {
    error.value = errorText(e, 'tagEditor.createFailed')
  } finally {
    creating.value = false
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api(`/api/videos/${props.video.id}/tags`, {
      method: 'PUT',
      body: JSON.stringify({ tag_ids: selected.value }),
    })
    emit('saved')
  } catch (e) {
    error.value = errorText(e, 'tagEditor.failed')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="modal-mask" @click.self="emit('close')">
    <div class="modal">
      <div class="modal-head">
        <div>
          <h3>{{ t('tagEditor.title') }}</h3>
          <div class="sub">{{ video.filename }}</div>
        </div>
        <button class="close" :aria-label="t('common.close')" @click="emit('close')">
          <Icon name="close" :size="18" />
        </button>
      </div>

      <div v-if="loading" class="tree-empty">{{ t('common.loading') }}</div>

      <template v-else>
        <div class="tag-picker">
          <button
            v-for="tag in tags"
            :key="tag.id"
            class="tag-choice"
            :class="{ on: selected.includes(tag.id) }"
            @click="toggle(tag.id)"
          >
            #{{ tag.name }}
          </button>
          <span v-if="tags.length === 0" class="chip plain">{{ t('tagEditor.empty') }}</span>
        </div>

        <div class="divider" />

        <div class="copy-box">
          <input
            v-model="newName"
            class="input"
            :placeholder="t('tagEditor.new')"
            maxlength="50"
            @keyup.enter="createTag"
          />
          <button class="btn btn-soft" :disabled="creating || !newName.trim()" @click="createTag">
            {{ t('tagEditor.create') }}
          </button>
        </div>

        <div v-if="error" class="alert error" style="margin-top: 12px">
          <Icon name="alert" :size="15" />
          <span>{{ error }}</span>
        </div>
      </template>

      <div class="modal-foot">
        <button class="btn" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving || loading" @click="save">
          {{ saving ? t('common.saving') : t('tagEditor.save') }}
        </button>
      </div>
    </div>
  </div>
</template>
