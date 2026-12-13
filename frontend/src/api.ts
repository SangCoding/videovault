export interface Library {
  id: number
  name: string
  path?: string
}

export interface FolderEntry {
  name: string
  path: string
  has_children: boolean
  video_count?: number
}

export interface Breadcrumb {
  name: string
  path: string
}

export interface FolderResponse {
  library: { id: number; name: string }
  path: string
  parent: string
  breadcrumbs: Breadcrumb[]
  folders: FolderEntry[]
  exists: boolean
}

export interface Tag {
  id: number
  name: string
  sort_order?: number
  video_count?: number
}

export interface Video {
  id: number
  library_id: number
  filename: string
  relative_path: string
  size: number
  mtime: number
  duration: number
  width: number
  height: number
  codec: string
  status: string
  status_detail?: string
  thumb_status: 'pending' | 'ok' | 'failed' | 'skipped'
  created_at: string
  tags: Tag[] | null
}

export interface VideoList {
  list: Video[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

export interface ScanStatus {
  state: 'idle' | 'pending' | 'running' | 'done' | 'failed'
  library_id: number
  job_id?: number
  running?: boolean
  total?: number
  added?: number
  updated?: number
  skipped?: number
  failed?: number
  detail?: string
  started_at?: string
  finished_at?: string
}

export interface Health {
  status: string
  db: boolean
  ffmpeg: boolean
  ffprobe: boolean
  version: string
}

export interface PlayTicket {
  ticket: string
  expires_in: number
  video_id: number
}

export interface ExchangeResult {
  stream_url: string
  expires_in: number
  filename: string
  video_id: number
}

export class ApiError extends Error {
  status: number
  code?: string

  constructor(message: string, status: number, code?: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  const res = await fetch(path, {
    credentials: 'include',
    ...init,
    headers,
  })

  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }

  if (!res.ok) {
    const body = (data ?? {}) as { error?: string; code?: string }
    throw new ApiError(body.error || `请求失败（${res.status}）`, res.status, body.code)
  }
  return data as T
}

export function formatDuration(seconds: number): string {
  if (!seconds || seconds <= 0) return '--:--'
  const total = Math.round(seconds)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const mm = h > 0 ? String(m).padStart(2, '0') : String(m)
  const ss = String(s).padStart(2, '0')
  return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`
}

export function formatSize(bytes: number): string {
  if (!bytes) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let idx = 0
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024
    idx++
  }
  return `${value >= 10 || idx === 0 ? Math.round(value) : value.toFixed(1)} ${units[idx]}`
}

export function fileExt(name: string): string {
  const i = name.lastIndexOf('.')
  return i >= 0 ? name.slice(i + 1).toUpperCase() : 'VIDEO'
}

export function formatDate(iso?: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
