import * as React from 'react'
import DeleteOutlineRoundedIcon from '@mui/icons-material/DeleteOutlineRounded'
import RestartAltRoundedIcon from '@mui/icons-material/RestartAltRounded'
import SplitscreenRoundedIcon from '@mui/icons-material/SplitscreenRounded'
import {
  Box,
  Button,
  ButtonBase,
  Chip,
  Dialog,
  DialogContent,
  Paper,
  Slider,
  Stack,
  TextField,
  Typography,
  alpha,
} from '@mui/material'
import { DesktopWallpaperSettings } from './DesktopWallpaperSettings'
import { ExternalAccessSettings } from './ExternalAccessSettings'
import { orderedViewCategoryDefinitions, type CategoryDefinition } from './categoryRegistry'
import {
  DEFAULT_DESKTOP_ICON_LAYOUT,
  DESKTOP_ICON_GAP_MAX,
  DESKTOP_ICON_GAP_MIN,
  DESKTOP_ICON_GAP_STEP,
  DESKTOP_ICON_SCALE_MAX,
  DESKTOP_ICON_SCALE_MIN,
  DESKTOP_ICON_SCALE_STEP,
  normalizeDesktopIconLayout,
} from './folder-grid/iconLayout'
import { DEFAULT_KEYBOARD_NAV_ORIGIN, KEYBOARD_NAV_ORIGIN_OPTIONS } from './folder-grid/keyboardNavigation'
import { groupContainerCount, groupItemCount } from './groupMembership'
import { ScrollArea } from './shared/scroll-area'
import { SortHandleButton, SortModeButton } from './sortable/SortControls'
import { SortableItem, SortableRoot, SortableSection, moveSortableId } from './sortable/SortableDnd'
import type {
  CategoryWorkspaceView,
  CollectionCategoryId,
  CollectionGroup,
  ConfirmState,
  DataDirStatus,
  DesktopIconLayout,
  DesktopWallpaperView,
  DirectClient,
  GroupFormState,
  KeyboardNavOrigin,
} from './types'

export function GroupDialog(props: {
  saving: boolean
  doc: CategoryWorkspaceView
  editableGroups: CollectionGroup[]
  open: boolean
  form: GroupFormState
  onChange(form: GroupFormState): void
  onClose(): void
  onDelete(group: CollectionGroup): void
  onMoveGroup(groupOrder: string[]): void
  onNew(): void
  onSave(): void
}) {
  const selected = props.editableGroups.find(group => group.id === props.form.id)
  const [groupSortMode, setGroupSortMode] = React.useState(false)
  const groupIds = props.editableGroups.map(group => group.id)
  const moveGroup = (activeId: string, overId: string) => props.onMoveGroup(moveSortableId(groupIds, activeId, overId))

  return (
    <Dialog open={props.open} onClose={props.onClose} fullWidth maxWidth="sm">
      <DialogContent sx={{ p: 3 }}>
        <Stack spacing={2.25}>
          <Box>
            <Typography variant="h2">{props.form.id ? '编辑分组' : '创建分组'}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>用分组把常用收藏按场景收纳。</Typography>
          </Box>
          <TextField
            label="分组名称"
            value={props.form.name}
            onChange={event => props.onChange({ ...props.form, name: event.target.value })}
            placeholder="例如：工作"
            autoFocus
            fullWidth
          />
          {props.editableGroups.length ? (
            <Stack spacing={1}>
              <Stack direction="row" spacing={1} alignItems="center">
                <Typography variant="caption" color="text.secondary" sx={{ flex: 1 }}>已有分组</Typography>
                <SortModeButton enabled={groupSortMode} onClick={() => setGroupSortMode(current => !current)} disabled={props.saving || groupIds.length <= 1} />
              </Stack>
              <ScrollArea ariaLabel="已有分组列表" tone="surface" sx={{ maxHeight: 'min(320px, 42vh)' }} viewportSx={{ pr: 1.5, py: 0.25 }}>
                <SortableRoot onMove={moveGroup}>
                  <SortableSection items={groupIds}>
                    <Stack spacing={1}>
                      {props.editableGroups.map(group => {
                        const active = group.id === props.form.id
                        return (
                          <SortableItem key={group.id} id={group.id} disabled={!groupSortMode || props.saving}>
                            {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                              <Paper
                                ref={setNodeRef}
                                data-group-dialog-row={group.id}
                                elevation={active ? 1 : 0}
                                sx={{
                                  flexShrink: 0,
                                  borderRadius: 2,
                                  bgcolor: active ? 'primary.main' : theme => alpha(theme.palette.primary.main, 0.06),
                                  color: active ? 'primary.contrastText' : 'text.primary',
                                  opacity: isDragging ? 0.55 : 1,
                                  overflow: 'hidden',
                                }}
                                style={style}
                              >
                                <Stack direction="row" alignItems="center" spacing={0.5} sx={{ minHeight: 42, px: 0.75 }}>
                                  <SortHandleButton
                                    enabled={groupSortMode}
                                    label={`拖拽排序分组 ${group.name}`}
                                    handleRef={setHandleRef}
                                    handleProps={handleProps}
                                    isDragging={isDragging}
                                  />
                                  <ButtonBase
                                    onClick={() => props.onChange({ id: group.id, name: group.name })}
                                    sx={{
                                      flex: 1,
                                      minWidth: 0,
                                      display: 'flex',
                                      alignItems: 'center',
                                      justifyContent: 'space-between',
                                      gap: 1,
                                      py: 0.75,
                                      textAlign: 'left',
                                    }}
                                  >
                                    <Typography noWrap fontWeight={900}>{group.name}</Typography>
                                    <Chip size="small" label={`${groupItemCount(props.doc, group.id)} 个项目 · ${groupContainerCount(props.doc, group.id)} 个收纳夹`} />
                                  </ButtonBase>
                                </Stack>
                              </Paper>
                            )}
                          </SortableItem>
                        )
                      })}
                    </Stack>
                  </SortableSection>
                </SortableRoot>
              </ScrollArea>
            </Stack>
          ) : null}
          <Stack direction="row" spacing={1} justifyContent="flex-end" flexWrap="wrap">
            {selected ? <Button color="error" startIcon={<DeleteOutlineRoundedIcon />} onClick={() => props.onDelete(selected)} disabled={props.saving}>删除分组</Button> : null}
            <Box sx={{ flex: 1 }} />
            <Button onClick={props.onNew}>新建</Button>
            <Button variant="contained" onClick={props.onSave} disabled={props.saving}>保存</Button>
          </Stack>
        </Stack>
      </DialogContent>
    </Dialog>
  )
}

