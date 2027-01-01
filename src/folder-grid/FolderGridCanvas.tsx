import * as React from 'react'
import AddRoundedIcon from '@mui/icons-material/AddRounded'
import { Box, Button, Paper, Stack, Typography, alpha } from '@mui/material'
import type { ViewCategoryDefinition } from '../categoryRegistry'
import type { CategoryWorkspace, ContextMenuState, DesktopGridEntry, DesktopIconLayout, Phase } from '../types'
import { ScrollArea } from '../shared/scroll-area'
import { isInteractiveTarget } from '../utils'
import { DesktopGridIcon, type DesktopGridIconTargetState } from './DesktopGridIcon'
import { desktopEntryKey, type DesktopGridLayoutPatch } from './desktopEntries'
import { createFolderGridMetrics } from './iconLayout'
import { collectGridNavNodes } from './keyboardNavigation'
import {
  buildFolderGridLayoutMap,
  getFolderGridCanvasHeight,
  getFolderGridColumnCount,
  getFolderGridPixelRect,
  getFolderGridTrackWidth,
  type FolderGridLayoutSource,
} from './layout'
import type { DesktopGridApi, UnifiedDragUiState } from './useUnifiedDesktopDrag'

const noop = () => {}

type Props = {
  category: ViewCategoryDefinition
  workspace: CategoryWorkspace
  entries: DesktopGridEntry[]
  allEntries: DesktopGridEntry[]
  iconLayout: DesktopIconLayout
  phase: Phase
  search: string
  assetUrl?(assetId: string): string | null
  dragUiState?: UnifiedDragUiState | null
  consumeSuppressedClick?(entryKey: string): boolean
  onTilePointerDown?(entry: DesktopGridEntry, event: React.PointerEvent<HTMLElement>): void
  onAdd(): void
  onOpen(entry: DesktopGridEntry): void
  onContextMenu(menu: NonNullable<ContextMenuState>): void
  onReady?(api: DesktopGridApi | null): void
  keyboardSelectedKey?: string | null
}

export type { DesktopGridApi, DesktopGridLayoutPatch }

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

function resolveTileTargetState(
  dragUiState: UnifiedDragUiState | null | undefined,
  entry: DesktopGridEntry,
  entryKey: string,
): DesktopGridIconTargetState {
  const target = dragUiState?.target
  if (!target) return null
  if (target.kind === 'desktop-folder-icon' && entry.kind === 'container' && entry.id === target.containerId) {
    return 'folder-accept'
  }
  if (target.kind === 'desktop-merge-item' && entry.kind === 'item' && entry.id === target.targetItemId) {
    return 'merge'
  }
  if (target.kind === 'desktop-cell' && target.occupantKey === entryKey) {
    return 'swap'
  }
  return null
}

