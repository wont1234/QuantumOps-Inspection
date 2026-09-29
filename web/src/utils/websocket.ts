/**
 * WebSocket 连接地址构造工具
 * 自动适配生产环境（复用当前 host/nginx 代理）与开发环境（直接连接后端端口，规避 Vite 代理 WebSocket 异常）
 * 并自动附加当前登录用户的认证 Token。
 */

export function getWebSocketUrl(
  path: string,
  queryParams: Record<string, string | number | boolean | undefined | null> = {}
): string {
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'

  // 判断是否为前端开发环境（运行在 Vite 5173 等开发端口）
  const isDev = import.meta.env.DEV || window.location.port === '5173'
  let host = window.location.host

  if (isDev) {
    // 开发环境直连后端 9876 端口，避免经过 Vite 代理时升级握手丢失
    host = `${window.location.hostname}:9876`
  }

  // 获取用户认证 Token
  let token = localStorage.getItem('token') || ''
  if (token.startsWith('Bearer ')) {
    token = token.slice(7).trim()
  }

  const searchParams = new URLSearchParams()
  if (token) {
    searchParams.set('token', token)
  }

  for (const [key, val] of Object.entries(queryParams)) {
    if (val !== undefined && val !== null && val !== '') {
      searchParams.set(key, String(val))
    }
  }

  const cleanPath = path.startsWith('/') ? path : `/${path}`
  const queryString = searchParams.toString()

  return `${protocol}//${host}${cleanPath}${queryString ? `?${queryString}` : ''}`
}
