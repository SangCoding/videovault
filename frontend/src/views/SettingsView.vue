<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import {
  api,
  formatDate,
  type Health,
  type PlayTicket,
  type ScanStatus,
  type VideoList,
} from '../api'
import { isAdmin } from '../session'
import { loadLibraries, store } from '../store'
import { playback, setPlayMode } from '../playback'
import { buildLaunchUri, launchProtocol } from '../launcher'
import { errorText, i18n, setLocale, t } from '../i18n'
import Icon from '../components/Icon.vue'

const router = useRouter()

const health = ref<Health | null>(null)
const scan = ref<ScanStatus | null>(null)
const starting = ref(false)
const error = ref('')
const testing = ref(false)
const testResult = ref('')
const testOk = ref(false)
const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const passwordBusy = ref(false)
const passwordMsg = ref('')
const passwordOk = ref(false)
let timer: number | undefined

const activeLibrary = computed(() => store.libraries.find((l) => l.id === store.libraryId))
const running = computed(() => scan.value?.state === 'running' || scan.value?.running === true)

const stateLabel = computed(() => {
  switch (scan.value?.state) {
    case 'running':
      return t('settings.stateRunning')
    case 'done':
      return t('settings.stateDone')
    case 'failed':
      return t('settings.stateFailed')
    case 'pending':
      return t('settings.statePending')
    default:
      return t('settings.stateIdle')
  }
})

async function loadHealth() {
  try {
    health.value = await api<Health>('/api/healthz')
  } catch {
    health.value = null
  }
}

async function loadScan() {
  if (!store.libraryId) return
  try {
    scan.value = await api<ScanStatus>(`/api/libraries/${store.libraryId}/scan`)
  } catch {
    scan.value = null
  }
}

function schedule() {
  if (timer) window.clearInterval(timer)
  timer = window.setInterval(async () => {
    await loadScan()
    if (!running.value) {
      window.clearInterval(timer)
      timer = undefined
    }
  }, 1500)
}

async function startScan() {
  if (!store.libraryId || starting.value) return
  starting.value = true
  error.value = ''
  try {
    scan.value = await api<ScanStatus>(`/api/libraries/${store.libraryId}/scan`, { method: 'POST' })
    schedule()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    starting.value = false
  }
}

async function testLocalPlayback() {
  if (testing.value) return
  testing.value = true
  testResult.value = ''
  try {
    const list = await api<VideoList>('/api/videos?page_size=1')
    const video = list.list[0]
    if (!video) {
      testOk.value = false
      testResult.value = t('settings.testNoVideo')
      return
    }
    const res = await api<PlayTicket>(`/api/videos/${video.id}/play-ticket`, { method: 'POST' })
    const ok = await launchProtocol(buildLaunchUri(res.ticket))
    testOk.value = ok
    testResult.value = ok ? t('settings.testOk') : t('settings.testFail')
  } catch (e) {
    testOk.value = false
    testResult.value = errorText(e)
  } finally {
    testing.value = false
  }
}

async function changePassword() {
  if (passwordBusy.value) return
  if (newPassword.value !== confirmPassword.value) {
    passwordOk.value = false
    passwordMsg.value = t('settings.passwordMismatch')
    return
  }
  passwordBusy.value = true
  passwordMsg.value = ''
  try {
    await api('/api/users/password', {
      method: 'PUT',
      body: JSON.stringify({
        old_password: oldPassword.value,
        new_password: newPassword.value,
      }),
    })
    passwordOk.value = true
    passwordMsg.value = t('settings.passwordOk')
    oldPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
  } catch (e) {
    passwordOk.value = false
    passwordMsg.value = errorText(e)
  } finally {
    passwordBusy.value = false
  }
}

onMounted(async () => {
  await loadLibraries()
  await Promise.all([loadHealth(), loadScan()])
  if (running.value) schedule()
})

onBeforeUnmount(() => {
  if (timer) window.clearInterval(timer)
})
</script>

