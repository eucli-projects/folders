import { invoke } from '@tauri-apps/api/core'
import { getCurrentWindow } from '@tauri-apps/api/window'
import { createIconAssetCache, type IconAssetCache, type IconLoadPriority } from './iconAssetCache'
import type { BackendEndpoint, DirectClient, PendingRequest, RequestOptions } from './types'

const OPEN_TIMEOUT_MS = 15_000
const REQUEST_TIMEOUT_MS = 30_000
const RECONNECT_DELAY_MS = 300
const RESUME_GAP_MS = 45_000
const RESUME_CHECK_INTERVAL_MS = 10_000
const DEV_ENDPOINT_PATH = '/__folders_dev_endpoint'

export type FoldersDevEndpoint = {
  url: string
  token: string
  dataDir: string
}

type TauriAppWindow = ReturnType<typeof getCurrentWindow>

// 浏览器开发期桥接：仅 Vite dev 且非 Tauri 运行时启用；正式构建与 Tauri 路径不受影响。
function devBuildEnabled(): boolean {
  return (import.meta as ImportMeta & { readonly env: { readonly DEV: boolean } }).env.DEV
}

export function isTauriRuntime(): boolean {
  if (typeof window === 'undefined') return false
  const internals = (window as Window & { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__
  return typeof internals === 'object' && internals !== null
}

export function getTauriWindowSafe(): TauriAppWindow | null {
  return isTauriRuntime() ? getCurrentWindow() : null
}

export async function readFoldersDevEndpoint(): Promise<FoldersDevEndpoint> {
  const response = await fetch(DEV_ENDPOINT_PATH, { cache: 'no-store' })
  if (!response.ok) throw new Error(`开发桥接端点不可用：HTTP ${response.status}`)
  const payload = await response.json() as Partial<FoldersDevEndpoint>
  if (!payload || typeof payload.url !== 'string' || !payload.url.startsWith('ws://127.0.0.1:')) {
    throw new Error('开发桥接端点返回的 url 不合法')
  }
  if (typeof payload.token !== 'string' || !payload.token) throw new Error('开发桥接端点返回的 token 缺失')
  if (typeof payload.dataDir !== 'string' || !payload.dataDir) throw new Error('开发桥接端点返回的 dataDir 缺失')
  return { url: payload.url, token: payload.token, dataDir: payload.dataDir }
}

function abortError(): Error {
  return new Error('后台请求已取消')
}

function endpointUrlWithToken(endpoint: BackendEndpoint): string {
  if (endpoint.mode !== 'direct') throw new Error('后台 endpoint mode 必须是 direct')
  if (endpoint.transport !== 'local-websocket') throw new Error('后台 endpoint transport 必须是 local-websocket')
  if (endpoint.protocolVersion !== 1) throw new Error('后台 endpoint protocolVersion 必须是 1')
  if (!endpoint.url.startsWith('ws://127.0.0.1:')) throw new Error('后台 endpoint 必须绑定 127.0.0.1')
  if (!endpoint.token) throw new Error('后台 endpoint token 缺失')
  return `${endpoint.url}${endpoint.url.includes('?') ? '&' : '?'}token=${encodeURIComponent(endpoint.token)}`
}

function assetUrlWithToken(endpoint: BackendEndpoint, assetId: string): string {
  const base = new URL(endpoint.url.replace(/^ws:/, 'http:'))
  base.pathname = `/assets/${assetId.split('/').map(encodeURIComponent).join('/')}`
  base.searchParams.set('token', endpoint.token)
  return base.toString()
}

function assetBundleUrlWithToken(endpoint: BackendEndpoint): string {
  const base = new URL(endpoint.url.replace(/^ws:/, 'http:'))
  base.pathname = '/assets/bundle'
  base.searchParams.set('token', endpoint.token)
  return base.toString()
}

function waitForOpen(ws: WebSocket) {
  return new Promise<void>((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('后台连接超时')), OPEN_TIMEOUT_MS)
    ws.addEventListener('open', () => { clearTimeout(timer); resolve() }, { once: true })
    ws.addEventListener('error', () => { clearTimeout(timer); reject(new Error('后台连接失败')) }, { once: true })
  })
}

function installResumeTriggers(onResume: () => void) {
  let lastTick = Date.now()
  const checkResume = () => {
    const now = Date.now()
    if (now - lastTick > RESUME_GAP_MS) onResume()
    lastTick = now
  }
  const timer = window.setInterval(checkResume, RESUME_CHECK_INTERVAL_MS)
  const onVisible = () => { if (document.visibilityState === 'visible') checkResume() }
  const onFocus = () => checkResume()
  const onOnline = () => onResume()
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('focus', onFocus)
  window.addEventListener('online', onOnline)
  return () => {
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', onVisible)
    window.removeEventListener('focus', onFocus)
    window.removeEventListener('online', onOnline)
  }
}