export function FolderGridCanvas(props: Props): React.ReactNode {
  const layoutItems = React.useMemo<FolderGridLayoutSource[]>(
    () => props.allEntries.map(entry => ({ id: desktopEntryKey(entry.kind, entry.id), layout: entry.layout })),
    [props.allEntries],
  )
  const renderedItemIds = React.useMemo(
    () => props.entries.map(entry => desktopEntryKey(entry.kind, entry.id)),
    [props.entries],
  )
  const visibleEntryByKey = React.useMemo(
    () => new Map(props.entries.map(entry => [desktopEntryKey(entry.kind, entry.id), entry])),
    [props.entries],
  )
  const metrics = React.useMemo(() => createFolderGridMetrics(props.iconLayout), [props.iconLayout])

  const [measureNode, setMeasureNode] = React.useState<HTMLDivElement | null>(null)
  const [gridNode, setGridNode] = React.useState<HTMLDivElement | null>(null)
  const [containerWidth, setContainerWidth] = React.useState(0)
  const viewportRef = React.useRef<HTMLDivElement | null>(null)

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
      getNavNodes: () => collectGridNavNodes(renderedItemIds, baseLayouts),
      scrollEntryIntoView: key => {
        const tile = Array.from(gridNode.children).find(
          (child): child is HTMLElement => child instanceof HTMLElement && child.dataset.entryKey === key,
        )
        tile?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      },
      getSurfaceSnapshot: () => {
        const gridRect = toRectLike(gridNode.getBoundingClientRect())
        const boundsEl = viewportRef.current || gridNode.parentElement
        const boundsRect = boundsEl ? toRectLike(boundsEl.getBoundingClientRect()) : gridRect
        return {
          gridRect,
          boundsRect,
          scrollViewport: viewportRef.current,
          columnCount,
          metrics,
          items: layoutItems,
          baseLayouts,
          visibleEntryByKey,
        }
      },
    })
    return () => props.onReady?.(null)
  }, [baseLayouts, columnCount, gridNode, layoutItems, metrics, props.onReady, renderedItemIds, visibleEntryByKey])

  const openDesktopContextMenu: React.MouseEventHandler<HTMLDivElement> = event => {
    if (event.defaultPrevented || isInteractiveTarget(event.target)) return
    event.preventDefault()
    event.stopPropagation()
    props.onContextMenu({ kind: 'desktop', x: event.clientX, y: event.clientY })
  }

  const dragUiState = props.dragUiState || null
  const isExternalDesktopDrag = Boolean(dragUiState && dragUiState.entity.sourceSurface === 'container' && dragUiState.hasExitedSourceContainer)

  if (!props.entries.length && !isExternalDesktopDrag) {
    return (
      <ScrollArea sx={{ flex: 1, minHeight: 0 }} viewportSx={{ p: { xs: 1.5, sm: 2 }, pt: 1 }} onContextMenu={openDesktopContextMenu}>
        <EmptyState category={props.category} phase={props.phase} search={props.search} onAdd={props.onAdd} />
      </ScrollArea>
    )
  }

  const desktopDropTarget = dragUiState?.target.kind === 'desktop-cell' ? dragUiState.target : null
  const emptyCellIndicatorRect = desktopDropTarget && !desktopDropTarget.occupantKey
    ? getFolderGridPixelRect(desktopDropTarget.layout, metrics)
    : null

  const draggedDesktopEntryKey = dragUiState?.entity.sourceSurface === 'desktop' ? dragUiState.entity.entryKey : null
  const originGhostEntry = draggedDesktopEntryKey ? visibleEntryByKey.get(draggedDesktopEntryKey) ?? null : null
  const originGhostLayout = draggedDesktopEntryKey ? baseLayouts.get(draggedDesktopEntryKey) ?? null : null
  const originGhostRect = originGhostEntry && originGhostLayout ? getFolderGridPixelRect(originGhostLayout, metrics) : null

  const heightLayouts = desktopDropTarget ? [...baseLayouts.values(), desktopDropTarget.layout] : baseLayouts.values()
  const canvasHeight = getFolderGridCanvasHeight(heightLayouts, metrics)

  return (
    <ScrollArea
      component="section"
      ariaLabel={`${props.category.label}收藏图标布局`}
      viewportRef={viewportRef}
      sx={{ flex: 1, minHeight: 0 }}
      viewportSx={{ px: { xs: 1, sm: 1.5 }, pb: { xs: 1.5, sm: 2 }, pt: 1 }}
      onContextMenu={openDesktopContextMenu}
    >
      <Box ref={handleMeasureRef} sx={{ width: '100%' }}>
        <Box
          ref={setGridNode}
          sx={{
            position: 'relative',
            width: containerWidth > 0 ? Math.min(containerWidth, trackWidth) : '100%',
            mx: 'auto',
            minHeight: canvasHeight,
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
                borderRadius: '16px',
                bgcolor: 'rgba(59, 130, 246, 0.14)',
                boxShadow: 'inset 0 0 0 2px rgba(147, 197, 253, 0.62)',
                backdropFilter: 'blur(6px)',
              }}
            />
          </Box>
        ) : null}

        {originGhostEntry && originGhostRect ? (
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
            <DesktopGridIcon
              assetUrl={props.assetUrl}
              dragging={false}
              entry={originGhostEntry}
              metrics={metrics}
              workspace={props.workspace}
              onContextMenu={noop}
              onOpen={noop}
            />
          </Box>
        ) : null}

        {containerWidth > 0 ? props.entries.map(entry => {
          const key = desktopEntryKey(entry.kind, entry.id)
          const baseLayout = baseLayouts.get(key)
          if (!baseLayout) return null
          const isDragged = draggedDesktopEntryKey === key
          const renderLayout = isDragged && desktopDropTarget ? desktopDropTarget.layout : baseLayout
          const rect = getFolderGridPixelRect(renderLayout, metrics)
          const targetState = isDragged ? null : resolveTileTargetState(dragUiState, entry, key)

          return (
            <Box
              key={key}
              data-entry-key={key}
              data-keyboard-selected={props.keyboardSelectedKey === key ? 'true' : undefined}
              onPointerDown={event => props.onTilePointerDown?.(entry, event)}
              sx={{
                position: 'absolute',
                top: 0,
                left: 0,
                display: 'block',
                width: rect.width,
                height: rect.height,
                minWidth: 0,
                minHeight: 0,
                boxSizing: 'border-box',
                transform: `translate3d(${rect.left}px, ${rect.top}px, 0)`,
                transition: isDragged ? 'none' : 'transform 200ms cubic-bezier(0.22, 1, 0.36, 1)',
                opacity: isDragged ? 0 : 1,
                pointerEvents: isDragged ? 'none' : 'auto',
                willChange: dragUiState ? 'transform' : undefined,
                zIndex: targetState ? 3 : props.keyboardSelectedKey === key ? 2 : 1,
              }}
            >
              <DesktopGridIcon
                assetUrl={props.assetUrl}
                dragging={false}
                dragTargetState={targetState}
                entry={entry}
                metrics={metrics}
                selected={props.keyboardSelectedKey === key}
                workspace={props.workspace}
                onOpen={() => {
                  if (!props.consumeSuppressedClick?.(key)) props.onOpen(entry)
                }}
                onContextMenu={(x, y) => props.onContextMenu({ kind: 'entry', entry: visibleEntryByKey.get(key) || entry, x, y })}
              />
            </Box>
          )
        }) : null}
        </Box>
      </Box>
    </ScrollArea>
  )
}

