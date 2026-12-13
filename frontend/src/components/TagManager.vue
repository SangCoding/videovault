<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type Tag } from '../api'
import { errorText, t } from '../i18n'
import Icon from './Icon.vue'

const emit = defineEmits<{ (e: 'close'): void; (e: 'changed'): void }>()

const tags = ref<Tag[]>([])
const loading = ref(true)
const error = ref('')
const editingId = ref(0)
const editingName = ref('')
const newName = ref('')

async function load() {
  loading.value = true
  try {
    tags.value = await api<Tag[]>('/api/tags')
  } catch (e) {
    error.value = errorText(e, 'tagManager.loadFailed')
  } finally {
    loading.value = false
  }
}

async function createTag() {
  const name = newName.value.trim()
  if (!name) return
  error.value = ''
  try {
    await api('/api/tags', { method: 'POST', body: JSON.stringify({ name }) })
    newName.value = ''
    await load()
    emit('changed')
  } catch (e) {
    error.value = errorText(e, 'tagManager.createFailed')
  }
}

function startEdit(tag: Tag) {
  editingId.value = tag.id
  editingName.value = tag.name
}

async function saveEdit(tag: Tag) {
  const name = editingName.value.trim()
  if (!name) return
  error.value = ''
  try {
    await api(`/api/tags/${tag.id}`, { method: 'PATCH', body: JSON.stringify({ name }) })
    editingId.value = 0
    await load()
    emit('changed')
  } catch (e) {
    error.value = errorText(e, 'tagManager.renameFailed')
  }
}

async function remove(tag: Tag) {
  if (!window.confirm(t('tagManager.deleteConfirm', { name: tag.name }))) return
  error.value = ''
  try {
    await api(`/api/tags/${tag.id}`, { method: 'DELETE' })
    await load()
    emit('changed')
  } catch (e) {
    error.value = errorText(e, 'tagManager.deleteFailed')
  }
}

onMounted(load)
</script>

<template>
  <div class="modal-mask" @click.self="emit('close')">
    <div class="modal">
      <div class="modal-head">
        <div>
          <h3>{{ t('tagManager.title') }}</h3>
          <div class="sub">{{ t('tagManager.subtitle') }}</div>
        </div>
        <button class="close" :aria-label="t('common.close')" @click="emit('close')">
          <Icon name="close" :size="18" />
        </button>
      </div>

      <div class="copy-box">
        <input
          v-model="newName"
          class="input"
          :placeholder="t('tagManager.new')"
          maxlength="50"
          @keyup.enter="createTag"
        />
        <button class="btn btn-soft" :disabled="!newName.trim()" @click="createTag">
          {{ t('common.create') }}
        </button>
      </div>

      <div v-if="error" class="alert error" style="margin-top: 12px">
        <Icon name="alert" :size="15" />
        <span>{{ error }}</span>
      </div>

      <div class="divider" />

      <div v-if="loading" class="tree-empty">{{ t('common.loading') }}</div>
      <div v-else-if="tags.length === 0" class="tree-empty">{{ t('tagManager.empty') }}</div>
      <div v-else style="display: flex; flex-direction: column; gap: 6px">
        <div
          v-for="tag in tags"
          :key="tag.id"
          style="display: flex; align-items: center; gap: 8px; padding: 6px 4px"
        >
          <template v-if="editingId === tag.id">
            <input v-model="editingName" class="input" style="height: 32px" @keyup.enter="saveEdit(tag)" />
            <button class="btn btn-sm btn-primary" @click="saveEdit(tag)">{{ t('common.save') }}</button>
            <button class="btn btn-sm" @click="editingId = 0">{{ t('common.cancel') }}</button>
          </template>
          <template v-else>
            <span style="font-weight: 600">#{{ tag.name }}</span>
            <span class="chip plain">{{ t('tagManager.videos', { n: tag.video_count ?? 0 }) }}</span>
            <span style="margin-left: auto; display: flex; gap: 6px">
              <button class="btn btn-sm" @click="startEdit(tag)">{{ t('common.rename') }}</button>
              <button class="btn btn-sm btn-danger" @click="remove(tag)">{{ t('common.delete') }}</button>
            </span>
          </template>
        </div>
      </div>

      <div class="modal-foot">
        <button class="btn" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </div>
  </div>
</template>
