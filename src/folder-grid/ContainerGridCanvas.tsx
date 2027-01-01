import * as React from 'react'
import LogoutRoundedIcon from '@mui/icons-material/LogoutRounded'
import { Box } from '@mui/material'
import type { CollectionItem } from '../types'
import { CollectionItemIconTile, type CollectionItemDragTargetState } from './CollectionItemIconTile'
import { desktopEntryKey } from './desktopEntries'
import { DEFAULT_CONTAINER_ICON_LAYOUT, createFolderGridMetrics, type FolderGridMetrics } from './iconLayout'
import { collectGridNavNodes } from './keyboardNavigation'
import {
  buildFolderGridLayoutMap,
  getFolderGridCanvasHeight,
  getFolderGridColumnCount,
  getFolderGridPixelRect,
  getFolderGridTrackWidth,
  type FolderGridLayoutSource,
} from './layout'
import type { ContainerGridApi, ContainerGridPlacement, UnifiedDragUiState } from './useUnifiedDesktopDrag'

const noop = () => {}

type Props = {
  assetUrl?(assetId: string): string | null
  containerId: string
  dropTargetActive?: boolean
  dragUiState?: UnifiedDragUiState | null
  items: CollectionItem[]
  keyboardSelectedItemId?: string | null
  panelRef: React.RefObject<HTMLDivElement>
  viewportRef: React.RefObject<HTMLDivElement>
  consumeSuppressedClick?(entryKey: string): boolean
  onTilePointerDown?(item: CollectionItem, event: React.PointerEvent<HTMLElement>): void
  onContextMenu(item: CollectionItem, x: number, y: number): void
  onOpenItem(item: CollectionItem): void
  onRemoveItem(item: CollectionItem): void
  onReady?(api: ContainerGridApi | null): void
}

export type { ContainerGridApi, ContainerGridPlacement }

function toRectLike(rect: DOMRect) {
  return {
    left: rect.left,
    top: rect.top,
    right: rect.right,
    bottom: rect.bottom,
    width: rect.width,
    height: rect.height,
  }
}

