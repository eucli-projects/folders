import * as React from 'react'
import type { CategoryWorkspaceView, CollectionContainer, CollectionItem, DesktopGridEntry } from '../types'
import { desktopEntryKey, parseDesktopEntryKey, type DesktopGridLayoutPatch } from './desktopEntries'
import {
  DEFAULT_CONTAINER_ICON_LAYOUT,
  createFolderGridMetrics,
  type FolderGridMetrics,
} from './iconLayout'
import type { GridNavNode } from './keyboardNavigation'
import {
  diffFolderGridLayouts,
  getFolderGridPixelRect,
  resolveFolderGridDragLayout,
  type FolderGridLayoutPatch,
} from './layout'
import {
  DRAG_ACTIVATION_DISTANCE_PX,
  computeFloatingCardPosition,
  computeGrabRatio,
  resolveUnifiedDragFrame,
  unifiedDragTargetEquals,
  type DragVisualSurface,
  type DraggedEntity,
  type GrabRatio,
  type OpenContainerSurfaceSnapshot,
  type RectLike,
  type UnifiedDesktopSurfaceSnapshot,
  type UnifiedDragFrame,
  type UnifiedDragTarget,
} from './unifiedDragState'

export type ContainerGridPlacement = { id: string; layout: NonNullable<CollectionItem['containerLayout']> }

export type DesktopGridApi = {
  getNavNodes(): GridNavNode[]
  scrollEntryIntoView(key: string): void
  getSurfaceSnapshot(): (UnifiedDesktopSurfaceSnapshot & { scrollViewport: HTMLDivElement | null }) | null
}

export type ContainerGridApi = {
  getNavNodes(): GridNavNode[]
  scrollItemIntoView(itemId: string): void
  getSurfaceSnapshot(): (Omit<OpenContainerSurfaceSnapshot, 'container' | 'openedByHover'> & { scrollViewport: HTMLDivElement | null }) | null
}

export type UnifiedDragUiState = {
  entity: DraggedEntity
  activeVisualSurface: DragVisualSurface
  ctrlKey: boolean
  target: UnifiedDragTarget
  hasExitedSourceContainer: boolean
  hoverOpenedContainerId: string | null
}

type PendingDragCandidate = {
  pointerId: number
  startClientX: number
  startClientY: number
  entity: DraggedEntity
  grabRatio: GrabRatio
  ctrlKey: boolean
}

type ActiveDragSession = {
  pointerId: number
  entity: DraggedEntity
  grabRatio: GrabRatio
  ctrlKey: boolean
  lastClientX: number
  lastClientY: number
  hasExitedSourceContainer: boolean
  hoverOpenedContainerId: string | null
  hoverOpenAnchorRect: RectLike | null
  hasEnteredHoverContainer: boolean
  activeVisualSurface: DragVisualSurface
  lastFrame: UnifiedDragFrame | null
}

type RecentDragEnd = {
  entryKey: string
  endedAtMs: number
  consumedTileClick: boolean
}

type UseUnifiedDesktopDragOptions = {
  doc: CategoryWorkspaceView
  docRef: React.MutableRefObject<CategoryWorkspaceView>
  containerView: CollectionContainer | null
  setContainerView: React.Dispatch<React.SetStateAction<CollectionContainer | null>>
  desktopMetrics: FolderGridMetrics
  scheduleHoverOpen(containerId: string, onOpen: () => void): void
  clearHoverOpenTimer(): void
  saveItemContainer(ids: string[], containerId: string): Promise<void>
  placeContainerItems(containerId: string, movedId: string | null, placements: ContainerGridPlacement[]): Promise<void>
  createContainerFromItems(sourceItemId: string, targetItemId: string, layout: NonNullable<CollectionItem['layout']>): Promise<void>
  saveDesktopLayouts(patches: DesktopGridLayoutPatch[]): Promise<void>
  extractContainerItemToDesktop(containerId: string, itemId: string, patches: DesktopGridLayoutPatch[]): Promise<void>
}

const WHEEL_DELTA_LINE = 1
const WHEEL_DELTA_PAGE = 2
const EDGE_SCROLL_ZONE_PX = 56
const EDGE_SCROLL_MAX_STEP_PX = 14
const CLICK_SUPPRESSION_WINDOW_MS = 350

function isNoDragPointerTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false
  return Boolean(target.closest('[data-folder-grid-no-drag="1"], input, textarea, select'))
}

function toRectLike(rect: DOMRect): RectLike {
  return {
    left: rect.left,
    top: rect.top,
    right: rect.right,
    bottom: rect.bottom,
    width: rect.width,
    height: rect.height,
  }
}

function toDesktopGridLayoutPatch(patch: FolderGridLayoutPatch): DesktopGridLayoutPatch | null {
  const parsed = parseDesktopEntryKey(patch.id)
  return parsed ? { ...parsed, layout: patch.layout } : null
}

function wheelDeltaY(event: WheelEvent, pageHeight: number): number {
  if (event.deltaMode === WHEEL_DELTA_LINE) return event.deltaY * 16
  if (event.deltaMode === WHEEL_DELTA_PAGE) return event.deltaY * pageHeight
  return event.deltaY
}

function applyEdgeAutoScroll(viewport: HTMLDivElement | null, clientY: number): boolean {
  if (!viewport) return false
  const maxScrollTop = viewport.scrollHeight - viewport.clientHeight
  if (maxScrollTop <= 1) return false
  const rect = viewport.getBoundingClientRect()
  if (clientY < rect.top + EDGE_SCROLL_ZONE_PX && viewport.scrollTop > 0) {
    const ratio = Math.min(1, Math.max(0, (rect.top + EDGE_SCROLL_ZONE_PX - clientY) / EDGE_SCROLL_ZONE_PX))
    const prev = viewport.scrollTop
    viewport.scrollTop = Math.max(0, prev - Math.max(2, Math.round(ratio * EDGE_SCROLL_MAX_STEP_PX)))
    return viewport.scrollTop !== prev
  }
  if (clientY > rect.bottom - EDGE_SCROLL_ZONE_PX && viewport.scrollTop < maxScrollTop) {
    const ratio = Math.min(1, Math.max(0, (clientY - (rect.bottom - EDGE_SCROLL_ZONE_PX)) / EDGE_SCROLL_ZONE_PX))
    const prev = viewport.scrollTop
    viewport.scrollTop = Math.min(maxScrollTop, prev + Math.max(2, Math.round(ratio * EDGE_SCROLL_MAX_STEP_PX)))
    return viewport.scrollTop !== prev
  }
  return false
}

function dragUiStateEquals(a: UnifiedDragUiState | null, b: UnifiedDragUiState | null): boolean {
  if (a === b) return true
  if (!a || !b) return false
  return (
    a.entity.entryKey === b.entity.entryKey &&
    a.activeVisualSurface === b.activeVisualSurface &&
    a.ctrlKey === b.ctrlKey &&
    a.hasExitedSourceContainer === b.hasExitedSourceContainer &&
    a.hoverOpenedContainerId === b.hoverOpenedContainerId &&
    unifiedDragTargetEquals(a.target, b.target)
  )
}

