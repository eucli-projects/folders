import { describe, expect, it } from 'vitest'
import {
  createFolderGridMetrics,
  DEFAULT_CONTAINER_ICON_LAYOUT,
  DEFAULT_DESKTOP_ICON_LAYOUT,
} from './iconLayout'
import {
  buildFolderGridLayoutMap,
  diffFolderGridLayouts,
  findFolderGridOccupant,
  findNearestFreeLayout,
  folderGridSlot,
  getFolderGridColumnCount,
  getFolderGridLayoutFromPixel,
  getFolderGridPixelRect,
  getFolderGridTrackWidth,
  resolveFolderGridDragLayout,
  type FolderGridLayoutSource,
} from './layout'

function makeItem(id: string, x?: number, y?: number): FolderGridLayoutSource {
  return x === undefined || y === undefined ? { id } : { id, layout: { x, y } }
}

describe('自由网格单格对调布局引擎 (layout.ts)', () => {
  it('拖放到空位时仅移动当前图标，其他任意位置的图标纹丝不动', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 1, 0), makeItem('c', 2, 0), makeItem('d', 0, 2)]
    const base = buildFolderGridLayoutMap(items, 4)

    const next = resolveFolderGridDragLayout(items, base, 'a', { x: 3, y: 1 }, 4)

    expect(next.get('a')).toEqual({ x: 3, y: 1 })
    expect(next.get('b')).toEqual({ x: 1, y: 0 })
    expect(next.get('c')).toEqual({ x: 2, y: 0 })
    expect(next.get('d')).toEqual({ x: 0, y: 2 })
    expect(diffFolderGridLayouts(base, next)).toEqual([{ id: 'a', layout: { x: 3, y: 1 } }])
  })

  it('同网格拖放到已占格位时执行 1 对 1 互换，零连锁多米诺推移', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 1, 0), makeItem('c', 2, 0), makeItem('d', 3, 0)]
    const base = buildFolderGridLayoutMap(items, 4)

    const next = resolveFolderGridDragLayout(items, base, 'a', { x: 1, y: 0 }, 4)

    expect(next.get('a')).toEqual({ x: 1, y: 0 })
    expect(next.get('b')).toEqual({ x: 0, y: 0 })
    expect(next.get('c')).toEqual({ x: 2, y: 0 })
    expect(next.get('d')).toEqual({ x: 3, y: 0 })
    expect(diffFolderGridLayouts(base, next)).toEqual([
      { id: 'a', layout: { x: 1, y: 0 } },
      { id: 'b', layout: { x: 0, y: 0 } },
    ])
  })

  it('同网格跨多行对调远端图标时仍保持所有邻居原地不动', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 1, 0), makeItem('c', 2, 2), makeItem('d', 3, 2)]
    const base = buildFolderGridLayoutMap(items, 4)

    const next = resolveFolderGridDragLayout(items, base, 'a', { x: 3, y: 2 }, 4)

    expect(next.get('a')).toEqual({ x: 3, y: 2 })
    expect(next.get('d')).toEqual({ x: 0, y: 0 })
    expect(next.get('b')).toEqual({ x: 1, y: 0 })
    expect(next.get('c')).toEqual({ x: 2, y: 2 })
    expect(diffFolderGridLayouts(base, next)).toHaveLength(2)
  })

  it('拖放到自身原格位时零变更、零补丁', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 2, 1)]
    const base = buildFolderGridLayoutMap(items, 4)

    const next = resolveFolderGridDragLayout(items, base, 'a', { x: 0, y: 0 }, 4)

    expect(diffFolderGridLayouts(base, next)).toEqual([])
  })

  it('外部图标（无原格位）落入空位时仅放置该图标', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 1, 0)]
    const base = buildFolderGridLayoutMap(items, 4)
    const nextItems = [...items, makeItem('ext')]

    const next = resolveFolderGridDragLayout(nextItems, base, 'ext', { x: 2, y: 1 }, 4)

    expect(next.get('ext')).toEqual({ x: 2, y: 1 })
    expect(next.get('a')).toEqual({ x: 0, y: 0 })
    expect(next.get('b')).toEqual({ x: 1, y: 0 })
    expect(diffFolderGridLayouts(base, next)).toEqual([{ id: 'ext', layout: { x: 2, y: 1 } }])
  })

  it('外部图标落入已占格位时仅将被挤占的单个图标移至最近空位，其余邻居不动', () => {
    const items = [
      makeItem('a', 0, 0),
      makeItem('b', 1, 0),
      makeItem('c', 2, 0),
      makeItem('d', 3, 0),
    ]
    const base = buildFolderGridLayoutMap(items, 4)
    const nextItems = [...items, makeItem('ext')]

    const next = resolveFolderGridDragLayout(nextItems, base, 'ext', { x: 1, y: 0 }, 4)

    expect(next.get('ext')).toEqual({ x: 1, y: 0 })
    // 第一行全满，(1,0) 正下方 (1,1) 是曼哈顿距离 1 的唯一最近空位
    expect(next.get('b')).toEqual({ x: 1, y: 1 })
    expect(next.get('a')).toEqual({ x: 0, y: 0 })
    expect(next.get('c')).toEqual({ x: 2, y: 0 })
    expect(next.get('d')).toEqual({ x: 3, y: 0 })
    expect(diffFolderGridLayouts(base, next)).toEqual([
      { id: 'ext', layout: { x: 1, y: 0 } },
      { id: 'b', layout: { x: 1, y: 1 } },
    ])
  })

  it('findNearestFreeLayout 按曼哈顿环 + 欧氏距离 + 行列序确定性收敛', () => {
    const columns = 4
    // (1,1) 四周正交邻格全被占，对角线 (0,0)/(2,0)/(0,2)/(2,2) 均为距离 2 且欧氏距离²=2，
    // 优于 (3,1)（曼哈顿 2 但欧氏距离²=4），且优先最小 y 再最小 x -> (0,0)
    const occupied = new Set([
      folderGridSlot({ x: 1, y: 1 }, columns),
      folderGridSlot({ x: 1, y: 0 }, columns),
      folderGridSlot({ x: 0, y: 1 }, columns),
      folderGridSlot({ x: 2, y: 1 }, columns),
      folderGridSlot({ x: 1, y: 2 }, columns),
    ])

    expect(findNearestFreeLayout(occupied, { x: 1, y: 1 }, columns)).toEqual({ x: 0, y: 0 })

    // 占满 (0,0) 后，下一个同环最优应为 (2,0)
    occupied.add(folderGridSlot({ x: 0, y: 0 }, columns))
    expect(findNearestFreeLayout(occupied, { x: 1, y: 1 }, columns)).toEqual({ x: 2, y: 0 })

    // 当目标自身未占时直接返回自身
    expect(findNearestFreeLayout(occupied, { x: 3, y: 0 }, columns)).toEqual({ x: 3, y: 0 })
  })

  it('findFolderGridOccupant 准确识别被占目标且排除自身', () => {
    const items = [makeItem('a', 0, 0), makeItem('b', 2, 1)]
    const base = buildFolderGridLayoutMap(items, 4)

    expect(findFolderGridOccupant(base, 'a', { x: 2, y: 1 })).toBe('b')
    expect(findFolderGridOccupant(base, 'a', { x: 0, y: 0 })).toBeNull()
    expect(findFolderGridOccupant(base, 'a', { x: 3, y: 0 })).toBeNull()
  })

  it('桌面 (0.75x) 与收纳夹 (1.0x) 使用各自 metrics 时像素与格位双向换算精确一致', () => {
    const desktopMetrics = createFolderGridMetrics(DEFAULT_DESKTOP_ICON_LAYOUT)
    const containerMetrics = createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT)
    expect(containerMetrics.cellWidth).toBeGreaterThan(desktopMetrics.cellWidth)
    expect(containerMetrics.cellHeight).toBeGreaterThan(desktopMetrics.cellHeight)

    const columns = getFolderGridColumnCount(containerMetrics.padding * 2 + containerMetrics.cellWidth * 4, containerMetrics)
    expect(columns).toBe(4)

    const target = { x: 2, y: 1 }
    const containerRect = getFolderGridPixelRect(target, containerMetrics)
    // 使用容器 metrics 精确还原 (2, 1)
    expect(getFolderGridLayoutFromPixel(containerRect.left, containerRect.top, columns, containerMetrics)).toEqual(target)
    // 若误漏传 metrics（回退到默认桌面 0.75x）会产生坐标漂移，证明显式传参的必要性
    const wrongWithDefaultMetrics = getFolderGridLayoutFromPixel(containerRect.left, containerRect.top, columns)
    expect(wrongWithDefaultMetrics).not.toEqual(target)
  })

  it('网格轨道宽度紧贴可用列数，水平居中后单侧余量严格小于半个图标格，不出现右侧死区', () => {
    const containerMetrics = createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT)
    for (const width of [640, 960, 1253, 1318, 1406, 1478]) {
      const columns = getFolderGridColumnCount(width, containerMetrics)
      const trackWidth = getFolderGridTrackWidth(columns, containerMetrics)
      expect(trackWidth).toBeLessThanOrEqual(width)
      expect(width - trackWidth).toBeLessThan(containerMetrics.cellWidth)
      expect((width - trackWidth) / 2).toBeLessThan(containerMetrics.cellWidth / 2)
    }
  })
})
