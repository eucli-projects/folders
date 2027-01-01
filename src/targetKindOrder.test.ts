import { describe, expect, it } from 'vitest'
import {
  ALL_CATEGORY_ID,
  DEFAULT_TARGET_KIND_ORDER,
  categoryDefinition,
  normalizeTargetKindOrder,
  orderedTargetKindDefinitions,
  resolveDefaultTargetKind,
} from './categoryRegistry'
import { moveSortableId } from './sortable/SortableDnd'

describe('全部类别添加弹窗的收藏类型排序与默认项', () => {
  it('默认顺序将网址排在首位，并默认选中网址', () => {
    expect(DEFAULT_TARGET_KIND_ORDER).toEqual(['url', 'folder', 'file'])
    expect(categoryDefinition(ALL_CATEGORY_ID).allowedTargetKinds).toEqual(['url', 'folder', 'file'])
    expect(resolveDefaultTargetKind(categoryDefinition(ALL_CATEGORY_ID).allowedTargetKinds)).toBe('url')
  })

  it('normalizeTargetKindOrder 对缺省或非法输入回退到默认顺序，并保留合法排列', () => {
    expect(normalizeTargetKindOrder(undefined)).toEqual(['url', 'folder', 'file'])
    expect(normalizeTargetKindOrder([])).toEqual(['url', 'folder', 'file'])
    expect(normalizeTargetKindOrder(['folder', 'folder', 'file'])).toEqual(['url', 'folder', 'file'])
    expect(normalizeTargetKindOrder(['file', 'url'])).toEqual(['url', 'folder', 'file'])
    expect(normalizeTargetKindOrder(['file', 'folder', 'url'])).toEqual(['file', 'folder', 'url'])
  })

  it('拖拽重排后按自定义顺序渲染，且首位自动成为新建默认类型', () => {
    const allowed = categoryDefinition(ALL_CATEGORY_ID).allowedTargetKinds
    const reordered = moveSortableId(DEFAULT_TARGET_KIND_ORDER, 'file', 'url')
    expect(reordered).toEqual(['file', 'url', 'folder'])

    const defs = orderedTargetKindDefinitions(allowed, reordered)
    expect(defs.map(def => def.id)).toEqual(['file', 'url', 'folder'])
    expect(resolveDefaultTargetKind(allowed, reordered)).toBe('file')
  })

  it('单一分类始终锁定自身类型，不受全部类别自定义顺序影响', () => {
    const customOrder = ['file', 'url', 'folder'] as const
    expect(resolveDefaultTargetKind(categoryDefinition('folder').allowedTargetKinds, customOrder)).toBe('folder')
    expect(resolveDefaultTargetKind(categoryDefinition('url').allowedTargetKinds, customOrder)).toBe('url')
    expect(resolveDefaultTargetKind(categoryDefinition('file').allowedTargetKinds, customOrder)).toBe('file')
  })
})