<template>
  <div class="content">
    <button class="btn btn-ghost btn-sm" style="margin-bottom: 10px" @click="router.push('/')">
      ← {{ t('settings.back') }}
    </button>

    <div class="page-head">
      <div>
        <h1 class="page-title">{{ t('settings.title') }}</h1>
        <div class="page-sub">{{ t('settings.subtitle') }}</div>
      </div>
    </div>

    <div v-if="error" class="alert error" style="margin-bottom: 14px">
      <Icon name="alert" :size="15" />
      <span>{{ error }}</span>
    </div>

    <section class="panel">
      <h2>{{ t('settings.language') }}</h2>
      <p class="desc">{{ t('settings.languageDesc') }}</p>
      <div style="display: flex; gap: 8px">
        <button class="btn btn-sm" :class="i18n.locale === 'zh' ? 'btn-primary' : ''" @click="setLocale('zh')">
          中文
        </button>
        <button class="btn btn-sm" :class="i18n.locale === 'en' ? 'btn-primary' : ''" @click="setLocale('en')">
          English
        </button>
      </div>
    </section>

    <section class="panel">
      <h2>{{ t('settings.password') }}</h2>
      <p class="desc">{{ t('settings.passwordDesc') }}</p>
      <div class="field">
        <label>{{ t('settings.oldPassword') }}</label>
        <input v-model="oldPassword" class="input" type="password" autocomplete="current-password" />
      </div>
      <div class="field" style="margin-top: 10px">
        <label>{{ t('settings.newPassword') }}</label>
        <input v-model="newPassword" class="input" type="password" autocomplete="new-password" />
      </div>
      <div class="field" style="margin-top: 10px">
        <label>{{ t('settings.confirmPassword') }}</label>
        <input v-model="confirmPassword" class="input" type="password" autocomplete="new-password" />
      </div>
      <div style="display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin-top: 12px">
        <button
          class="btn btn-primary"
          :disabled="passwordBusy || !oldPassword || !newPassword || !confirmPassword"
          @click="changePassword"
        >
          {{ passwordBusy ? t('settings.changing') : t('settings.changePassword') }}
        </button>
        <span v-if="passwordMsg" class="badge" :class="passwordOk ? 'ok' : 'bad'">{{ passwordMsg }}</span>
      </div>
    </section>

    <section class="panel">
      <h2>{{ t('settings.env') }}</h2>
      <p class="desc">{{ t('settings.envDesc') }}</p>
      <div v-if="!health" class="alert warn">
        <Icon name="alert" :size="15" />
        <span>{{ t('settings.ffmpegMissing') }}</span>
      </div>
      <div v-else class="stats">
        <div class="stat">
          <div class="num">
            <span class="badge" :class="health.db ? 'ok' : 'bad'">
              {{ health.db ? t('settings.ok') : t('settings.missing') }}
            </span>
          </div>
          <div class="label">{{ t('settings.db') }}</div>
        </div>
        <div class="stat">
          <div class="num">
            <span class="badge" :class="health.ffmpeg ? 'ok' : 'bad'">
              {{ health.ffmpeg ? t('settings.available') : t('settings.missing') }}
            </span>
          </div>
          <div class="label">{{ t('settings.ffmpeg') }}</div>
        </div>
        <div class="stat">
          <div class="num">
            <span class="badge" :class="health.ffprobe ? 'ok' : 'bad'">
              {{ health.ffprobe ? t('settings.available') : t('settings.missing') }}
            </span>
          </div>
          <div class="label">{{ t('settings.ffprobe') }}</div>
        </div>
        <div class="stat">
          <div class="num">{{ health.version }}</div>
          <div class="label">{{ t('settings.version') }}</div>
        </div>
      </div>
      <div v-if="!health?.ffmpeg" class="alert warn" style="margin-top: 12px">
        <Icon name="alert" :size="15" />
        <span>{{ t('settings.ffmpegMissing') }}</span>
      </div>
    </section>

    <section class="panel">
      <h2>{{ t('settings.playback') }}</h2>
      <p class="desc">{{ t('settings.playbackDesc') }}</p>
      <div class="mode-grid">
        <button class="mode-card" :class="{ on: playback.mode === 'local' }" @click="setPlayMode('local')">
          <span class="mode-icon"><Icon name="play" :size="16" /></span>
          <span class="mode-body">
            <b>{{ t('settings.local') }}</b>
            <small>{{ t('settings.localDesc') }}</small>
          </span>
        </button>
        <button class="mode-card" :class="{ on: playback.mode === 'browser' }" @click="setPlayMode('browser')">
          <span class="mode-icon"><Icon name="film" :size="16" /></span>
          <span class="mode-body">
            <b>{{ t('settings.browser') }}</b>
            <small>{{ t('settings.browserDesc') }}</small>
          </span>
        </button>
      </div>
      <div style="display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin-top: 12px">
        <button class="btn" :disabled="testing" @click="testLocalPlayback">
          {{ testing ? t('settings.testing') : t('settings.test') }}
        </button>
        <span v-if="testResult" class="badge" :class="testOk ? 'ok' : 'bad'">{{ testResult }}</span>
      </div>
      <div class="page-sub" style="margin-top: 8px">{{ t('settings.testHint') }}</div>
    </section>

    <section class="panel">
      <h2>{{ t('settings.library') }}</h2>
      <p class="desc">{{ t('settings.libraryDesc') }}</p>
      <div class="kv">
        <div class="k">{{ t('settings.current') }}</div>
        <div class="v">{{ activeLibrary?.name || '—' }}</div>
        <div class="k">{{ t('settings.path') }}</div>
        <div class="v mono">{{ activeLibrary?.path || t('settings.adminOnlyPath') }}</div>
      </div>
    </section>

    <section class="panel">
      <h2>{{ t('settings.scan') }}</h2>
      <p class="desc">{{ t('settings.scanDesc') }}</p>

      <div style="display: flex; align-items: center; gap: 10px; flex-wrap: wrap">
        <button v-if="isAdmin()" class="btn btn-primary" :disabled="starting || running" @click="startScan">
          <Icon name="refresh" :size="14" />
          {{ running ? t('settings.scanning') : starting ? t('settings.starting') : t('settings.startScan') }}
        </button>
        <span v-else class="badge idle">{{ t('settings.adminOnly') }}</span>
        <span v-if="scan" class="badge" :class="scan.state === 'done' ? 'ok' : scan.state === 'failed' ? 'bad' : 'idle'">
          {{ stateLabel }}
        </span>
      </div>

      <div v-if="scan && scan.state !== 'idle'" class="stats" style="margin-top: 12px">
        <div class="stat">
          <div class="num">{{ scan.total ?? 0 }}</div>
          <div class="label">{{ t('settings.total') }}</div>
        </div>
        <div class="stat">
          <div class="num">{{ scan.added ?? 0 }}</div>
          <div class="label">{{ t('settings.added') }}</div>
        </div>
        <div class="stat">
          <div class="num">{{ scan.updated ?? 0 }}</div>
          <div class="label">{{ t('settings.updated') }}</div>
        </div>
        <div class="stat">
          <div class="num">{{ scan.skipped ?? 0 }}</div>
          <div class="label">{{ t('settings.skipped') }}</div>
        </div>
        <div class="stat">
          <div class="num">{{ scan.failed ?? 0 }}</div>
          <div class="label">{{ t('settings.failed') }}</div>
        </div>
      </div>

      <div v-if="scan?.finished_at" class="page-sub" style="margin-top: 10px">
        {{ t('settings.last', { d: formatDate(scan.finished_at) }) }}
      </div>

      <pre
        v-if="scan?.detail"
        class="mono"
        style="margin-top: 12px; background: #fff7f7; border: 1px solid #f5cfcf; border-radius: 8px; padding: 10px; white-space: pre-wrap; color: #9b1c1c; max-height: 180px; overflow: auto"
      >{{ scan.detail }}</pre>
    </section>

    <section class="panel">
      <h2>{{ t('settings.security') }}</h2>
      <p class="desc">{{ t('settings.securityDesc') }}</p>
      <div class="kv">
        <div class="k">{{ t('settings.raw') }}</div>
        <div class="v">{{ t('settings.rawDesc') }}</div>
        <div class="k">{{ t('settings.ticket') }}</div>
        <div class="v">{{ t('settings.ticketDesc') }}</div>
        <div class="k">{{ t('settings.thumb') }}</div>
        <div class="v">{{ t('settings.thumbDesc') }}</div>
      </div>
    </section>
  </div>
</template>
