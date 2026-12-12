import type { Notice, ToastCenter } from '../feedback/center'
import type { DirectClient } from '../types'
import { errorMessage } from '../utils'
import type { Progress } from './model'

export type Report = { revision: number; manual: boolean; rows: Progress[] }

export function describeReport({ manual, rows }: Report): Notice | null {
  if (!rows.length) return null
  const total = rows.length
  const completed = total - rows.filter(row => row.state === 'pending').length
  if (completed !== total) return {
    kind: 'progress',
    message: manual ? '正在更新网页信息' : '正在获取网页信息',
    progress: total > 1 ? { completed, total } : undefined,
  }
  const done = rows.filter(row => row.state === 'done').length
  const partial = rows.filter(row => row.state === 'partial').length
  const failed = rows.filter(row => row.state === 'failed').length
  const skipped = total - done - partial - failed
  if (done === total) {
    const verb = manual ? '已更新' : '已收藏'
    const name = Array.from(rows[0].name)
    const shortName = name.length > 32 ? `${name.slice(0, 32).join('')}…` : rows[0].name
    return { kind: 'success', message: `${verb} ${total === 1 ? shortName : `${total} 个网址`}` }
  }
  const summary = [done && `成功 ${done}`, partial && `部分完成 ${partial}`, failed && `失败 ${failed}`, skipped && `跳过 ${skipped}`]
  const single = rows[0]
  return {
    kind: failed === total ? 'error' : 'warning',
    message: total === 1 ? (single.detail || '网页信息未完整获取') : summary.filter(Boolean).join(' · '),
  }
}

// One subscription per mounted client. Acknowledgement targets exactly the report
// displayed to the user; unrelated collection events must not restart its timeout.
export function createReportStore(client: DirectClient, center: ToastCenter) {
  let details: Report | null = null
  const listeners = new Set<() => void>()
  let stop: (() => void) | undefined
  function update(next: Report | null) {
    details = next
    listeners.forEach(notify => notify())
  }
  return {
    close: () => update(null),
    snapshot: () => details,
    subscribe(notify: () => void) {
      listeners.add(notify)
      if (listeners.size === 1) stop = subscribeMetadata(client, center, update)
      return () => {
        listeners.delete(notify)
        if (!listeners.size) { stop?.(); stop = undefined }
      }
    },
  }
}

function subscribeMetadata(client: DirectClient, center: ToastCenter, openDetails: (report: Report) => void) {
  let seq = 0
  let lastRevision: number | undefined
  let active = true
  const key = 'metadata'
  const acknowledge = (revision: number) => {
    void client.request('collections.metadata.dismiss', { revision }).catch(e => {
      if (active) center.show(errorMessage(e, '确认网页信息结果失败'), 'error')
    })
  }
  const read = async () => {
    const request = ++seq
    try {
      const report = await client.request<Report>('collections.metadata.status')
      if (!active || request !== seq) return
      center.clear('metadata-read')
      if (lastRevision === report.revision) return
      lastRevision = report.revision
      const notice = describeReport(report)
      if (!notice) { center.clear(key); return }
      if (notice.kind !== 'progress') {
        notice.onDismiss = () => acknowledge(report.revision)
        if (notice.kind !== 'success') notice.actions = [{
          label: '详情与重试', run: () => {
            center.clear(key)
            acknowledge(report.revision)
            openDetails(report)
          },
        }]
      }
      center.put(key, notice)
    } catch (e) {
      if (!active || request !== seq) return
      lastRevision = undefined
      center.clear(key)
      center.put('metadata-read', { kind: 'error', message: errorMessage(e, '读取网页任务失败'),
        actions: [{ label: '重试', run: read }] })
    }
  }
  const unsubscribe = client.onCollectionsChanged(read)
  void read()
  return () => {
    active = false
    unsubscribe()
    center.clear(key)
    center.clear('metadata-read')
  }
}
