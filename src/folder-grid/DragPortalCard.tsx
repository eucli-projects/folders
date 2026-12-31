import * as React from 'react'
import { createPortal } from 'react-dom'
import { Box } from '@mui/material'
import { categoryDefinition, targetKindDefinition } from '../categoryRegistry'
import type { CategoryWorkspace, DesktopGridEntry } from '../types'
import { CollectionItemIconTile } from './CollectionItemIconTile'
import { DesktopGridIcon } from './DesktopGridIcon'
import { DESKTOP_ICON_DRAG_SHADOW } from './desktopIconTokens'
import type { FolderGridMetrics } from './iconLayout'
import type { DragVisualSurface, DraggedEntity } from './unifiedDragState'

const noop = () => {}

type Props = {
  assetUrl?(assetId: string): string | null
  activeVisualSurface: DragVisualSurface
  cardRef: React.RefObject<HTMLDivElement>
  containerMetrics: FolderGridMetrics
  desktopMetrics: FolderGridMetrics
  entity: DraggedEntity
  latestPositionRef: React.MutableRefObject<{ left: number; top: number }>
  workspace: CategoryWorkspace
}

export function DragPortalCard(props: Props): React.ReactNode {
  if (typeof document === 'undefined') return null

  const activeMetrics = props.entity.kind === 'container'
    ? props.desktopMetrics
    : props.activeVisualSurface === 'container'
      ? props.containerMetrics
      : props.desktopMetrics
  const pos = props.latestPositionRef.current

  const content = props.entity.kind === 'container'
    ? renderDraggedContainer(props.entity, props.workspace, props.desktopMetrics, props.assetUrl)
    : renderDraggedItem(props.entity.item, props.workspace, props.activeVisualSurface, activeMetrics, props.assetUrl)

  return createPortal(
    <Box
      ref={props.cardRef}
      aria-hidden="true"
      data-drag-portal-card="true"
      data-drag-surface={props.activeVisualSurface}
      style={{
        transform: `translate3d(${pos.left}px, ${pos.top}px, 0)`,
      }}
      sx={{
        position: 'fixed',
        top: 0,
        left: 0,
        zIndex: theme => theme.zIndex.modal + 10,
        pointerEvents: 'none',
        willChange: 'transform',
      }}
    >
      <Box
        sx={{
          width: activeMetrics.itemWidth,
          height: activeMetrics.itemHeight,
          transition: 'width 160ms cubic-bezier(0.22, 1, 0.36, 1), height 160ms cubic-bezier(0.22, 1, 0.36, 1)',
          filter: `drop-shadow(${DESKTOP_ICON_DRAG_SHADOW})`,
        }}
      >
        {content}
      </Box>
    </Box>,
    document.body,
  )
}

function renderDraggedContainer(
  entity: Extract<DraggedEntity, { kind: 'container' }>,
  workspace: CategoryWorkspace,
  metrics: FolderGridMetrics,
  assetUrl?: (assetId: string) => string | null,
): React.ReactNode {
  const entry: DesktopGridEntry = {
    kind: 'container',
    id: entity.container.id,
    name: entity.container.name,
    layout: entity.container.layout,
    container: entity.container,
    itemCount: entity.itemCount,
  }
  return (
    <DesktopGridIcon
      assetUrl={assetUrl}
      dragging
      entry={entry}
      metrics={metrics}
      workspace={workspace}
      onContextMenu={noop}
      onOpen={noop}
    />
  )
}

function renderDraggedItem(
  item: Extract<DraggedEntity, { kind: 'item' }>['item'],
  workspace: CategoryWorkspace,
  surface: DragVisualSurface,
  metrics: FolderGridMetrics,
  assetUrl?: (assetId: string) => string | null,
): React.ReactNode {
  const sourceCategory = surface === 'desktop' && categoryDefinition(workspace.id).allowedTargetKinds.length > 1
    ? targetKindDefinition(item.target.kind)
    : null
  return (
    <CollectionItemIconTile
      assetUrl={assetUrl}
      dragging
      item={item}
      metrics={metrics}
      sourceCategory={sourceCategory}
      variant={surface}
      onContextMenu={noop}
      onOpen={noop}
    />
  )
}
