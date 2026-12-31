import { describe, expect, it } from 'vitest'
import type { CollectionContainer, CollectionItem, DesktopGridEntry } from '../types'
import { desktopEntryKey } from './desktopEntries'
import {
  createFolderGridMetrics,
  DEFAULT_CONTAINER_ICON_LAYOUT,
  DEFAULT_DESKTOP_ICON_LAYOUT,
} from './iconLayout'
import { buildFolderGridLayoutMap, getFolderGridPixelRect } from './layout'
import {
  CONTAINER_EXIT_HYSTERESIS_PX,
  computeFloatingCardPosition,
  computeGrabRatio,
  resolveUnifiedDragFrame,
  type DraggedEntity,
  type OpenContainerSurfaceSnapshot,
  type RectLike,
  type UnifiedDesktopSurfaceSnapshot,
  type UnifiedDragSessionSnapshot,
} from './unifiedDragState'

const DESKTOP_METRICS = createFolderGridMetrics(DEFAULT_DESKTOP_ICON_LAYOUT)
const CONTAINER_METRICS = createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT)

function makeItem(id: string, extra?: Partial<CollectionItem>): CollectionItem {
  return {
    id,
    name: id,
    target: { kind: 'folder', path: `E:/${id}` },
    groupId: 'default',
    pageOrder: 0,
    createdAt: '',
    updatedAt: '',
    createdAtMs: 1,
    updatedAtMs: 1,
    ...extra,
  }
}

function makeContainer(id: string, extra?: Partial<CollectionContainer>): CollectionContainer {
  return {
    id,
    name: `夹-${id}`,
    groupId: 'default',
    pageOrder: 0,
    createdAt: '',
    updatedAt: '',
    createdAtMs: 1,
    updatedAtMs: 1,
    ...extra,
  }
}

function makeRect(left: number, top: number, width: number, height: number): RectLike {
  return { left, top, right: left + width, bottom: top + height, width, height }
}

function makeDesktopSurface(entries: DesktopGridEntry[], columnCount = 5): UnifiedDesktopSurfaceSnapshot {
  const items = entries.map(entry => ({ id: desktopEntryKey(entry.kind, entry.id), layout: entry.layout }))
  const baseLayouts = buildFolderGridLayoutMap(items, columnCount)
  const entryByKey = new Map(entries.map(entry => [desktopEntryKey(entry.kind, entry.id), entry]))
  const width = DESKTOP_METRICS.padding * 2 + DESKTOP_METRICS.cellWidth * columnCount
  const height = 700
  const gridRect = makeRect(0, 60, width, height)
  return {
    gridRect,
    boundsRect: gridRect,
    columnCount,
    metrics: DESKTOP_METRICS,
    items,
    baseLayouts,
    visibleEntryByKey: entryByKey,
  }
}

function makeContainerSurface(
  container: CollectionContainer,
  containerItems: CollectionItem[],
  options?: { openedByHover?: boolean; panelRect?: RectLike; columnCount?: number },
): OpenContainerSurfaceSnapshot {
  const columnCount = options?.columnCount ?? 4
  const items = containerItems.map(item => ({ id: item.id, layout: item.containerLayout }))
  const baseLayouts = buildFolderGridLayoutMap(items, columnCount)
  const panelRect = options?.panelRect ?? makeRect(160, 140, 760, 480)
  const gridRect = makeRect(panelRect.left + 40, panelRect.top + 32, panelRect.width - 80, panelRect.height - 64)
  return {
    container,
    panelRect,
    gridRect,
    boundsRect: panelRect,
    columnCount,
    metrics: CONTAINER_METRICS,
    items,
    baseLayouts,
    openedByHover: Boolean(options?.openedByHover),
  }
}

function cellCenter(
  gridRect: RectLike,
  layout: { x: number; y: number },
  metrics: typeof DESKTOP_METRICS,
): { clientX: number; clientY: number } {
  const rect = getFolderGridPixelRect(layout, metrics)
  return {
    clientX: gridRect.left + rect.left + rect.width / 2,
    clientY: gridRect.top + rect.top + rect.height / 2,
  }
}

function makeSession(
  entity: DraggedEntity,
  overrides?: Partial<UnifiedDragSessionSnapshot>,
): UnifiedDragSessionSnapshot {
  return {
    entity,
    grabRatioX: 0.5,
    grabRatioY: 0.5,
    ctrlKey: false,
    hasExitedSourceContainer: false,
    hoverOpenedContainerId: null,
    hoverOpenAnchorRect: null,
    hasEnteredHoverContainer: false,
    ...overrides,
  }
}

