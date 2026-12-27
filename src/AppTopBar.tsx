import * as React from 'react'
import AddRoundedIcon from '@mui/icons-material/AddRounded'
import AppsRoundedIcon from '@mui/icons-material/AppsRounded'
import CloseRoundedIcon from '@mui/icons-material/CloseRounded'
import CreateNewFolderRoundedIcon from '@mui/icons-material/CreateNewFolderRounded'
import EditRoundedIcon from '@mui/icons-material/EditRounded'
import HorizontalRuleRoundedIcon from '@mui/icons-material/HorizontalRuleRounded'
import Inventory2RoundedIcon from '@mui/icons-material/Inventory2Rounded'
import SearchRoundedIcon from '@mui/icons-material/SearchRounded'
import SettingsRoundedIcon from '@mui/icons-material/SettingsRounded'
import WindowRoundedIcon from '@mui/icons-material/WindowRounded'
import {
  Box,
  Button,
  Chip,
  FormControl,
  IconButton,
  InputAdornment,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
} from '@mui/material'
import type { SelectChangeEvent } from '@mui/material/Select'
import type { CategoryDefinition } from './categoryRegistry'
import type {
  CategoryWorkspaceView,
  CollectionCategoryId,
  CollectionGroup,
  FwLaunchInfo,
  Phase,
} from './types'
import { isInteractiveTarget } from './utils'

export function TopBar(props: {
  activeCategory: CategoryDefinition
  activeCategoryId: CollectionCategoryId
  categorySynced: boolean
  categories: CategoryDefinition[]
  doc: CategoryWorkspaceView
  groupId: string
  launchInfo: FwLaunchInfo
  phase: Phase
  search: string
  selectedGroup: CollectionGroup | undefined
  onCategoryChange(categoryId: CollectionCategoryId): void
  onAdd(): void
  onAddContainer(): void
  onGroupChange(groupId: string): void
  onOpenGroupEditor(): void
  onOpenImportDialog(): void
  onMetadata(): void
  onOpenSettings(): void
  onSearchChange(search: string): void
  onStartDragging(): void
  onMinimize(): void
  onToggleMaximize(): void
  onHideToTray(): void
}) {
  const statusColor = props.phase === 'failed' ? 'error' : 'warning'
  const statusText = props.phase === 'data-error' ? '数据异常' : '需处理'
  const canEdit = props.phase === 'ready'
  const workspaceReady = canEdit && props.categorySynced
  const groupActionLabel = props.selectedGroup ? '编辑分组' : '新分组'

  return (
    <Paper
      square
      elevation={0}
      onPointerDown={event => { if (event.button === 0 && !isInteractiveTarget(event.target)) props.onStartDragging() }}
      sx={{
        minHeight: 56,
        px: { xs: 1.25, sm: 1.5 },
        display: 'grid',
        gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'minmax(0, 1fr) auto minmax(0, 1fr)' },
        alignItems: 'center',
        columnGap: 1.25,
        rowGap: 1,
        bgcolor: 'transparent',
        backdropFilter: 'none',
        WebkitBackdropFilter: 'none',
        borderBottom: '1px solid transparent',
        boxShadow: 'none',
        userSelect: 'none',
        flexShrink: 0,
        py: { xs: 1, md: 0.75 },
      }}
    >
      <Stack direction="row" spacing={1.25} alignItems="center" sx={{ minWidth: 0, flexWrap: 'wrap', rowGap: 1 }}>
        <GroupFilterSelect doc={props.doc} groupId={props.groupId} disabled={!workspaceReady || !props.doc.groups.length} onGroupChange={props.onGroupChange} />
        <ToggleButtonGroup
          exclusive
          size="small"
          disabled={!canEdit}
          value={props.activeCategoryId}
          onChange={(_, value: CollectionCategoryId | null) => { if (value) props.onCategoryChange(value) }}
          aria-label="收藏类别"
          sx={{
            bgcolor: 'rgba(255,255,255,0.64)',
            borderRadius: 3,
            p: 0.35,
            '& .MuiToggleButton-root': { border: 0, borderRadius: 2.5, px: 1.35, fontWeight: 900 },
          }}
        >
          {props.categories.map(category => {
            const CategoryIcon = category.icon
            return <ToggleButton key={category.id} value={category.id} aria-label={category.label}><CategoryIcon fontSize="small" sx={{ mr: 0.6 }} />{category.label}</ToggleButton>
          })}
        </ToggleButtonGroup>
        {props.phase === 'failed' || props.phase === 'data-error' ? <Chip color={statusColor} size="small" label={statusText} onClick={props.onOpenSettings} /> : null}
      </Stack>

      <TextField
        value={props.search}
        onChange={event => props.onSearchChange(event.target.value)}
        placeholder="按名称或路径搜索"
        size="small"
        sx={{ width: { xs: '100%', md: 200 }, justifySelf: { xs: 'stretch', md: 'center' } }}
        InputProps={{ startAdornment: <InputAdornment position="start"><SearchRoundedIcon fontSize="small" /></InputAdornment> }}
      />

      <Stack direction="row" spacing={1} alignItems="center" sx={{ justifySelf: { xs: 'stretch', md: 'end' }, flexWrap: 'wrap', rowGap: 1 }}>
        <Button variant="contained" startIcon={<AddRoundedIcon />} onClick={props.onAdd} disabled={!workspaceReady}>新增</Button>
        {props.activeCategory.supportsImportFromOtherCategories ? <Button variant="outlined" startIcon={<AppsRoundedIcon />} onClick={props.onOpenImportDialog} disabled={!workspaceReady || !props.selectedGroup}>选择图标</Button> : null}
        <Button variant="text" startIcon={<Inventory2RoundedIcon />} onClick={props.onAddContainer} disabled={!workspaceReady || !props.selectedGroup}>收纳夹</Button>
        <Button
          variant="text"
          startIcon={props.selectedGroup ? <EditRoundedIcon /> : <CreateNewFolderRoundedIcon />}
          onClick={props.onOpenGroupEditor}
          disabled={!workspaceReady}
          sx={{ minWidth: 108 }}
        >
          {groupActionLabel}
        </Button>
        {props.activeCategory.supportsWebMetadataBatch ? <Button variant="text" onClick={props.onMetadata} disabled={!workspaceReady}>补全网页信息</Button> : null}
        <Button variant="text" startIcon={<SettingsRoundedIcon />} onClick={props.onOpenSettings}>设置</Button>
        <WindowControlsDock
          standalone={props.launchInfo.standalone}
          onMinimize={props.onMinimize}
          onToggleMaximize={props.onToggleMaximize}
          onHideToTray={props.onHideToTray}
        />
      </Stack>
    </Paper>
  )
}

