<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, type FolderEntry, type FolderResponse } from '../api'
import { t } from '../i18n'
import Icon from './Icon.vue'

const props = defineProps<{
  node: FolderEntry
  libraryId: number
  activePath: string
  depth: number
}>()

const emit = defineEmits<{ (e: 'select', path: string): void }>()

const open = ref(false)
const loaded = ref(false)
const loading = ref(false)
const children = ref<FolderEntry[]>([])

const active = computed(() => props.activePath === props.node.path)
const containsActive = computed(() => props.activePath.startsWith(props.node.path + '/'))

async function load() {
  if (loaded.value || loading.value) return
  loading.value = true
  try {
    const res = await api<FolderResponse>(
      `/api/libraries/${props.libraryId}/folders?path=${encodeURIComponent(props.node.path)}`,
    )
    children.value = res.folders
    loaded.value = true
  } catch {
    children.value = []
  } finally {
    loading.value = false
  }
}

async function toggle(event: MouseEvent) {
  event.stopPropagation()
  open.value = !open.value
  if (open.value) await load()
}

async function select() {
  emit('select', props.node.path)
  if (props.node.has_children) {
    open.value = true
    await load()
  }
}

watch(
  containsActive,
  (inside) => {
    if (inside) {
      open.value = true
      void load()
    }
  },
  { immediate: true },
)
</script>

<template>
  <div>
    <div
      class="tree-node"
      :class="{ active }"
      :style="{ paddingLeft: 4 + depth * 12 + 'px' }"
      :title="node.name"
      @click="select"
    >
      <span class="caret" :style="{ transform: open ? 'rotate(90deg)' : 'none' }" @click="toggle">
        <Icon v-if="node.has_children" name="chevron" :size="12" />
      </span>
      <Icon name="folder" :size="15" />
      <span class="label">{{ node.name }}</span>
    </div>
    <div v-if="open">
      <div v-if="loading" class="tree-empty" :style="{ paddingLeft: 24 + depth * 12 + 'px' }">{{ t('common.loading') }}</div>
      <template v-else-if="children.length">
        <FolderNode
          v-for="child in children"
          :key="child.path"
          :node="child"
          :library-id="libraryId"
          :active-path="activePath"
          :depth="depth + 1"
          @select="emit('select', $event)"
        />
      </template>
      <div
        v-else-if="loaded"
        class="tree-empty"
        :style="{ paddingLeft: 24 + depth * 12 + 'px' }"
      >
        {{ t('folder.noChildren') }}
      </div>
    </div>
  </div>
</template>
