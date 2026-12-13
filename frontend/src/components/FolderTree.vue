<script setup lang="ts">
import { ref, watch } from 'vue'
import { api, type FolderEntry, type FolderResponse } from '../api'
import { errorText, t } from '../i18n'
import FolderNode from './FolderNode.vue'
import Icon from './Icon.vue'

const props = defineProps<{ libraryId: number; activePath: string }>()
const emit = defineEmits<{ (e: 'select', path: string): void }>()

const roots = ref<FolderEntry[]>([])
const loading = ref(false)
const error = ref('')

async function load() {
  if (!props.libraryId) return
  loading.value = true
  error.value = ''
  try {
    const res = await api<FolderResponse>(`/api/libraries/${props.libraryId}/folders`)
    roots.value = res.folders
  } catch (e) {
    error.value = errorText(e, 'common.error')
    roots.value = []
  } finally {
    loading.value = false
  }
}

watch(() => props.libraryId, load, { immediate: true })
</script>

<template>
  <div class="tree">
    <button
      class="tree-node"
      :class="{ active: activePath === '' }"
      style="width: 100%; border: 0; background: none; text-align: left"
      @click="emit('select', '')"
    >
      <span class="caret" />
      <Icon name="folder" :size="15" />
      <span class="label">{{ t('folder.all') }}</span>
    </button>

    <div v-if="loading" class="tree-empty">{{ t('common.loading') }}</div>
    <div v-else-if="error" class="tree-empty">{{ error }}</div>
    <template v-else>
      <FolderNode
        v-for="node in roots"
        :key="node.path"
        :node="node"
        :library-id="libraryId"
        :active-path="activePath"
        :depth="0"
        @select="emit('select', $event)"
      />
      <div v-if="roots.length === 0" class="tree-empty">{{ t('folder.empty') }}</div>
    </template>
  </div>
</template>
