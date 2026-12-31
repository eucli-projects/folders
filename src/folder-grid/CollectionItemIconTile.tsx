import * as React from 'react'
import { Box, ButtonBase, IconButton, Stack, Typography } from '@mui/material'
import type { SvgIconComponent } from '@mui/icons-material'
import { itemTargetValue } from '../categoryRegistry'
import type { CollectionItem } from '../types'
import { DesktopIconVisual } from './DesktopIconVisual'
import type { FolderGridMetrics } from './iconLayout'
import { DESKTOP_ICON_TITLE_SHADOW } from './desktopIconTokens'

type CollectionItemIconTileVariant = 'desktop' | 'container'
export type CollectionItemDragTargetState = 'swap' | 'merge' | null

type Props = {
  action?: {
    ariaLabel: string
    icon: React.ReactNode
    title: string
    onClick(): void
  }
  assetUrl?(assetId: string): string | null
  dragging: boolean
  dragTargetState?: CollectionItemDragTargetState
  item: CollectionItem
  metrics: FolderGridMetrics
  selected?: boolean
  sourceCategory?: { icon: SvgIconComponent; label: string } | null
  variant: CollectionItemIconTileVariant
  onContextMenu(x: number, y: number): void
  onOpen(): void
}

export function CollectionItemIconTile(props: Props): React.ReactNode {
  const target = itemTargetValue(props.item)
  const isDesktop = props.variant === 'desktop'
  const isMergeTarget = props.dragTargetState === 'merge'
  const isSwapTarget = props.dragTargetState === 'swap'
  const contentWidth = isDesktop ? props.metrics.contentWidth : Math.max(props.metrics.contentWidth, Math.round(props.metrics.itemWidth * 0.84))
  const iconSize = isDesktop ? props.metrics.iconSize : Math.max(props.metrics.iconSize, 76)
  const iconRadius = isDesktop ? props.metrics.iconRadius : Math.max(props.metrics.iconRadius, 22)
  const titleColor = isDesktop ? '#FFFFFF' : 'text.primary'
  const titleShadow = isDesktop ? DESKTOP_ICON_TITLE_SHADOW : 'none'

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
        display: 'grid',
        justifyItems: 'center',
        alignContent: 'start',
        pt: isDesktop ? 0 : 0.5,
        cursor: props.dragging ? 'grabbing' : 'grab',
        touchAction: 'none',
        userSelect: 'none',
        transition: props.dragging ? 'none' : 'transform 160ms cubic-bezier(0.22, 1, 0.36, 1), filter 160ms ease',
        transform: props.dragging
          ? 'scale(1.06)'
          : isMergeTarget
            ? 'scale(1.06)'
            : isSwapTarget
              ? 'scale(0.95)'
              : 'scale(1)',
        '&:hover .collection-icon-action, &:focus-within .collection-icon-action': { opacity: 1, transform: 'translateY(0) scale(1)' },
      }}
    >
      <ButtonBase
        disableRipple
        onClick={props.onOpen}
        aria-label={`打开：${props.item.name}`}
        data-keyboard-selected={props.selected ? 'true' : undefined}
        title={target}
        sx={{
          width: contentWidth,
          minWidth: 0,
          p: 0.5,
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'flex-start',
          alignItems: 'center',
          gap: isDesktop ? 0.9 : 1,
          borderRadius: isDesktop ? 4 : 5,
          color: 'inherit',
          textAlign: 'center',
          bgcolor: isMergeTarget
            ? 'rgba(246, 249, 250, 0.32)'
            : isSwapTarget
              ? (isDesktop ? 'rgba(255, 255, 255, 0.14)' : 'rgba(37, 99, 235, 0.08)')
              : props.selected
                ? (isDesktop ? 'rgba(37, 99, 235, 0.28)' : 'rgba(37, 99, 235, 0.12)')
                : 'transparent',
          outline: isMergeTarget
            ? '2.5px solid rgba(147, 197, 253, 0.98)'
            : isSwapTarget
              ? (isDesktop ? '2px solid rgba(255, 255, 255, 0.72)' : '2px solid rgba(37, 99, 235, 0.55)')
              : props.selected
                ? (isDesktop ? '2px solid rgba(255, 255, 255, 0.96)' : '2px solid rgba(37, 99, 235, 0.92)')
                : 'none',
          outlineOffset: isMergeTarget || isSwapTarget || props.selected ? (isDesktop ? 2 : 3) : 0,
          boxShadow: isMergeTarget
            ? '0 0 0 7px rgba(59, 130, 246, 0.34), 0 18px 38px rgba(37, 99, 235, 0.3)'
            : isSwapTarget
              ? (isDesktop
                  ? '0 0 0 4px rgba(59, 130, 246, 0.22), 0 12px 24px rgba(15, 23, 42, 0.22)'
                  : '0 0 0 4px rgba(37, 99, 235, 0.16)')
              : props.selected
                ? (isDesktop
                    ? '0 0 0 5px rgba(37, 99, 235, 0.52), 0 14px 30px rgba(15, 23, 42, 0.28)'
                    : '0 0 0 5px rgba(37, 99, 235, 0.22), 0 12px 24px rgba(37, 99, 235, 0.16)')
                : 'none',
          backdropFilter: (isMergeTarget || isSwapTarget || props.selected) && isDesktop ? 'blur(10px)' : undefined,
          transition: 'background-color .14s ease, box-shadow .14s ease, outline-color .14s ease',
          '& .desktop-grid-icon-surface': props.selected ? {
            transform: 'translateY(-3px) scale(1.03)',
          } : undefined,
          '& .desktop-grid-source-badge': props.selected ? {
            transform: 'translateY(-3px) scale(1.08)',
            bgcolor: 'rgba(37, 99, 235, 0.92)',
            boxShadow: '0 12px 24px rgba(37, 99, 235, 0.28), 0 8px 18px rgba(15, 23, 42, 0.24)',
          } : undefined,
          '&:hover .desktop-grid-icon-surface': {
            transform: 'translateY(-3px)',
          },
          '&:hover .desktop-grid-source-badge': {
            transform: 'translateY(-3px) scale(1.08)',
            bgcolor: 'rgba(37, 99, 235, 0.92)',
            boxShadow: '0 12px 24px rgba(37, 99, 235, 0.28), 0 8px 18px rgba(15, 23, 42, 0.24)',
          },
          '&:active .desktop-grid-icon-surface': {
            transform: 'translateY(0) scale(0.98)',
          },
          '&:active .desktop-grid-source-badge': {
            transform: 'translateY(0) scale(0.98)',
          },
          '&:focus-visible': {
            outline: isDesktop ? '2px solid rgba(255, 255, 255, 0.92)' : '2px solid rgba(37, 99, 235, 0.75)',
            outlineOffset: isDesktop ? 3 : 4,
            boxShadow: isDesktop ? '0 0 0 5px rgba(37, 99, 235, 0.34)' : 'none',
          },
        }}
      >
        <DesktopIconVisual
          assetUrl={props.assetUrl}
          className="desktop-grid-icon-surface"
          dragging={props.dragging}
          icon={props.item.icon}
          radius={iconRadius}
          seed={`${props.item.target.kind}:${props.item.id}:${props.item.name}`}
          size={iconSize}
          targetKind={props.item.target.kind}
        />
        {props.sourceCategory ? <SourceCategoryBadge icon={props.sourceCategory.icon} label={props.sourceCategory.label} /> : null}
        <Stack spacing={isDesktop ? 0.35 : 0.25} sx={{ minWidth: 0, width: '100%', alignItems: 'center' }}>
          <Typography
            component="span"
            title={props.item.name}
            sx={{
              maxWidth: '100%',
              color: titleColor,
              fontSize: props.metrics.titleFontSize,
              fontWeight: 850,
              lineHeight: 1.14,
              letterSpacing: '-0.01em',
              textShadow: titleShadow,
              overflow: 'hidden',
              display: '-webkit-box',
              WebkitBoxOrient: 'vertical',
              WebkitLineClamp: isDesktop ? 2 : 1,
              overflowWrap: 'anywhere',
            }}
          >
            {props.item.name}
          </Typography>
          {!isDesktop ? (
            <Typography noWrap title={target} variant="caption" sx={{ display: 'block', maxWidth: '100%', color: 'rgba(15, 23, 42, 0.45)' }}>
              {target}
            </Typography>
          ) : null}
        </Stack>
      </ButtonBase>
      {props.action ? (
        <IconButton
          className="collection-icon-action"
          data-folder-grid-no-drag="1"
          aria-label={props.action.ariaLabel}
          title={props.action.title}
          onClick={event => { event.stopPropagation(); props.action?.onClick() }}
          size="small"
          sx={{
            position: 'absolute',
            top: -4,
            right: Math.max(10, Math.round((props.metrics.itemWidth - contentWidth) / 2)),
            opacity: { xs: 1, sm: 0 },
            transform: { xs: 'translateY(0) scale(1)', sm: 'translateY(-4px) scale(0.92)' },
            transition: 'opacity .16s ease, transform .16s ease, background-color .16s ease',
            bgcolor: 'rgba(255, 255, 255, 0.92)',
            boxShadow: '0 10px 22px rgba(15, 23, 42, 0.16)',
            '&:hover': { bgcolor: '#FFFFFF', color: 'primary.main' },
          }}
        >
          {props.action.icon}
        </IconButton>
      ) : null}
    </Box>
  )
}

function SourceCategoryBadge(props: { icon: SvgIconComponent; label: string }) {
  const BadgeIcon = props.icon
  return (
    <Box
      className="desktop-grid-source-badge"
      aria-label={`类型：${props.label}`}
      title={`类型：${props.label}`}
      sx={{
        position: 'absolute',
        right: 12,
        top: 42,
        width: 24,
        height: 24,
        display: 'grid',
        placeItems: 'center',
        borderRadius: '50%',
        bgcolor: 'rgba(15, 23, 42, 0.76)',
        border: '1px solid rgba(255, 255, 255, 0.72)',
        color: '#FFFFFF',
        boxShadow: '0 8px 18px rgba(15, 23, 42, 0.28)',
        pointerEvents: 'none',
        backdropFilter: 'blur(12px) saturate(1.12)',
        WebkitBackdropFilter: 'blur(12px) saturate(1.12)',
        transform: 'translateY(0) scale(1)',
        transition: 'transform .18s ease, background-color .18s ease, box-shadow .18s ease',
      }}
    >
      <BadgeIcon sx={{ fontSize: 15, filter: 'drop-shadow(0 1px 2px rgba(15, 23, 42, 0.42))' }} />
    </Box>
  )
}
