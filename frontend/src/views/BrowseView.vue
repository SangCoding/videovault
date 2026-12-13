<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  api,
  type Breadcrumb,
  type FolderEntry,
  type FolderResponse,
  type ScanStatus,
  type Video,
  type VideoList,
} from '../api'
import { setGridDensity, store } from '../store'
import { isAdmin } from '../session'
import { errorText, t } from '../i18n'
import VideoCard from '../components/VideoCard.vue'
import Icon from '../components/Icon.vue'

const route = useRoute()
const router = useRouter()

const libId = computed(() => Number(route.query.lib) || store.libraryId)
const folder = computed(() => (typeof route.query.path === 'string' ? route.query.path : ''))
const keyword = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const field = computed(() => (typeof route.query.field === 'string' ? route.query.field : 'folder'))
const folderSearch = computed(() => field.value === 'folder' && !!keyword.value)
const page = computed(() => Number(route.query.page) || 1)
const sort = computed(() => (typeof route.query.sort === 'string' ? route.query.sort : 'name'))
const order = computed(() => {
  const raw = typeof route.query.order === 'string' ? route.query.order : ''
  if (raw === 'asc' || raw === 'desc') return raw
  return sort.value === 'name' ? 'asc' : 'desc'
})
const activeLibrary = computed(() => store.libraries.find((l) => l.id === libId.value))

const videos = ref<Video[]>([])
const total = ref(0)
const totalPages = ref(1)
const folders = ref<FolderEntry[]>([])
const crumbs = ref<Breadcrumb[]>([])
const loading = ref(false)
const error = ref('')

const selectMode = ref(false)
const selectedIds = ref<number[]>([])
const deleteOpen = ref(false)
const moveOpen = ref(false)
const moveTarget = ref('')
const acting = ref(false)
const actionMsg = ref('')
const actionOk = ref(false)
const selectedCount = computed(() => selectedIds.value.length)
const moveFolders = ref<FolderEntry[]>([])
const folderDeleteOpen = ref(false)
const folderDeleteTarget = ref<FolderEntry | null>(null)
const folderActing = ref(false)
const folderActionMsg = ref('')
let folderPressTimer = 0
let folderPressArmed = false
let folderPressX = 0
let folderPressY = 0
let folderClickBlockedUntil = 0
let folderMenuOpenedAt = 0
const folderMenuOpen = ref(false)
const folderMenuTarget = ref<FolderEntry | null>(null)
const folderMenuX = ref(0)
const folderMenuY = ref(0)
const renameOpen = ref(false)
const renameTarget = ref<FolderEntry | null>(null)
const renameName = ref('')
const renameBusy = ref(false)
const renameMsg = ref('')

let seq = 0

const title = computed(() => {
  if (keyword.value) return t('browse.searchTitle', { q: keyword.value })
  if (!folder.value) return activeLibrary.value?.name || t('nav.folders')
  const parts = folder.value.split('/')
  return parts[parts.length - 1]
})

const subtitle = computed(() => {
  if (loading.value) return t('common.loading')
  if (folderSearch.value) return t('browse.folderMatch', { n: folders.value.length })
  if (keyword.value) return t('browse.searchResult', { n: total.value })
  if (folders.value.length) {
    return t('browse.folderSummary', { n: total.value, m: folders.value.length })
  }
  return t('browse.videos', { n: total.value })
})

async function loadVideos() {
  const current = ++seq
  loading.value = true
  error.value = ''
  if (folderSearch.value) {
    videos.value = []
    total.value = 0
    totalPages.value = 1
    loading.value = false
    return
  }
  try {
    const params = new URLSearchParams()
    params.set('page', String(page.value))
    params.set('page_size', '48')
    if (libId.value) params.set('library_id', String(libId.value))
    if (keyword.value) {
      params.set('keyword', keyword.value)
      params.set('field', field.value)
    } else {
      params.set('folder_set', '1')
      if (folder.value) params.set('folder', folder.value)
      params.set('sort', sort.value)
      params.set('order', order.value)
    }

    const res = await api<VideoList>(`/api/videos?${params.toString()}`)
    if (current !== seq) return
    videos.value = res.list
    total.value = res.total
    totalPages.value = Math.max(1, res.total_pages)
  } catch (e) {
    if (current !== seq) return
    error.value = errorText(e)
    videos.value = []
    total.value = 0
  } finally {
    if (current === seq) loading.value = false
  }
}