export function SettingsDialog(props: {
  client: DirectClient | null
  assetUrl?(assetId: string): string
  categoryOrderSaving: boolean
  lifecycleBusy: boolean
  wallpaperBusy: boolean
  doc: CategoryWorkspaceView
  iconLayout: DesktopIconLayout
  keyboardNavOrigin: KeyboardNavOrigin
  open: boolean
  status: DataDirStatus | null
  onClearWallpaper(): void
  onClose(): void
  onPickDataDir(): void
  onPickWallpaper(): void
  onPreviewIconLayout(layout: DesktopIconLayout): void
  onRemoveWallpaperPreset(id: string): void
  onRestart(): void
  onSaveCategoryOrder(categoryOrder: CollectionCategoryId[]): void
  onSaveIconLayout(layout: DesktopIconLayout): void
  onSaveKeyboardNavOrigin(origin: KeyboardNavOrigin): void
  onSaveWallpaperPresetView(id: string, view: DesktopWallpaperView): void
  onSelectWallpaperPreset(id: string): void
}) {
  const iconLayout = normalizeDesktopIconLayout(props.iconLayout)
  const categories = orderedViewCategoryDefinitions(props.doc.categoryOrder)
  const [categorySortMode, setCategorySortMode] = React.useState(false)
  const updateDraftIconLayout = (patch: Partial<DesktopIconLayout>) => props.onPreviewIconLayout(normalizeDesktopIconLayout({ ...iconLayout, ...patch }))
  const saveDraftIconLayout = (patch: Partial<DesktopIconLayout>) => props.onSaveIconLayout(normalizeDesktopIconLayout({ ...iconLayout, ...patch }))
  const moveCategory = (activeId: string, overId: string) => props.onSaveCategoryOrder(moveSortableId(props.doc.categoryOrder, activeId as CollectionCategoryId, overId as CollectionCategoryId))

  return (
    <Dialog open={props.open} onClose={props.onClose} fullWidth maxWidth="md">
      <DialogContent sx={{ p: 3 }}>
        <Stack spacing={2.25}>
          <Box>
            <Typography variant="h2">设置</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>管理桌面图标、壁纸、外部控制、数据目录和后台状态。</Typography>
          </Box>
          <Paper elevation={0} sx={{ p: 2, borderRadius: 3, bgcolor: theme => alpha(theme.palette.primary.main, 0.06) }}>
            <Stack spacing={1.5}>
              <Stack direction="row" spacing={1} alignItems="flex-start">
                <Box sx={{ flex: 1, minWidth: 0 }}>
                  <Typography fontWeight={900}>分类顺序</Typography>
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.35 }}>调整顶部收藏类别的展示顺序，保存后会立即同步到主界面。</Typography>
                </Box>
                <SortModeButton enabled={categorySortMode} onClick={() => setCategorySortMode(current => !current)} disabled={props.categoryOrderSaving || categories.length <= 1} />
              </Stack>
              <SortableRoot onMove={moveCategory}>
                <SortableSection items={props.doc.categoryOrder}>
                  <Stack spacing={1}>
                    {categories.map((category, index) => {
                      const CategoryIcon = category.icon
                      return (
                        <SortableItem key={category.id} id={category.id} disabled={!categorySortMode || props.categoryOrderSaving}>
                          {({ setNodeRef, setHandleRef, handleProps, isDragging, style }) => (
                            <Paper
                              ref={setNodeRef}
                              elevation={0}
                              sx={{
                                p: 1.25,
                                borderRadius: 2.5,
                                display: 'flex',
                                alignItems: 'center',
                                gap: 1.25,
                                bgcolor: 'rgba(255,255,255,0.72)',
                                opacity: isDragging ? 0.55 : 1,
                              }}
                              style={style}
                            >
                              <SortHandleButton
                                enabled={categorySortMode}
                                label={`拖拽排序分类 ${category.label}`}
                                handleRef={setHandleRef}
                                handleProps={handleProps}
                                isDragging={isDragging}
                              />
                              <Box sx={{ width: 28, height: 28, borderRadius: 2, display: 'grid', placeItems: 'center', bgcolor: theme => alpha(theme.palette.primary.main, 0.12), color: 'primary.main' }}>
                                <CategoryIcon fontSize="small" />
                              </Box>
                              <Box sx={{ flex: 1, minWidth: 0 }}>
                                <Typography fontWeight={900}>{category.label}</Typography>
                                <Typography variant="caption" color="text.secondary">第 {index + 1} 位</Typography>
                              </Box>
                            </Paper>
                          )}
                        </SortableItem>
                      )
                    })}
                  </Stack>
                </SortableSection>
              </SortableRoot>
            </Stack>
          </Paper>
          <Paper elevation={0} sx={{ p: 2, borderRadius: 3, bgcolor: theme => alpha(theme.palette.primary.main, 0.06) }}>
            <Stack spacing={1.75}>
              <Box>
                <Typography fontWeight={900}>桌面图标布局</Typography>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.35 }}>控制桌面图标之间的行列间距，以及图标整体显示大小。</Typography>
              </Box>
              <Box sx={{ display: 'grid', gap: 2 }}>
                <Box>
                  <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                    <Typography fontWeight={800}>图标行间距</Typography>
                    <Chip size="small" label={`${iconLayout.rowGap}px`} />
                  </Stack>
                  <Slider
                    aria-label="图标行间距"
                    value={iconLayout.rowGap}
                    min={DESKTOP_ICON_GAP_MIN}
                    max={DESKTOP_ICON_GAP_MAX}
                    step={DESKTOP_ICON_GAP_STEP}
                    marks={[
                      { value: DESKTOP_ICON_GAP_MIN, label: `${DESKTOP_ICON_GAP_MIN}px` },
                      { value: DESKTOP_ICON_GAP_MAX, label: `${DESKTOP_ICON_GAP_MAX}px` },
                    ]}
                    valueLabelDisplay="auto"
                    valueLabelFormat={value => `${value}px`}
                    onChange={(_, value) => updateDraftIconLayout({ rowGap: Array.isArray(value) ? value[0] : value })}
                    onChangeCommitted={(_, value) => saveDraftIconLayout({ rowGap: Array.isArray(value) ? value[0] : value })}
                  />
                </Box>
                <Box>
                  <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                    <Typography fontWeight={800}>图标列间距</Typography>
                    <Chip size="small" label={`${iconLayout.columnGap}px`} />
                  </Stack>
                  <Slider
                    aria-label="图标列间距"
                    value={iconLayout.columnGap}
                    min={DESKTOP_ICON_GAP_MIN}
                    max={DESKTOP_ICON_GAP_MAX}
                    step={DESKTOP_ICON_GAP_STEP}
                    marks={[
                      { value: DESKTOP_ICON_GAP_MIN, label: `${DESKTOP_ICON_GAP_MIN}px` },
                      { value: DESKTOP_ICON_GAP_MAX, label: `${DESKTOP_ICON_GAP_MAX}px` },
                    ]}
                    valueLabelDisplay="auto"
                    valueLabelFormat={value => `${value}px`}
                    onChange={(_, value) => updateDraftIconLayout({ columnGap: Array.isArray(value) ? value[0] : value })}
                    onChangeCommitted={(_, value) => saveDraftIconLayout({ columnGap: Array.isArray(value) ? value[0] : value })}
                  />
                </Box>
                <Box>
                  <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                    <Typography fontWeight={800}>图标大小缩放</Typography>
                    <Chip size="small" label={`${Math.round(iconLayout.iconScale * 100)}%`} />
                  </Stack>
                  <Slider
                    aria-label="图标大小缩放"
                    value={iconLayout.iconScale}
                    min={DESKTOP_ICON_SCALE_MIN}
                    max={DESKTOP_ICON_SCALE_MAX}
                    step={DESKTOP_ICON_SCALE_STEP}
                    marks={[
                      { value: DESKTOP_ICON_SCALE_MIN, label: `${Math.round(DESKTOP_ICON_SCALE_MIN * 100)}%` },
                      { value: 1, label: '100%' },
                      { value: DESKTOP_ICON_SCALE_MAX, label: `${Math.round(DESKTOP_ICON_SCALE_MAX * 100)}%` },
                    ]}
                    valueLabelDisplay="auto"
                    valueLabelFormat={value => `${Math.round(value * 100)}%`}
                    onChange={(_, value) => updateDraftIconLayout({ iconScale: Array.isArray(value) ? value[0] : value })}
                    onChangeCommitted={(_, value) => saveDraftIconLayout({ iconScale: Array.isArray(value) ? value[0] : value })}
                  />
                </Box>
              </Box>
              <Stack direction="row" justifyContent="flex-end">
                <Button
                  startIcon={<RestartAltRoundedIcon />}
                  onClick={() => {
                    props.onPreviewIconLayout(DEFAULT_DESKTOP_ICON_LAYOUT)
                    props.onSaveIconLayout(DEFAULT_DESKTOP_ICON_LAYOUT)
                  }}
                >
                  恢复默认图标布局
                </Button>
              </Stack>
            </Stack>
          </Paper>
          <Paper elevation={0} sx={{ p: 2, borderRadius: 3, bgcolor: theme => alpha(theme.palette.primary.main, 0.06) }}>
            <Stack spacing={1.5}>
              <Box>
                <Typography fontWeight={900}>键盘方向键选中</Typography>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.35 }}>
                  不按 Ctrl 直接按方向键时高亮选中桌面或收纳夹内图标，按 Enter / Space 打开；选择无高亮时首次按方向键的默认起始角。
                </Typography>
              </Box>
              <Box
                role="group"
                aria-label="键盘选中起始位置"
                sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: 1 }}
              >
                {KEYBOARD_NAV_ORIGIN_OPTIONS.map(option => {
                  const selected = props.keyboardNavOrigin === option.value
                  const isDefault = option.value === DEFAULT_KEYBOARD_NAV_ORIGIN
                  return (
                    <Button
                      key={option.value}
                      aria-pressed={selected}
                      data-keyboard-nav-origin={option.value}
                      variant={selected ? 'contained' : 'outlined'}
                      onClick={() => props.onSaveKeyboardNavOrigin(option.value)}
                      sx={{
                        justifyContent: 'space-between',
                        px: 1.5,
                        py: 1,
                        borderRadius: 2.5,
                        fontWeight: 800,
                        bgcolor: selected ? 'primary.main' : 'rgba(255,255,255,0.72)',
                      }}
                    >
                      <span>{option.label}</span>
                      {isDefault ? <Typography component="span" variant="caption" sx={{ opacity: selected ? 0.9 : 0.7 }}>默认</Typography> : null}
                    </Button>
                  )
                })}
              </Box>
            </Stack>
          </Paper>
          <DesktopWallpaperSettings
            assetUrl={props.assetUrl}
            busy={props.wallpaperBusy}
            wallpaper={props.doc.desktop.wallpaper}
            onAddWallpaper={props.onPickWallpaper}
            onClearWallpaper={props.onClearWallpaper}
            onRemovePreset={props.onRemoveWallpaperPreset}
            onSavePresetView={props.onSaveWallpaperPresetView}
            onSelectPreset={props.onSelectWallpaperPreset}
          />
          {props.open && props.client && <ExternalAccessSettings client={props.client} />}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, minmax(0, 1fr))' }, gap: 1.5 }}>
            <InfoBlock label="当前数据目录" value={props.status?.dataDir || '读取中'} mono />
            <InfoBlock label="默认数据目录" value={props.status?.defaultDataDir || '读取中'} mono />
            <InfoBlock label="数据版本" value={`${props.doc.schemaVersion} / ${props.doc.dataVersion}`} />
            <InfoBlock label="可写状态" value={props.status?.writable ? '可写' : '不可写或未知'} />
          </Box>
          <Stack direction="row" spacing={1} justifyContent="flex-end" flexWrap="wrap">
            <Button startIcon={<SplitscreenRoundedIcon />} onClick={props.onPickDataDir} disabled={props.lifecycleBusy}>选择数据目录</Button>
            <Button startIcon={<RestartAltRoundedIcon />} onClick={props.onRestart} disabled={props.lifecycleBusy}>重启后台</Button>
            <Button variant="contained" onClick={props.onClose}>完成</Button>
          </Stack>
        </Stack>
      </DialogContent>
    </Dialog>
  )
}

