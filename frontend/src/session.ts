import { reactive } from 'vue'
import { api } from './api'

interface CheckResponse {
  is_login: boolean
  username?: string
  role?: string
}

export const session = reactive({
  username: '',
  role: '',
  ready: false,
})

let inflight: Promise<boolean> | null = null

export async function ensureSession(force = false): Promise<boolean> {
  if (session.ready && !force) return Boolean(session.username)
  if (inflight) return inflight

  inflight = (async () => {
    try {
      const res = await api<CheckResponse>('/api/auth/check')
      if (res.is_login) {
        session.username = res.username || ''
        session.role = res.role || 'member'
      } else {
        session.username = ''
        session.role = ''
      }
    } catch {
      session.username = ''
      session.role = ''
    } finally {
      session.ready = true
      inflight = null
    }
    return Boolean(session.username)
  })()

  return inflight
}

export async function login(username: string, password: string): Promise<void> {
  const res = await api<{ username: string; role: string }>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  })
  session.username = res.username
  session.role = res.role
  session.ready = true
}

export async function logout(): Promise<void> {
  try {
    await api('/api/auth/logout', { method: 'POST' })
  } finally {
    session.username = ''
    session.role = ''
  }
}

export function isAdmin(): boolean {
  return session.role === 'admin'
}
