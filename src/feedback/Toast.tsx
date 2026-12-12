import * as React from 'react'
import { Box, Button, CircularProgress, Fade, IconButton, Portal, Snackbar, Typography } from '@mui/material'
import CheckCircleOutlineRounded from '@mui/icons-material/CheckCircleOutlineRounded'
import InfoOutlined from '@mui/icons-material/InfoOutlined'
import ErrorOutlineRounded from '@mui/icons-material/ErrorOutlineRounded'
import CloseRounded from '@mui/icons-material/CloseRounded'
import { createToastCenter, duration, type Entry, type Notice, type ToastCenter } from './center'

const Feedback = React.createContext<ToastCenter | null>(null)

export function ToastProvider({ children }: React.PropsWithChildren) {
  const [center] = React.useState(createToastCenter)
  return <Feedback.Provider value={center}>{children}</Feedback.Provider>
}

export function useToast() {
  const center = React.useContext(Feedback)
  if (!center) throw new Error('ToastProvider 未挂载')
  return center
}

function SymbolMark({ notice }: { notice: Notice }) {
  const size = 17
  if (notice.kind === 'progress') {
    const progress = notice.progress
    return <Box sx={{ position: 'relative', display: 'grid', placeItems: 'center', flexShrink: 0, color: '#90e4c2' }}>
      <CircularProgress aria-hidden variant="determinate" value={100} size={size} thickness={4.6}
        sx={{ position: 'absolute', color: '#52605d' }} />
      <CircularProgress aria-label="操作进度" size={size} color="inherit" thickness={4.6}
        variant={progress?.completed ? 'determinate' : 'indeterminate'}
        value={progress ? 100 * progress.completed / progress.total : undefined} />
    </Box>
  }
  const icon = { success: CheckCircleOutlineRounded, info: InfoOutlined, warning: ErrorOutlineRounded, error: ErrorOutlineRounded }
  const Icon = icon[notice.kind]
  const colors = { success: '#90e4c2', info: '#e0e8e6', warning: '#ffcf82', error: '#ffaaa2' }
  return <Icon aria-hidden sx={{ fontSize: size, color: colors[notice.kind] }} />
}

function Bubble({ item, dismiss }: { item: Entry; dismiss(): void }) {
  const [closing, setClosing] = React.useState(false)
  const important = item.kind === 'error' || item.kind === 'warning'
  const close = () => setClosing(true)
  return <Snackbar
    open={!closing}
    autoHideDuration={duration(item)}
    anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
    onClose={(_, reason) => { if (reason === 'timeout') close() }}
    slots={{ transition: Fade }} transitionDuration={{ enter: 150, exit: 130 }}
    slotProps={{ transition: { onExited: () => { if (closing) dismiss() } } }}
    sx={{ pointerEvents: 'none', zIndex: theme => theme.zIndex.snackbar,
      '&&': { left: '50%', right: 'auto', transform: 'translateX(-50%)', bottom: 'clamp(48px, 7vh, 64px)', width: 'max-content', maxWidth: 'calc(100vw - 24px)' } }}>
    <Box data-toast={item.key.split(':')[0]} data-kind={item.kind} data-persistent={!!item.persistent}
      sx={{ display: 'flex', gap: 1, alignItems: 'center', minWidth: 0, py: 0.85, pl: 1.75,
        pr: important || item.actions?.length ? 1 : 1.75, minHeight: 38, borderRadius: '22px',
        bgcolor: '#202a2a', color: '#fafcfb', boxShadow: '0 5px 20px rgb(15 23 42 / 22%)',
        border: '1px solid rgb(255 255 255 / 10%)', maxWidth: 'min(560px, calc(100vw - 24px))',
        '@keyframes toast-in': { from: { translate: '0 6px' }, to: { translate: '0 0' } },
        '@media (prefers-reduced-motion: no-preference)': { animation: 'toast-in 150ms ease-out' } }}>
      <SymbolMark notice={item} />
      <Typography role={important ? 'alert' : 'status'} aria-atomic="true" component="span"
        sx={{ fontSize: 13, fontWeight: 500, lineHeight: 1.45, overflowWrap: 'anywhere', minWidth: 0,
          maxHeight: '28vh', overflow: 'auto', pointerEvents: item.persistent ? 'auto' : 'none' }}>
        {item.message}
        {item.progress && <Box component="span" sx={{ ml: 1, whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums', color: '#90e4c2' }}>
          {item.progress.completed} / {item.progress.total}
        </Box>}
      </Typography>
      {item.actions?.map(action => <Button key={action.label} onMouseDown={e => e.preventDefault()}
        onClick={e => { e.stopPropagation(); action.run() }}
        sx={{ pointerEvents: 'auto', flexShrink: 0, color: '#90e4c2', minWidth: 0, minHeight: 24, px: 0.65, py: 0, fontSize: 12 }}>
        {action.label}
      </Button>)}
      {(important || item.persistent) && <IconButton aria-label="关闭提示" onMouseDown={e => e.preventDefault()}
        onClick={e => { e.stopPropagation(); close() }} sx={{ pointerEvents: 'auto', p: 0.4, color: '#e1e7e5' }}>
        <CloseRounded sx={{ fontSize: 16 }} />
      </IconButton>}
    </Box>
  </Snackbar>
}

export function ToastViewport({ paused, override }: { paused: boolean; override?: Entry }) {
  const center = useToast()
  const queued = React.useSyncExternalStore(center.subscribe, center.snapshot)
  const item = override ?? queued
  if (!item || paused) return null
  return <Portal><Bubble key={item.instance} item={item}
    dismiss={() => override ? override.onDismiss?.() : center.dismiss(item)} /></Portal>
}