function InfoBlock(props: { label: string; value: string; mono?: boolean }) {
  return (
    <Paper elevation={0} sx={{ p: 1.5, borderRadius: 2.5, minWidth: 0, bgcolor: theme => alpha(theme.palette.primary.main, 0.06) }}>
      <Typography variant="caption" color="text.secondary">{props.label}</Typography>
      <Typography sx={{ mt: 0.5, overflowWrap: 'anywhere', fontFamily: props.mono ? 'ui-monospace, SFMono-Regular, Consolas, monospace' : undefined }}>{props.value}</Typography>
    </Paper>
  )
}

export function ConfirmDialog(props: { submitting: boolean; category: CategoryDefinition; confirm: ConfirmState; doc: CategoryWorkspaceView; onClose(): void; onConfirm(): void }) {
  const matchingGroupItemCount = props.confirm?.kind === 'group' ? groupItemCount(props.doc, props.confirm.id) : 0
  const matchingGroupContainerCount = props.confirm?.kind === 'group' ? groupContainerCount(props.doc, props.confirm.id) : 0
  const remainingGroups = props.confirm?.kind === 'group' ? props.doc.groups.filter(group => group.id !== props.confirm?.id) : []
  const groupObjectCount = matchingGroupItemCount + matchingGroupContainerCount
  const groupCannotBeRemoved = props.confirm?.kind === 'group' && groupObjectCount > 0 && remainingGroups.length === 0
  const containerItemCount = props.confirm?.kind === 'container' ? props.doc.items.filter(item => item.containerId === props.confirm?.id).length : 0
  const message = props.confirm?.kind === 'group'
    ? groupCannotBeRemoved
      ? `分组“${props.confirm.label}”是最后一个有内容的分组。请先创建另一个分组，或清空里面的 ${matchingGroupItemCount} 个${props.category.singularLabel}和 ${matchingGroupContainerCount} 个收纳夹。`
      : remainingGroups.length
        ? `删除分组“${props.confirm.label}”？其中 ${matchingGroupItemCount} 个${props.category.singularLabel}和 ${matchingGroupContainerCount} 个收纳夹会移动到“${remainingGroups[0].name}”。`
        : `删除空分组“${props.confirm.label}”？删除后当前分类会暂时没有分组。`
    : props.confirm?.kind === 'container'
      ? `删除收纳夹“${props.confirm.label}”？夹内 ${containerItemCount} 个项目会移回桌面。`
      : `删除${props.category.singularLabel}“${props.confirm?.label || ''}”？`
  return (
    <Dialog open={Boolean(props.confirm)} onClose={props.onClose} fullWidth maxWidth="xs">
      <DialogContent sx={{ p: 3 }}>
        <Stack spacing={2.25}>
          <Box>
            <Typography variant="h2">确认删除</Typography>
            <Typography color="text.secondary" sx={{ mt: 1 }}>
              {message}
            </Typography>
          </Box>
          <Stack direction="row" spacing={1} justifyContent="flex-end">
            <Button onClick={props.onClose}>取消</Button>
            <Button color="error" variant="contained" onClick={props.onConfirm} disabled={props.submitting || groupCannotBeRemoved}>确认删除</Button>
          </Stack>
        </Stack>
      </DialogContent>
    </Dialog>
  )
}
