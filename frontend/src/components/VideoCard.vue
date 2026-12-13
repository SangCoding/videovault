<script setup lang="ts">
import { computed, ref } from 'vue'
import { fileExt, formatDuration, formatSize, type Video } from '../api'
import { t } from '../i18n'
import Icon from './Icon.vue'

const props = defineProps<{ video: Video; selectable?: boolean; selected?: boolean }>()
const emit = defineEmits<{
  (e: 'play', video: Video): void
  (e: 'toggle', video: Video): void
}>()

const thumbFailed = ref(false)
const showThumb = computed(() => props.video.thumb_status === 'ok' && !thumbFailed.value)

const resolution = computed(() => {
  if (!props.video.width || !props.video.height) return ''
  return `${props.video.width}×${props.video.height}`
})

const statusLabel = computed(() => {
  switch (props.video.status) {
    case 'missing':
      return t('video.missing')
    case 'probe_error':
      return t('video.probeError')
    case 'probe_timeout':
      return t('video.probeTimeout')
    case 'no_video_stream':
      return t('video.noStream')
    case 'unreadable':
      return t('video.unreadable')
    default:
      return ''
  }
})

function thumbUrl(): string {
  return `/api/videos/${props.video.id}/thumbnail?v=2`
}
</script>

<template>
  <article
    class="video-card"
    :class="{ selectable: selectable, selected: selected }"
    @click="selectable ? emit('toggle', video) : emit('play', video)"
  >
    <div class="thumb">
      <img
        v-if="showThumb"
        :src="thumbUrl()"
        :alt="video.filename"
        loading="lazy"
        @error="thumbFailed = true"
      />
      <div v-else class="placeholder">
        <span class="ext">{{ fileExt(video.filename) }}</span>
      </div>

      <button
        v-if="!selectable"
        class="thumb-play"
        aria-label="Play"
        @click.stop="emit('play', video)"
      >
        <Icon name="play" :size="15" />
      </button>

      <span v-if="selectable" class="select-check" :class="{ on: selected }">
        {{ selected ? '✓' : '' }}
      </span>

      <span v-if="statusLabel" class="status-flag">{{ statusLabel }}</span>
      <span class="duration">{{ formatDuration(video.duration) }}</span>
    </div>

    <div class="video-body">
      <div class="video-title" :title="video.filename">{{ video.filename }}</div>
      <div class="video-meta">
        <span v-if="resolution">{{ resolution }}</span>
        <span>{{ formatSize(video.size) }}</span>
      </div>
    </div>
  </article>
</template>
