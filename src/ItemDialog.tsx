import * as React from 'react'
import LaunchRoundedIcon from '@mui/icons-material/LaunchRounded'
import {
  Box,
  Button,
  Dialog,
  DialogContent,
  FormControl,
  FormHelperText,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
  alpha,
} from '@mui/material'
import { TARGET_KIND_DEFINITIONS, targetKindDefinition, type CategoryDefinition } from './categoryRegistry'
import { IconAppearancePanel } from './DesktopDialogs'
import type {
  CategoryWorkspaceView,
  CollectionItem,
  CollectionItemFormState,
  CollectionTargetKind,
  DesktopIcon,
  IconAppearanceCandidate,
  WebIconDiscoveryProgress,
} from './types'

type Props = {
  assetUrl?(assetId: string): string | null
  category: CategoryDefinition
  doc: CategoryWorkspaceView
  editing: CollectionItem | null
  form: CollectionItemFormState
  iconLoading: boolean
  saving: boolean
  webIconDiscovery: WebIconDiscoveryProgress
  onChangeIconDraft(icon: DesktopIcon | null): void
  onChange(form: CollectionItemFormState): void
  onClose(): void
  onFetchWebIcons(): void
  onFetchSystemIcon(): void
  onPasteIconImage(): void
  onPickIconImage(): void
  onPickTarget(): void
  onResetIcon(): void
  onSave(): void
  onSelectIconCandidate(candidate: IconAppearanceCandidate): void
  onTargetBlur(): void
}

export function ItemDialog(props: Props): React.ReactNode {
  const open = Boolean(props.editing)
  const targetKindDef = targetKindDefinition(props.form.targetKind)
  const supportsMultipleTargetKinds = props.category.allowedTargetKinds.length > 1
  const targetValue = props.form.target.trim()
  const targetContainer = props.editing?.containerId
    ? props.doc.containers.find(container => container.id === props.editing?.containerId) ?? null
    : null
  const canFetchIcon = Boolean(targetValue) && !targetKindDef.validateTarget(targetValue)
  const iconDisabledText = targetKindDef.id === 'url' ? '请先填写有效网址' : '请先填写有效路径'
  const iconSeed = props.editing ? props.editing.id || props.form.target || props.form.name || 'item-icon' : 'item-icon'

  return (
    <Dialog open={open} onClose={props.onClose} fullWidth maxWidth="sm">
      <DialogContent sx={{ p: 3 }}>
        <Stack spacing={2.25}>
          <Box>
            <Typography variant="h2">{props.editing?.id ? `编辑${targetKindDef.singularLabel}` : targetKindDef.addLabel}</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
              {`保存常用${targetKindDef.singularLabel}，之后可以一键打开。`}
            </Typography>
          </Box>
          {supportsMultipleTargetKinds ? (
            <Stack spacing={0.75}>
              <Typography variant="caption" color="text.secondary">收藏类型</Typography>
              <ToggleButtonGroup
                exclusive
                size="small"
                disabled={props.saving}
                value={props.form.targetKind}
                onChange={(_, value: CollectionTargetKind | null) => {
                  if (value && props.category.allowedTargetKinds.includes(value)) {
                    props.onChange({ ...props.form, targetKind: value })
                  }
                }}
                aria-label="收藏类型"
                sx={theme => ({
                  alignSelf: 'flex-start',
                  bgcolor: alpha(theme.palette.primary.main, 0.06),
                  borderRadius: 2.5,
                  p: 0.35,
                  '& .MuiToggleButton-root': { border: 0, borderRadius: 2, px: 1.5, fontWeight: 800 },
                })}
              >
                {TARGET_KIND_DEFINITIONS.filter(kind => props.category.allowedTargetKinds.includes(kind.id)).map(kind => {
                  const KindIcon = kind.icon
                  return (
                    <ToggleButton key={kind.id} value={kind.id} aria-label={kind.label}>
                      <KindIcon fontSize="small" sx={{ mr: 0.6 }} />
                      {kind.label}
                    </ToggleButton>
                  )
                })}
              </ToggleButtonGroup>
            </Stack>
          ) : null}
          <TextField
            label="名称"
            value={props.form.name}
            onChange={event => props.onChange({ ...props.form, name: event.target.value })}
            placeholder={targetKindDef.id === 'url' ? '留空自动获取网页标题' : '例如：项目目录'}
            fullWidth
          />
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
            <TextField
              label={targetKindDef.targetLabel}
              value={props.form.target}
              onChange={event => props.onChange({ ...props.form, target: event.target.value })}
              onBlur={props.onTargetBlur}
              placeholder={targetKindDef.targetPlaceholder}
              autoFocus
              fullWidth
            />
            {targetKindDef.pickCommand ? <Button variant="text" startIcon={<LaunchRoundedIcon />} onClick={props.onPickTarget} sx={{ minWidth: 96 }}>选择</Button> : null}
          </Stack>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.25} alignItems="flex-start">
            <FormControl variant="filled" fullWidth size="small" disabled={props.saving || Boolean(targetContainer)}>
              <InputLabel id="folder-dialog-group-label">所属分类页</InputLabel>
              <Select
                variant="filled"
                labelId="folder-dialog-group-label"
                label="所属分类页"
                value={props.form.groupId}
                onChange={event => props.onChange({ ...props.form, groupId: event.target.value })}
              >
                {props.doc.groups.length ? props.doc.groups.map(group => <MenuItem key={group.id} value={group.id}>{group.name}</MenuItem>) : <MenuItem value="" disabled>请先创建分组或填写新分组</MenuItem>}
              </Select>
              {targetContainer ? <FormHelperText>收纳夹内新建会跟随“{targetContainer.name}”所在分组</FormHelperText> : null}
            </FormControl>
            <TextField
              label="新分组（可选）"
              value={props.form.newGroupName}
              onChange={event => props.onChange({ ...props.form, newGroupName: event.target.value })}
              placeholder="输入新分组名"
              disabled={Boolean(targetContainer)}
              helperText={targetContainer ? '收纳夹内项目不能单独新建分组' : undefined}
              fullWidth
            />
          </Stack>
          <IconAppearancePanel
            assetUrl={props.assetUrl}
            icon={props.form.icon}
            iconLoading={props.iconLoading}
            saving={props.saving}
            seed={iconSeed}
            systemIconDisabledText={iconDisabledText}
            systemIconEnabled={canFetchIcon}
            targetKind={targetKindDef.id}
            webIconDiscovery={props.webIconDiscovery}
            onChangeDraft={props.onChangeIconDraft}
            onFetchSystemIcon={props.onFetchSystemIcon}
            onFetchWebIcons={props.onFetchWebIcons}
            onPasteImage={props.onPasteIconImage}
            onPickImage={props.onPickIconImage}
            onReset={props.onResetIcon}
            onSelectCandidate={props.onSelectIconCandidate}
          />
          <Typography variant="caption" color="text.secondary">
            {`每个${targetKindDef.singularLabel}只属于当前分类的一个分组；右键可打开、编辑、移动、复制或删除。`}
          </Typography>
          <Stack direction="row" spacing={1} justifyContent="flex-end">
            <Button onClick={props.onClose}>取消</Button>
            <Button variant="contained" onClick={props.onSave} disabled={props.saving}>{props.editing?.id ? '保存' : '添加'}</Button>
          </Stack>
        </Stack>
      </DialogContent>
    </Dialog>
  )
}