async function loadFolders() {
  if ((keyword.value && !folderSearch.value) || !libId.value) {
    folders.value = []
    return
  }
  try {
    const params = new URLSearchParams()
    params.set('path', folder.value)
    if (folderSearch.value) {
      // 目录名搜索跨层查找；普通浏览只看当前目录的直接子目录
      params.set('recursive', '1')
      params.set('keyword', keyword.value)
    }
    const res = await api<FolderResponse>(
      `/api/libraries/${libId.value}/folders?${params.toString()}`,
    )
    folders.value = res.folders
    crumbs.value = res.breadcrumbs
  } catch {
    folders.value = []
  }
}

function reload() {
  void loadVideos()
  void loadFolders()
}

async function refreshWithScan() {
  reload()
  if (!libId.value) return
  try {
    const job = await api<ScanStatus>(`/api/libraries/${libId.value}/scan`, { method: 'POST' })
    store.pendingScanLib = libId.value
    if (job.state === 'done' || job.state === 'failed' || job.state === 'idle') {
      store.pendingScanLib = 0
      reload()
    }
  } catch {
    // 已有扫描在跑（SCAN_RUNNING）时忽略，继续等待当前任务
  }
}

watch([libId, folder, keyword, field, page, sort, order, () => store.refreshKey], () => reload(), { immediate: true })

watch([libId, folder, keyword, field], () => {
  if (selectMode.value) exitSelect()
})

watch(
  () => route.query.tag,
  (tag) => {
    if (!tag) return
    void router.replace({
      path: '/tags',
      query: { lib: libId.value || undefined, tag: String(tag) },
    })
  },
  { immediate: true },
)

function openFolder(path: string) {
  if (selectMode.value) exitSelect()
  void router.push({ path: '/', query: { lib: libId.value || undefined, path: path || undefined } })
}

function openPlayer(video: Video) {
  if (selectMode.value) {
    toggleSelect(video)
    return
  }
  void router.push(`/play/${video.id}`)
}

function enterSelect() {
  selectMode.value = true
  selectedIds.value = []
}

function exitSelect() {
  selectMode.value = false
  selectedIds.value = []
  deleteOpen.value = false
  moveOpen.value = false
  actionMsg.value = ''
}

function toggleSelect(video: Video) {
  const idx = selectedIds.value.indexOf(video.id)
  if (idx >= 0) selectedIds.value.splice(idx, 1)
  else selectedIds.value.push(video.id)
}

async function confirmDelete() {
  if (acting.value || selectedIds.value.length === 0) return
  acting.value = true
  actionMsg.value = ''
  try {
    for (const id of [...selectedIds.value]) {
      await api(`/api/videos/${id}`, { method: 'DELETE' })
    }
    const deleted = selectedIds.value.length
    deleteOpen.value = false
    exitSelect()
    actionOk.value = true
    actionMsg.value = t('select.deleteOk', { n: deleted })
    reload()
  } catch (e) {
    actionOk.value = false
    actionMsg.value = errorText(e, 'select.failed')
  } finally {
    acting.value = false
  }
}

async function openMove() {
  moveOpen.value = true
  actionMsg.value = ''
  moveTarget.value = ''
  try {
    const res = await api<FolderResponse>(`/api/libraries/${libId.value}/folders?recursive=1`)
    moveFolders.value = res.folders
  } catch {
    moveFolders.value = folders.value
  }
}

function startFolderPress(item: FolderEntry, event: PointerEvent) {
  if (!isAdmin() || selectMode.value || event.button !== 0) return
  folderPressArmed = false
  folderPressX = event.clientX
  folderPressY = event.clientY
  window.clearTimeout(folderPressTimer)
  folderPressTimer = window.setTimeout(() => {
    folderPressArmed = true
  }, 650)
}

function moveFolderPress(event: PointerEvent) {
  if (!folderPressTimer) return
  if (Math.abs(event.clientX - folderPressX) > 10 || Math.abs(event.clientY - folderPressY) > 10) {
    cancelFolderPress()
  }
}

function cancelFolderPress() {
  window.clearTimeout(folderPressTimer)
  folderPressTimer = 0
  folderPressArmed = false
}

function endFolderPress(item: FolderEntry) {
  const armed = folderPressArmed
  const x = folderPressX
  const y = folderPressY
  cancelFolderPress()
  if (armed) {
    folderClickBlockedUntil = Date.now() + 700
    openFolderMenu(item, x, y)
  }
}

