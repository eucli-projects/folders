import * as React from 'react'
import { horizontalListSortingStrategy } from '@dnd-kit/sortable'
import DragIndicatorRoundedIcon from '@mui/icons-material/DragIndicatorRounded'
import { Box, ButtonBase, Stack, Typography, alpha } from '@mui/material'
import { orderedTargetKindDefinitions } from './categoryRegistry'
import { SortableItem, SortableRoot, SortableSection, moveSortableId } from './sortable/SortableDnd'
import type { CollectionTargetKind } from './types'

type Props = {
  allowedTargetKinds: readonly CollectionTargetKind[]
  disabled?: boolean
  order: readonly CollectionTargetKind[]
  value: CollectionTargetKind
  onChange(kind: CollectionTargetKind): void
  onReorder(nextOrder: CollectionTargetKind[]): void
}

export function TargetKindSelector(props: Props): React.ReactNode {
  const { allowedTargetKinds, disabled = false, order, value, onChange, onReorder } = props
  const orderedDefs = React.useMemo(
    () => orderedTargetKindDefinitions(allowedTargetKinds, order),
    [allowedTargetKinds, order],
  )
  const orderedIds = React.useMemo(() => orderedDefs.map(kind => kind.id), [orderedDefs])

  const handleMove = React.useCallback(
    (activeId: string, overId: string) => {
      const next = moveSortableId(orderedIds, activeId as CollectionTargetKind, overId as CollectionTargetKind)
      if (next.some((id, index) => id !== orderedIds[index])) {
        onReorder(next)
      }
    },
    [onReorder, orderedIds],
  )

  return (
    <Stack spacing={0.75}>
      <Stack direction="row" spacing={1} alignItems="baseline">
        <Typography variant="caption" color="text.secondary">收藏类型</Typography>
        <Typography variant="caption" sx={{ color: 'text.disabled', fontSize: 11 }}>
          可拖拽排序，首位为默认
        </Typography>
      </Stack>
      <SortableRoot onMove={handleMove}>
        <SortableSection items={orderedIds} strategy={horizontalListSortingStrategy}>
          <Box
            role="group"
            aria-label="收藏类型"
            sx={theme => ({
              alignSelf: 'flex-start',
              display: 'inline-flex',
              alignItems: 'center',
              gap: 0.5,
              bgcolor: alpha(theme.palette.primary.main, 0.06),
              borderRadius: '14px',
              p: 0.45,
            })}
          >
            {orderedDefs.map(kind => {
              const KindIcon = kind.icon
              const selected = value === kind.id
              return (
                <SortableItem key={kind.id} id={kind.id} disabled={disabled}>
                  {({ setNodeRef, handleProps, isDragging, style }) => (
                    <Box ref={setNodeRef} style={style} sx={{ display: 'inline-flex' }}>
                      <ButtonBase
                        component="button"
                        type="button"
                        disabled={disabled}
                        aria-label={kind.label}
                        aria-pressed={selected}
                        data-target-kind-id={kind.id}
                        data-dragging={isDragging ? 'true' : undefined}
                        onClick={() => {
                          if (!isDragging && value !== kind.id) onChange(kind.id)
                        }}
                        {...handleProps}
                        sx={theme => ({
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: 0.55,
                          px: 1.35,
                          py: 0.65,
                          borderRadius: '10px',
                          fontSize: 13,
                          fontWeight: 800,
                          lineHeight: 1.3,
                          userSelect: 'none',
                          touchAction: 'none',
                          cursor: disabled ? 'default' : isDragging ? 'grabbing' : 'grab',
                          color: selected ? theme.palette.text.primary : theme.palette.text.secondary,
                          bgcolor: isDragging
                            ? theme.palette.background.paper
                            : selected
                              ? alpha(theme.palette.primary.main, 0.14)
                              : 'transparent',
                          boxShadow: isDragging
                            ? '0 10px 24px rgba(15, 23, 42, 0.18), 0 0 0 1.5px rgba(37, 99, 235, 0.42)'
                            : 'none',
                          transition: isDragging ? 'none' : 'background-color 140ms ease, color 140ms ease, box-shadow 140ms ease',
                          '&:hover': disabled || isDragging
                            ? undefined
                            : {
                                bgcolor: selected
                                  ? alpha(theme.palette.primary.main, 0.18)
                                  : alpha(theme.palette.primary.main, 0.08),
                                color: theme.palette.text.primary,
                              },
                          '&:focus-visible': {
                            outline: `2px solid ${theme.palette.primary.main}`,
                            outlineOffset: 1,
                          },
                        })}
                      >
                        <DragIndicatorRoundedIcon sx={{ fontSize: 14, opacity: isDragging ? 0.8 : 0.36, ml: -0.35 }} />
                        <KindIcon fontSize="small" />
                        <span>{kind.label}</span>
                      </ButtonBase>
                    </Box>
                  )}
                </SortableItem>
              )
            })}
          </Box>
        </SortableSection>
      </SortableRoot>
    </Stack>
  )
}
