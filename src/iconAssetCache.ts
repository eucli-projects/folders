import type { CategoryWorkspace } from './types'

const ICON_ASSET_PREFIX = 'icons/'
const ICON_BUNDLE_MAGIC = [0x46, 0x57, 0x49, 0x31] as const // "FWI1"
const DEFAULT_BUNDLE_CHUNK_SIZE = 64
const DEFAULT_MAX_CACHE_ENTRIES = 1000

const utf8Decoder = new TextDecoder('utf-8')

export type IconLoadPriority = 'high' | 'low'

export type DecodedIconAsset = {
  assetId: string
  mime: string
  bytes: Uint8Array
}

export type IconAssetCacheOptions = {
  fetchBundle(assetIds: string[]): Promise<ArrayBuffer>
  fallbackUrl(assetId: string): string
  createObjectUrl?(bytes: Uint8Array, mime: string): string
  revokeObjectUrl?(url: string): void
  decodeImage?(url: string): Promise<unknown>
  chunkSize?: number
  maxEntries?: number
}

export type IconAssetCache = {
  resolve(assetId: string): string | null
  warm(assetIds: readonly string[], priority?: IconLoadPriority): void
  clearFailures(): void
  version(): number
  subscribe(listener: () => void): () => void
  dispose(): void
}

type ReadyEntry = {
  url: string
  decoded: unknown
}

export function isIconAssetId(assetId: string): boolean {
  return assetId.startsWith(ICON_ASSET_PREFIX)
}

export function decodeIconAssetBundle(buffer: ArrayBuffer): DecodedIconAsset[] {
  const bytes = new Uint8Array(buffer)
  if (bytes.byteLength < 8) throw new Error('图标数据包头部不完整')
  for (let index = 0; index < ICON_BUNDLE_MAGIC.length; index += 1) {
    if (bytes[index] !== ICON_BUNDLE_MAGIC[index]) throw new Error('图标数据包格式不支持')
  }
  const view = new DataView(buffer)
  const count = view.getUint32(4, true)
  const entries: DecodedIconAsset[] = []
  let offset = 8
  for (let index = 0; index < count; index += 1) {
    if (offset + 2 > bytes.byteLength) throw new Error('图标数据包资产标识长度截断')
    const idLen = view.getUint16(offset, true)
    offset += 2
    if (offset + idLen > bytes.byteLength) throw new Error('图标数据包资产标识内容截断')
    const assetId = utf8Decoder.decode(bytes.subarray(offset, offset + idLen))
    offset += idLen

    if (offset + 2 > bytes.byteLength) throw new Error('图标数据包类型长度截断')
    const mimeLen = view.getUint16(offset, true)
    offset += 2
    if (offset + mimeLen > bytes.byteLength) throw new Error('图标数据包类型内容截断')
    const mime = utf8Decoder.decode(bytes.subarray(offset, offset + mimeLen))
    offset += mimeLen

    if (offset + 4 > bytes.byteLength) throw new Error('图标数据包内容长度截断')
    const dataLen = view.getUint32(offset, true)
    offset += 4
    if (offset + dataLen > bytes.byteLength) throw new Error('图标数据包内容截断')
    const payload = bytes.subarray(offset, offset + dataLen)
    offset += dataLen

    entries.push({ assetId, mime, bytes: payload })
  }
  return entries
}

export function collectWorkspaceIconAssetIds(
  workspace: Pick<CategoryWorkspace, 'items'>,
  activeGroupId: string,
): { priority: string[]; background: string[] } {
  const priority: string[] = []
  const background: string[] = []
  const prioritySeen = new Set<string>()
  const backgroundSeen = new Set<string>()

  for (const item of workspace.items) {
    if (item.icon?.kind !== 'image') continue
    const assetId = item.icon.assetId.trim()
    if (!isIconAssetId(assetId)) continue
    if (item.groupId === activeGroupId) {
      if (!prioritySeen.has(assetId)) {
        prioritySeen.add(assetId)
        priority.push(assetId)
      }
      continue
    }
    if (!prioritySeen.has(assetId) && !backgroundSeen.has(assetId)) {
      backgroundSeen.add(assetId)
      background.push(assetId)
    }
  }

  return {
    priority,
    background: background.filter(assetId => !prioritySeen.has(assetId)),
  }
}

