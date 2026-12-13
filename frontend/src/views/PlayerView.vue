<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  api,
  formatDuration,
  formatSize,
  type ExchangeResult,
  type PlayTicket,
  type Video,
} from '../api'
import { playback, setPlayMode } from '../playback'
import { buildLaunchUri, copyText, launchProtocol } from '../launcher'
import { errorText, t } from '../i18n'
import { store } from '../store'
import Icon from '../components/Icon.vue'
import VideoProperties from '../components/VideoProperties.vue'
import TagEditor from '../components/TagEditor.vue'

const route = useRoute()
const router = useRouter()

const video = ref<Video | null>(null)
const loading = ref(true)
const error = ref('')
const propsOpen = ref(false)
const tagsOpen = ref(false)

const mode = computed(() => playback.mode)
const ticket = ref('')
const launchUri = ref('')
const streamUrl = ref('')
const streamError = ref('')
const phase = ref<'preparing' | 'launching' | 'launched' | 'failed' | 'browser'>('preparing')
const copied = ref(false)
const videoEl = ref<HTMLVideoElement | null>(null)
const seekHint = ref('')
let touchStartX = 0
let hintTimer = 0

function showSeekHint(text: string) {
  seekHint.value = text
  window.clearTimeout(hintTimer)
  hintTimer = window.setTimeout(() => (seekHint.value = ''), 900)
}

function onTouchStart(event: TouchEvent) {
  touchStartX = event.changedTouches[0]?.clientX ?? 0
}

function onTouchEnd(event: TouchEvent) {
  const el = videoEl.value
  if (!el || !Number.isFinite(el.duration) || el.duration <= 0) return
  const dx = (event.changedTouches[0]?.clientX ?? touchStartX) - touchStartX
  if (Math.abs(dx) < 50) return
  // 用户约定：右滑快进，左滑快退
  const delta = dx > 0 ? 10 : -10
  el.currentTime = Math.max(0, Math.min(el.duration, el.currentTime + delta))
  showSeekHint(`${formatDuration(el.currentTime)} / ${formatDuration(el.duration)}`)
}

const metaLine = computed(() => {
  if (!video.value) return ''
  const parts = [formatDuration(video.value.duration)]
  if (video.value.width && video.value.height) parts.push(`${video.value.width}×${video.value.height}`)
  if (video.value.codec) parts.push(video.value.codec.toUpperCase())
  parts.push(formatSize(video.value.size))
  return parts.join(' · ')
})

async function load() {
  const id = Number(route.params.id)
  if (!id) {
    error.value = t('play.badId')
    loading.value = false
    return
  }
  loading.value = true
  try {
    video.value = await api<Video>(`/api/videos/${id}`)
    await prepare()
  } catch (e) {
    error.value = errorText(e, 'play.noInfo')
  } finally {
    loading.value = false
  }
}

async function requestTicket(): Promise<string> {
  if (!video.value) throw new Error(t('errors.VIDEO_NOT_FOUND'))
  const res = await api<PlayTicket>(`/api/videos/${video.value.id}/play-ticket`, { method: 'POST' })
  ticket.value = res.ticket
  launchUri.value = buildLaunchUri(res.ticket)
  return launchUri.value
}

async function ensureStream(): Promise<string> {
  if (streamUrl.value) return streamUrl.value
  if (!video.value) throw new Error(t('errors.VIDEO_NOT_FOUND'))
  if (!ticket.value) await requestTicket()
  const res = await api<ExchangeResult>('/api/play/exchange', {
    method: 'POST',
    body: JSON.stringify({ ticket: ticket.value }),
  })
  streamUrl.value = res.stream_url
  return res.stream_url
}

async function prepare() {
  streamError.value = ''
  if (mode.value === 'browser') {
    phase.value = 'browser'
    try {
      await ensureStream()
    } catch (e) {
      streamError.value = errorText(e, 'play.streamFailed')
    }
    return
  }

  phase.value = 'launching'
  try {
    const uri = await requestTicket()
    const ok = await launchProtocol(uri)
    phase.value = ok ? 'launched' : 'failed'
  } catch (e) {
    error.value = errorText(e, 'play.ticketFailed')
    phase.value = 'failed'
  }
}

async function retryLocal() {
  phase.value = 'launching'
  try {
    const uri = launchUri.value || (await requestTicket())
    const ok = await launchProtocol(uri)
    phase.value = ok ? 'launched' : 'failed'
  } catch {
    phase.value = 'failed'
  }
}

async function switchToBrowser() {
  setPlayMode('browser')
  phase.value = 'browser'
  try {
    await ensureStream()
  } catch (e) {
    streamError.value = errorText(e, 'play.streamFailed')
  }
}

async function copyLaunch() {
  const uri = launchUri.value || (await requestTicket())
  copied.value = await copyText(uri)
  window.setTimeout(() => (copied.value = false), 1600)
}

function onVideoError() {
  streamError.value = t('play.codecError')
}

function goBack() {
  const current = video.value
  if (current) {
    const rel = current.relative_path || ''
    const idx = rel.lastIndexOf('/')
    const dir = idx > 0 ? rel.slice(0, idx) : ''
    void router.push({
      path: '/',
      query: { lib: current.library_id || undefined, path: dir || undefined },
    })
    return
  }
  void router.back()
}