describe('统一世界跨面拖拽状态机 (unifiedDragState.ts)', () => {
  const itemA = makeItem('a', { layout: { x: 0, y: 0 } })
  const itemB = makeItem('b', { layout: { x: 1, y: 0 } })
  const folderF = makeContainer('f', { layout: { x: 2, y: 0 } })
  const folderG = makeContainer('g', { layout: { x: 3, y: 0 } })
  const insideM = makeItem('m', { containerId: 'f', containerLayout: { x: 0, y: 0 } })
  const insideN = makeItem('n', { containerId: 'f', containerLayout: { x: 1, y: 0 } })

  const desktopEntries: DesktopGridEntry[] = [
    { kind: 'item', id: 'a', name: 'a', layout: itemA.layout, item: itemA },
    { kind: 'item', id: 'b', name: 'b', layout: itemB.layout, item: itemB },
    { kind: 'container', id: 'f', name: folderF.name, layout: folderF.layout, container: folderF, itemCount: 2 },
    { kind: 'container', id: 'g', name: folderG.name, layout: folderG.layout, container: folderG, itemCount: 0 },
  ]

  const desktop = makeDesktopSurface(desktopEntries)

  it('按比例抓点重锚定在桌面 (0.75x) 与收纳夹 (1.0x) 间切换时光标相对位置零跳变', () => {
    const tileRect = makeRect(100, 200, DESKTOP_METRICS.itemWidth, DESKTOP_METRICS.itemHeight)
    const ratio = computeGrabRatio(
      100 + DESKTOP_METRICS.itemWidth * 0.25,
      200 + DESKTOP_METRICS.itemHeight * 0.75,
      tileRect,
    )
    expect(ratio.grabRatioX).toBeCloseTo(0.25, 5)
    expect(ratio.grabRatioY).toBeCloseTo(0.75, 5)

    const pointer = { clientX: 400, clientY: 320 }
    const desktopPos = computeFloatingCardPosition(pointer.clientX, pointer.clientY, ratio, DESKTOP_METRICS)
    const containerPos = computeFloatingCardPosition(pointer.clientX, pointer.clientY, ratio, CONTAINER_METRICS)

    expect((pointer.clientX - desktopPos.left) / DESKTOP_METRICS.itemWidth).toBeCloseTo(0.25, 5)
    expect((pointer.clientY - desktopPos.top) / DESKTOP_METRICS.itemHeight).toBeCloseTo(0.75, 5)
    expect((pointer.clientX - containerPos.left) / CONTAINER_METRICS.itemWidth).toBeCloseTo(0.25, 5)
    expect((pointer.clientY - containerPos.top) / CONTAINER_METRICS.itemHeight).toBeCloseTo(0.75, 5)
  })

  it('桌面普通拖拽识别空位与已占对调目标', () => {
    const entity: DraggedEntity = { kind: 'item', entryKey: 'item:a', item: itemA, sourceSurface: 'desktop' }
    const session = makeSession(entity)

    const emptyPt = cellCenter(desktop.gridRect, { x: 4, y: 1 }, DESKTOP_METRICS)
    const emptyFrame = resolveUnifiedDragFrame(session, emptyPt, desktop, null)
    expect(emptyFrame.activeVisualSurface).toBe('desktop')
    expect(emptyFrame.target).toEqual({
      kind: 'desktop-cell',
      surface: 'desktop',
      layout: { x: 4, y: 1 },
      occupantKey: null,
    })

    const swapPt = cellCenter(desktop.gridRect, { x: 1, y: 0 }, DESKTOP_METRICS)
    const swapFrame = resolveUnifiedDragFrame(session, swapPt, desktop, null)
    expect(swapFrame.target).toEqual({
      kind: 'desktop-cell',
      surface: 'desktop',
      layout: { x: 1, y: 0 },
      occupantKey: 'item:b',
    })
  })

  it('拖拽桌面收纳夹本体时即使按住 Ctrl 也仅做桌面定位与对调，不触发嵌套或合并', () => {
    const entity: DraggedEntity = {
      kind: 'container',
      entryKey: 'container:f',
      container: folderF,
      itemCount: 2,
      previewItems: [insideM, insideN],
      sourceSurface: 'desktop',
    }
    const session = makeSession(entity, { ctrlKey: true })
    const pt = cellCenter(desktop.gridRect, { x: 1, y: 0 }, DESKTOP_METRICS)

    const frame = resolveUnifiedDragFrame(session, pt, desktop, null)
    expect(frame.target).toEqual({
      kind: 'desktop-cell',
      surface: 'desktop',
      layout: { x: 1, y: 0 },
      occupantKey: 'item:b',
    })
    expect(frame.hoverOpenCandidateId).toBeNull()
  })

  it('Ctrl 拖拽悬停桌面另一项触发合并，悬停收纳夹图标触发快放与停留展开，悬停空白处取消', () => {
    const entity: DraggedEntity = { kind: 'item', entryKey: 'item:a', item: itemA, sourceSurface: 'desktop' }
    const session = makeSession(entity, { ctrlKey: true })

    // 悬停桌面图标 B -> 合并创建新收纳夹
    const mergePt = cellCenter(desktop.gridRect, { x: 1, y: 0 }, DESKTOP_METRICS)
    const mergeFrame = resolveUnifiedDragFrame(session, mergePt, desktop, null)
    expect(mergeFrame.target).toEqual({
      kind: 'desktop-merge-item',
      surface: 'desktop',
      targetItemId: 'b',
      targetItemName: 'b',
      layout: { x: 1, y: 0 },
    })
    expect(mergeFrame.hoverOpenCandidateId).toBeNull()

    // 悬停收纳夹 F -> 接受放手直投 + 登记停留展开候选
    const folderPt = cellCenter(desktop.gridRect, { x: 2, y: 0 }, DESKTOP_METRICS)
    const folderFrame = resolveUnifiedDragFrame(session, folderPt, desktop, null)
    expect(folderFrame.target).toEqual({
      kind: 'desktop-folder-icon',
      surface: 'desktop',
      containerId: 'f',
      containerName: folderF.name,
      layout: { x: 2, y: 0 },
    })
    expect(folderFrame.hoverOpenCandidateId).toBe('f')

    // 悬停桌面空白处 -> Ctrl 空闲取消态
    const blankPt = cellCenter(desktop.gridRect, { x: 4, y: 2 }, DESKTOP_METRICS)
    const blankFrame = resolveUnifiedDragFrame(session, blankPt, desktop, null)
    expect(blankFrame.target).toEqual({ kind: 'desktop-ctrl-idle', surface: 'desktop' })
    expect(blankFrame.hoverOpenCandidateId).toBeNull()

    // 悬停自身原位 -> Ctrl 空闲取消态（不与自己合并）
    const selfPt = cellCenter(desktop.gridRect, { x: 0, y: 0 }, DESKTOP_METRICS)
    const selfFrame = resolveUnifiedDragFrame(session, selfPt, desktop, null)
    expect(selfFrame.target).toEqual({ kind: 'desktop-ctrl-idle', surface: 'desktop' })
  })

  it('Ctrl 停留展开收纳夹后，即使在面板内松开 Ctrl 依然稳定落位，拖出 >20px 滞回带自动收起回桌面', () => {
    const entity: DraggedEntity = { kind: 'item', entryKey: 'item:a', item: itemA, sourceSurface: 'desktop' }
    const openF = makeContainerSurface(folderF, [insideM, insideN], { openedByHover: true })

    // 指针进入面板内并释放 Ctrl
    const inPanelSlot = cellCenter(openF.gridRect, { x: 2, y: 0 }, CONTAINER_METRICS)
    const enteredSession = makeSession(entity, {
      ctrlKey: false,
      hoverOpenedContainerId: 'f',
      hasEnteredHoverContainer: true,
    })
    const insideFrame = resolveUnifiedDragFrame(enteredSession, inPanelSlot, desktop, openF)
    expect(insideFrame.activeVisualSurface).toBe('container')
    expect(insideFrame.shouldCloseHoverContainer).toBe(false)
    expect(insideFrame.target).toEqual({
      kind: 'container-cell',
      surface: 'container',
      containerId: 'f',
      containerName: folderF.name,
      layout: { x: 2, y: 0 },
      occupantItemId: null,
      isExternalDrop: true,
    })

    // 拖到面板外仅 12px（<= 20px 滞回带）时仍不关闭，防边缘抖动
    const nearEdge = {
      clientX: openF.panelRect.left - 12,
      clientY: openF.panelRect.top + 80,
    }
    const edgeFrame = resolveUnifiedDragFrame(enteredSession, nearEdge, desktop, openF)
    expect(edgeFrame.shouldCloseHoverContainer).toBe(false)
    expect(edgeFrame.activeVisualSurface).toBe('container')

    // 拖出面板外超过 20px（21px）-> 自动关闭停留展开的收纳夹并切回桌面
    const farOutside = {
      clientX: openF.panelRect.left - CONTAINER_EXIT_HYSTERESIS_PX - 1,
      clientY: openF.panelRect.top + 80,
    }
    const exitedFrame = resolveUnifiedDragFrame(enteredSession, farOutside, desktop, openF)
    expect(exitedFrame.shouldCloseHoverContainer).toBe(true)
    expect(exitedFrame.activeVisualSurface).toBe('desktop')
    expect(exitedFrame.target.kind).toBe('desktop-cell')
  })

  it('角落收纳夹停留展开瞬间光标尚在面板外时不会立刻误关，直接松手仍安全投递至该收纳夹', () => {
    const entity: DraggedEntity = { kind: 'item', entryKey: 'item:a', item: itemA, sourceSurface: 'desktop' }
    const cornerFolderRect = getFolderGridPixelRect({ x: 0, y: 0 }, DESKTOP_METRICS)
    const anchorClientRect = makeRect(
      desktop.gridRect.left + cornerFolderRect.left,
      desktop.gridRect.top + cornerFolderRect.top,
      cornerFolderRect.width,
      cornerFolderRect.height,
    )
    const openF = makeContainerSurface(folderF, [insideM], {
      openedByHover: true,
      panelRect: makeRect(220, 180, 720, 460),
    })

    const justOpenedSession = makeSession(entity, {
      ctrlKey: true,
      hoverOpenedContainerId: 'f',
      hoverOpenAnchorRect: anchorClientRect,
      hasEnteredHoverContainer: false,
    })

    // 光标还在角落图标上（在 panelRect 外但在宽限并集内）
    const atAnchor = {
      clientX: anchorClientRect.left + anchorClientRect.width / 2,
      clientY: anchorClientRect.top + anchorClientRect.height / 2,
    }
    const graceFrame = resolveUnifiedDragFrame(justOpenedSession, atAnchor, desktop, openF)
    expect(graceFrame.shouldCloseHoverContainer).toBe(false)
    expect(graceFrame.hasEnteredHoverContainer).toBe(false)
    expect(graceFrame.target).toEqual({
      kind: 'desktop-folder-icon',
      surface: 'desktop',
      containerId: 'f',
      containerName: folderF.name,
      layout: { x: 2, y: 0 },
    })

    // 向面板移动进入 panelRect 后，立即切换为 hasEnteredHoverContainer=true 且进入容器选位模式
    const insidePanel = cellCenter(openF.gridRect, { x: 1, y: 0 }, CONTAINER_METRICS)
    const enterFrame = resolveUnifiedDragFrame(justOpenedSession, insidePanel, desktop, openF)
    expect(enterFrame.shouldCloseHoverContainer).toBe(false)
    expect(enterFrame.hasEnteredHoverContainer).toBe(true)
    expect(enterFrame.activeVisualSurface).toBe('container')
    expect(enterFrame.target.kind).toBe('container-cell')
  })

  it('收纳夹内拖拽先在面板内自由定位/对调，拖出 >20px 滞回后无缝切入桌面态并支持直接落位或 Ctrl 再收纳/合并', () => {
    const entity: DraggedEntity = {
      kind: 'item',
      entryKey: 'item:m',
      item: insideM,
      sourceSurface: 'container',
      sourceContainerId: 'f',
    }
    const openF = makeContainerSurface(folderF, [insideM, insideN], { openedByHover: false })
    const initialSession = makeSession(entity)

    // 1. 面板内悬停同夹邻居 N -> 面板内对调
    const swapInContainerPt = cellCenter(openF.gridRect, { x: 1, y: 0 }, CONTAINER_METRICS)
    const inFrame = resolveUnifiedDragFrame(initialSession, swapInContainerPt, desktop, openF)
    expect(inFrame.activeVisualSurface).toBe('container')
    expect(inFrame.hasExitedSourceContainer).toBe(false)
    expect(inFrame.target).toEqual({
      kind: 'container-cell',
      surface: 'container',
      containerId: 'f',
      containerName: folderF.name,
      layout: { x: 1, y: 0 },
      occupantItemId: 'n',
      isExternalDrop: false,
    })

    // 2. 越过面板边缘仅 15px（<= 20px）-> 仍在收纳夹内
    const withinHysteresis = {
      clientX: openF.panelRect.left - 15,
      clientY: openF.panelRect.top + 100,
    }
    const stayFrame = resolveUnifiedDragFrame(initialSession, withinHysteresis, desktop, openF)
    expect(stayFrame.hasExitedSourceContainer).toBe(false)
    expect(stayFrame.activeVisualSurface).toBe('container')

    // 3. 越过面板边缘 25px（> 20px）-> 单向转入桌面移出态
    const pastHysteresis = cellCenter(desktop.gridRect, { x: 0, y: 0 }, DESKTOP_METRICS)
    expect(pastHysteresis.clientX).toBeLessThan(openF.panelRect.left - CONTAINER_EXIT_HYSTERESIS_PX)
    const extractFrame = resolveUnifiedDragFrame(initialSession, pastHysteresis, desktop, openF)
    expect(extractFrame.hasExitedSourceContainer).toBe(true)
    expect(extractFrame.activeVisualSurface).toBe('desktop')
    expect(extractFrame.target).toEqual({
      kind: 'desktop-cell',
      surface: 'desktop',
      layout: { x: 0, y: 0 },
      occupantKey: 'item:a',
    })

    // 4. 已移出到桌面后即使指针回到原面板区域坐标，仍保持桌面态（面板已软关闭）
    const extractedSession = makeSession(entity, { hasExitedSourceContainer: true })
    const backOverOldPanel = cellCenter(desktop.gridRect, { x: 4, y: 1 }, DESKTOP_METRICS)
    const stillDesktopFrame = resolveUnifiedDragFrame(extractedSession, backOverOldPanel, desktop, openF)
    expect(stillDesktopFrame.activeVisualSurface).toBe('desktop')
    expect(stillDesktopFrame.target.kind).toBe('desktop-cell')

    // 5. 移出到桌面后按住 Ctrl 拖到另一个收纳夹 G 上 -> 可直接转入或停留展开 G
    const extractedCtrlSession = makeSession(entity, { hasExitedSourceContainer: true, ctrlKey: true })
    const folderGPt = cellCenter(desktop.gridRect, { x: 3, y: 0 }, DESKTOP_METRICS)
    const transferFrame = resolveUnifiedDragFrame(extractedCtrlSession, folderGPt, desktop, null)
    expect(transferFrame.target).toEqual({
      kind: 'desktop-folder-icon',
      surface: 'desktop',
      containerId: 'g',
      containerName: folderG.name,
      layout: { x: 3, y: 0 },
    })
    expect(transferFrame.hoverOpenCandidateId).toBe('g')

    // 6. 移出到桌面后按住 Ctrl 拖到桌面图标 B 上 -> 可与 B 合并新建收纳夹
    const mergeDesktopBPt = cellCenter(desktop.gridRect, { x: 1, y: 0 }, DESKTOP_METRICS)
    const mergeFrame = resolveUnifiedDragFrame(extractedCtrlSession, mergeDesktopBPt, desktop, null)
    expect(mergeFrame.target).toEqual({
      kind: 'desktop-merge-item',
      surface: 'desktop',
      targetItemId: 'b',
      targetItemName: 'b',
      layout: { x: 1, y: 0 },
    })

    // 7. 移出到桌面后再次 Ctrl 停留展开原收纳夹 F -> 识别为夹内重排（isExternalDrop=false）而非跨夹移入
    const reopenedOriginF = makeContainerSurface(folderF, [insideM, insideN], { openedByHover: true })
    const reentrySession = makeSession(entity, {
      hasExitedSourceContainer: true,
      hoverOpenedContainerId: 'f',
      hasEnteredHoverContainer: true,
    })
    const reentryPt = cellCenter(reopenedOriginF.gridRect, { x: 2, y: 0 }, CONTAINER_METRICS)
    const reentryFrame = resolveUnifiedDragFrame(reentrySession, reentryPt, desktop, reopenedOriginF)
    expect(reentryFrame.activeVisualSurface).toBe('container')
    expect(reentryFrame.target).toEqual({
      kind: 'container-cell',
      surface: 'container',
      containerId: 'f',
      containerName: folderF.name,
      layout: { x: 2, y: 0 },
      occupantItemId: null,
      isExternalDrop: false,
    })
  })
})
