import * as React from 'react'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from '@mui/material'
import { useToast } from '../feedback/Toast'
import type { DirectClient } from '../types'
import { MetadataPreview } from './MetadataPreview'
import { createReportStore, describeReport } from './feedback'
import type { MetadataIntent } from './model'

const labels = { pending: '获取中', done: '成功', partial: '部分完成', failed: '失败', skipped: '已跳过' }

type Props = { client: DirectClient; intent: MetadataIntent; onIntent(value: MetadataIntent): void }

// Render only the user's explicit dialogs. Progress itself never creates a grid sibling.
export function MetadataPanel({ client, intent, onIntent }: Props) {
  const center = useToast()
  const store = React.useMemo(() => createReportStore(client, center), [client, center])
  const details = React.useSyncExternalStore(store.subscribe, store.snapshot)
  const closePreview = React.useCallback(() => onIntent(null), [onIntent])
  return <>
    {intent && <MetadataPreview client={client} intent={intent} close={closePreview} />}
    <Dialog open={!!details} onClose={store.close} fullWidth maxWidth="sm">
      <DialogTitle>{details && describeReport(details)?.message}</DialogTitle>
      <DialogContent dividers>
        {details?.rows.map(row => <Stack key={row.id} direction="row" alignItems="center" spacing={1} sx={{ py: 0.8 }}>
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <Typography noWrap title={row.name}>{row.name}</Typography>
            <Typography variant="body2" color="text.secondary">{labels[row.state]}{row.detail && ` · ${row.detail}`}</Typography>
          </Box>
          {(row.retry.title || row.retry.icon) && <Button onClick={() => {
            store.close(); onIntent({ categoryId: row.categoryId, id: row.id, fields: row.retry })
          }}>重试</Button>}
        </Stack>)}
      </DialogContent>
      <DialogActions><Button onClick={store.close}>关闭</Button></DialogActions>
    </Dialog>
  </>
}
