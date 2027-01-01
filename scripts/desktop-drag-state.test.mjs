import { strict as assert } from 'node:assert'
import { describe, it } from 'node:test'

import { applyContainerItemDesktopExtraction } from '../src/containerExtractDragState.ts'
import { desktopEntryKey } from '../src/folder-grid/desktopEntries.ts'
import {
  createFolderGridMetrics,
  DEFAULT_CONTAINER_ICON_LAYOUT,
  DEFAULT_DESKTOP_ICON_LAYOUT,
} from '../src/folder-grid/iconLayout.ts'
import { buildFolderGridLayoutMap, getFolderGridPixelRect } from '../src/folder-grid/layout.ts'
import {
  CONTAINER_EXIT_HYSTERESIS_PX,
  resolveUnifiedDragFrame,
} from '../src/folder-grid/unifiedDragState.ts'

const DESKTOP_METRICS = createFolderGridMetrics(DEFAULT_DESKTOP_ICON_LAYOUT)
const CONTAINER_METRICS = createFolderGridMetrics(DEFAULT_CONTAINER_ICON_LAYOUT)

function container(id) {
  return {
    id,
    name: id,
    groupId: 'default',
    pageOrder: 0,
    createdAt: '',
    updatedAt: '',
    createdAtMs: 1,
    updatedAtMs: 1,
  }
}

function folderItem(id) {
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
  }
}

function foldersDoc() {
  return {
    schemaVersion: 1,
    dataVersion: 4,
    groups: [{ id: 'default', name: '默认' }],
    items: [
      { ...folderItem('inside'), containerId: 'container-a', containerLayout: { x: 0, y: 0 } },
      { ...folderItem('desktop'), layout: { x: 1, y: 0 } },
    ],
    containers: [{ ...container('container-a'), layout: { x: 0, y: 0 } }],
    desktop: { iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 } },
    updatedAt: '',
  }
}

function makeRect(left, top, width, height) {
  return { left, top, right: left + width, bottom: top + height, width, height }
}

function desktopSurface(entries, columnCount = 4) {
  const items = entries.map(entry => ({ id: desktopEntryKey(entry.kind, entry.id), layout: entry.layout }))
  const baseLayouts = buildFolderGridLayoutMap(items, columnCount)
  const visibleEntryByKey = new Map(entries.map(entry => [desktopEntryKey(entry.kind, entry.id), entry]))
  const gridRect = makeRect(0, 0, DESKTOP_METRICS.padding * 2 + DESKTOP_METRICS.cellWidth * columnCount, 600)
  return { gridRect, boundsRect: gridRect, columnCount, metrics: DESKTOP_METRICS, items, baseLayouts, visibleEntryByKey }
}

function containerSurface(targetContainer, containerItems, openedByHover) {
  const columnCount = 4
  const items = containerItems.map(item => ({ id: item.id, layout: item.containerLayout }))
  const baseLayouts = buildFolderGridLayoutMap(items, columnCount)
  const panelRect = makeRect(200, 140, 720, 420)
  const gridRect = makeRect(240, 170, 640, 360)
  return { container: targetContainer, panelRect, gridRect, boundsRect: panelRect, columnCount, metrics: CONTAINER_METRICS, items, baseLayouts, openedByHover }
}

function centerOf(gridRect, layout, metrics) {
  const rect = getFolderGridPixelRect(layout, metrics)
  return { clientX: gridRect.left + rect.left + rect.width / 2, clientY: gridRect.top + rect.top + rect.height / 2 }
}

