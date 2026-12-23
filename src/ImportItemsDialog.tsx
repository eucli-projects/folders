import * as React from 'react'
import { Box, Button, Checkbox, Chip, CircularProgress, Dialog, DialogContent, Paper, Stack, Typography, alpha } from '@mui/material'
import { targetKindDefinition } from './categoryRegistry'
import { ScrollArea } from './shared/scroll-area'
import type { CollectionTargetKind, ImportItemCandidate } from './types'

export type ImportSelectionState = Record<string, boolean>

export function importSelectionKey(categoryId: CollectionTargetKind, itemId: string): string {
  return `${categoryId}:${itemId}`
}

export function importTargetSignature(kind: CollectionTargetKind, value: string): string {
  return `${kind}:${value.trim().toLowerCase()}`
}

type Props = {
  candidates: ImportItemCandidate[]
  existingTargetSignatures: ReadonlySet<string>
  groupName: string
  loading: boolean
  open: boolean
  selection: ImportSelectionState
  submitting: boolean
  onChange(selection: ImportSelectionState): void
  onClose(): void
  onImport(): void
}

export function ImportItemsDialog(props: Props): React.ReactNode {
  const selectedCount = Object.values(props.selection).filter(Boolean).length
  const setSelected = (candidate: ImportItemCandidate, selected: boolean) => {
    const key = importSelectionKey(candidate.categoryId, candidate.item.id)
    props.onChange({ ...props.selection, [key]: selected })
  }

  return (
    <Dialog open={props.open} onClose={props.onClose} fullWidth maxWidth="md">
      <DialogContent sx={{ p: 3 }}>
        <Stack spacing={2.25}>
          <Box>
            <Typography variant="h2">选择图标 · {props.groupName}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
              从文件夹、网址和文件分类挑选已有项目，以独立副本导入当前分组；导入后可自由编辑或删除，不影响原分类。
            </Typography>
          </Box>
          <Paper elevation={0} sx={{ p: 1.25, borderRadius: 3, bgcolor: theme => alpha(theme.palette.primary.main, 0.06) }}>
            <ScrollArea tone="surface" sx={{ maxHeight: 420 }} viewportSx={{ pr: 1.5, py: 0.25 }}>
              {props.loading ? (
                <Stack direction="row" spacing={1.25} alignItems="center" justifyContent="center" sx={{ py: 4 }}>
                  <CircularProgress size={20} />
                  <Typography color="text.secondary">正在加载可选图标…</Typography>
                </Stack>
              ) : (
                <Stack spacing={1}>
                  {props.candidates.length ? props.candidates.map(candidate => {
                    const targetKind = targetKindDefinition(candidate.categoryId)
                    const KindIcon = targetKind.icon
                    const targetValue = targetKind.targetValue(candidate.item)
                    const key = importSelectionKey(candidate.categoryId, candidate.item.id)
                    const checked = Boolean(props.selection[key])
                    const alreadyExists = props.existingTargetSignatures.has(importTargetSignature(candidate.categoryId, targetValue))
                    return (
                      <Paper
                        key={key}
                        elevation={0}
                        sx={{
                          flexShrink: 0,
                          p: 1.15,
                          borderRadius: 2.5,
                          display: 'flex',
                          alignItems: 'center',
                          gap: 1.25,
                          bgcolor: checked ? 'rgba(37, 99, 235, 0.11)' : 'rgba(255,255,255,0.72)',
                        }}
                      >
                        <Checkbox
                          checked={checked}
                          onChange={event => setSelected(candidate, event.target.checked)}
                          disabled={props.submitting}
                          inputProps={{ 'aria-label': `选择${candidate.item.name}` }}
                        />
                        <Box sx={{ width: 32, height: 32, borderRadius: 2, display: 'grid', placeItems: 'center', bgcolor: theme => alpha(theme.palette.primary.main, 0.12), color: 'primary.main', flex: '0 0 auto' }}>
                          <KindIcon fontSize="small" />
                        </Box>
                        <Box sx={{ flex: 1, minWidth: 0 }}>
                          <Typography fontWeight={900} noWrap>{candidate.item.name}</Typography>
                          <Typography variant="caption" color="text.secondary" noWrap>{targetKind.label} · {targetValue}</Typography>
                        </Box>
                        {alreadyExists ? <Chip size="small" variant="outlined" label="当前分组已有" /> : null}
                        <Chip size="small" label={targetKind.label} />
                      </Paper>
                    )
                  }) : <Typography color="text.secondary" sx={{ p: 2 }}>其他分类里还没有可导入的图标，可以直接点击顶部“新增”或右键桌面“新建”。</Typography>}
                </Stack>
              )}
            </ScrollArea>
          </Paper>
          <Stack direction="row" spacing={1} justifyContent="space-between" alignItems="center">
            <Chip size="small" label={`已选择 ${selectedCount} 个`} />
            <Stack direction="row" spacing={1}>
              <Button onClick={props.onClose}>取消</Button>
              <Button variant="contained" onClick={props.onImport} disabled={props.loading || props.submitting || selectedCount === 0}>导入到当前分组</Button>
            </Stack>
          </Stack>
        </Stack>
      </DialogContent>
    </Dialog>
  )
}
