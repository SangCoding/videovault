<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { isAdmin, logout, session } from './session'
import { loadLibraries, loadTags, store } from './store'
import { i18n, setLocale, t } from './i18n'
import type { Library } from './api'
import TagManager from './components/TagManager.vue'
import AddLibraryDialog from './components/AddLibraryDialog.vue'
import Icon from './components/Icon.vue'
import BrandMark from './components/BrandMark.vue'

const route = useRoute()
const router = useRouter()

const drawer = ref(false)
const keyword = ref(typeof route.query.q === 'string' ? route.query.q : '')
const storedField = localStorage.getItem('videovault.searchField')
const searchField = ref<'folder' | 'name' | 'tag' | 'all'>(
  storedField === 'folder' || storedField === 'name' || storedField === 'tag' || storedField === 'all'
    ? storedField
    : 'folder',
)
const tagManagerOpen = ref(false)

const isLogin = computed(() => route.name === 'login')
const activeTagId = computed(() => Number(route.query.tag) || 0)
const activeTab = computed<'folders' | 'tags'>(() => (route.name === 'tags' ? 'tags' : 'folders'))

watch(
  () => route.query.q,
  (q) => {
    keyword.value = typeof q === 'string' ? q : ''
  },
)

watch(
  () => route.query.lib,
  (lib) => {
    const id = Number(lib)
    if (id && id !== store.libraryId) store.libraryId = id
  },
)

function selectRoot(id: number) {
  store.libraryId = id
  drawer.value = false
  void router.push({ path: '/', query: { lib: id } })
}

function goTag(id: number) {
  drawer.value = false
  void router.push({ path: '/tags', query: { lib: store.libraryId || undefined, tag: id } })
}

function submitSearch() {
  const q = keyword.value.trim()
  const query: Record<string, string> = {}
  if (q) query.q = q
  query.field = searchField.value
  try {
    localStorage.setItem('videovault.searchField', searchField.value)
  } catch {
    /* ignore */
  }
  void router.push({ path: '/', query })
}

function switchLibrary(id: number) {
  store.libraryId = id
  void router.push({ path: route.path, query: { ...route.query, lib: id } })
}

function switchTab(tab: 'folders' | 'tags') {
  drawer.value = false
  if (tab === 'folders') {
    void router.push({ path: '/', query: { lib: store.libraryId || undefined } })
  } else {
    void router.push({ path: '/tags', query: { lib: store.libraryId || undefined } })
  }
}

function toggleLocale() {
  setLocale(i18n.locale === 'zh' ? 'en' : 'zh')
}

async function onLogout() {
  await logout()
  void router.push('/login')
}

async function onTagsChanged() {
  await loadTags()
  store.refreshKey++
}

async function onLibraryAdded(library: Library) {
  store.addLibraryOpen = false
  await loadLibraries(true)
  store.libraryId = library.id
  store.pendingScanLib = library.id
  await loadTags()
  drawer.value = false
  await router.push({ path: '/', query: { lib: library.id } })
}

watch(
  () => session.username,
  async (name) => {
    if (!name) return
    try {
      await loadLibraries()
      await loadTags()
    } catch {
      /* 由页面级错误提示处理 */
    }
  },
  { immediate: true },
)
</script>

