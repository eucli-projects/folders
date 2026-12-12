import { describe, expect, it, vi } from 'vitest'
import { createToastCenter, duration } from './center'

describe('统一悬浮反馈', () => {
  it('同一任务从进度到结果保留展示实例，过期关闭不能消掉新消息', () => {
    const center = createToastCenter()
    const job = center.put('job', { kind: 'progress', message: '加载' })
    const next = center.put('job', { kind: 'progress', message: '2 / 3' })
    const result = center.put('job', { kind: 'success', message: '完成' })
    expect(job.instance).toBe(next.instance)
    expect(job.instance).toBe(result.instance)
    expect(duration(next)).toBeNull()
    expect(duration(result)).toBe(2000)
    center.dismiss(job)
    expect(center.snapshot()).toBe(result)
    const fresh = center.put('job', { kind: 'progress', message: '重新加载' })
    expect(fresh.instance).not.toBe(job.instance)
    center.dismiss(result)
    expect(center.snapshot()).toBe(fresh)
  })

  it('警告插队、相同消息去重，返回时显示任务最新进度', () => {
    const center = createToastCenter()
    center.put('job', { kind: 'progress', message: '开始' })
    center.show('操作失败', 'error')
    const error = center.snapshot()!
    center.show('操作失败', 'error')
    center.put('job', { kind: 'progress', message: '更新中' })
    expect(center.snapshot()).toBe(error)
    expect(duration(error)).toBeGreaterThan(2000)
    center.dismiss(error)
    expect(center.snapshot()?.message).toBe('更新中')
    center.clear('job')
    expect(center.snapshot()).toBeNull()
  })

  it('严重故障保持到处理或关闭，回执仅触发一次', () => {
    const center = createToastCenter()
    const onDismiss = vi.fn()
    const entry = center.put('blocked', { kind: 'error', message: '读取失败', persistent: true, onDismiss })
    center.show('已复制', 'success')
    expect(center.snapshot()).toBe(entry)
    expect(duration(entry)).toBeNull()
    center.dismiss(entry)
    center.dismiss(entry)
    expect(onDismiss).toHaveBeenCalledOnce()
    expect(center.snapshot()?.message).toBe('已复制')
  })
})
