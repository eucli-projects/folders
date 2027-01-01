import * as React from 'react'
import { Box, ButtonBase, Typography } from '@mui/material'
import { categoryDefinition, targetKindDefinition } from '../categoryRegistry'
import type { CategoryWorkspace, DesktopGridEntry } from '../types'
import { CollectionItemIconTile } from './CollectionItemIconTile'
import { DesktopIconVisual } from './DesktopIconVisual'
import type { FolderGridMetrics } from './iconLayout'
import {
  DESKTOP_ICON_DRAG_SHADOW,
  DESKTOP_ICON_TITLE_SHADOW,
} from './desktopIconTokens'

export type DesktopGridIconTargetState = 'swap' | 'folder-accept' | 'merge' | null

type Props = {
  assetUrl?(assetId: string): string | null
  workspace: CategoryWorkspace
  dragging: boolean
  dragTargetState?: DesktopGridIconTargetState
  entry: DesktopGridEntry
  metrics: FolderGridMetrics
  selected?: boolean
  onOpen(): void
  onContextMenu(x: number, y: number): void
}

export function DesktopGridIcon(props: Props): React.ReactNode {
  if (props.entry.kind === 'item') {
    if (!props.entry.item) throw new Error(`desktop item entry missing item: ${props.entry.id}`)
    const targetKindBadge = categoryDefinition(props.workspace.id).allowedTargetKinds.length > 1
      ? targetKindDefinition(props.entry.item.target.kind)
      : null
    return (
      <CollectionItemIconTile
        assetUrl={props.assetUrl}
        dragging={props.dragging}
        dragTargetState={props.dragTargetState === 'swap' || props.dragTargetState === 'merge' ? props.dragTargetState : null}
        item={props.entry.item}
        metrics={props.metrics}
        selected={props.selected}
        sourceCategory={targetKindBadge}
        variant="desktop"
        onContextMenu={props.onContextMenu}
        onOpen={props.onOpen}
      />
    )
  }

  const detailLabel = props.entry.kind === 'container' ? `${props.entry.itemCount || 0} 个项目` : null
  const containerItems = props.entry.kind === 'container' ? props.workspace.items.filter(item => item.containerId === props.entry.id).slice(0, 4) : []
  const isFolderAccept = props.dragTargetState === 'folder-accept'
  const isSwapTarget = props.dragTargetState === 'swap'

  return (
    <Box
      data-drag-target-state={props.dragTargetState || undefined}
      onContextMenu={event => {
        event.preventDefault()
        event.stopPropagation()
        props.onContextMenu(event.clientX, event.clientY)
      }}
      sx={{
        position: 'relative',
        width: props.metrics.itemWidth,
        height: props.metrics.itemHeight,
        cursor: props.dragging ? 'grabbing' : 'grab',
        touchAction: 'none',
        userSelect: 'none',
        transition: props.dragging ? 'none' : 'transform 160ms cubic-bezier(0.22, 1, 0.36, 1), filter 160ms ease',
        transform: props.dragging
          ? 'scale(1.06)'
          : isFolderAccept
            ? 'scale(1.05)'
            : isSwapTarget
              ? 'scale(0.96)'
              : 'scale(1)',
        filter: props.dragging ? `drop-shadow(${DESKTOP_ICON_DRAG_SHADOW})` : 'none',
      }}
    >
      <ButtonBase
        disableRipple
        onClick={props.onOpen}
        aria-label={`打开：${props.entry.name}`}
        data-keyboard-selected={props.selected ? 'true' : undefined}
        title={props.entry.name}
        sx={{
          width: props.metrics.itemWidth,
          height: props.metrics.itemHeight,
          p: 0.5,
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'flex-start',
          alignItems: 'center',
          gap: 0.9,
          borderRadius: '16px',
          color: 'inherit',
          textAlign: 'center',
          bgcolor: isFolderAccept
            ? 'rgba(59, 130, 246, 0.20)'
            : isSwapTarget
              ? 'rgba(255, 255, 255, 0.16)'
              : props.selected
                ? 'rgba(37, 99, 235, 0.28)'
                : 'transparent',
          outline: props.selected && !isFolderAccept && !isSwapTarget
            ? '2px solid rgba(255, 255, 255, 0.96)'
            : 'none',
          outlineOffset: props.selected && !isFolderAccept && !isSwapTarget ? 2 : 0,
          boxShadow: isFolderAccept
            ? 'inset 0 0 0 2px rgba(96, 165, 250, 0.92), 0 16px 34px rgba(37, 99, 235, 0.26)'
            : isSwapTarget
              ? 'inset 0 0 0 1.5px rgba(255, 255, 255, 0.42), 0 8px 20px rgba(15, 23, 42, 0.16)'
              : props.selected
                ? '0 0 0 5px rgba(37, 99, 235, 0.52), 0 14px 30px rgba(15, 23, 42, 0.28)'
                : 'none',
          backdropFilter: isFolderAccept || isSwapTarget || props.selected ? 'blur(8px)' : undefined,
          transition: 'background-color .14s ease, box-shadow .14s ease, outline-color .14s ease',
          '& .desktop-grid-icon-surface': props.selected ? {
            transform: 'translateY(-3px) scale(1.03)',
            boxShadow: '0 18px 34px rgba(15, 23, 42, 0.22)',
          } : undefined,
          '&:hover .desktop-grid-icon-surface': {
            transform: 'translateY(-3px)',
            boxShadow: '0 18px 34px rgba(15, 23, 42, 0.18)',
          },
          '&:active .desktop-grid-icon-surface': {
            transform: 'translateY(0) scale(0.98)',
          },
          '&:focus-visible': {
            outline: '2px solid rgba(255, 255, 255, 0.92)',
            outlineOffset: 3,
            boxShadow: '0 0 0 5px rgba(37, 99, 235, 0.34)',
          },
        }}
      >
        <ContainerFolderPreview
          assetUrl={props.assetUrl}
          dragging={props.dragging}
          items={containerItems}
          metrics={props.metrics}
        />
        <Box sx={{ width: '100%', minWidth: 0, display: 'grid', justifyItems: 'center', gap: 0.35 }}>
          <Typography
            component="span"
            title={props.entry.name}
            sx={{
              maxWidth: '100%',
              color: '#FFFFFF',
              fontSize: props.metrics.titleFontSize,
              fontWeight: 850,
              lineHeight: 1.14,
              letterSpacing: '-0.01em',
              textShadow: DESKTOP_ICON_TITLE_SHADOW,
              overflow: 'hidden',
              display: '-webkit-box',
              WebkitBoxOrient: 'vertical',
              WebkitLineClamp: 2,
              overflowWrap: 'anywhere',
            }}
          >
            {props.entry.name}
          </Typography>
          {detailLabel ? (
            <Typography
              component="span"
              title={detailLabel}
              sx={{
                maxWidth: '86%',
                px: 0.75,
                py: 0.15,
                borderRadius: 999,
                color: '#FFFFFF',
                fontSize: props.metrics.detailFontSize,
                fontWeight: 800,
                lineHeight: 1.35,
                textShadow: '0 1px 2px rgba(15, 23, 42, 0.72)',
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                whiteSpace: 'nowrap',
              }}
            >
              {detailLabel}
            </Typography>
          ) : null}
        </Box>
      </ButtonBase>
    </Box>
  )
}

