import type { Phase } from '../types'
import type { Entry } from './center'
import { ToastViewport } from './Toast'

type Props = {
  phase: Phase
  error: string | null
  paused: boolean
  onRestart(): void
  onPickDataDir(): void
  onDismiss(): void
}

// Connection failures are blocking states. Their actions must always use the
// current client, including after a directory change or a failed restart.
function connectionNotice(props: Props): Entry | undefined {
  if (props.phase === 'starting') {
    return { key: 'connection', instance: -1, kind: 'progress', message: '正在连接收藏集后台…' }
  }
  if (!props.error || props.phase === 'ready') return undefined
  const dataError = props.phase === 'data-error'
  const actions = [{ label: '数据目录', run: props.onPickDataDir }]
  if (!dataError) actions.unshift({ label: '重试', run: props.onRestart })
  return {
    key: 'connection', instance: -2, kind: 'error', persistent: true,
    message: `${dataError ? '数据文件需要处理' : '后台暂不可用'}：${props.error}`,
    actions, onDismiss: props.onDismiss,
  }
}

export function AppFeedback(props: Props) {
  return <ToastViewport paused={props.paused} override={connectionNotice(props)} />
}