function defaultCreateObjectUrl(bytes: Uint8Array, mime: string): string {
  const copy = new Uint8Array(bytes.byteLength)
  copy.set(bytes)
  return URL.createObjectURL(new Blob([copy], { type: mime || 'application/octet-stream' }))
}

function defaultRevokeObjectUrl(url: string): void {
  try {
    URL.revokeObjectURL(url)
  } catch {
    // 浏览器已回收或测试桩不支持 revokeObjectURL 时安全忽略。
    return
  }
}

async function defaultDecodeImage(url: string): Promise<HTMLImageElement | null> {
  if (typeof Image === 'undefined') return null
  const image = new Image()
  image.decoding = 'async'
  image.src = url
  try {
    await image.decode()
  } catch {
    // 解码失败时仍返回 Image 实例，交由浏览器默认渲染流程继续处理或降级。
    return image
  }
  return image
}

export function createIconAssetCache(options: IconAssetCacheOptions): IconAssetCache {
  const createObjectUrl = options.createObjectUrl ?? defaultCreateObjectUrl
  const revokeObjectUrl = options.revokeObjectUrl ?? defaultRevokeObjectUrl
  const decodeImage = options.decodeImage ?? defaultDecodeImage
  const chunkSize = Math.max(1, options.chunkSize ?? DEFAULT_BUNDLE_CHUNK_SIZE)
  const maxEntries = Math.max(1, options.maxEntries ?? DEFAULT_MAX_CACHE_ENTRIES)

  const ready = new Map<string, ReadyEntry>()
  const fallback = new Set<string>()
  const inFlight = new Set<string>()
  const highQueue: string[] = []
  const highQueued = new Set<string>()
  const lowQueue: string[] = []
  const lowQueued = new Set<string>()
  const listeners = new Set<() => void>()

  let currentVersion = 0
  let pumping = false
  let flushScheduled = false
  let disposed = false

  const notify = () => {
    if (disposed) return
    currentVersion += 1
    listeners.forEach(listener => listener())
  }

  const removeFromLowQueue = (assetId: string) => {
    if (!lowQueued.delete(assetId)) return
    const index = lowQueue.indexOf(assetId)
    if (index >= 0) lowQueue.splice(index, 1)
  }

  const enqueueOne = (rawId: string, priority: IconLoadPriority) => {
    const assetId = rawId.trim()
    if (!assetId || !isIconAssetId(assetId) || disposed) return
    if (ready.has(assetId) || fallback.has(assetId) || inFlight.has(assetId)) return
    if (priority === 'high') {
      if (highQueued.has(assetId)) return
      removeFromLowQueue(assetId)
      highQueued.add(assetId)
      highQueue.push(assetId)
      return
    }
    if (highQueued.has(assetId) || lowQueued.has(assetId)) return
    lowQueued.add(assetId)
    lowQueue.push(assetId)
  }

  const takeNextBatch = (): string[] => {
    const batch: string[] = []
    const takeFrom = (queue: string[], queued: Set<string>) => {
      while (batch.length < chunkSize && queue.length > 0) {
        const nextId = queue.shift()!
        queued.delete(nextId)
        if (ready.has(nextId) || fallback.has(nextId) || inFlight.has(nextId)) continue
        inFlight.add(nextId)
        batch.push(nextId)
      }
    }
    takeFrom(highQueue, highQueued)
    if (batch.length === 0) takeFrom(lowQueue, lowQueued)
    return batch
  }

  const setReadyEntry = (assetId: string, entry: ReadyEntry) => {
    const previous = ready.get(assetId)
    if (previous) {
      revokeObjectUrl(entry.url)
      return
    }
    ready.set(assetId, entry)
    while (ready.size > maxEntries) {
      const oldest = ready.keys().next()
      if (oldest.done) break
      const oldestEntry = ready.get(oldest.value)
      ready.delete(oldest.value)
      if (oldestEntry) revokeObjectUrl(oldestEntry.url)
    }
  }

  const processBatch = async (batch: string[]) => {
    const createdUrls: string[] = []
    try {
      const buffer = await options.fetchBundle(batch)
      if (disposed) return
      const entries = decodeIconAssetBundle(buffer)
      const prepared = await Promise.all(
        entries.map(async entry => {
          const url = createObjectUrl(entry.bytes, entry.mime)
          createdUrls.push(url)
          const decoded = await decodeImage(url)
          return { assetId: entry.assetId, url, decoded }
        }),
      )
      if (disposed) {
        createdUrls.forEach(revokeObjectUrl)
        return
      }
      const received = new Set<string>()
      let changed = false
      for (const item of prepared) {
        received.add(item.assetId)
        fallback.delete(item.assetId)
        setReadyEntry(item.assetId, { url: item.url, decoded: item.decoded })
        changed = true
      }
      for (const assetId of batch) {
        if (!received.has(assetId) && !ready.has(assetId)) {
          fallback.add(assetId)
          changed = true
        }
      }
      if (changed) notify()
    } catch {
      createdUrls.forEach(revokeObjectUrl)
      if (disposed) return
      let changed = false
      for (const assetId of batch) {
        if (!ready.has(assetId) && !fallback.has(assetId)) {
          fallback.add(assetId)
          changed = true
        }
      }
      if (changed) notify()
    } finally {
      batch.forEach(assetId => inFlight.delete(assetId))
    }
  }

  const pump = async () => {
    if (pumping || disposed) return
    pumping = true
    try {
      while (!disposed) {
        const batch = takeNextBatch()
        if (batch.length === 0) break
        await processBatch(batch)
      }
    } finally {
      pumping = false
      if (!disposed && (highQueue.length > 0 || lowQueue.length > 0)) {
        scheduleFlush()
      }
    }
  }

  const scheduleFlush = () => {
    if (disposed || flushScheduled || pumping) return
    flushScheduled = true
    void Promise.resolve().then(() => {
      flushScheduled = false
      void pump()
    })
  }

  return {
    resolve(assetId: string): string | null {
      const normalized = assetId.trim()
      if (!normalized) return null
      if (!isIconAssetId(normalized)) return options.fallbackUrl(normalized)
      if (disposed) return options.fallbackUrl(normalized)
      const hit = ready.get(normalized)
      if (hit) {
        if (ready.size > 1) {
          ready.delete(normalized)
          ready.set(normalized, hit)
        }
        return hit.url
      }
      if (fallback.has(normalized)) return options.fallbackUrl(normalized)
      enqueueOne(normalized, 'high')
      scheduleFlush()
      return null
    },

    warm(assetIds: readonly string[], priority: IconLoadPriority = 'low'): void {
      if (disposed || !assetIds.length) return
      for (const assetId of assetIds) enqueueOne(assetId, priority)
      if (highQueue.length > 0 || lowQueue.length > 0) scheduleFlush()
    },

    clearFailures(): void {
      if (disposed || fallback.size === 0) return
      fallback.clear()
      notify()
    },

    version(): number {
      return currentVersion
    },

    subscribe(listener: () => void): () => void {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },

    dispose(): void {
      if (disposed) return
      disposed = true
      ready.forEach(entry => revokeObjectUrl(entry.url))
      ready.clear()
      fallback.clear()
      inFlight.clear()
      highQueue.length = 0
      highQueued.clear()
      lowQueue.length = 0
      lowQueued.clear()
      listeners.clear()
    },
  }
}
