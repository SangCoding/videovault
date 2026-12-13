<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  api,
  formatDate,
  formatDuration,
  formatSize,
  type ExchangeResult,
  type PlayTicket,
  type Video,
} from '../api'
import { buildLaunchUri, copyText } from '../launcher'
import { errorText, t } from '../i18n'
import Icon from './Icon.vue'

const props = defineProps<{ video: Video }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const ticket = ref('')
const launchUri = ref('')
const streamUrl = ref('')
const error = ref('')
const loading = ref(true)
const streamLoading = ref(false)
const copied = ref<'launch' | 'stream' | ''>('')

const resolution = computed(() =>
  props.video.width && props.video.height ? `${props.video.width}×${props.video.height}` : '—',
)

async function init() {
  loading.value = true
  try {
    const res = await api<PlayTicket>(`/api/videos/${props.video.id}/play-ticket`, { method: 'POST' })
    ticket.value = res.ticket
    launchUri.value = buildLaunchUri(res.ticket)
  } catch (e) {
    error.value = errorText(e, 'props.ticketFail')
  } finally {
    loading.value = false
  }
}

async function makeStream() {
  if (streamUrl.value || streamLoading.value) return streamUrl.value
  streamLoading.value = true
  error.value = ''
  try {
    if (!ticket.value) await init()
    const res = await api<ExchangeResult>('/api/play/exchange', {
      method: 'POST',
      body: JSON.stringify({ ticket: ticket.value }),
    })
    streamUrl.value = res.stream_url
    return res.stream_url
  } catch (e) {
    error.value = errorText(e, 'props.streamFail')
    return ''
  } finally {
    streamLoading.value = false
  }
}

async function copy(kind: 'launch' | 'stream') {
  let text = kind === 'launch' ? launchUri.value : streamUrl.value
  if (!text && kind === 'stream') text = await makeStream()
  if (!text) return
  if (await copyText(text)) {
    copied.value = kind
    window.setTimeout(() => (copied.value = ''), 1600)
  } else {
    error.value = t('props.copyFail')
  }
}

onMounted(init)
</script>

<template>
  <div class="modal-mask" @click.self="emit('close')">
    <div class="modal">
      <div class="modal-head">
        <div>
          <h3>{{ t('props.title') }}</h3>
          <div class="sub">{{ video.filename }}</div>
        </div>
        <button class="close" :aria-label="t('common.close')" @click="emit('close')">
          <Icon name="close" :size="18" />
        </button>
      </div>

      <div class="kv">
        <div class="k">{{ t('props.path') }}</div>
        <div class="v mono">{{ video.relative_path }}</div>
        <div class="k">{{ t('props.size') }}</div>
        <div class="v">{{ formatSize(video.size) }}</div>
        <div class="k">{{ t('props.duration') }}</div>
        <div class="v">{{ formatDuration(video.duration) }}</div>
        <div class="k">{{ t('props.resolution') }}</div>
        <div class="v">{{ resolution }}</div>
        <div class="k">{{ t('props.codec') }}</div>
        <div class="v">{{ video.codec || '—' }}</div>
        <div class="k">{{ t('props.status') }}</div>
        <div class="v">{{ video.status }}</div>
        <div class="k">{{ t('props.created') }}</div>
        <div class="v">{{ formatDate(video.created_at) }}</div>
      </div>

      <div style="margin-top: 12px" class="video-tags">
        <span v-for="tag in video.tags ?? []" :key="tag.id" class="chip">#{{ tag.name }}</span>
        <span v-if="(video.tags ?? []).length === 0" class="chip plain">{{ t('props.untagged') }}</span>
      </div>

      <div class="divider" />

      <div class="field">
        <label>{{ t('props.launch') }}</label>
        <div class="copy-box">
          <input readonly :value="loading ? t('common.loading') : launchUri" />
          <button class="btn btn-sm" :disabled="loading" @click="copy('launch')">
            {{ copied === 'launch' ? t('common.copied') : t('common.copy') }}
          </button>
        </div>
        <div class="page-sub">{{ t('props.launchHint') }}</div>
      </div>

      <div class="field" style="margin-top: 12px">
        <label>{{ t('props.stream') }}</label>
        <div class="copy-box">
          <input readonly :value="streamUrl || t('props.streamPlaceholder')" />
          <button class="btn btn-sm" :disabled="streamLoading" @click="streamUrl ? copy('stream') : makeStream()">
            {{
              streamLoading
                ? t('props.generating')
                : streamUrl
                  ? copied === 'stream'
                    ? t('common.copied')
                    : t('common.copy')
                  : t('props.generate')
            }}
          </button>
        </div>
      </div>

      <div v-if="error" class="alert error" style="margin-top: 12px">
        <Icon name="alert" :size="15" />
        <span>{{ error }}</span>
      </div>

      <div class="modal-foot">
        <button class="btn" @click="emit('close')">{{ t('common.close') }}</button>
      </div>
    </div>
  </div>
</template>
