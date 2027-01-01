import type { FolderGridLayout } from '../types'
import { FOLDER_GRID_MAX_COORD } from './constants'
import { DEFAULT_FOLDER_GRID_METRICS, type FolderGridMetrics } from './iconLayout'

export type FolderGridLayoutMap = Map<string, FolderGridLayout>
export type FolderGridLayoutPatch = { id: string; layout: FolderGridLayout }
export type FolderGridPixelRect = { left: number; top: number; width: number; height: number }
export type FolderGridLayoutSource = { id: string; layout?: FolderGridLayout }

export function getFolderGridColumnCount(containerWidth: number, metrics: FolderGridMetrics = DEFAULT_FOLDER_GRID_METRICS): number {
  const usableWidth = Math.max(metrics.itemWidth, Math.floor(containerWidth) - metrics.padding * 2)
  return Math.max(1, Math.floor((usableWidth + metrics.cellWidth - metrics.itemWidth) / metrics.cellWidth))
}

export function getFolderGridTrackWidth(columnCount: number, metrics: FolderGridMetrics = DEFAULT_FOLDER_GRID_METRICS): number {
  const columns = Math.max(1, Math.floor(columnCount))
  return metrics.padding * 2 + columns * metrics.itemWidth + Math.max(0, columns - 1) * metrics.columnGap
}

export function normalizeFolderGridLayout(layout: Partial<FolderGridLayout> | null | undefined, columnCount: number): FolderGridLayout {
  const columns = Math.max(1, Math.floor(columnCount))
  const rawX = Number(layout?.x ?? 0)
  const rawY = Number(layout?.y ?? 0)
  const x = Number.isFinite(rawX) ? Math.max(0, Math.min(columns - 1, Math.floor(rawX))) : 0
  const y = Number.isFinite(rawY) ? Math.max(0, Math.min(FOLDER_GRID_MAX_COORD, Math.floor(rawY))) : 0
  return { x, y }
}

export function folderGridLayoutEquals(a: FolderGridLayout | undefined, b: FolderGridLayout | undefined): boolean {
  return Boolean(a && b && a.x === b.x && a.y === b.y)
}

export function folderGridSlot(layout: FolderGridLayout, columnCount: number): number {
  return layout.y * Math.max(1, columnCount) + layout.x
}

export function folderGridLayoutFromSlot(slot: number, columnCount: number): FolderGridLayout {
  const columns = Math.max(1, columnCount)
  const safeSlot = Math.max(0, Math.floor(slot))
  return { x: safeSlot % columns, y: Math.floor(safeSlot / columns) }
}

function firstFreeLayout(occupiedSlots: ReadonlySet<number>, startSlot: number, columnCount: number): FolderGridLayout {
  let slot = Math.max(0, startSlot)
  while (occupiedSlots.has(slot)) slot += 1
  return folderGridLayoutFromSlot(slot, columnCount)
}

export function findFolderGridOccupant(
  baseLayouts: ReadonlyMap<string, FolderGridLayout>,
  activeId: string,
  targetLayout: FolderGridLayout,
): string | null {
  for (const [id, layout] of baseLayouts) {
    if (id !== activeId && layout.x === targetLayout.x && layout.y === targetLayout.y) return id
  }
  return null
}

/**
 * Deterministic nearest-free cell search around `origin`:
 * expands by Manhattan ring distance, tie-breaking by squared Euclidean distance
 * (making rings visually circular), then top-to-bottom (`y`), then left-to-right (`x`).
 */
export function findNearestFreeLayout(
  occupiedSlots: ReadonlySet<number>,
  origin: FolderGridLayout,
  columnCount: number,
): FolderGridLayout {
  const columns = Math.max(1, Math.floor(columnCount))
  const center = normalizeFolderGridLayout(origin, columns)
  if (!occupiedSlots.has(folderGridSlot(center, columns))) return center

  const maxDist = columns + Math.max(center.y, Math.ceil((occupiedSlots.size + 1) / columns)) + 2
  for (let dist = 1; dist <= maxDist; dist += 1) {
    const minDy = Math.max(-dist, -center.y)
    const maxDy = Math.min(dist, FOLDER_GRID_MAX_COORD - center.y)
    let best: { layout: FolderGridLayout; distSq: number } | null = null

    for (let dy = minDy; dy <= maxDy; dy += 1) {
      const y = center.y + dy
      const absDx = dist - Math.abs(dy)
      const candidateXs = absDx === 0 ? [center.x] : [center.x - absDx, center.x + absDx]
      for (const x of candidateXs) {
        if (x < 0 || x >= columns) continue
        const candidate = { x, y }
        if (occupiedSlots.has(folderGridSlot(candidate, columns))) continue
        const distSq = absDx * absDx + dy * dy
        if (
          !best ||
          distSq < best.distSq ||
          (distSq === best.distSq && (y < best.layout.y || (y === best.layout.y && x < best.layout.x)))
        ) {
          best = { layout: candidate, distSq }
        }
      }
    }

    if (best) return best.layout
  }

  return firstFreeLayout(occupiedSlots, 0, columns)
}

