const SERVER_ALIAS = (import.meta.env.VITE_LAUNCHER_ALIAS as string) || 'srv1'

export function buildLaunchUri(ticket: string): string {
  return `companyvideo://play?s=${SERVER_ALIAS}&t=${encodeURIComponent(ticket)}`
}

/**
 * 尝试拉起本机启动器。
 * 若浏览器把页面切到后台（启动器接管的典型表现）视为成功；
 * 1.8 秒内页面仍在前台则视为失败（通常是没有安装启动器）。
 */
export function launchProtocol(uri: string): Promise<boolean> {
  return new Promise((resolve) => {
    let settled = false
    let timer = 0

    const finish = (ok: boolean) => {
      if (settled) return
      settled = true
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener('blur', onBlur)
      resolve(ok)
    }

    const onVisibility = () => {
      if (document.hidden) finish(true)
    }
    const onBlur = () => {
      window.setTimeout(() => {
        if (document.hidden) finish(true)
      }, 300)
    }

    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener('blur', onBlur, { once: true })

    timer = window.setTimeout(() => finish(document.hidden), 1800)

    try {
      window.location.href = uri
    } catch {
      finish(false)
    }
  })
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && document.hasFocus()) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    /* 继续走兼容方案 */
  }
  try {
    const area = document.createElement('textarea')
    area.value = text
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(area)
    return ok
  } catch {
    return false
  }
}
