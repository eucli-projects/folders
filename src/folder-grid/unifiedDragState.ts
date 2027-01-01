import type { CollectionContainer, CollectionGridLayout, CollectionItem, DesktopGridEntry } from '../types'
import { desktopEntryKey } from './desktopEntries'
import type { FolderGridMetrics } from './iconLayout'
import {
  findFolderGridOccupant,
  folderGridLayoutEquals,
  getFolderGridLayoutFromPixel,
  getFolderGridPixelRect,
  type FolderGridLayoutMap,
  type FolderGridLayoutSource,
} from './layout'

export const DRAG_ACTIVATION_DISTANCE_PX = 6
export const CONTAINER_EXIT_HYSTERESIS_PX = 20

export type RectLike = {
  left: number
  top: number
  right: number
  bottom: number
  width: number
  height: number
}

export type PointerPoint = {
  clientX: number
  clientY: number
}

export type GrabRatio = {
  grabRatioX: number
  grabRatioY: number
}

export type DragVisualSurface = 'desktop' | 'container'

export type DraggedEntity =
  | {
      kind: 'item'
      entryKey: string
      item: CollectionItem
      sourceSurface: 'desktop'
    }
  | {
      kind: 'container'
      entryKey: string
      container: CollectionContainer
      itemCount: number
      previewItems: CollectionItem[]
      sourceSurface: 'desktop'
    }
  | {
      kind: 'item'
      entryKey: string
      item: CollectionItem
      sourceSurface: 'container'
      sourceContainerId: string
    }

export type UnifiedDesktopSurfaceSnapshot = {
  gridRect: RectLike
  boundsRect: RectLike
  columnCount: number
  metrics: FolderGridMetrics
  items: FolderGridLayoutSource[]
  baseLayouts: FolderGridLayoutMap
  visibleEntryByKey: ReadonlyMap<string, DesktopGridEntry>
}

export type OpenContainerSurfaceSnapshot = {
  container: CollectionContainer
  panelRect: RectLike
  gridRect: RectLike
  boundsRect: RectLike
  columnCount: number
  metrics: FolderGridMetrics
  items: FolderGridLayoutSource[]
  baseLayouts: FolderGridLayoutMap
  openedByHover: boolean
}

export type UnifiedDragSessionSnapshot = {
  entity: DraggedEntity
  grabRatioX: number
  grabRatioY: number
  ctrlKey: boolean
  hasExitedSourceContainer: boolean
  hoverOpenedContainerId: string | null
  hoverOpenAnchorRect: RectLike | null
  hasEnteredHoverContainer: boolean
}

export type UnifiedDragTarget =
  | {
      kind: 'desktop-cell'
      surface: 'desktop'
      layout: CollectionGridLayout
      occupantKey: string | null
    }
  | {
      kind: 'desktop-ctrl-idle'
      surface: 'desktop'
    }
  | {
      kind: 'desktop-folder-icon'
      surface: 'desktop'
      containerId: string
      containerName: string
      layout: CollectionGridLayout
    }
  | {
      kind: 'desktop-merge-item'
      surface: 'desktop'
      targetItemId: string
      targetItemName: string
      layout: CollectionGridLayout
    }
  | {
      kind: 'container-cell'
      surface: 'container'
      containerId: string
      containerName: string
      layout: CollectionGridLayout
      occupantItemId: string | null
      isExternalDrop: boolean
    }

export type UnifiedDragFrame = {
  activeVisualSurface: DragVisualSurface
  target: UnifiedDragTarget
  hoverOpenCandidateId: string | null
  shouldCloseHoverContainer: boolean
  hasExitedSourceContainer: boolean
  hasEnteredHoverContainer: boolean
}

function clampUnit(value: number): number {
  if (!Number.isFinite(value)) return 0.5
  return Math.max(0, Math.min(1, value))
}