export function buildFolderGridLayoutMap(items: FolderGridLayoutSource[], columnCount: number): FolderGridLayoutMap {
  const occupiedSlots = new Set<number>()
  const layoutMap: FolderGridLayoutMap = new Map()

  const persistedItems = items
    .map((item, index) => ({ item, index, layout: item.layout ? normalizeFolderGridLayout(item.layout, columnCount) : null }))
    .filter((entry): entry is { item: FolderGridLayoutSource; index: number; layout: FolderGridLayout } => Boolean(entry.layout))
    .sort((a, b) => folderGridSlot(a.layout, columnCount) - folderGridSlot(b.layout, columnCount) || a.index - b.index)

  for (const { item, layout: desired } of persistedItems) {
    const layout = firstFreeLayout(occupiedSlots, folderGridSlot(desired, columnCount), columnCount)
    layoutMap.set(item.id, layout)
    occupiedSlots.add(folderGridSlot(layout, columnCount))
  }

  items.forEach((item, index) => {
    if (layoutMap.has(item.id)) return
    const desired = folderGridLayoutFromSlot(index, columnCount)
    const layout = firstFreeLayout(occupiedSlots, folderGridSlot(desired, columnCount), columnCount)
    layoutMap.set(item.id, layout)
    occupiedSlots.add(folderGridSlot(layout, columnCount))
  })

  return layoutMap
}

/**
 * Free-grid single-slot swap layout resolver (no cascading 1D domino reflow):
 * - Empty target cell: only `activeId` moves; zero other items move.
 * - Occupied target cell with same-grid origin: clean 1-to-1 swap (`activeId <-> occupant`).
 * - Occupied target cell from an external source (no origin cell in `baseLayouts`):
 *   `activeId` takes the target cell and only the single displaced occupant moves to `findNearestFreeLayout`.
 */
export function resolveFolderGridDragLayout(
  items: FolderGridLayoutSource[],
  baseLayouts: FolderGridLayoutMap,
  activeId: string,
  targetLayout: FolderGridLayout,
  columnCount: number,
): FolderGridLayoutMap {
  const columns = Math.max(1, Math.floor(columnCount))
  const activeTarget = normalizeFolderGridLayout(targetLayout, columns)
  const rawOrigin = baseLayouts.get(activeId)
  const originLayout = rawOrigin ? normalizeFolderGridLayout(rawOrigin, columns) : undefined

  const nextLayouts: FolderGridLayoutMap = new Map([[activeId, activeTarget]])
  const occupiedSlots = new Set<number>()

  let occupantId: string | null = null
  items.forEach((item, index) => {
    if (item.id === activeId) return
    const existing = baseLayouts.get(item.id)
    const desired = existing ? normalizeFolderGridLayout(existing, columns) : folderGridLayoutFromSlot(index, columns)
    const desiredSlot = folderGridSlot(desired, columns)
    const resolved = occupiedSlots.has(desiredSlot)
      ? findNearestFreeLayout(occupiedSlots, desired, columns)
      : desired
    if (folderGridLayoutEquals(resolved, activeTarget)) occupantId = item.id
    nextLayouts.set(item.id, resolved)
    occupiedSlots.add(folderGridSlot(resolved, columns))
  })

  occupiedSlots.add(folderGridSlot(activeTarget, columns))

  if (!occupantId) return nextLayouts

  if (originLayout && !folderGridLayoutEquals(originLayout, activeTarget)) {
    const originSlot = folderGridSlot(originLayout, columns)
    if (!occupiedSlots.has(originSlot)) {
      nextLayouts.set(occupantId, originLayout)
      occupiedSlots.add(originSlot)
      return nextLayouts
    }
  }

  nextLayouts.set(occupantId, findNearestFreeLayout(occupiedSlots, activeTarget, columns))
  return nextLayouts
}

export function resolveFolderGridOverlayLayout(
  baseLayouts: FolderGridLayoutMap,
  activeId: string,
  targetLayout: FolderGridLayout,
  columnCount: number,
): FolderGridLayoutMap {
  const nextLayouts = new Map(baseLayouts)
  nextLayouts.set(activeId, normalizeFolderGridLayout(targetLayout, columnCount))
  return nextLayouts
}

export function getFolderGridPixelRect(layout: FolderGridLayout, metrics: FolderGridMetrics = DEFAULT_FOLDER_GRID_METRICS): FolderGridPixelRect {
  return {
    left: metrics.padding + layout.x * metrics.cellWidth,
    top: metrics.padding + layout.y * metrics.cellHeight,
    width: metrics.itemWidth,
    height: metrics.itemHeight,
  }
}

export function getFolderGridLayoutFromPixel(left: number, top: number, columnCount: number, metrics: FolderGridMetrics = DEFAULT_FOLDER_GRID_METRICS): FolderGridLayout {
  return normalizeFolderGridLayout({
    x: Math.round((left - metrics.padding) / metrics.cellWidth),
    y: Math.round((top - metrics.padding) / metrics.cellHeight),
  }, columnCount)
}

export function getFolderGridCanvasHeight(layouts: Iterable<FolderGridLayout>, metrics: FolderGridMetrics = DEFAULT_FOLDER_GRID_METRICS): number {
  let maxBottom = metrics.minHeight
  for (const layout of layouts) {
    const rect = getFolderGridPixelRect(layout, metrics)
    maxBottom = Math.max(maxBottom, rect.top + rect.height + metrics.padding)
  }
  return maxBottom
}

export function diffFolderGridLayouts(baseLayouts: FolderGridLayoutMap, nextLayouts: FolderGridLayoutMap): FolderGridLayoutPatch[] {
  const patches: FolderGridLayoutPatch[] = []
  for (const [id, nextLayout] of nextLayouts) {
    if (!folderGridLayoutEquals(baseLayouts.get(id), nextLayout)) patches.push({ id, layout: nextLayout })
  }
  return patches
}