class FoldersDirectClient implements DirectClient {
  private endpoint: BackendEndpoint | null = null
  private ws: WebSocket | null = null
  private connectPromise: Promise<void> | null = null
  private reconnectTimer: number | null = null
  private seq = 0
  private closed = false
  private readonly pending = new Map<string, PendingRequest>()
  private revision = 0
  private readonly changeListeners = new Set<() => void>()
  private readonly cleanupResumeTriggers: () => void
  private readonly iconCache: IconAssetCache

  constructor() {
    this.cleanupResumeTriggers = installResumeTriggers(() => this.scheduleReconnect(true))
    this.iconCache = createIconAssetCache({
      fetchBundle: assetIds => this.fetchIconBundle(assetIds),
      fallbackUrl: assetId => this.assetUrl(assetId),
    })
  }

  collectionsRevision = () => this.revision

  onCollectionsChanged = (listener: () => void) => {
    this.changeListeners.add(listener)
    return () => { this.changeListeners.delete(listener) }
  }

  iconCacheVersion = () => this.iconCache.version()

  onIconCacheChanged = (listener: () => void) => this.iconCache.subscribe(listener)

  private notifyChanges() {
    this.revision++
    this.changeListeners.forEach(listener => listener())
  }

  open = async (): Promise<void> => {
    await this.ensureConnected()
  }

  request = async <T,>(method: string, params?: unknown, options?: RequestOptions): Promise<T> => {
    if (options?.signal?.aborted) throw abortError()
    await this.ensureConnected()
    const ws = this.ws
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      this.markDisconnected(ws, new Error('后台连接已关闭'))
      await this.ensureConnected()
    }