function WindowControlsDock(props: {
  standalone: boolean
  onMinimize(): void
  onToggleMaximize(): void
  onHideToTray(): void
}) {
  if (!props.standalone) return null
  return (
    <Box sx={{ display: 'flex', justifyContent: 'flex-end', alignItems: 'center', flex: '0 0 auto' }}>
      <Stack direction="row" spacing={0.5} data-window-control>
        <Tooltip title="最小化"><IconButton aria-label="最小化" onClick={props.onMinimize}><HorizontalRuleRoundedIcon fontSize="small" /></IconButton></Tooltip>
        <Tooltip title="最大化或还原"><IconButton aria-label="最大化或还原" onClick={props.onToggleMaximize}><WindowRoundedIcon fontSize="small" /></IconButton></Tooltip>
        <Tooltip title="隐藏到托盘"><IconButton aria-label="隐藏到托盘" onClick={props.onHideToTray}><CloseRoundedIcon fontSize="small" /></IconButton></Tooltip>
      </Stack>
    </Box>
  )
}

function GroupFilterSelect(props: { disabled?: boolean; doc: CategoryWorkspaceView; groupId: string; onGroupChange(groupId: string): void }) {
  const [open, setOpen] = React.useState(false)
  return (
    <FormControl variant="filled" size="small" disabled={props.disabled} sx={{ width: { xs: 'calc(50% - 6px)', sm: 180 }, minWidth: 148 }}>
      <InputLabel id="folders-group-filter-label">分组</InputLabel>
      <Select
        variant="filled"
        labelId="folders-group-filter-label"
        value={props.groupId}
        label="分组"
        open={open}
        onClose={() => setOpen(false)}
        onOpen={() => setOpen(true)}
        onMouseDown={event => {
          if (!open) return
          event.preventDefault()
          setOpen(false)
        }}
        onChange={(event: SelectChangeEvent) => {
          props.onGroupChange(event.target.value)
          setOpen(false)
        }}
      >
        {props.doc.groups.length ? props.doc.groups.map(group => <MenuItem key={group.id} value={group.id}>{group.name}</MenuItem>) : <MenuItem value="" disabled>暂无分组</MenuItem>}
      </Select>
    </FormControl>
  )
}