export function computeGrabRatio(clientX: number, clientY: number, tileRect: RectLike): GrabRatio {
  const width = tileRect.width > 0 ? tileRect.width : 1
  const height = tileRect.height > 0 ? tileRect.height : 1
  return {
    grabRatioX: clampUnit((clientX - tileRect.left) / width),
    grabRatioY: clampUnit((clientY - tileRect.top) / height),
  }
}

export function computeFloatingCardPosition(
  clientX: number,
  clientY: number,
  ratio: GrabRatio,
  metrics: FolderGridMetrics,
): { left: number; top: number; offsetX: number; offsetY: number } {
  const offsetX = ratio.grabRatioX * metrics.itemWidth
  const offsetY = ratio.grabRatioY * metrics.itemHeight
  return {
    left: clientX - offsetX,
    top: clientY - offsetY,
    offsetX,
    offsetY,
  }
}

export function isPointInsideRect(x: number, y: number, rect: RectLike): boolean {
  return x >= rect.left && x <= rect.right && y >= rect.top && y <= rect.bottom
}

export function isPointOutsideRectWithHysteresis(
  x: number,
  y: number,
  rect: RectLike,
  margin: number = CONTAINER_EXIT_HYSTERESIS_PX,
): boolean {
  return x < rect.left - margin || x > rect.right + margin || y < rect.top - margin || y > rect.bottom + margin
}

function unionRects(a: RectLike, b: RectLike): RectLike {
  const left = Math.min(a.left, b.left)
  const top = Math.min(a.top, b.top)
  const right = Math.max(a.right, b.right)
  const bottom = Math.max(a.bottom, b.bottom)
  return { left, top, right, bottom, width: right - left, height: bottom - top }
}

function resolveContainerCellTarget(
  session: UnifiedDragSessionSnapshot,
  pointer: PointerPoint,
  openContainer: OpenContainerSurfaceSnapshot,
  isExternalDrop: boolean,
): Extract<UnifiedDragTarget, { kind: 'container-cell' }> {
  const activeItemId = session.entity.kind === 'item' ? session.entity.item.id : ''
  const card = computeFloatingCardPosition(pointer.clientX, pointer.clientY, session, openContainer.metrics)
  const layout = getFolderGridLayoutFromPixel(
    card.left - openContainer.gridRect.left,
    card.top - openContainer.gridRect.top,
    openContainer.columnCount,
    openContainer.metrics,
  )
  const occupantItemId = findFolderGridOccupant(openContainer.baseLayouts, activeItemId, layout)
  return {
    kind: 'container-cell',
    surface: 'container',
    containerId: openContainer.container.id,
    containerName: openContainer.container.name,
    layout,
    occupantItemId,
    isExternalDrop,
  }
}

function hitTestDesktopVisibleEntry(
  pointer: PointerPoint,
  activeEntryKey: string,
  desktop: UnifiedDesktopSurfaceSnapshot,
): { entry: DesktopGridEntry; layout: CollectionGridLayout } | null {
  const localX = pointer.clientX - desktop.gridRect.left
  const localY = pointer.clientY - desktop.gridRect.top
  for (const [key, entry] of desktop.visibleEntryByKey) {
    if (key === activeEntryKey) continue
    const layout = desktop.baseLayouts.get(key)
    if (!layout) continue
    const rect = getFolderGridPixelRect(layout, desktop.metrics)
    if (localX >= rect.left && localX <= rect.left + rect.width && localY >= rect.top && localY <= rect.top + rect.height) {
      return { entry, layout }
    }
  }
  return null
}