async function onTagsSaved() {
  tagsOpen.value = false
  if (!video.value) return
  try {
    video.value = await api<Video>(`/api/videos/${video.value.id}`)
  } catch {
    /* ignore */
  }
  store.refreshKey++
}

onMounted(load)
</script>

<template>
  <div class="content play-page">
    <button class="btn btn-ghost btn-sm" style="margin-bottom: 10px" @click="goBack">
      ← {{ t('play.back') }}
    </button>

    <div v-if="loading" class="skeleton" style="height: 320px; border-radius: 14px" />

    <div v-else-if="error" class="empty">
      <Icon name="alert" :size="28" />
      <div class="title">{{ error }}</div>
      <div class="hint">{{ t('play.noInfo') }}</div>
    </div>

    <template v-else-if="video">
      <div class="page-head">
        <div style="min-width: 0">
          <h1 class="page-title" style="word-break: break-all">{{ video.filename }}</h1>
          <div class="page-sub">{{ metaLine }}</div>
        </div>
        <div class="toolbar">
          <span class="badge" :class="mode === 'local' ? 'ok' : 'idle'">
            {{ mode === 'local' ? t('play.local') : t('play.browser') }}
          </span>
          <button class="btn btn-sm" @click="tagsOpen = true">
            <Icon name="tag" :size="14" />
            {{ t('play.tags') }}
          </button>
          <button class="btn btn-sm" @click="router.push('/settings')">
            <Icon name="settings" :size="14" />
            {{ t('play.settings') }}
          </button>
          <button class="btn btn-sm" @click="propsOpen = true">
            <Icon name="info" :size="14" />
            {{ t('play.properties') }}
          </button>
        </div>
      </div>

      <div class="play-stage" :class="{ 'has-video': streamUrl && phase === 'browser' }">
        <video
          v-if="streamUrl && phase === 'browser'"
          :src="streamUrl"
          controls
          autoplay
          playsinline
          webkit-playsinline
          preload="metadata"
          ref="videoEl"
          class="play-video"
          @error="onVideoError"
          @touchstart.passive="onTouchStart"
          @touchend.passive="onTouchEnd"
        />
        <div v-else class="play-standby">
          <template v-if="phase === 'preparing' || phase === 'launching'">
            <span class="play-spinner" />
            <div>{{ mode === 'local' ? t('play.preparingLocal') : t('play.preparingBrowser') }}</div>
          </template>
          <template v-else-if="phase === 'launched'">
            <Icon name="play" :size="34" />
            <div>{{ t('play.launched') }}</div>
            <div class="play-hint">{{ t('play.launchedHint') }}</div>
          </template>
          <template v-else-if="phase === 'failed'">
            <Icon name="alert" :size="30" />
            <div>{{ t('play.failedTitle') }}</div>
            <div class="play-hint">{{ t('play.failedHint') }}</div>
          </template>
        </div>
        <div v-if="seekHint" class="seek-hint">{{ seekHint }}</div>
      </div>

      <div v-if="phase === 'failed'" class="alert error" style="margin-top: 14px">
        <Icon name="alert" :size="15" />
        <div>
          <div><b>{{ t('play.failedTitle') }}</b>：{{ t('play.failedDetail') }}</div>
          <div class="page-sub" style="margin-top: 4px">{{ t('play.failedHint') }}</div>
          <div style="display: flex; gap: 8px; flex-wrap: wrap; margin-top: 10px">
            <button class="btn btn-sm btn-primary" @click="retryLocal">{{ t('play.retry') }}</button>
            <button class="btn btn-sm" @click="switchToBrowser">{{ t('play.useBrowser') }}</button>
            <button class="btn btn-sm" @click="copyLaunch">{{ t('play.copyLaunch') }}</button>
            <button class="btn btn-sm" @click="router.push('/settings')">{{ t('play.toSettings') }}</button>
          </div>
        </div>
      </div>

      <div v-if="streamError" class="alert warn" style="margin-top: 14px">
        <Icon name="alert" :size="15" />
        <div>
          <div>{{ streamError }}</div>
          <div style="margin-top: 8px">
            <button class="btn btn-sm" @click="setPlayMode('local'); prepare()">
              {{ t('play.switchLocal') }}
            </button>
          </div>
        </div>
      </div>

      <div class="play-meta">
        <div class="kv">
          <div class="k">{{ t('play.path') }}</div>
          <div class="v mono">{{ video.relative_path }}</div>
          <div class="k">{{ t('play.codec') }}</div>
          <div class="v">{{ video.codec || '—' }}</div>
          <div class="k">{{ t('play.status') }}</div>
          <div class="v">{{ video.status }}</div>
        </div>
        <div class="video-tags">
          <span v-for="tag in video.tags ?? []" :key="tag.id" class="chip">#{{ tag.name }}</span>
          <span v-if="(video.tags ?? []).length === 0" class="chip plain">{{ t('play.untagged') }}</span>
        </div>
      </div>

      <div v-if="copied" class="page-sub" style="margin-top: 8px; color: var(--ok)">
        {{ t('play.copied') }}
      </div>
    </template>

    <VideoProperties v-if="propsOpen && video" :video="video" @close="propsOpen = false" />
    <TagEditor v-if="tagsOpen && video" :video="video" @close="tagsOpen = false" @saved="onTagsSaved" />
  </div>
</template>