function openFolderMenu(item: FolderEntry, x: number, y: number) {
  folderMenuTarget.value = item
  folderMenuX.value = Math.max(8, Math.min(x, window.innerWidth - 180))
  folderMenuY.value = Math.max(8, Math.min(y, window.innerHeight - 170))
  folderMenuOpenedAt = Date.now()
  folderMenuOpen.value = true
}

function closeFolderMenu() {
  if (Date.now() < folderMenuOpenedAt + 250) return
  folderMenuOpen.value = false
}

function openFromFolderMenu() {
  const target = folderMenuTarget.value
  folderMenuOpen.value = false
  if (target) openFolder(target.path)
}

function startRenameFolder() {
  const target = folderMenuTarget.value
  folderMenuOpen.value = false
  if (!target) return
  renameTarget.value = target
  renameName.value = target.name
  renameMsg.value = ''
  renameOpen.value = true
}

function deleteFromFolderMenu() {
  const target = folderMenuTarget.value
  folderMenuOpen.value = false
  if (target) askDeleteFolder(target)
}

async function confirmRenameFolder() {
  const target = renameTarget.value
  if (!target || renameBusy.value) return
  renameBusy.value = true
  renameMsg.value = ''
  try {
    const res = await api<{ path: string }>(`/api/libraries/${libId.value}/folders`, {
      method: 'PATCH',
      body: JSON.stringify({ path: target.path, name: renameName.value.trim() }),
    })
    renameOpen.value = false
    let next = folder.value
    if (next === target.path) {
      next = res.path
    } else if (next.startsWith(target.path + '/')) {
      next = res.path + next.slice(target.path.length)
    }
    actionOk.value = true
    actionMsg.value = t('folder.renameOk')
    if (next !== folder.value) openFolder(next)
    else reload()
  } catch (e) {
    renameMsg.value = errorText(e, 'folder.renameFailed')
  } finally {
    renameBusy.value = false
  }
}

function onFolderClick(path: string) {
  if (Date.now() < folderClickBlockedUntil) return
  openFolder(path)
}

function onFolderContext(item: FolderEntry, event: MouseEvent) {
  if (!isAdmin() || selectMode.value) return
  folderClickBlockedUntil = Date.now() + 700
  openFolderMenu(item, event.clientX, event.clientY)
}

function askDeleteFolder(item: FolderEntry) {
  folderDeleteTarget.value = item
  folderDeleteOpen.value = true
  folderActionMsg.value = ''
}

async function confirmDeleteFolder() {
  const target = folderDeleteTarget.value
  if (!target || folderActing.value) return
  folderActing.value = true
  folderActionMsg.value = ''
  try {
    await api(`/api/libraries/${libId.value}/folders?path=${encodeURIComponent(target.path)}`, {
      method: 'DELETE',
    })
    folderDeleteOpen.value = false
    actionOk.value = true
    actionMsg.value = t('folder.deleteOk')
    if (folder.value === target.path || folder.value.startsWith(target.path + '/')) {
      const parent = target.path.split('/').slice(0, -1).join('/')
      openFolder(parent)
    } else {
      reload()
    }
  } catch (e) {
    folderActionMsg.value = errorText(e, 'folder.deleteFailed')
  } finally {
    folderActing.value = false
  }
}

async function confirmMove() {
  if (acting.value || selectedIds.value.length === 0) return
  acting.value = true
  actionMsg.value = ''
  try {
    await api('/api/videos/move', {
      method: 'POST',
      body: JSON.stringify({ ids: selectedIds.value, target: moveTarget.value }),
    })
    actionOk.value = true
    actionMsg.value = t('select.moveOk', { n: selectedIds.value.length })
    moveOpen.value = false
    exitSelect()
    reload()
  } catch (e) {
    actionOk.value = false
    actionMsg.value = errorText(e, 'select.failed')
  } finally {
    acting.value = false
  }
}

function goPage(next: number) {
  if (next < 1 || next > totalPages.value) return
  void router.push({
    path: '/',
    query: { ...route.query, page: next > 1 ? String(next) : undefined },
  })
}

function toggleOrder() {
  void router.push({
    path: '/',
    query: { ...route.query, order: order.value === 'asc' ? 'desc' : 'asc' },
  })
}

function changeSort(event: Event) {
  const value = (event.target as HTMLSelectElement).value
  void router.push({ path: '/', query: { ...route.query, sort: value === 'name' ? undefined : value } })
}