export function ContainerGridCanvas(props: Props): React.ReactNode {
  const layoutItems = React.useMemo<FolderGridLayoutSource[]>(
    () => props.items.map(item => ({ id: item.id, layout: item.containerLayout })),
    [props.items],
  )
  const itemById = React.useMemo(() => new Map(props.items.map(item => [item.id, item])), [props.items])
  const metrics = React.useMemo(() => createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT), [])

  const [measureNode, setMeasureNode] = React.useState<HTMLDivElement | null>(null)
  const [gridNode, setGridNode] = React.useState<HTMLDivElement | null>(null)
  const [containerWidth, setContainerWidth] = React.useState(0)

  const handleMeasureRef = React.useCallback((node: HTMLDivElement | null) => {
    setMeasureNode(node)
    setContainerWidth(node ? Math.max(0, node.clientWidth) : 0)
  }, [])

  React.useLayoutEffect(() => {
    if (!measureNode) {
      setContainerWidth(0)
      return undefined
    }
    const updateWidth = () => setContainerWidth(prev => {
      const next = Math.max(0, measureNode.clientWidth)
      return prev === next ? prev : next
    })
    updateWidth()
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', updateWidth)
      return () => window.removeEventListener('resize', updateWidth)
    }
    const observer = new ResizeObserver(updateWidth)
    observer.observe(measureNode)
    return () => observer.disconnect()
  }, [measureNode])

  const columnCount = React.useMemo(() => getFolderGridColumnCount(containerWidth, metrics), [containerWidth, metrics])
  const trackWidth = React.useMemo(() => getFolderGridTrackWidth(columnCount, metrics), [columnCount, metrics])
  const baseLayouts = React.useMemo(() => buildFolderGridLayoutMap(layoutItems, columnCount), [columnCount, layoutItems])

  React.useLayoutEffect(() => {
    if (!props.onReady) return undefined
    if (!gridNode) {
      props.onReady(null)
      return undefined
    }
    props.onReady({
      getNavNodes: () => collectGridNavNodes(layoutItems.map(item => item.id), baseLayouts),
      scrollItemIntoView: itemId => {
        const tile = Array.from(gridNode.children).find(
          (child): child is HTMLElement => child instanceof HTMLElement && child.dataset.entryKey === itemId,
        )
        tile?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      },
      getSurfaceSnapshot: () => {
        const gridRect = toRectLike(gridNode.getBoundingClientRect())
        const panelEl = props.panelRef.current || gridNode.parentElement
        const panelRect = panelEl ? toRectLike(panelEl.getBoundingClientRect()) : gridRect
        return {
          panelRect,
          gridRect,
          boundsRect: panelRect,
          scrollViewport: props.viewportRef.current,
          columnCount,
          metrics,
          items: layoutItems,
          baseLayouts,
        }
      },
    })
    return () => props.onReady?.(null)
  }, [baseLayouts, columnCount, gridNode, layoutItems, metrics, props.onReady, props.panelRef, props.viewportRef])

  const dragUiState = props.dragUiState || null
  const containerDropTarget = dragUiState?.target.kind === 'container-cell' && dragUiState.target.containerId === props.containerId
    ? dragUiState.target
    : null
  const emptyCellIndicatorRect = containerDropTarget && !containerDropTarget.occupantItemId
    ? getFolderGridPixelRect(containerDropTarget.layout, metrics)
    : null

  const draggedOwnItemId = dragUiState?.entity.sourceSurface === 'container' &&
    dragUiState.entity.sourceContainerId === props.containerId &&
    (!dragUiState.hasExitedSourceContainer || dragUiState.hoverOpenedContainerId === props.containerId)
    ? dragUiState.entity.item.id
    : null
  const originGhostItem = draggedOwnItemId ? itemById.get(draggedOwnItemId) ?? null : null
  const originGhostLayout = draggedOwnItemId ? baseLayouts.get(draggedOwnItemId) ?? null : null
  const originGhostRect = originGhostItem && originGhostLayout ? getFolderGridPixelRect(originGhostLayout, metrics) : null

  const heightLayouts = containerDropTarget ? [...baseLayouts.values(), containerDropTarget.layout] : baseLayouts.values()
  const canvasHeight = getFolderGridCanvasHeight(heightLayouts, metrics)

  return (
    <Box
      ref={handleMeasureRef}
      sx={{
        width: '100%',
        minHeight: Math.max(canvasHeight, 230),
        outline: props.dropTargetActive ? '2px solid rgba(37, 99, 235, 0.32)' : '0 solid transparent',
        outlineOffset: 10,
        borderRadius: '28px',
        transition: 'outline-color .18s ease, outline-width .18s ease',
      }}
    >
      <Box
        ref={setGridNode}
        sx={{
          position: 'relative',
          width: containerWidth > 0 ? Math.min(containerWidth, trackWidth) : '100%',
          mx: 'auto',
          minHeight: Math.max(canvasHeight, 230),
        }}
      >
      {emptyCellIndicatorRect ? (
        <Box
          aria-hidden="true"
          data-drag-drop-indicator="empty-cell"
          sx={{
            position: 'absolute',
            top: 0,
            left: 0,
            width: emptyCellIndicatorRect.width,
            height: emptyCellIndicatorRect.height,
            transform: `translate3d(${emptyCellIndicatorRect.left}px, ${emptyCellIndicatorRect.top}px, 0)`,
            transition: 'transform 140ms cubic-bezier(0.22, 1, 0.36, 1)',
            pointerEvents: 'none',
            zIndex: 0,
            display: 'grid',
            placeItems: 'center',
          }}
        >
          <Box
            sx={{
              width: '100%',
              height: '100%',
              borderRadius: '20px',
              bgcolor: 'rgba(37, 99, 235, 0.09)',
              boxShadow: 'inset 0 0 0 2px rgba(37, 99, 235, 0.34)',
            }}
          />
        </Box>
      ) : null}

      {originGhostItem && originGhostRect ? (
        <Box
          aria-hidden="true"
          data-drag-origin-ghost="true"
          sx={{
            position: 'absolute',
            top: 0,
            left: 0,
            width: originGhostRect.width,
            height: originGhostRect.height,
            transform: `translate3d(${originGhostRect.left}px, ${originGhostRect.top}px, 0)`,
            opacity: 0.22,
            filter: 'grayscale(0.2)',
            pointerEvents: 'none',
            zIndex: 0,
          }}
        >
          <ContainerGridItem
            assetUrl={props.assetUrl}
            dragging={false}
            item={originGhostItem}
            metrics={metrics}
            onContextMenu={noop}
            onOpen={noop}
            onRemove={noop}
          />
        </Box>
      ) : null}

      {containerWidth > 0 ? props.items.map(item => {
        const baseLayout = baseLayouts.get(item.id)
        if (!baseLayout) return null
        const isDragged = draggedOwnItemId === item.id
        const renderLayout = isDragged && containerDropTarget ? containerDropTarget.layout : baseLayout
        const rect = getFolderGridPixelRect(renderLayout, metrics)
        const targetState: CollectionItemDragTargetState = !isDragged && containerDropTarget?.occupantItemId === item.id ? 'swap' : null

        return (
          <Box
            key={item.id}
            data-entry-key={item.id}
            data-container-grid-item="true"
            data-keyboard-selected={props.keyboardSelectedItemId === item.id ? 'true' : undefined}
            onPointerDown={event => props.onTilePointerDown?.(item, event)}
            sx={{
              position: 'absolute',
              top: 0,
              left: 0,
              width: rect.width,
              height: rect.height,
              transform: `translate3d(${rect.left}px, ${rect.top}px, 0)`,
              transition: isDragged ? 'none' : 'transform 200ms cubic-bezier(0.22, 1, 0.36, 1)',
              opacity: isDragged ? 0 : 1,
              pointerEvents: isDragged ? 'none' : 'auto',
              willChange: dragUiState ? 'transform' : undefined,
              zIndex: targetState ? 3 : props.keyboardSelectedItemId === item.id ? 2 : 1,
            }}
          >
            <ContainerGridItem
              assetUrl={props.assetUrl}
              dragging={false}
              dragTargetState={targetState}
              item={itemById.get(item.id) || item}
              metrics={metrics}
              selected={props.keyboardSelectedItemId === item.id}
              onContextMenu={(x, y) => props.onContextMenu(item, x, y)}
              onOpen={() => {
                if (!props.consumeSuppressedClick?.(desktopEntryKey('item', item.id))) props.onOpenItem(item)
              }}
              onRemove={() => props.onRemoveItem(item)}
            />
          </Box>
        )
      }) : null}
      </Box>
    </Box>
  )
}

function ContainerGridItem(props: {
  assetUrl?(assetId: string): string | null
  dragging: boolean
  dragTargetState?: CollectionItemDragTargetState
  item: CollectionItem
  metrics: FolderGridMetrics
  selected?: boolean
  onContextMenu(x: number, y: number): void
  onOpen(): void
  onRemove(): void
}) {
  return (
    <CollectionItemIconTile
      action={{
        ariaLabel: `移出收纳夹：${props.item.name}`,
        icon: <LogoutRoundedIcon fontSize="small" />,
        title: '移出到桌面',
        onClick: props.onRemove,
      }}
      assetUrl={props.assetUrl}
      dragging={props.dragging}
      dragTargetState={props.dragTargetState}
      item={props.item}
      metrics={props.metrics}
      selected={props.selected}
      variant="container"
      onContextMenu={props.onContextMenu}
      onOpen={props.onOpen}
    />
  )
}