    const active = this.ws
    if (!active || active.readyState !== WebSocket.OPEN) throw new Error('后台未连接')
    const id = `folders-${Date.now()}-${++this.seq}`
    return new Promise<T>((resolve, reject) => {
      let timer: number | null = null
      const clearTimer = () => { if (timer) window.clearTimeout(timer) }
      const resetTimer = () => {
        clearTimer()
        timer = window.setTimeout(() => {
          const entry = this.pending.get(id)
          if (!entry) return
          this.pending.delete(id)
          entry.dispose()
          entry.cancelBackend()
          reject(new Error('后台请求超时'))
        }, REQUEST_TIMEOUT_MS)
      }
      resetTimer()
      const cancelBackend = () => {
        if (active.readyState === WebSocket.OPEN) {
          try {
            active.send(JSON.stringify({ id, type: 'cancel' }))
          } catch {
            // 连接在发送取消帧瞬间关闭时无需重试。
            return
          }
        }
      }
      const rejectAbort = () => {
        const entry = this.pending.get(id)
        this.pending.delete(id)
        entry?.dispose()
        cancelBackend()
        reject(abortError())
      }
      options?.signal?.addEventListener('abort', rejectAbort, { once: true })
      const dispose = () => {
        clearTimer()
        options?.signal?.removeEventListener('abort', rejectAbort)
      }
      if (options?.signal?.aborted) {
        dispose()
        reject(abortError())
        return
      }
      this.pending.set(id, { resolve: resolve as (value: unknown) => void, reject, cancelBackend, dispose, onProgress: options?.onProgress, resetTimer })
      try {
        active.send(JSON.stringify({ id, type: 'request', method, params: params ?? {} }))
      } catch {
        this.pending.delete(id)
        dispose()
        this.markDisconnected(active, new Error('后台连接已关闭'))
        reject(new Error('后台连接已关闭'))
      }
    })
  }

  assetUrl = (assetId: string): string => {
    if (!this.endpoint) throw new Error('后台 endpoint 尚未就绪')
    return assetUrlWithToken(this.endpoint, assetId)
  }

  iconAssetUrl = (assetId: string): string | null => this.iconCache.resolve(assetId)

  warmIcons = (assetIds: readonly string[], priority: IconLoadPriority = 'low'): void => {
    this.iconCache.warm(assetIds, priority)
  }

  private async fetchIconBundle(assetIds: string[]): Promise<ArrayBuffer> {
    if (!this.endpoint) throw new Error('后台 endpoint 尚未就绪')
    const response = await fetch(assetBundleUrlWithToken(this.endpoint), {
      method: 'POST',
      headers: { 'Content-Type': 'text/plain;charset=UTF-8' },
      body: JSON.stringify({ assetIds }),
      cache: 'no-store',
    })
    if (!response.ok) throw new Error(`批量加载图标失败：HTTP ${response.status}`)
    return response.arrayBuffer()
  }

  close = () => {
    this.closed = true
    if (this.reconnectTimer) window.clearTimeout(this.reconnectTimer)
    this.changeListeners.clear()
    this.cleanupResumeTriggers()
    this.iconCache.dispose()
    this.rejectPending(new Error('后台连接已关闭'))
    const ws = this.ws
    this.ws = null
    if (ws && ws.readyState !== WebSocket.CLOSED) ws.close()
  }

  private async ensureConnected(): Promise<void> {
    if (this.closed) throw new Error('后台连接已关闭')
    if (this.ws?.readyState === WebSocket.OPEN) return
    if (this.connectPromise) return this.connectPromise
    this.connectPromise = this.connect()
    try { await this.connectPromise } finally { this.connectPromise = null }
  }

  private async resolveEndpoint(): Promise<BackendEndpoint> {
    if (devBuildEnabled() && !isTauriRuntime()) {
      const devEndpoint = await readFoldersDevEndpoint()
      return {
        mode: 'direct',
        transport: 'local-websocket',
        url: devEndpoint.url,
        token: devEndpoint.token,
        protocolVersion: 1,
      }
    }
    return invoke<BackendEndpoint>('backend_endpoint')
  }

  private async connect(): Promise<void> {
    const endpoint = await this.resolveEndpoint()
    const ws = new WebSocket(endpointUrlWithToken(endpoint))
    this.ws = ws
    this.endpoint = endpoint
    ws.addEventListener('message', event => this.handleMessage(event))
    ws.addEventListener('close', () => this.markDisconnected(ws, new Error('后台连接已关闭')))
    ws.addEventListener('error', () => this.markDisconnected(ws, new Error('后台连接异常')))
    try {
      await waitForOpen(ws)
    } catch (error) {
      if (this.ws === ws) this.ws = null
      if (ws.readyState !== WebSocket.CLOSED) ws.close()
      throw error
    }
    if (this.closed || this.ws !== ws) {
      ws.close()
      throw new Error('后台连接已关闭')
    }
  }

  private handleMessage(event: MessageEvent) {
    let frame: any = null
    try { frame = JSON.parse(String(event.data)) } catch { return }
    if (!frame || this.ws !== event.target) return
    if (frame.type === 'event' && frame.event === 'collections.changed') { this.notifyChanges(); return }
    const id = String(frame.id || '')
    const entry = this.pending.get(id)
    if (!entry) return
    if (frame.type === 'progress') {
      entry.resetTimer()
      try {
        entry.onProgress?.(String(frame.event || ''), frame.payload)
      } catch (error) {
        this.pending.delete(id)
        entry.dispose()
        entry.cancelBackend()
        entry.reject(error instanceof Error ? error : new Error(String(error || '后台进度处理失败')))
      }
      return
    }
    if (frame.type !== 'response') return
    this.pending.delete(id)
    entry.dispose()
    if (frame.ok) entry.resolve(frame.result)
    else entry.reject(new Error(String(frame.error?.message || '后台请求失败')))
  }

  private markDisconnected(ws: WebSocket | null, error: Error) {
    if (ws && this.ws !== ws) return
    this.ws = null
    this.rejectPending(error)
    if (ws && ws.readyState !== WebSocket.CLOSED) ws.close()
    if (!this.closed) this.scheduleReconnect(false)
  }

  private scheduleReconnect(force: boolean) {
    if (this.closed || this.reconnectTimer) return
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = null
      void this.reconnect(force).catch(() => {})
    }, RECONNECT_DELAY_MS)
  }

  private async reconnect(force: boolean) {
    if (this.closed) return
    if (force && this.ws) {
      const ws = this.ws
      this.ws = null
      this.rejectPending(new Error('后台连接刷新中'))
      if (ws.readyState !== WebSocket.CLOSED) ws.close()
    }
    await this.ensureConnected()
    this.iconCache.clearFailures()
    this.notifyChanges()
  }

  private rejectPending(error: Error) {
    for (const entry of this.pending.values()) {
      entry.dispose()
      entry.reject(error)
    }
    this.pending.clear()
  }
}

export async function createDirectClient(): Promise<DirectClient> {
  const client = new FoldersDirectClient()
  try {
    await client.open()
    return client
  } catch (error) {
    client.close()
    throw error
  }
}