function resolveDesktopTarget(
  session: UnifiedDragSessionSnapshot,
  pointer: PointerPoint,
  desktop: UnifiedDesktopSurfaceSnapshot,
): { target: UnifiedDragTarget; hoverOpenCandidateId: string | null } {
  const canUseCtrlOverlay = session.entity.kind === 'item' && session.ctrlKey
  if (canUseCtrlOverlay) {
    const hit = hitTestDesktopVisibleEntry(pointer, session.entity.entryKey, desktop)
    if (!hit) {
      return { target: { kind: 'desktop-ctrl-idle', surface: 'desktop' }, hoverOpenCandidateId: null }
    }
    if (hit.entry.kind === 'container') {
      return {
        target: {
          kind: 'desktop-folder-icon',
          surface: 'desktop',
          containerId: hit.entry.id,
          containerName: hit.entry.name,
          layout: hit.layout,
        },
        hoverOpenCandidateId: hit.entry.id,
      }
    }
    if (hit.entry.kind === 'item' && hit.entry.item) {
      return {
        target: {
          kind: 'desktop-merge-item',
          surface: 'desktop',
          targetItemId: hit.entry.item.id,
          targetItemName: hit.entry.name,
          layout: hit.layout,
        },
        hoverOpenCandidateId: null,
      }
    }
    return { target: { kind: 'desktop-ctrl-idle', surface: 'desktop' }, hoverOpenCandidateId: null }
  }

  const card = computeFloatingCardPosition(pointer.clientX, pointer.clientY, session, desktop.metrics)
  const layout = getFolderGridLayoutFromPixel(
    card.left - desktop.gridRect.left,
    card.top - desktop.gridRect.top,
    desktop.columnCount,
    desktop.metrics,
  )
  const occupantKey = findFolderGridOccupant(desktop.baseLayouts, session.entity.entryKey, layout)
  return {
    target: {
      kind: 'desktop-cell',
      surface: 'desktop',
      layout,
      occupantKey,
    },
    hoverOpenCandidateId: null,
  }
}