<template>
  <div v-if="isLogin" class="auth-shell">
    <router-view />
  </div>

  <div v-else class="app">
    <header class="topbar">
      <button class="icon-btn" :aria-label="t('nav.folders')" @click="drawer = true">
        <Icon name="menu" :size="18" />
      </button>

      <div class="brand">
        <BrandMark class="mark" :size="32" />
        <span>
          <b>影仓</b>
          <small>VIDEO VAULT</small>
        </span>
      </div>

      <select
        v-model="searchField"
        class="search-field"
        :title="t('nav.search')"
        @change="submitSearch"
      >
        <option value="folder">{{ t('search.folder') }}</option>
        <option value="name">{{ t('search.name') }}</option>
        <option value="tag">{{ t('search.tag') }}</option>
        <option value="all">{{ t('search.all') }}</option>
      </select>

      <div class="search">
        <Icon name="search" :size="15" />
        <input
          v-model="keyword"
          :placeholder="t('nav.search')"
          enterkeyhint="search"
          @keyup.enter="submitSearch"
        />
      </div>

      <div class="topbar-right">
        <button class="btn btn-ghost btn-sm" @click="onLogout">
          <Icon name="logout" :size="15" />
          <span class="logout-text">{{ t('nav.logout') }}</span>
        </button>
      </div>
    </header>

    <div class="body">
      <aside class="sidebar" :class="{ open: drawer }">
        <div class="sidebar-scroll">
          <div class="side-head">
            <span class="side-title">{{ t('settings.library') }}</span>
            <button
              v-if="isAdmin()"
              class="icon-mini"
              :title="t('addLib.title')"
              :aria-label="t('addLib.title')"
              @click="store.addLibraryOpen = true"
            >
              +
            </button>
          </div>
          <div v-if="store.libraries.length === 0" class="tree-empty">{{ t('browse.noLibraryTitle') }}</div>

          <div class="tabs">
            <button :class="{ active: activeTab === 'folders' }" @click="switchTab('folders')">
              {{ t('nav.folders') }}
            </button>
            <button :class="{ active: activeTab === 'tags' }" @click="switchTab('tags')">
              {{ t('nav.tags') }}
            </button>
          </div>

          <template v-if="activeTab === 'folders'">
            <div class="root-list">
              <button
                v-for="lib in store.libraries"
                :key="lib.id"
                class="root-item"
                :class="{ active: lib.id === store.libraryId }"
                @click="selectRoot(lib.id)"
              >
                <Icon name="folder" :size="16" />
                <span class="root-name">{{ lib.name }}</span>
              </button>
            </div>
          </template>

          <template v-else>
            <div class="tag-list">
              <button
                v-for="tag in store.tags"
                :key="tag.id"
                class="tag-item"
                :class="{ active: activeTagId === tag.id }"
                @click="goTag(tag.id)"
              >
                <span class="hash">#</span>
                <span class="label" style="overflow: hidden; text-overflow: ellipsis">{{ tag.name }}</span>
                <span class="count">{{ tag.video_count ?? 0 }}</span>
              </button>
              <div v-if="store.tags.length === 0" class="tree-empty">{{ t('tags.empty') }}</div>
            </div>
            <button class="btn btn-ghost btn-sm" style="margin: 8px 6px 0" @click="tagManagerOpen = true">
              <Icon name="settings" :size="14" />
              {{ t('tags.manage') }}
            </button>
          </template>
        </div>

        <div class="sidebar-footer">
          <button
            v-if="isAdmin()"
            class="btn btn-soft btn-sm"
            style="width: 100%; justify-content: flex-start; margin-bottom: 6px"
            @click="store.addLibraryOpen = true"
          >
            <Icon name="plus" :size="15" />
            {{ t('browse.addRoot') }}
          </button>
          <button
            class="btn btn-ghost btn-sm"
            style="width: 100%; justify-content: flex-start"
            @click="toggleLocale(); drawer = false"
          >
            <span class="mono" style="font-size: 12px">文</span>
            {{ i18n.locale === 'zh' ? 'English' : '中文' }}
          </button>
          <router-link
            to="/settings"
            class="btn btn-ghost btn-sm"
            style="width: 100%; justify-content: flex-start"
            @click="drawer = false"
          >
            <Icon name="settings" :size="15" />
            {{ t('nav.settings') }}
          </router-link>
        </div>
      </aside>

      <main class="main">
        <router-view />
      </main>
    </div>

    <div v-if="drawer" class="overlay" @click="drawer = false" />

    <TagManager v-if="tagManagerOpen" @close="tagManagerOpen = false" @changed="onTagsChanged" />
    <AddLibraryDialog v-if="store.addLibraryOpen" @close="store.addLibraryOpen = false" @added="onLibraryAdded" />
  </div>
</template>
