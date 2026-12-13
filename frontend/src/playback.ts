import { reactive } from 'vue'

export type PlayMode = 'local' | 'browser'

const STORAGE_KEY = 'videovault.playMode'

function readMode(): PlayMode {
  try {
    const value = localStorage.getItem(STORAGE_KEY)
    if (value === 'local' || value === 'browser') return value
  } catch {
    /* 隐私模式下忽略 */
  }
  return 'local'
}

export const playback = reactive({
  mode: readMode() as PlayMode,
})

export function setPlayMode(mode: PlayMode): void {
  playback.mode = mode
  try {
    localStorage.setItem(STORAGE_KEY, mode)
  } catch {
    /* 忽略存储失败 */
  }
}