describe('unified cross-surface desktop drag state', () => {
  const desktopContainer = { ...container('container-a'), layout: { x: 0, y: 0 } }
  const desktopItem = { ...folderItem('desktop-a'), layout: { x: 1, y: 0 } }
  const activeItem = { ...folderItem('active-item'), layout: { x: 2, y: 0 } }
  const insideItem = { ...folderItem('inside'), containerId: 'container-a', containerLayout: { x: 0, y: 0 } }

  const desktop = desktopSurface([
    { kind: 'container', id: 'container-a', name: 'container-a', layout: desktopContainer.layout, container: desktopContainer, itemCount: 1 },
    { kind: 'item', id: 'desktop-a', name: 'desktop-a', layout: desktopItem.layout, item: desktopItem },
    { kind: 'item', id: 'active-item', name: 'active-item', layout: activeItem.layout, item: activeItem },
  ])

  it('resolves ctrl hover targets on desktop (folder quick-drop, item merge, empty cancel)', () => {
    const session = {
      entity: { kind: 'item', entryKey: 'item:active-item', item: activeItem, sourceSurface: 'desktop' },
      grabRatioX: 0.5,
      grabRatioY: 0.5,
      ctrlKey: true,
      hasExitedSourceContainer: false,
      hoverOpenedContainerId: null,
      hoverOpenAnchorRect: null,
      hasEnteredHoverContainer: false,
    }

    const overFolder = resolveUnifiedDragFrame(session, centerOf(desktop.gridRect, { x: 0, y: 0 }, DESKTOP_METRICS), desktop, null)
    assert.equal(overFolder.target.kind, 'desktop-folder-icon')
    assert.equal(overFolder.target.containerId, 'container-a')
    assert.equal(overFolder.hoverOpenCandidateId, 'container-a')

    const overItem = resolveUnifiedDragFrame(session, centerOf(desktop.gridRect, { x: 1, y: 0 }, DESKTOP_METRICS), desktop, null)
    assert.equal(overItem.target.kind, 'desktop-merge-item')
    assert.equal(overItem.target.targetItemId, 'desktop-a')

    const overEmpty = resolveUnifiedDragFrame(session, centerOf(desktop.gridRect, { x: 3, y: 1 }, DESKTOP_METRICS), desktop, null)
    assert.equal(overEmpty.target.kind, 'desktop-ctrl-idle')
  })

  it('keeps container slot drop active after releasing Ctrl inside a hover-opened container and closes past 20px hysteresis', () => {
    const openA = containerSurface(desktopContainer, [insideItem], true)
    const session = {
      entity: { kind: 'item', entryKey: 'item:active-item', item: activeItem, sourceSurface: 'desktop' },
      grabRatioX: 0.5,
      grabRatioY: 0.5,
      ctrlKey: false,
      hasExitedSourceContainer: false,
      hoverOpenedContainerId: 'container-a',
      hoverOpenAnchorRect: null,
      hasEnteredHoverContainer: true,
    }

    const insideFrame = resolveUnifiedDragFrame(session, centerOf(openA.gridRect, { x: 1, y: 0 }, CONTAINER_METRICS), desktop, openA)
    assert.equal(insideFrame.activeVisualSurface, 'container')
    assert.equal(insideFrame.shouldCloseHoverContainer, false)
    assert.equal(insideFrame.target.kind, 'container-cell')
    assert.deepEqual(insideFrame.target.layout, { x: 1, y: 0 })

    const exitedFrame = resolveUnifiedDragFrame(
      session,
      { clientX: openA.panelRect.left - CONTAINER_EXIT_HYSTERESIS_PX - 2, clientY: openA.panelRect.top + 80 },
      desktop,
      openA,
    )
    assert.equal(exitedFrame.shouldCloseHoverContainer, true)
    assert.equal(exitedFrame.activeVisualSurface, 'desktop')
    assert.equal(exitedFrame.target.kind, 'desktop-cell')
  })

  it('transitions container extraction to desktop only after crossing the 20px hysteresis collar', () => {
    const openA = containerSurface(desktopContainer, [insideItem], false)
    const session = {
      entity: { kind: 'item', entryKey: 'item:inside', item: insideItem, sourceSurface: 'container', sourceContainerId: 'container-a' },
      grabRatioX: 0.5,
      grabRatioY: 0.5,
      ctrlKey: false,
      hasExitedSourceContainer: false,
      hoverOpenedContainerId: null,
      hoverOpenAnchorRect: null,
      hasEnteredHoverContainer: false,
    }

    const withinMargin = resolveUnifiedDragFrame(
      session,
      { clientX: openA.panelRect.left - 10, clientY: openA.panelRect.top + 60 },
      desktop,
      openA,
    )
    assert.equal(withinMargin.hasExitedSourceContainer, false)
    assert.equal(withinMargin.activeVisualSurface, 'container')

    const beyondMargin = resolveUnifiedDragFrame(
      session,
      centerOf(desktop.gridRect, { x: 0, y: 0 }, DESKTOP_METRICS),
      desktop,
      openA,
    )
    assert.equal(beyondMargin.hasExitedSourceContainer, true)
    assert.equal(beyondMargin.activeVisualSurface, 'desktop')
    assert.equal(beyondMargin.target.kind, 'desktop-cell')
  })
})

describe('container item desktop extraction applier', () => {
  it('applies desktop extraction without mutating unrelated container items', () => {
    const nextDoc = applyContainerItemDesktopExtraction(foldersDoc(), 'container-a', 'inside', [
      { kind: 'item', id: 'inside', layout: { x: 2, y: 0 } },
      { kind: 'item', id: 'desktop', layout: { x: 3, y: 0 } },
      { kind: 'container', id: 'container-a', layout: { x: 0, y: 1 } },
    ])

    const moved = nextDoc.items.find(item => item.id === 'inside')
    const desktop = nextDoc.items.find(item => item.id === 'desktop')
    assert.equal(moved.containerId, undefined)
    assert.equal(moved.containerLayout, undefined)
    assert.deepEqual(moved.layout, { x: 2, y: 0 })
    assert.deepEqual(desktop.layout, { x: 3, y: 0 })
    assert.deepEqual(nextDoc.containers[0].layout, { x: 0, y: 1 })
  })

  it('rejects extraction patches for folders that are still in a container', () => {
    assert.throws(() => applyContainerItemDesktopExtraction(foldersDoc(), 'container-a', 'inside', [
      { kind: 'item', id: 'inside', layout: { x: 2, y: 0 } },
      { kind: 'item', id: 'missing', layout: { x: 3, y: 0 } },
    ]), /desktop entry not found/)
    assert.throws(() => applyContainerItemDesktopExtraction(foldersDoc(), 'container-a', 'desktop', [
      { kind: 'item', id: 'desktop', layout: { x: 2, y: 0 } },
    ]), /item is not in container/)
  })
})
