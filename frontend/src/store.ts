import { reactive } from 'vue'
import { api, type Library, type Tag } from './api'

export type GridDensity = 'compact' | 'normal' | 'large'

function readDensity(): GridDensity {
  try {
    const v = localStorage.getItem('videovault.gridDensity')
    if (v === 'compact' || v === 'normal' || v === 'large') return v
  } catch {
    /* ignore */
  }
  return 'normal'
}

export const store = reactive({
  libraries: [] as Library[],
  tags: [] as Tag[],
  libraryId: 0,
  tab: 'folders' as 'folders' | 'tags',
  librariesLoaded: false,
  refreshKey: 0,
  addLibraryOpen: false,
  pendingScanLib: 0,
  gridDensity: readDensity() as GridDensity,
})

export function setGridDensity(density: GridDensity): void {
  store.gridDensity = density
  try {
    localStorage.setItem('videovault.gridDensity', density)
  } catch {
    /* ignore */
  }
}

export async function loadLibraries(force = false): Promise<void> {
  if (store.librariesLoaded && !force) return
  const list = await api<Library[]>('/api/libraries')
  store.libraries = list
  if (!store.libraryId && list.length > 0) {
    store.libraryId = list[0].id
  }
  if (store.libraryId && !list.some((l) => l.id === store.libraryId)) {
    store.libraryId = list.length > 0 ? list[0].id : 0
  }
  store.librariesLoaded = true
}

export async function loadTags(): Promise<void> {
  store.tags = await api<Tag[]>('/api/tags')
}