function clearFilters() {
  void router.push({ path: '/', query: { lib: libId.value || undefined } })
}

let scanPollTimer: number | undefined

async function pollPendingScan(lib: number) {
  if (scanPollTimer) window.clearTimeout(scanPollTimer)

  const tick = async (attempt: number) => {
    if (store.pendingScanLib !== lib) return
    try {
      const status = await api<ScanStatus>(`/api/libraries/${lib}/scan`)
      const finished = status.state === 'done' || status.state === 'failed' || status.state === 'idle'
      if (finished || attempt > 40) {
        store.pendingScanLib = 0
        reload()
        return
      }
    } catch {
      store.pendingScanLib = 0
      reload()
      return
    }
    scanPollTimer = window.setTimeout(() => void tick(attempt + 1), 1200)
  }

  scanPollTimer = window.setTimeout(() => void tick(0), 700)
}

watch(
  () => store.pendingScanLib,
  (lib) => {
    if (lib) void pollPendingScan(lib)
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (scanPollTimer) window.clearTimeout(scanPollTimer)
})
</script>

<template>
  <div class="content">
    <div v-if="!store.librariesLoaded" class="skeleton-grid">
      <div v-for="i in 3" :key="i" class="skeleton-card">
        <div class="skeleton thumb-s" />
        <div class="skeleton line" />
        <div class="skeleton line short" />
      </div>
    </div>

    <div v-else-if="store.libraries.length === 0" class="empty">
      <Icon name="folder" :size="30" />
      <div class="title">{{ t('browse.noLibraryTitle') }}</div>
      <div class="hint">{{ t('browse.noLibraryHint') }}</div>
      <div v-if="isAdmin()" style="margin-top: 16px">
        <button class="btn btn-primary" @click="store.addLibraryOpen = true">
          <Icon name="plus" :size="14" />
          {{ t('browse.addRoot') }}
        </button>
      </div>
      <div v-else class="hint" style="margin-top: 10px">{{ t('browse.contactAdmin') }}</div>
    </div>

    <template v-else>
      <nav v-if="(!keyword || folderSearch) && crumbs.length" class="breadcrumbs">
        <template v-for="(crumb, idx) in crumbs" :key="crumb.path || 'root'">
          <span v-if="idx > 0" class="sep">/</span>
          <button v-if="idx < crumbs.length - 1" @click="openFolder(crumb.path)">{{ crumb.name }}</button>
          <span v-else class="current">{{ crumb.name }}</span>
        </template>
      </nav>
      <nav v-else-if="keyword" class="breadcrumbs">
        <button @click="clearFilters">{{ t('browse.clearFilter') }}</button>
        <span class="sep">/</span>
        <span class="current">{{ title }}</span>
      </nav>

      <div class="page-head">
        <div>
          <h1 class="page-title">{{ title }}</h1>
          <div class="page-sub">{{ subtitle }}</div>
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
          <select
            v-if="!keyword"
            class="input"
            style="height: 32px; width: 132px"
            :value="sort"
            @change="changeSort"
          >
            <option value="name">{{ t('browse.sortName') }}</option>
            <option value="mtime">{{ t('browse.sortMtime') }}</option>
            <option value="duration">{{ t('browse.sortDuration') }}</option>
            <option value="size">{{ t('browse.sortSize') }}</option>
          </select>
          <button
            v-if="!keyword"
            class="btn btn-sm"
            :title="order === 'asc' ? t('browse.asc') : t('browse.desc')"
            @click="toggleOrder"
          >
            {{ order === 'asc' ? '↑' : '↓' }}
          </button>
          <button v-if="videos.length && !selectMode" class="btn btn-sm" @click="enterSelect">
            {{ t('select.select') }}
          </button>
          <button class="btn btn-sm" @click="refreshWithScan">
            <Icon name="refresh" :size="14" />
            {{ t('common.refresh') }}
          </button>
        </div>
      </div>

      <div v-if="selectMode" class="select-bar">
        <span class="select-count">{{ t('select.selected', { n: selectedCount }) }}</span>
        <button class="btn btn-sm" :disabled="!selectedCount || acting" @click="openMove">
          {{ t('select.move') }}
        </button>
        <button
          class="btn btn-sm btn-danger"
          :disabled="!selectedCount || acting"
          @click="deleteOpen = true"
        >
          {{ t('select.delete') }}
        </button>
        <button class="btn btn-sm" @click="exitSelect">{{ t('select.cancel') }}</button>
      </div>

      <div v-if="actionMsg" class="alert" :class="actionOk ? 'info' : 'error'" style="margin-bottom: 14px">
        <Icon :name="actionOk ? 'info' : 'alert'" :size="15" />
        <span>{{ actionMsg }}</span>
      </div>

      <div v-if="store.pendingScanLib === libId" class="alert info" style="margin-bottom: 14px">
        <Icon name="refresh" :size="15" />
        <span>{{ t('browse.scanning') }}</span>
      </div>

      <div v-if="error" class="alert error" style="margin-bottom: 14px">
        <Icon name="alert" :size="15" />
        <span>{{ error }}</span>
      </div>

      <div v-if="(!keyword || folderSearch) && folders.length" class="folder-grid" :class="`density-${store.gridDensity}`">
        <div v-for="item in folders" :key="item.path" class="folder-wrap">
          <button
            class="folder-card"
            :title="isAdmin() && !selectMode ? `${item.path} · ${t('folder.longPressHint')}` : item.path"
            @click="onFolderClick(item.path)"
            @pointerdown="startFolderPress(item, $event)"
            @pointermove="moveFolderPress"
            @pointerup="endFolderPress(item)"
            @pointercancel="cancelFolderPress"
            @pointerleave="cancelFolderPress"
            @contextmenu.prevent="onFolderContext(item, $event)"
          >
            <span class="icon"><Icon name="folder" :size="18" /></span>
            <span style="min-width: 0">
              <span class="name" style="display: block">{{ folderSearch ? item.path : item.name }}</span>
              <span class="folder-count">{{ t('browse.videos', { n: item.video_count ?? 0 }) }}</span>
            </span>
          </button>
        </div>
      </div>

      <div
        v-if="!keyword && folders.length && !videos.length && !loading && !error"
        class="page-sub"
        style="margin: 0 0 14px"
      >
        {{ t('browse.directVideoHint') }}
      </div>

      <div v-if="loading" class="skeleton-grid">
        <div v-for="i in 8" :key="i" class="skeleton-card">
          <div class="skeleton thumb-s" />
          <div class="skeleton line" />
          <div class="skeleton line short" />
        </div>
      </div>

      <template v-else>
        <div v-if="videos.length" class="video-grid" :class="`density-${store.gridDensity}`">
          <VideoCard
            v-for="video in videos"
            :key="video.id"
            :video="video"
            :selectable="selectMode"
            :selected="selectedIds.includes(video.id)"
            @play="openPlayer"
            @toggle="toggleSelect"
          />
        </div>

        <div v-else-if="!error && !folders.length" class="empty">
          <Icon :name="keyword ? 'search' : 'folder'" :size="28" />
          <div class="title">
            {{ folderSearch ? t('browse.noFolderMatch') : keyword ? t('browse.noMatch') : t('browse.emptyFolder') }}
          </div>
          <div class="hint">
            {{ folderSearch ? t('browse.noFolderMatchHint') : keyword ? t('browse.noMatchHint') : t('browse.emptyFolderHint') }}
          </div>
          <div style="margin-top: 14px">
            <button v-if="keyword" class="btn" @click="clearFilters">{{ t('browse.clearFilter') }}</button>
            <button v-else-if="folder" class="btn" @click="openFolder('')">{{ t('browse.backRoot') }}</button>
          </div>
        </div>

        <div v-if="totalPages > 1" class="pagination">
          <button class="btn btn-sm" :disabled="page <= 1" @click="goPage(page - 1)">
            {{ t('browse.prev') }}
          </button>
          <span>{{ t('browse.page', { page, total: totalPages }) }}</span>
          <button class="btn btn-sm" :disabled="page >= totalPages" @click="goPage(page + 1)">
            {{ t('browse.next') }}
          </button>
        </div>
      </template>
    </template>

    <div v-if="deleteOpen" class="modal-mask" @click.self="deleteOpen = false">
      <div class="modal">
        <div class="modal-head">
          <div>
            <h3>{{ t('select.deleteTitle') }}</h3>
            <div class="sub">{{ t('select.deleteWarning', { n: selectedCount }) }}</div>
          </div>
          <button class="close" :aria-label="t('common.close')" @click="deleteOpen = false">
            <Icon name="close" :size="18" />
          </button>
        </div>
        <div v-if="actionMsg && !actionOk" class="alert error">
          <Icon name="alert" :size="15" />
          <span>{{ actionMsg }}</span>
        </div>
        <div class="modal-foot">
          <button class="btn" @click="deleteOpen = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" :disabled="acting" @click="confirmDelete">
            {{ acting ? t('common.saving') : t('select.deleteConfirm') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="folderMenuOpen" class="folder-menu-mask" @click.self="closeFolderMenu">
      <div
        class="folder-menu"
        :style="{ left: folderMenuX + 'px', top: folderMenuY + 'px' }"
      >
        <div class="folder-menu-title">{{ folderMenuTarget?.path }}</div>
        <button @click="openFromFolderMenu">
          <Icon name="folder" :size="15" class="mi" />
          <span>{{ t('folder.open') }}</span>
        </button>
        <button @click="startRenameFolder">
          <Icon name="edit" :size="15" class="mi" />
          <span>{{ t('folder.rename') }}</span>
        </button>
        <button class="danger" @click="deleteFromFolderMenu">
          <Icon name="trash" :size="15" class="mi" />
          <span>{{ t('folder.delete') }}</span>
        </button>
      </div>
    </div>

    <div v-if="renameOpen" class="modal-mask" @click.self="renameOpen = false">
      <div class="modal">
        <div class="modal-head">
          <div>
            <h3>{{ t('folder.renameTitle') }}</h3>
            <div class="sub mono">{{ renameTarget?.path }}</div>
          </div>
          <button class="close" :aria-label="t('common.close')" @click="renameOpen = false">
            <Icon name="close" :size="18" />
          </button>
        </div>
        <div class="field">
          <label>{{ t('folder.renameLabel') }}</label>
          <input v-model="renameName" class="input" :placeholder="t('folder.renameLabel')" />
        </div>
        <div v-if="renameMsg" class="alert error" style="margin-top: 12px">
          <Icon name="alert" :size="15" />
          <span>{{ renameMsg }}</span>
        </div>
        <div class="modal-foot">
          <button class="btn" @click="renameOpen = false">{{ t('common.cancel') }}</button>
          <button
            class="btn btn-primary"
            :disabled="renameBusy || !renameName.trim()"
            @click="confirmRenameFolder"
          >
            {{ renameBusy ? t('common.saving') : t('folder.renameConfirm') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="folderDeleteOpen" class="modal-mask" @click.self="folderDeleteOpen = false">
      <div class="modal">
        <div class="modal-head">
          <div>
            <h3>{{ t('folder.deleteTitle') }}</h3>
            <div class="sub">{{ t('folder.deleteWarning', { path: folderDeleteTarget?.path, n: folderDeleteTarget?.video_count ?? 0 }) }}</div>
          </div>
          <button class="close" :aria-label="t('common.close')" @click="folderDeleteOpen = false">
            <Icon name="close" :size="18" />
          </button>
        </div>
        <div v-if="folderActionMsg" class="alert error">
          <Icon name="alert" :size="15" />
          <span>{{ folderActionMsg }}</span>
        </div>
        <div class="modal-foot">
          <button class="btn" @click="folderDeleteOpen = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-danger" :disabled="folderActing" @click="confirmDeleteFolder">
            {{ folderActing ? t('common.saving') : t('folder.deleteConfirm') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="moveOpen" class="modal-mask" @click.self="moveOpen = false">
      <div class="modal">
        <div class="modal-head">
          <div>
            <h3>{{ t('select.moveTitle') }}</h3>
            <div class="sub">{{ t('select.moveHint', { n: selectedCount }) }}</div>
          </div>
          <button class="close" :aria-label="t('common.close')" @click="moveOpen = false">
            <Icon name="close" :size="18" />
          </button>
        </div>
        <div class="field">
          <label>{{ t('select.moveTarget') }}</label>
          <select v-model="moveTarget" class="input">
            <option value="">{{ t('select.moveRoot') }}</option>
            <option v-for="item in moveFolders" :key="item.path" :value="item.path">{{ item.path }}</option>
          </select>
        </div>
        <div v-if="actionMsg && !actionOk" class="alert error" style="margin-top: 12px">
          <Icon name="alert" :size="15" />
          <span>{{ actionMsg }}</span>
        </div>
        <div class="modal-foot">
          <button class="btn" @click="moveOpen = false">{{ t('common.cancel') }}</button>
          <button class="btn btn-primary" :disabled="acting" @click="confirmMove">
            {{ acting ? t('common.saving') : t('select.moveConfirm') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