export function resolveUnifiedDragFrame(
  session: UnifiedDragSessionSnapshot,
  pointer: PointerPoint,
  desktop: UnifiedDesktopSurfaceSnapshot,
  openContainer: OpenContainerSurfaceSnapshot | null,
): UnifiedDragFrame {
  // 1. Hover-opened container session (from desktop Ctrl dwell OR extracted item Ctrl dwell).
  if (session.entity.kind === 'item' && openContainer && openContainer.openedByHover && session.hoverOpenedContainerId === openContainer.container.id) {
    const insidePanel = isPointInsideRect(pointer.clientX, pointer.clientY, openContainer.panelRect)
    const hasEntered = session.hasEnteredHoverContainer || insidePanel

    if (hasEntered) {
      const exited = isPointOutsideRectWithHysteresis(pointer.clientX, pointer.clientY, openContainer.panelRect)
      if (!exited) {
        const isExternalDrop = !(
          session.entity.sourceSurface === 'container' &&
          session.entity.sourceContainerId === openContainer.container.id
        )
        return {
          activeVisualSurface: 'container',
          target: resolveContainerCellTarget(session, pointer, openContainer, isExternalDrop),
          hoverOpenCandidateId: null,
          shouldCloseHoverContainer: false,
          hasExitedSourceContainer: session.hasExitedSourceContainer,
          hasEnteredHoverContainer: true,
        }
      }
      const desktopResolved = resolveDesktopTarget(session, pointer, desktop)
      return {
        activeVisualSurface: 'desktop',
        target: desktopResolved.target,
        hoverOpenCandidateId: desktopResolved.hoverOpenCandidateId,
        shouldCloseHoverContainer: true,
        hasExitedSourceContainer: session.hasExitedSourceContainer,
        hasEnteredHoverContainer: false,
      }
    }

    // Cursor has not yet crossed from corner folder icon into centered panel:
    // keep the hover-opened container alive within the union of panelRect & anchorRect + hysteresis.
    const graceRegion = session.hoverOpenAnchorRect
      ? unionRects(openContainer.panelRect, session.hoverOpenAnchorRect)
      : openContainer.panelRect
    if (!isPointOutsideRectWithHysteresis(pointer.clientX, pointer.clientY, graceRegion)) {
      const folderKey = desktopEntryKey('container', openContainer.container.id)
      const folderLayout = desktop.baseLayouts.get(folderKey) || openContainer.container.layout || { x: 0, y: 0 }
      return {
        activeVisualSurface: 'desktop',
        target: {
          kind: 'desktop-folder-icon',
          surface: 'desktop',
          containerId: openContainer.container.id,
          containerName: openContainer.container.name,
          layout: folderLayout,
        },
        hoverOpenCandidateId: null,
        shouldCloseHoverContainer: false,
        hasExitedSourceContainer: session.hasExitedSourceContainer,
        hasEnteredHoverContainer: false,
      }
    }

    const desktopResolved = resolveDesktopTarget(session, pointer, desktop)
    return {
      activeVisualSurface: 'desktop',
      target: desktopResolved.target,
      hoverOpenCandidateId: desktopResolved.hoverOpenCandidateId,
      shouldCloseHoverContainer: true,
      hasExitedSourceContainer: session.hasExitedSourceContainer,
      hasEnteredHoverContainer: false,
    }
  }

  // 2. Source container session (dragging an item that started inside an open folder).
  if (
    session.entity.sourceSurface === 'container' &&
    !session.hasExitedSourceContainer &&
    openContainer &&
    !openContainer.openedByHover &&
    openContainer.container.id === session.entity.sourceContainerId
  ) {
    const exited = isPointOutsideRectWithHysteresis(pointer.clientX, pointer.clientY, openContainer.panelRect)
    if (!exited) {
      return {
        activeVisualSurface: 'container',
        target: resolveContainerCellTarget(session, pointer, openContainer, false),
        hoverOpenCandidateId: null,
        shouldCloseHoverContainer: false,
        hasExitedSourceContainer: false,
        hasEnteredHoverContainer: false,
      }
    }

    const desktopResolved = resolveDesktopTarget(session, pointer, desktop)
    return {
      activeVisualSurface: 'desktop',
      target: desktopResolved.target,
      hoverOpenCandidateId: desktopResolved.hoverOpenCandidateId,
      shouldCloseHoverContainer: false,
      hasExitedSourceContainer: true,
      hasEnteredHoverContainer: false,
    }
  }

  // 3. Desktop surface (desktop drag, or container item already extracted to desktop).
  const desktopResolved = resolveDesktopTarget(session, pointer, desktop)
  return {
    activeVisualSurface: 'desktop',
    target: desktopResolved.target,
    hoverOpenCandidateId: desktopResolved.hoverOpenCandidateId,
    shouldCloseHoverContainer: false,
    hasExitedSourceContainer: session.hasExitedSourceContainer,
    hasEnteredHoverContainer: false,
  }
}

export function unifiedDragTargetEquals(a: UnifiedDragTarget | null | undefined, b: UnifiedDragTarget | null | undefined): boolean {
  if (a === b) return true
  if (!a || !b || a.kind !== b.kind) return false
  switch (a.kind) {
    case 'desktop-ctrl-idle':
      return true
    case 'desktop-cell':
      return b.kind === 'desktop-cell' && a.occupantKey === b.occupantKey && folderGridLayoutEquals(a.layout, b.layout)
    case 'desktop-folder-icon':
      return b.kind === 'desktop-folder-icon' && a.containerId === b.containerId && folderGridLayoutEquals(a.layout, b.layout)
    case 'desktop-merge-item':
      return b.kind === 'desktop-merge-item' && a.targetItemId === b.targetItemId && folderGridLayoutEquals(a.layout, b.layout)
    case 'container-cell':
      return (
        b.kind === 'container-cell' &&
        a.containerId === b.containerId &&
        a.occupantItemId === b.occupantItemId &&
        a.isExternalDrop === b.isExternalDrop &&
        folderGridLayoutEquals(a.layout, b.layout)
      )
  }
}
