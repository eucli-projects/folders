import { useToast } from '../feedback/Toast'
import { errorMessage } from '../utils'
import * as React from 'react'
import { Box, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from '@mui/material'
import type { DirectClient } from '../types'
import { initialChoices, type Fields, type MetadataIntent, type Plan } from './model'

type Props = { client: DirectClient; intent: NonNullable<MetadataIntent>; close(): void }

// Read a single snapshot per preview. The server checks it again before enqueueing.
export function MetadataPreview(props: Props) {
  const { client, intent, close } = props
  const toast = useToast()
  const store = React.useMemo(() => {
    let result: Plan[] | null = null
    return {
      snapshot: () => result,
      subscribe(notify: () => void) {
        let live = true
        toast.put('metadata-preview', { kind: 'progress', message: '正在读取可补全的网址…' })
        void client.request<Plan[]>('collections.metadata.preview', { categoryId: intent.categoryId, id: intent.id }).then(rows => {
          if (!live) return
          toast.clear('metadata-preview')
          if (!rows.length) {
            toast.show('当前没有需要补全的网址')
            close()
            return
          }
          result = rows
          notify()
        }).catch(e => {
          if (!live) return
          toast.show(errorMessage(e, '读取网址失败'), 'error')
          close()
        })
        return () => { live = false; toast.clear('metadata-preview') }
      },
    }
  }, [client, intent, toast, close])
  const rows = React.useSyncExternalStore(store.subscribe, store.snapshot)
  if (!rows) return null
  return <Dialog open onClose={close} fullWidth maxWidth="sm">
    <DialogTitle>{intent.id ? '重新获取网页信息' : '批量补全网页信息'}</DialogTitle>
    <Choices {...props} rows={rows} />
  </Dialog>
}

function Choices({ client, intent, close, rows }: Props & { rows: Plan[] }) {
  const [choices, setChoices] = React.useState(() => initialChoices(rows, intent.fields))
  const [submitting, setSubmitting] = React.useState(false)
  const toast = useToast()
  const selection = choices.filter(c => c.fields.title || c.fields.icon)
  const submit = async () => {
    setSubmitting(true)
    try {
      await client.request('collections.metadata.start', { categoryId: intent.categoryId, id: intent.id, selection })
      close()
    } catch (e) { toast.show(errorMessage(e, '提交网页信息任务失败'), 'error'); setSubmitting(false) }
  }
  function toggle(id: string, field: keyof Fields, checked: boolean) {
    setChoices(items => items.map(c => c.id === id ? { ...c, fields: { ...c.fields, [field]: checked } } : c))
  }
  return <>
    <DialogContent dividers>
      <Stack spacing={1.5}>
        <Typography variant="body2" color="text.secondary">
          {intent.id ? '仅替换勾选项，包括手动设置的值。获取失败时保留原值。'
            : '范围：当前分类的全部分组。仅列出缺失项和默认名称。旧名称来源不明时，需你主动勾选才会替换。'}
          确认后会访问这些网页，不使用浏览器登录状态。
        </Typography>
        <Box sx={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) 56px 56px', alignItems: 'center', gap: 0.5 }}>
          <Typography variant="caption">当前名称 · 分组 / 网址</Typography>
          <Typography variant="caption" align="center">名称</Typography>
          <Typography variant="caption" align="center">图标</Typography>
          {rows.map((row, i) => <React.Fragment key={row.id}>
            <Box sx={{ minWidth: 0, py: 0.6 }}>
              <Typography fontWeight={700} noWrap title={row.name}>{row.name}</Typography>
              <Typography variant="body2" noWrap color="text.secondary" title={row.url}>{row.group} · {row.url}</Typography>
              {row.ambiguous && <Typography variant="caption" color="warning.main">旧名称可能是手填的，需确认</Typography>}
            </Box>
            {(['title', 'icon'] as const).map(key => <Checkbox key={key}
              disabled={submitting || !row.fields[key]} checked={choices[i].fields[key]}
              slotProps={{ input: { 'aria-label': `${key === 'title' ? '更新名称' : '更新图标'}：${row.name}` } }}
              onChange={e => toggle(row.id, key, e.target.checked)} />)}
          </React.Fragment>)}
        </Box>
      </Stack>
    </DialogContent>
    <DialogActions sx={{ p: 2 }}>
      <Typography sx={{ flex: 1 }} variant="body2">已选 {selection.length} / {rows.length} 个网址</Typography>
      <Button onClick={close} disabled={submitting}>取消</Button>
      <Button variant="contained" onClick={submit} disabled={!selection.length || submitting}>确认获取</Button>
    </DialogActions>
  </>
}