export function useUnifiedDesktopDrag(options: UseUnifiedDesktopDragOptions) {
  const containerMetrics = React.useMemo(() => createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT), [])
  const [dragUiState, setDragUiState] = React.useState<UnifiedDragUiState | null>(null)

  const liveRef = React.useRef(options)
  liveRef.current = options

  const desktopGridApiRef = React.useRef<DesktopGridApi | null>(null)
  const containerGridApiByIdRef = React.useRef<Map<string, ContainerGridApi>>(new Map())
  const portalCardRef = React.useRef<HTMLDivElement | null>(null)
  const latestCardPosRef = React.useRef<{ left: number; top: number }>({ left: 0, top: 0 })
  const dragUiStateRef = React.useRef<UnifiedDragUiState | null>(null)
  const pendingRef = React.useRef<PendingDragCandidate | null>(null)
  const activeRef = React.useRef<ActiveDragSession | null>(null)
  const recentDragEndRef = React.useRef<RecentDragEnd | null>(null)
  const windowListenersAttachedRef = React.useRef(false)

  const updateUiStateIfChanged = React.useCallback((next: UnifiedDragUiState | null) => {
    if (dragUiStateEquals(dragUiStateRef.current, next)) return
    dragUiStateRef.current = next
    setDragUiState(next)
  }, [])

  const updatePortalCardTransform = React.useCallback((session: ActiveDragSession, surface: DragVisualSurface) => {
    const metrics = session.entity.kind === 'container'
      ? liveRef.current.desktopMetrics
      : surface === 'container'
        ? containerMetrics
        : liveRef.current.desktopMetrics
    const pos = computeFloatingCardPosition(session.lastClientX, session.lastClientY, session.grabRatio, metrics)
    latestCardPosRef.current = { left: pos.left, top: pos.top }
    if (portalCardRef.current) {
      portalCardRef.current.style.transform = `translate3d(${pos.left}px, ${pos.top}px, 0)`
    }
  }, [containerMetrics])

  const readOpenContainerSurface = React.useCallback((session: ActiveDragSession): (OpenContainerSurfaceSnapshot & { scrollViewport: HTMLDivElement | null }) | null => {
    const hoverId = session.hoverOpenedContainerId
    if (hoverId) {
      const container = liveRef.current.docRef.current.containers.find(current => current.id === hoverId)
      const api = containerGridApiByIdRef.current.get(hoverId)
      const snapshot = api?.getSurfaceSnapshot()
      if (!container || !snapshot) return null
      return { ...snapshot, container, openedByHover: true }
    }
    if (session.entity.sourceSurface === 'container' && !session.hasExitedSourceContainer) {
      const sourceId = session.entity.sourceContainerId
      const container = liveRef.current.containerView?.id === sourceId
        ? liveRef.current.containerView
        : liveRef.current.docRef.current.containers.find(current => current.id === sourceId)
      const api = containerGridApiByIdRef.current.get(sourceId)
      const snapshot = api?.getSurfaceSnapshot()
      if (!container || !snapshot) return null
      return { ...snapshot, container, openedByHover: false }
    }
    return null
  }, [])

  const evaluateActiveSessionRef = React.useRef<() => UnifiedDragFrame | null>(() => null)

  const evaluateActiveSession = React.useCallback((): UnifiedDragFrame | null => {
    const session = activeRef.current
    if (!session) return null
    const desktopSurface = desktopGridApiRef.current?.getSurfaceSnapshot()
    if (!desktopSurface) return null

    const openContainerSurface = readOpenContainerSurface(session)
    const frame = resolveUnifiedDragFrame(
      {
        entity: session.entity,
        grabRatioX: session.grabRatio.grabRatioX,
        grabRatioY: session.grabRatio.grabRatioY,
        ctrlKey: session.ctrlKey,
        hasExitedSourceContainer: session.hasExitedSourceContainer,
        hoverOpenedContainerId: session.hoverOpenedContainerId,
        hoverOpenAnchorRect: session.hoverOpenAnchorRect,
        hasEnteredHoverContainer: session.hasEnteredHoverContainer,
      },
      { clientX: session.lastClientX, clientY: session.lastClientY },
      desktopSurface,
      openContainerSurface,
    )

    session.hasExitedSourceContainer = frame.hasExitedSourceContainer
    session.hasEnteredHoverContainer = frame.hasEnteredHoverContainer
    if (frame.shouldCloseHoverContainer) {
      session.hoverOpenedContainerId = null
      session.hoverOpenAnchorRect = null
      session.hasEnteredHoverContainer = false
    }
    session.activeVisualSurface = frame.activeVisualSurface
    session.lastFrame = frame

    updatePortalCardTransform(session, frame.activeVisualSurface)

    if (frame.hoverOpenCandidateId) {
      const candidateId = frame.hoverOpenCandidateId
      liveRef.current.scheduleHoverOpen(candidateId, () => {
        const current = activeRef.current
        if (!current || current.entity.kind !== 'item') return
        const latestDesktop = desktopGridApiRef.current?.getSurfaceSnapshot()
        const folderKey = desktopEntryKey('container', candidateId)
        const folderLayout = latestDesktop?.baseLayouts.get(folderKey)
        const anchorRect = latestDesktop && folderLayout
          ? (() => {
              const localRect = getFolderGridPixelRect(folderLayout, latestDesktop.metrics)
              return {
                left: latestDesktop.gridRect.left + localRect.left,
                top: latestDesktop.gridRect.top + localRect.top,
                right: latestDesktop.gridRect.left + localRect.left + localRect.width,
                bottom: latestDesktop.gridRect.top + localRect.top + localRect.height,
                width: localRect.width,
                height: localRect.height,
              }
            })()
          : null
        current.hoverOpenedContainerId = candidateId
        current.hoverOpenAnchorRect = anchorRect
        current.hasEnteredHoverContainer = false
        updateUiStateIfChanged({
          entity: current.entity,
          activeVisualSurface: current.activeVisualSurface,
          ctrlKey: current.ctrlKey,
          target: current.lastFrame?.target || frame.target,
          hasExitedSourceContainer: current.hasExitedSourceContainer,
          hoverOpenedContainerId: candidateId,
        })
        evaluateActiveSessionRef.current()
      })
    } else {
      liveRef.current.clearHoverOpenTimer()
    }

    updateUiStateIfChanged({
      entity: session.entity,
      activeVisualSurface: frame.activeVisualSurface,
      ctrlKey: session.ctrlKey,
      target: frame.target,
      hasExitedSourceContainer: session.hasExitedSourceContainer,
      hoverOpenedContainerId: session.hoverOpenedContainerId,
    })

    return frame
  }, [readOpenContainerSurface, updatePortalCardTransform, updateUiStateIfChanged])
  evaluateActiveSessionRef.current = evaluateActiveSession

  const detachWindowListenersRef = React.useRef<() => void>(() => {})

  const resetDragState = React.useCallback((recordEndEntryKey?: string) => {
    detachWindowListenersRef.current()
    liveRef.current.clearHoverOpenTimer()
    pendingRef.current = null
    activeRef.current = null
    if (recordEndEntryKey) {
      recentDragEndRef.current = {
        entryKey: recordEndEntryKey,
        endedAtMs: performance.now(),
        consumedTileClick: false,
      }
    }
    updateUiStateIfChanged(null)
  }, [updateUiStateIfChanged])

  const commitActiveDrag = React.useCallback((session: ActiveDragSession, finalFrame: UnifiedDragFrame | null) => {
    if (!finalFrame) return
    const target = finalFrame.target
    const entity = session.entity
    const current = liveRef.current

    switch (target.kind) {
      case 'desktop-ctrl-idle':
        return

      case 'desktop-cell': {
        const desktopSurface = desktopGridApiRef.current?.getSurfaceSnapshot()
        if (!desktopSurface) return
        if (entity.sourceSurface === 'desktop') {
          const nextLayouts = resolveFolderGridDragLayout(
            desktopSurface.items,
            desktopSurface.baseLayouts,
            entity.entryKey,
            target.layout,
            desktopSurface.columnCount,
          )
          const patches = diffFolderGridLayouts(desktopSurface.baseLayouts, nextLayouts)
            .map(toDesktopGridLayoutPatch)
            .filter((patch): patch is DesktopGridLayoutPatch => Boolean(patch))
          if (patches.length) void current.saveDesktopLayouts(patches)
          return
        }
        const nextItems = desktopSurface.items.some(item => item.id === entity.entryKey)
          ? desktopSurface.items
          : [...desktopSurface.items, { id: entity.entryKey }]
        const nextLayouts = resolveFolderGridDragLayout(
          nextItems,
          desktopSurface.baseLayouts,
          entity.entryKey,
          target.layout,
          desktopSurface.columnCount,
        )
        const patches = diffFolderGridLayouts(desktopSurface.baseLayouts, nextLayouts)
          .map(toDesktopGridLayoutPatch)
          .filter((patch): patch is DesktopGridLayoutPatch => Boolean(patch))
        if (patches.length) {
          void current.extractContainerItemToDesktop(entity.sourceContainerId, entity.item.id, patches)
        }
        return
      }

      case 'desktop-folder-icon': {
        if (entity.kind !== 'item') return
        if (entity.sourceSurface === 'container' && entity.sourceContainerId === target.containerId) return
        void current.saveItemContainer([entity.item.id], target.containerId)
        if (entity.sourceSurface === 'container') current.setContainerView(null)
        return
      }

      case 'desktop-merge-item': {
        if (entity.kind !== 'item') return
        if (entity.sourceSurface === 'container') current.setContainerView(null)
        void current.createContainerFromItems(entity.item.id, target.targetItemId, target.layout)
        return
      }

      case 'container-cell': {
        if (entity.kind !== 'item') return
        const containerSurface = containerGridApiByIdRef.current.get(target.containerId)?.getSurfaceSnapshot()
        if (!containerSurface) {
          if (target.isExternalDrop) void current.saveItemContainer([entity.item.id], target.containerId)
          return
        }
        const nextItems = containerSurface.items.some(item => item.id === entity.item.id)
          ? containerSurface.items
          : [...containerSurface.items, { id: entity.item.id }]
        const nextLayouts = resolveFolderGridDragLayout(
          nextItems,
          containerSurface.baseLayouts,
          entity.item.id,
          target.layout,
          containerSurface.columnCount,
        )
        const placements: ContainerGridPlacement[] = Array.from(nextLayouts, ([id, layout]) => ({ id, layout }))
        if (target.isExternalDrop) {
          void current.placeContainerItems(target.containerId, entity.item.id, placements)
          const targetContainer = current.docRef.current.containers.find(c => c.id === target.containerId) || null
          if (targetContainer) current.setContainerView(targetContainer)
          return
        }
        const diffs = diffFolderGridLayouts(containerSurface.baseLayouts, nextLayouts)
        if (diffs.length) void current.placeContainerItems(target.containerId, null, placements)
      }
    }
  }, [])

  const handlersRef = React.useRef<{
    onPointerMove: (event: PointerEvent) => void
    onPointerUp: (event: PointerEvent) => void
    onPointerCancel: (event: PointerEvent) => void
    onKeyDown: (event: KeyboardEvent) => void
    onKeyUp: (event: KeyboardEvent) => void
    onWheel: (event: WheelEvent) => void
    onBlur: () => void
  } | null>(null)

  if (!handlersRef.current) {
    handlersRef.current = {
      onPointerMove: (event: PointerEvent) => {
        const active = activeRef.current
        if (active) {
          if (event.pointerId !== active.pointerId) return
          event.preventDefault()
          active.lastClientX = event.clientX
          active.lastClientY = event.clientY
          active.ctrlKey = event.ctrlKey
          const viewport = active.activeVisualSurface === 'container'
            ? readOpenContainerSurface(active)?.scrollViewport ?? null
            : desktopGridApiRef.current?.getSurfaceSnapshot()?.scrollViewport ?? null
          applyEdgeAutoScroll(viewport, event.clientY)
          evaluateActiveSessionRef.current()
          return
        }

        const pending = pendingRef.current
        if (!pending || event.pointerId !== pending.pointerId) return
        const distance = Math.hypot(event.clientX - pending.startClientX, event.clientY - pending.startClientY)
        if (distance < DRAG_ACTIVATION_DISTANCE_PX) return

        event.preventDefault()
        const initialSurface: DragVisualSurface = pending.entity.sourceSurface === 'container' ? 'container' : 'desktop'
        const session: ActiveDragSession = {
          pointerId: pending.pointerId,
          entity: pending.entity,
          grabRatio: pending.grabRatio,
          ctrlKey: event.ctrlKey,
          lastClientX: event.clientX,
          lastClientY: event.clientY,
          hasExitedSourceContainer: false,
          hoverOpenedContainerId: null,
          hoverOpenAnchorRect: null,
          hasEnteredHoverContainer: false,
          activeVisualSurface: initialSurface,
          lastFrame: null,
        }
        pendingRef.current = null
        activeRef.current = session
        updatePortalCardTransform(session, initialSurface)
        evaluateActiveSessionRef.current()
      },
      onPointerUp: (event: PointerEvent) => {
        const active = activeRef.current
        if (active) {
          if (event.pointerId !== active.pointerId) return
          active.lastClientX = event.clientX
          active.lastClientY = event.clientY
          active.ctrlKey = event.ctrlKey
          const finalFrame = evaluateActiveSessionRef.current()
          const entryKey = active.entity.entryKey
          resetDragState(entryKey)
          commitActiveDrag(active, finalFrame)
          return
        }
        const pending = pendingRef.current
        if (pending && event.pointerId === pending.pointerId) {
          resetDragState()
        }
      },
      onPointerCancel: (event: PointerEvent) => {
        const active = activeRef.current
        if (active && event.pointerId === active.pointerId) {
          resetDragState(active.entity.entryKey)
          return
        }
        const pending = pendingRef.current
        if (pending && event.pointerId === pending.pointerId) {
          resetDragState()
        }
      },
      onKeyDown: (event: KeyboardEvent) => {
        const active = activeRef.current
        if (!active) return
        if (event.key === 'Escape') {
          event.preventDefault()
          event.stopPropagation()
          resetDragState(active.entity.entryKey)
          return
        }
        if (event.ctrlKey !== active.ctrlKey) {
          active.ctrlKey = event.ctrlKey
          evaluateActiveSessionRef.current()
        }
      },
      onKeyUp: (event: KeyboardEvent) => {
        const active = activeRef.current
        if (!active) return
        if (event.ctrlKey !== active.ctrlKey) {
          active.ctrlKey = event.ctrlKey
          evaluateActiveSessionRef.current()
        }
      },
      onWheel: (event: WheelEvent) => {
        const active = activeRef.current
        if (!active) return
        if (event.ctrlKey || active.ctrlKey) {
          event.preventDefault()
          event.stopImmediatePropagation()
          return
        }
        const viewport = active.activeVisualSurface === 'container'
          ? readOpenContainerSurface(active)?.scrollViewport ?? null
          : desktopGridApiRef.current?.getSurfaceSnapshot()?.scrollViewport ?? null
        if (!viewport) return
        const maxScrollTop = viewport.scrollHeight - viewport.clientHeight
        if (maxScrollTop <= 1) return
        const previousTop = viewport.scrollTop
        viewport.scrollTop = Math.max(0, Math.min(maxScrollTop, previousTop + wheelDeltaY(event, viewport.clientHeight)))
        if (viewport.scrollTop !== previousTop) {
          event.preventDefault()
          evaluateActiveSessionRef.current()
        }
      },
      onBlur: () => {
        const active = activeRef.current
        if (active) resetDragState(active.entity.entryKey)
        else if (pendingRef.current) resetDragState()
      },
    }
  }

  const attachWindowListeners = React.useCallback(() => {
    if (windowListenersAttachedRef.current || !handlersRef.current) return
    const h = handlersRef.current
    window.addEventListener('pointermove', h.onPointerMove, { passive: false })
    window.addEventListener('pointerup', h.onPointerUp)
    window.addEventListener('pointercancel', h.onPointerCancel)
    window.addEventListener('keydown', h.onKeyDown, { capture: true })
    window.addEventListener('keyup', h.onKeyUp, { capture: true })
    window.addEventListener('wheel', h.onWheel, { capture: true, passive: false })
    window.addEventListener('blur', h.onBlur)
    windowListenersAttachedRef.current = true
  }, [])

  const detachWindowListeners = React.useCallback(() => {
    if (!windowListenersAttachedRef.current || !handlersRef.current) return
    const h = handlersRef.current
    window.removeEventListener('pointermove', h.onPointerMove)
    window.removeEventListener('pointerup', h.onPointerUp)
    window.removeEventListener('pointercancel', h.onPointerCancel)
    window.removeEventListener('keydown', h.onKeyDown, { capture: true })
    window.removeEventListener('keyup', h.onKeyUp, { capture: true })
    window.removeEventListener('wheel', h.onWheel, { capture: true })
    window.removeEventListener('blur', h.onBlur)
    windowListenersAttachedRef.current = false
  }, [])
  detachWindowListenersRef.current = detachWindowListeners

  const beginCandidateDrag = React.useCallback((
    event: React.PointerEvent<HTMLElement>,
    entity: DraggedEntity,
  ) => {
    if (event.button !== 0 || isNoDragPointerTarget(event.target)) return
    recentDragEndRef.current = null
    const rect = toRectLike(event.currentTarget.getBoundingClientRect())
    pendingRef.current = {
      pointerId: event.pointerId,
      startClientX: event.clientX,
      startClientY: event.clientY,
      entity,
      grabRatio: computeGrabRatio(event.clientX, event.clientY, rect),
      ctrlKey: event.ctrlKey,
    }
    attachWindowListeners()
  }, [attachWindowListeners])

  const handleDesktopTilePointerDown = React.useCallback((
    entry: DesktopGridEntry,
    event: React.PointerEvent<HTMLElement>,
  ) => {
    if (entry.kind === 'item') {
      if (!entry.item) return
      beginCandidateDrag(event, {
        kind: 'item',
        entryKey: desktopEntryKey('item', entry.id),
        item: entry.item,
        sourceSurface: 'desktop',
      })
      return
    }
    if (!entry.container) return
    const previewItems = liveRef.current.docRef.current.items.filter(item => item.containerId === entry.id).slice(0, 4)
    beginCandidateDrag(event, {
      kind: 'container',
      entryKey: desktopEntryKey('container', entry.id),
      container: entry.container,
      itemCount: entry.itemCount || 0,
      previewItems,
      sourceSurface: 'desktop',
    })
  }, [beginCandidateDrag])

  const handleContainerTilePointerDown = React.useCallback((
    containerId: string,
    item: CollectionItem,
    event: React.PointerEvent<HTMLElement>,
  ) => {
    if (item.containerId !== containerId) return
    beginCandidateDrag(event, {
      kind: 'item',
      entryKey: desktopEntryKey('item', item.id),
      item,
      sourceSurface: 'container',
      sourceContainerId: containerId,
    })
  }, [beginCandidateDrag])

  const handleDesktopGridReady = React.useCallback((api: DesktopGridApi | null) => {
    desktopGridApiRef.current = api
  }, [])

  const handleContainerGridReady = React.useCallback((containerId: string, api: ContainerGridApi | null) => {
    if (api) {
      containerGridApiByIdRef.current.set(containerId, api)
      if (activeRef.current?.hoverOpenedContainerId === containerId) {
        evaluateActiveSessionRef.current()
      }
      return
    }
    containerGridApiByIdRef.current.delete(containerId)
  }, [])

  const latestContainerGridApi = React.useCallback((containerId: string): ContainerGridApi | null => {
    return containerGridApiByIdRef.current.get(containerId) || null
  }, [])

  const consumeSuppressedClick = React.useCallback((entryKey: string): boolean => {
    const recent = recentDragEndRef.current
    if (!recent || recent.consumedTileClick || recent.entryKey !== entryKey) return false
    if (performance.now() - recent.endedAtMs > CLICK_SUPPRESSION_WINDOW_MS) {
      recentDragEndRef.current = null
      return false
    }
    recent.consumedTileClick = true
    return true
  }, [])

  const shouldIgnoreOverlayBackdropClick = React.useCallback((): boolean => {
    if (activeRef.current) return true
    const recent = recentDragEndRef.current
    if (!recent) return false
    if (performance.now() - recent.endedAtMs > CLICK_SUPPRESSION_WINDOW_MS) {
      recentDragEndRef.current = null
      return false
    }
    return true
  }, [])

  const cancelDrag = React.useCallback(() => {
    if (activeRef.current || pendingRef.current) resetDragState()
  }, [resetDragState])

  const hoverOpenedContainer = React.useMemo(
    () => (dragUiState?.hoverOpenedContainerId
      ? options.doc.containers.find(container => container.id === dragUiState.hoverOpenedContainerId) ?? null
      : null),
    [dragUiState?.hoverOpenedContainerId, options.doc.containers],
  )

  const isSourceContainerSoftClosed = Boolean(
    dragUiState?.hasExitedSourceContainer &&
    dragUiState.entity.sourceSurface === 'container' &&
    !hoverOpenedContainer,
  )

  return {
    containerMetrics,
    dragUiState,
    hoverOpenedContainer,
    isDragging: Boolean(dragUiState),
    isSourceContainerSoftClosed,
    desktopGridApiRef,
    portalCardRef,
    latestCardPosRef,
    cancelDrag,
    consumeSuppressedClick,
    shouldIgnoreOverlayBackdropClick,
    handleDesktopGridReady,
    handleContainerGridReady,
    latestContainerGridApi,
    handleDesktopTilePointerDown,
    handleContainerTilePointerDown,
  }
}
