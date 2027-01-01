import CreateNewFolderRoundedIcon from '@mui/icons-material/CreateNewFolderRounded'
import Inventory2RoundedIcon from '@mui/icons-material/Inventory2Rounded'
import OpenWithRoundedIcon from '@mui/icons-material/OpenWithRounded'
import { Box, Chip, Paper, Stack, Typography, alpha } from '@mui/material'
import type { UnifiedDragUiState } from './folder-grid/useUnifiedDesktopDrag'

type Props = {
  dragUiState: UnifiedDragUiState | null
}

export function DesktopDragHint(props: Props): React.ReactNode {
  const drag = props.dragUiState
  if (!drag) return null

  const { entity, target } = drag

  if (target.kind === 'container-cell') {
    if (target.isExternalDrop) {
      return (
        <DragHintShell
          chip="Drop"
          color="success"
          icon={<Inventory2RoundedIcon fontSize="small" />}
          title={`松手放入「${target.containerName}」`}
          description="可自由挑选格位（松开 Ctrl 也可放下），拖出面板外将回到桌面。"
        />
      )
    }
    return (
      <DragHintShell
        chip="Move"
        color="info"
        icon={<OpenWithRoundedIcon fontSize="small" />}
        title="调整位置或拖出收纳夹"
        description="在面板内可自由定位或单格对调；拖出收纳夹面板外可移回桌面。"
      />
    )
  }

  if (target.kind === 'desktop-folder-icon') {
    return (
      <DragHintShell
        chip="Ctrl"
        color="primary"
        icon={<Inventory2RoundedIcon fontSize="small" />}
        title={`松手放入「${target.containerName}」`}
        description="立即松手直接放入，继续停留片刻可自动展开收纳夹自由选位。"
      />
    )
  }

  if (target.kind === 'desktop-merge-item' && entity.kind === 'item') {
    return (
      <DragHintShell
        chip="Ctrl"
        color="primary"
        icon={<CreateNewFolderRoundedIcon fontSize="small" />}
        title="松手创建新收纳夹"
        description={`松手后会把“${entity.item.name}”和“${target.targetItemName}”合并为新收纳夹。`}
      />
    )
  }

  if (target.kind === 'desktop-ctrl-idle') {
    return (
      <DragHintShell
        chip="Ctrl"
        color="primary"
        icon={<Inventory2RoundedIcon fontSize="small" />}
        title="Ctrl 收纳模式"
        description="拖到收纳夹或另一个图标上方松手即可收纳；空白处松手将取消操作。"
      />
    )
  }

  if (entity.kind === 'container') {
    return (
      <DragHintShell
        chip="Move"
        color="info"
        icon={<OpenWithRoundedIcon fontSize="small" />}
        title="调整收纳夹位置"
        description="自由拖放到桌面任意空位，或与目标位置图标单格对调。"
      />
    )
  }

  if (entity.sourceSurface === 'container') {
    return (
      <DragHintShell
        chip="Ctrl"
        color="warning"
        icon={<Inventory2RoundedIcon fontSize="small" />}
        title="松手移出到桌面"
        description="直接松手放到当前桌面位置；按住 Ctrl 可拖入其他收纳夹或合并新建。"
      />
    )
  }

  return (
    <DragHintShell
      chip="Ctrl"
      color="warning"
      icon={<Inventory2RoundedIcon fontSize="small" />}
      title="按住 Ctrl 收纳"
      description="普通拖拽自由定位或单格对调；按住 Ctrl 拖到收纳夹或图标上才会收纳。"
    />
  )
}

function DragHintShell(props: {
  chip: string
  color: 'info' | 'primary' | 'success' | 'warning'
  description: string
  icon: React.ReactNode
  title: string
}) {
  return (
    <Box
      data-drag-hint="true"
      sx={{
        position: 'fixed',
        left: '50%',
        bottom: { xs: 18, sm: 26 },
        zIndex: theme => theme.zIndex.modal + 4,
        pointerEvents: 'none',
        transform: 'translateX(-50%)',
        width: 'min(92vw, 460px)',
      }}
    >
      <Paper
        elevation={0}
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 1.35,
          px: 1.6,
          py: 1.25,
          borderRadius: 5,
          color: '#0f172a',
          bgcolor: 'rgba(255, 255, 255, 0.9)',
          border: theme => `1px solid ${alpha(theme.palette[props.color].main, 0.24)}`,
          boxShadow: theme => `0 18px 44px ${alpha(theme.palette[props.color].main, 0.2)}`,
          backdropFilter: 'blur(18px) saturate(1.12)',
          WebkitBackdropFilter: 'blur(18px) saturate(1.12)',
        }}
      >
        <Box
          sx={{
            width: 44,
            height: 44,
            borderRadius: 3.2,
            flex: '0 0 auto',
            display: 'grid',
            placeItems: 'center',
            color: '#FFFFFF',
            bgcolor: `${props.color}.main`,
            boxShadow: theme => `0 12px 24px ${alpha(theme.palette[props.color].main, 0.24)}`,
          }}
        >
          {props.icon}
        </Box>
        <Box sx={{ minWidth: 0 }}>
          <Stack direction="row" alignItems="center" spacing={0.85} sx={{ minWidth: 0 }}>
            <Typography fontWeight={950} noWrap>{props.title}</Typography>
            <Chip size="small" label={props.chip} color={props.color} sx={{ height: 22, fontWeight: 950 }} />
          </Stack>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>{props.description}</Typography>
        </Box>
      </Paper>
    </Box>
  )
}
