import { useToast } from './feedback/Toast'
import { errorMessage } from './utils'
import * as React from 'react'
import { Button, Chip, FormControlLabel, InputAdornment, Paper, Stack, Switch, TextField, Typography } from '@mui/material'
import type { DirectClient } from './types'

type Settings = { enabled: boolean; port: number; apiKey: string }
type Status = { settings: Settings; running: boolean; error?: string }

export function ExternalAccessSettings({ client }: { client: DirectClient }) {
  const toast = useToast()
  const [attempt, retry] = React.useReducer((n: number) => n + 1, 0)
  const store = React.useMemo(() => {
    let snapshot: Status | null = null
    return {
      snapshot: () => snapshot,
      subscribe(notify: () => void) {
        let live = true
        toast.put('settings-read', { kind: 'progress', message: '正在读取外部控制设置…' })
        void client.request<Status>('external.status').then(status => {
          if (!live) return
          toast.clear('settings-read')
          if (status.error) toast.put('settings', { kind: 'error', message: status.error })
          snapshot = status
          notify()
        }).catch(e => {
          if (live) toast.put('settings-read', { kind: 'error', message: errorMessage(e, '读取外部控制设置失败'),
            actions: [{ label: '重试', run: retry }] })
        })
        return () => { live = false; toast.clear('settings-read') }
      },
    }
  }, [client, toast, attempt])
  const status = React.useSyncExternalStore(store.subscribe, store.snapshot)
  return status ? <AccessForm client={client} initial={status} /> : null
}

function AccessForm({ client, initial }: { client: DirectClient; initial: Status }) {
  const [status, setStatus] = React.useState(initial)
  const [draft, setDraft] = React.useState(initial.settings)
  const [visible, setVisible] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [generating, setGenerating] = React.useState(false)
  const toast = useToast()
  const setNotice = (message: string) => toast.put('settings', { kind: 'success', message })

  const portInvalid = !Number.isInteger(draft.port) || draft.port < 1 || draft.port > 65535
  const keyInvalid = (draft.enabled || draft.apiKey !== '') && !/^[!-~]{16,256}$/.test(draft.apiKey)
  const change = (patch: Partial<Settings>) => {
    setDraft(current => ({ ...current, ...patch }))
  }
  const save = async () => {
    setSaving(true)
    try {
      const next = await client.request<Status>('external.save', draft)
      setStatus(next); setDraft(next.settings); setVisible(false)
      setNotice(next.running ? '设置已生效，端口或 Key 变动时请同步更新 CLI' : '外部控制已关闭。')
    } catch (e) { toast.put('settings', { kind: 'error', message: errorMessage(e, '外部控制设置操作失败') }) }
    finally { setSaving(false) }
  }
  const generate = async () => {
    setGenerating(true)
    try {
      change({ apiKey: await client.request<string>('external.generateKey') })
      setNotice('新 Key 保存后生效，届时旧 Key 即失效。')
    } catch (e) { toast.put('settings', { kind: 'error', message: errorMessage(e, '生成访问 Key 失败') }) }
    finally { setGenerating(false) }
  }
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(draft.apiKey)
      setNotice('已复制访问 Key')
    } catch (e) { toast.put('settings', { kind: 'error', message: errorMessage(e, '复制访问 Key 失败') }) }
  }
  return (
    <Paper variant="outlined" sx={{ p: 2, borderRadius: 3 }}>
      <Stack spacing={1.5}>
        <Stack direction="row" alignItems="center" spacing={1} flexWrap="wrap" useFlexGap>
          <Typography fontWeight={900}>外部控制访问</Typography>
          <Chip size="small" color={status.error ? 'error' : status.running ? 'success' : 'default'}
            label={status.error ? '启动失败' : status.running ? `运行中 · 127.0.0.1:${status.settings.port}` : '未启用'} />
        </Stack>
        <Typography variant="body2" color="text.secondary">仅允许本机通过 Key 管理收藏与分组。设置跟随当前数据目录，不开放启动文件或网址操作。</Typography>
        <Stack direction={{ xs: 'column', sm: 'row' }} gap={1.5}>
          <FormControlLabel control={<Switch checked={draft.enabled} disabled={saving} onChange={e => change({ enabled: e.target.checked })} />} label="启用外部控制" />
          <TextField label="监听端口" size="small" type="number" disabled={saving} value={draft.port || ''}
            error={portInvalid} helperText={portInvalid ? '请输入 1–65535 的整数' : ''} onChange={e => change({ port: Number(e.target.value) })} />
        </Stack>
        <TextField label="访问 Key" type={visible ? 'text' : 'password'} value={draft.apiKey} autoComplete="off" disabled={saving}
          onChange={e => change({ apiKey: e.target.value })} error={keyInvalid} helperText={keyInvalid ? '请生成 Key 或填写 16–256 个非空白可见 ASCII 字符。' : ''}
          slotProps={{ input: { endAdornment: <InputAdornment position="end">
            <Button onClick={() => setVisible(v => !v)}>{visible ? '隐藏' : '显示'}</Button>
            <Button disabled={!draft.apiKey} onClick={() => void copy()}>复制</Button>
          </InputAdornment> } }} />
        <Stack direction="row" spacing={1}>
          <Button variant="contained" disabled={saving || portInvalid || keyInvalid} onClick={() => void save()}>保存外部控制设置</Button>
          <Button disabled={saving || generating} onClick={() => void generate()}>生成 Key</Button>
        </Stack>
      </Stack>
    </Paper>
  )
}
