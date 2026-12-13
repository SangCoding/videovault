<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type Video, type VideoList } from '../api'
import { t, errorText } from '../i18n'
import { loadTags, setGridDensity, store } from '../store'
import VideoCard from '../components/VideoCard.vue'
import TagManager from '../components/TagManager.vue'
import Icon from '../components/Icon.vue'

const route = useRoute()
const router = useRouter()

const libId = computed(() => Number(route.query.lib) || store.libraryId)
const tagId = computed(() => Number(route.query.tag) || 0)
const activeTag = computed(() => store.tags.find((tag) => tag.id === tagId.value))
const videos = ref<Video[]>([])
const total = ref(0)
const loading = ref(false)
const error = ref('')
const managerOpen = ref(false)

let seq = 0

async function load() {
  const current = ++seq
  loading.value = true
  error.value = ''
  try {
    const params = new URLSearchParams()
    params.set('page_size', '120')
    if (libId.value) params.set('library_id', String(libId.value))
    if (tagId.value) params.set('tag_ids', String(tagId.value))
    const res = await api<VideoList>(`/api/videos?${params.toString()}`)
    if (current !== seq) return
    videos.value = res.list
    total.value = res.total
  } catch (e) {
    if (current !== seq) return
    error.value = errorText(e)
    videos.value = []
    total.value = 0
  } finally {
    if (current === seq) loading.value = false
  }
}

function selectTag(id: number) {
  void router.push({
    path: '/tags',
    query: { lib: libId.value || undefined, tag: id || undefined },
  })
}

async function onTagsChanged() {
  await loadTags()
  if (tagId.value && !store.tags.some((tag) => tag.id === tagId.value)) {
    selectTag(0)
  }
  void load()
}

watch([libId, tagId, () => store.refreshKey], () => void load(), { immediate: true })
</script>

<template>
  <div class="content">
    <div class="page-head">
      <div>
        <h1 class="page-title">{{ activeTag ? `#${activeTag.name}` : t('tags.title') }}</h1>
        <div class="page-sub">
          {{ activeTag ? t('tags.videos', { n: total }) : t('tags.subtitle') }}
        </div>
      </div>
      <div class="toolbar">
        <select
          class="input"
          style="height: 32px; width: 112px"
          :value="store.gridDensity"
          :title="t('view.density')"
          @change="setGridDensity(($event.target as HTMLSelectElement).value as 'compact' | 'normal' | 'large')"
        >
          <option value="compact">{{ t('view.compact') }}</option>
          <option value="normal">{{ t('view.normal') }}</option>
          <option value="large">{{ t('view.large') }}</option>
        </select>
        <button class="btn btn-sm" @click="managerOpen = true">
          <Icon name="settings" :size="14" />
          {{ t('tags.manage') }}
        </button>
      </div>
    </div>

    <div class="tag-cloud">
      <button class="tag-choice" :class="{ on: tagId === 0 }" @click="selectTag(0)">
        {{ t('tags.all') }}
      </button>
      <button
        v-for="tag in store.tags"
        :key="tag.id"
        class="tag-choice"
        :class="{ on: tagId === tag.id }"
        @click="selectTag(tag.id)"
      >
        #{{ tag.name }}
        <span class="tag-count">{{ tag.video_count ?? 0 }}</span>
      </button>
      <span v-if="store.tags.length === 0" class="chip plain">{{ t('tags.empty') }}</span>
    </div>

    <div v-if="error" class="alert error" style="margin-bottom: 14px">
      <Icon name="alert" :size="15" />
      <span>{{ error }}</span>
    </div>

    <div v-if="loading" class="skeleton-grid">
      <div v-for="i in 6" :key="i" class="skeleton-card">
        <div class="skeleton thumb-s" />
        <div class="skeleton line" />
        <div class="skeleton line short" />
      </div>
    </div>

    <template v-else>
      <div v-if="videos.length" class="video-grid" :class="`density-${store.gridDensity}`">
        <VideoCard v-for="video in videos" :key="video.id" :video="video" @play="router.push(`/play/${video.id}`)" />
      </div>

      <div v-else class="empty">
        <Icon name="tag" :size="28" />
        <div class="title">{{ tagId ? t('tags.none') : t('tags.noneAll') }}</div>
        <div class="hint">{{ t('tags.emptyHint') }}</div>
      </div>
    </template>

    <TagManager v-if="managerOpen" @close="managerOpen = false" @changed="onTagsChanged" />
  </div>
</template>
