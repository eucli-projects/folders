import { describe, expect, it } from 'vitest'
import {
  collectWorkspaceIconAssetIds,
  createIconAssetCache,
  decodeIconAssetBundle,
} from './iconAssetCache'
import type { CategoryWorkspace } from './types'

function encodeBundle(entries: Array<{ assetId: string; mime: string; bytes: Uint8Array }>): ArrayBuffer {
  const encoder = new TextEncoder()
  const encodedEntries = entries.map(entry => ({
    id: encoder.encode(entry.assetId),
    mime: encoder.encode(entry.mime),
    bytes: entry.bytes,
  }))
  const totalBytes = encodedEntries.reduce(
    (sum, entry) => sum + 2 + entry.id.byteLength + 2 + entry.mime.byteLength + 4 + entry.bytes.byteLength,
    8,
  )
  const buffer = new ArrayBuffer(totalBytes)
  const out = new Uint8Array(buffer)
  const view = new DataView(buffer)
  out.set([0x46, 0x57, 0x49, 0x31], 0)
  view.setUint32(4, encodedEntries.length, true)
  let offset = 8
  for (const entry of encodedEntries) {
    view.setUint16(offset, entry.id.byteLength, true)
    offset += 2
    out.set(entry.id, offset)
    offset += entry.id.byteLength
    view.setUint16(offset, entry.mime.byteLength, true)
    offset += 2
    out.set(entry.mime, offset)
    offset += entry.mime.byteLength
    view.setUint32(offset, entry.bytes.byteLength, true)
    offset += 4
    out.set(entry.bytes, offset)
    offset += entry.bytes.byteLength
  }
  return buffer
}

async function flushMicrotasks(rounds = 32): Promise<void> {
  for (let i = 0; i < rounds; i += 1) {
    await Promise.resolve()
  }
}

