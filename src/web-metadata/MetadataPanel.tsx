import * as React from 'react'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, LinearProgress, Stack, Typography } from '@mui/material'
import type { DirectClient } from '../types'
import { MetadataPreview } from './MetadataPreview'
import { createProgressStore, type MetadataIntent } from './model'

const labels = { pending: '获取中', done: '成功', partial: '部分完成', failed: '失败', skipped: '已跳过' }

type Props = { client: DirectClient; intent: MetadataIntent; onIntent(value: MetadataIntent): void }

export function MetadataPanel({ client, intent, onIntent }: Props) {
  const store = React.useMemo(() => createProgressStore(client), [client])
  const { rows, error } = React.useSyncExternalStore(store.subscribe, store.snapshot)
  const [details, setDetails] = React.useState(false)
  const [failure, setFailure] = React.useState('')
  const pending = rows.filter(row => row.state === 'pending').length
  const failed = rows.filter(row => row.state === 'failed').length
  const done = rows.filter(row => row.state === 'done').length
  const partial = rows.filter(row => row.state === 'partial').length
  const skipped = rows.length - pending - failed - partial - done
  const dismiss = async () => {
    try { await client.request('collections.metadata.dismiss'); setDetails(false); setFailure('') }
    catch (e) { setFailure(String(e)) }
  }
  const summary = [`网页信息 ${rows.length - pending}/${rows.length}`, done && `成功 ${done}`, partial && `部分完成 ${partial}`,
    failed && `失败 ${failed}`, skipped && `跳过 ${skipped}`].filter(Boolean).join(' · ')
  return <>
    {intent && <MetadataPreview client={client} intent={intent} close={() => onIntent(null)} />}
    {(error || failure) && <Alert severity="error">{error || failure}</Alert>}
    {rows.length > 0 && <Box sx={{ flexShrink: 0, bgcolor: 'background.paper' }}>
      {pending > 0 && <LinearProgress aria-label="网页信息获取进度" variant={rows.length === 1 ? 'indeterminate' : 'determinate'} value={100 * (1 - pending / rows.length)} />}
      <Stack direction="row" alignItems="center" spacing={1} sx={{ px: 2 }}>
        <Typography variant="body2" role="status" noWrap sx={{ flex: 1 }}>{summary}</Typography>
        <Button size="small" onClick={() => setDetails(true)}>{failed || partial ? '详情与重试' : '详情'}</Button>
        {!pending && <Button size="small" onClick={dismiss}>收起结果</Button>}
      </Stack>
    </Box>}
    <Dialog open={details && rows.length > 0} onClose={() => setDetails(false)} fullWidth maxWidth="sm">
      <DialogTitle>{summary}</DialogTitle>
      <DialogContent dividers>
        {rows.map(row => <Stack key={row.id} direction="row" alignItems="center" spacing={1} sx={{ py: 0.8 }}>
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <Typography noWrap title={row.name}>{row.name}</Typography>
            <Typography variant="body2" color="text.secondary">{labels[row.state]}{row.detail && ` · ${row.detail}`}</Typography>
          </Box>
          {(row.retry.title || row.retry.icon) && <Button onClick={() => {
            setDetails(false); onIntent({ id: row.id, fields: row.retry })
          }}>重试</Button>}
        </Stack>)}
      </DialogContent>
      <DialogActions><Button onClick={() => setDetails(false)}>关闭</Button></DialogActions>
    </Dialog>
  </>
}