function EmptyState(props: { category: ViewCategoryDefinition; phase: Phase; search: string; onAdd(): void }) {
  const EmptyIcon = props.category.icon
  return (
    <Paper elevation={0} sx={{ minHeight: '100%', p: { xs: 3, sm: 5 }, borderRadius: 4, display: 'grid', placeItems: 'center', textAlign: 'center', bgcolor: 'transparent', boxShadow: 'none' }}>
      <Stack spacing={1.5} alignItems="center" sx={{ maxWidth: 420 }}>
        <Box sx={{ width: 72, height: 72, borderRadius: 4, display: 'grid', placeItems: 'center', color: 'primary.main', bgcolor: theme => alpha(theme.palette.primary.main, 0.1) }}>
          <EmptyIcon fontSize="large" />
        </Box>
        <Typography variant="h2">{props.search ? `未找到匹配的${props.category.label}` : props.category.emptyTitle}</Typography>
        <Typography color="text.secondary">{props.search ? '换个关键词试试，或者添加新的收藏项目。' : props.category.emptyDescription}</Typography>
        <Button variant="contained" startIcon={<AddRoundedIcon />} onClick={props.onAdd} disabled={props.phase !== 'ready'}>{props.category.addLabel}</Button>
      </Stack>
    </Paper>
  )
}