function ContainerFolderPreview(props: { assetUrl?(assetId: string): string | null; dragging: boolean; items: NonNullable<DesktopGridEntry['item']>[]; metrics: FolderGridMetrics }) {
  const slots = Array.from({ length: 4 }, (_, index) => props.items[index] || null)
  return (
    <Box
      className="desktop-grid-icon-surface"
      sx={{
        width: props.metrics.containerSurfaceSize,
        height: props.metrics.containerSurfaceSize,
        p: `${props.metrics.containerPreviewPadding}px`,
        display: 'grid',
        gridTemplateColumns: 'repeat(2, 1fr)',
        gap: `${props.metrics.containerPreviewGap}px`,
        placeItems: 'center',
        borderRadius: `${props.metrics.containerSurfaceRadius}px`,
        background: 'rgba(246, 249, 250, 0.92)',
        border: '1px solid rgba(255, 255, 255, 0.78)',
        boxShadow: props.dragging ? DESKTOP_ICON_DRAG_SHADOW : '0 18px 34px rgba(15, 23, 42, 0.16), inset 0 1px 0 rgba(255, 255, 255, 0.78)',
        backdropFilter: 'blur(18px) saturate(1.04)',
        WebkitBackdropFilter: 'blur(18px) saturate(1.04)',
        transition: props.dragging ? 'none' : 'transform .18s ease, box-shadow .18s ease',
      }}
    >
      {slots.map((item, index) => item ? (
        <DesktopIconVisual
          key={item.id}
          assetUrl={props.assetUrl}
          glyphSize={Math.round(props.metrics.containerPreviewSize * 0.62)}
          icon={item.icon}
          radius={Math.max(8, Math.round(props.metrics.containerPreviewSize * 0.3))}
          seed={`${item.target.kind}:${item.id}:${item.name}`}
          shadow={false}
          size={props.metrics.containerPreviewSize}
          targetKind={item.target.kind}
        />
      ) : <Box key={`empty-${index}`} sx={{ width: props.metrics.containerPreviewSize, height: props.metrics.containerPreviewSize }} />)}
    </Box>
  )
}
