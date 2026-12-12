import { describe, expect, it, vi } from 'vitest'
import { createToastCenter } from '../feedback/center'
import type { DirectClient } from '../types'
import { createReportStore, describeReport, type Report } from './feedback'
import type { Progress } from './model'

function report(revision: number, ...states: Progress['state'][]): Report {
  return { revision, manual: false, rows: states.map((state, i) => ({ id: String(i), name: `网址${i}`, state, retry: { title: false, icon: state === 'partial' } })) }
}

describe('网页任务反馈', () => {
  it('单项转圈，多项合计，失败和成功分开计数', () => {
    expect(describeReport(report(0))).toBeNull()
    expect(describeReport(report(1, 'pending'))?.progress).toBeUndefined()
    expect(describeReport(report(2, 'done', 'pending', 'partial'))?.progress).toEqual({ completed: 2, total: 3 })
    expect(describeReport(report(3, 'done', 'failed', 'partial'))?.message).toBe('成功 1 · 部分完成 1 · 失败 1')
    expect(describeReport(report(4, 'done', 'done'))?.message).toBe('已收藏 2 个网址')
    expect(describeReport({ ...report(5, 'done'), manual: true })?.message).toBe('已更新 网址0')
  })

  it('只接受最新状态，重复事件不刷新倒计时，详情保留失败字段', async () => {
    let changed: () => void = () => {}
    const resolvers: ((r: Report) => void)[] = []
    const request = vi.fn((method: string) => method.endsWith('.status')
      ? new Promise<Report>(resolve => resolvers.push(resolve)) : Promise.resolve(true))
    const client = { request, onCollectionsChanged: (fn: () => void) => { changed = fn; return () => {} } } as unknown as DirectClient
    const center = createToastCenter()
    const store = createReportStore(client, center)
    const unsubscribe = store.subscribe(vi.fn())
    changed()
    resolvers[1](report(2, 'partial'))
    await Promise.resolve()
    const warning = center.snapshot()!
    resolvers[0](report(1, 'pending'))
    changed()
    resolvers[2](report(2, 'partial'))
    await Promise.resolve()
    expect(center.snapshot()).toBe(warning)
    warning.actions![0].run()
    expect(store.snapshot()?.rows[0].retry.icon).toBe(true)
    expect(request).toHaveBeenCalledWith('collections.metadata.dismiss', { revision: 2 })
    expect(center.snapshot()).toBeNull()
    changed()
    unsubscribe()
    resolvers[3](report(3, 'pending'))
    await Promise.resolve()
    expect(center.snapshot()).toBeNull()
  })
})