describe('iconAssetCache', () => {
  it('decodes FWI1 binary icon bundles and rejects malformed headers', () => {
    const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3])
    const svg = new TextEncoder().encode('<svg/>')
    const buffer = encodeBundle([
      { assetId: 'icons/aaa.png', mime: 'image/png', bytes: png },
      { assetId: 'icons/bbb.svg', mime: 'image/svg+xml', bytes: svg },
    ])

    const decoded = decodeIconAssetBundle(buffer)
    expect(decoded).toHaveLength(2)
    expect(decoded[0].assetId).toBe('icons/aaa.png')
    expect(decoded[0].mime).toBe('image/png')
    expect(Array.from(decoded[0].bytes)).toEqual(Array.from(png))
    expect(decoded[1].assetId).toBe('icons/bbb.svg')
    expect(decoded[1].mime).toBe('image/svg+xml')
    expect(new TextDecoder().decode(decoded[1].bytes)).toBe('<svg/>')

    expect(() => decodeIconAssetBundle(new ArrayBuffer(4))).toThrow()
    const badMagic = new Uint8Array(8)
    expect(() => decodeIconAssetBundle(badMagic.buffer)).toThrow()
  })

  it('collects active group icons with higher priority than other groups', () => {
    const workspace: Pick<CategoryWorkspace, 'items'> = {
      items: [
        {
          id: '1',
          name: 'A',
          target: { kind: 'folder', path: 'E:\\A' },
          groupId: 'g1',
          pageOrder: 1,
          createdAt: '',
          updatedAt: '',
          createdAtMs: 0,
          updatedAtMs: 0,
          icon: { kind: 'image', assetId: 'icons/g1-a.png' },
        },
        {
          id: '2',
          name: 'B',
          target: { kind: 'folder', path: 'E:\\B' },
          groupId: 'g2',
          pageOrder: 2,
          createdAt: '',
          updatedAt: '',
          createdAtMs: 0,
          updatedAtMs: 0,
          icon: { kind: 'image', assetId: 'icons/g2-b.png' },
        },
        {
          id: '3',
          name: 'C',
          target: { kind: 'folder', path: 'E:\\C' },
          groupId: 'g2',
          containerId: 'c1',
          pageOrder: 3,
          createdAt: '',
          updatedAt: '',
          createdAtMs: 0,
          updatedAtMs: 0,
          icon: { kind: 'image', assetId: 'icons/g1-a.png' },
        },
        {
          id: '4',
          name: 'D',
          target: { kind: 'folder', path: 'E:\\D' },
          groupId: 'g1',
          pageOrder: 4,
          createdAt: '',
          updatedAt: '',
          createdAtMs: 0,
          updatedAtMs: 0,
          icon: { kind: 'color', color: '#8FA99B' },
        },
      ],
    }

    const collected = collectWorkspaceIconAssetIds(workspace, 'g1')
    expect(collected.priority).toEqual(['icons/g1-a.png'])
    expect(collected.background).toEqual(['icons/g2-b.png'])
  })

  it('preloads icon bundles in priority order, caches decoded blob URLs, and revokes on eviction/dispose', async () => {
    const fetchedBatches: string[][] = []
    const decodedUrls: string[] = []
    const revokedUrls: string[] = []
    let urlSeq = 0

    const cache = createIconAssetCache({
      chunkSize: 2,
      maxEntries: 2,
      fallbackUrl: assetId => `http://127.0.0.1:9999/assets/${assetId}`,
      createObjectUrl: (_bytes, mime) => `blob:test-${++urlSeq}-${mime}`,
      revokeObjectUrl: url => revokedUrls.push(url),
      decodeImage: async url => {
        decodedUrls.push(url)
        return { decodedUrl: url }
      },
      fetchBundle: async assetIds => {
        fetchedBatches.push([...assetIds])
        return encodeBundle(
          assetIds
            .filter(id => id !== 'icons/missing.png')
            .map(assetId => ({
              assetId,
              mime: 'image/png',
              bytes: new Uint8Array([1, 2, 3]),
            })),
        )
      },
    })

    let notifications = 0
    const unsubscribe = cache.subscribe(() => {
      notifications += 1
    })

    // Non-icon assets bypass bundling immediately.
    expect(cache.resolve('wallpapers/bg.png')).toBe('http://127.0.0.1:9999/assets/wallpapers/bg.png')

    cache.warm(['icons/low1.png', 'icons/low2.png'], 'low')
    cache.warm(['icons/high1.png', 'icons/missing.png'], 'high')
    await flushMicrotasks()

    expect(fetchedBatches).toEqual([
      ['icons/high1.png', 'icons/missing.png'],
      ['icons/low1.png', 'icons/low2.png'],
    ])
    expect(notifications).toBe(2)

    // Missing icon falls back to direct asset URL; maxEntries=2 evicted high1 once low1+low2 loaded.
    expect(cache.resolve('icons/missing.png')).toBe('http://127.0.0.1:9999/assets/icons/missing.png')
    expect(cache.resolve('icons/low1.png')).toBe('blob:test-2-image/png')
    expect(cache.resolve('icons/low2.png')).toBe('blob:test-3-image/png')
    expect(decodedUrls).toEqual(['blob:test-1-image/png', 'blob:test-2-image/png', 'blob:test-3-image/png'])
    expect(revokedUrls).toEqual(['blob:test-1-image/png'])

    unsubscribe()
    cache.dispose()
    expect(revokedUrls).toEqual([
      'blob:test-1-image/png',
      'blob:test-2-image/png',
      'blob:test-3-image/png',
    ])
  })

  it('falls back cleanly when bundle request fails and recovers after clearFailures', async () => {
    let shouldFail = true
    const cache = createIconAssetCache({
      fallbackUrl: assetId => `http://127.0.0.1:9999/assets/${assetId}`,
      createObjectUrl: () => 'blob:recovered',
      revokeObjectUrl: () => {},
      decodeImage: async () => null,
      fetchBundle: async assetIds => {
        if (shouldFail) throw new Error('network down')
        return encodeBundle(assetIds.map(assetId => ({ assetId, mime: 'image/png', bytes: new Uint8Array([9]) })))
      },
    })

    expect(cache.resolve('icons/a.png')).toBeNull()
    await flushMicrotasks()
    expect(cache.resolve('icons/a.png')).toBe('http://127.0.0.1:9999/assets/icons/a.png')

    shouldFail = false
    cache.clearFailures()
    expect(cache.resolve('icons/a.png')).toBeNull()
    await flushMicrotasks()
    expect(cache.resolve('icons/a.png')).toBe('blob:recovered')
    cache.dispose()
  })

  it('revokes newly decoded blob URLs if disposed while a bundle is in flight', async () => {
    const revokedUrls: string[] = []
    const gate: { release: (() => void) | null } = { release: null }
    const cache = createIconAssetCache({
      fallbackUrl: assetId => `http://127.0.0.1:9999/assets/${assetId}`,
      createObjectUrl: () => 'blob:in-flight',
      revokeObjectUrl: url => revokedUrls.push(url),
      decodeImage: () => new Promise<void>(resolve => { gate.release = resolve }),
      fetchBundle: async assetIds => encodeBundle(assetIds.map(assetId => ({ assetId, mime: 'image/png', bytes: new Uint8Array([7]) }))),
    })

    cache.warm(['icons/late.png'], 'high')
    await flushMicrotasks()
    cache.dispose()
    gate.release?.()
    await flushMicrotasks()
    expect(revokedUrls).toEqual(['blob:in-flight'])
  })
})
