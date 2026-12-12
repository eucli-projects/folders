import { describe, it, expect } from 'vitest'
import { resolveAdjacentGroupId, resolveGroupSelection } from '../groupSelection'
import type { CategoryWorkspace, CollectionItem } from '../types'
import { buildDesktopGridEntries, filterDesktopGridEntries } from './desktopEntries'

function reference(groupId: string): CollectionItem {
  return {
    id: `ref-${groupId}`, name: '使用手册', target: { kind: 'url', url: 'https://example.com/help' },
    sourceCategoryId: 'url', sourceItemId: 'shared', groupId, pageOrder: 0,
    createdAt: '', updatedAt: '', createdAtMs: 0, updatedAtMs: 0,
  }
}

const all: CategoryWorkspace = {
  id: 'all',
  groups: [{ id: 'one', name: '一' }, { id: 'two', name: '二' }],
  items: [reference('one'), reference('two')],
  containers: [],
  desktop: { iconLayout: { rowGap: 0, columnGap: 0, iconScale: 1 } },
}

describe('全部视图分组', () => {
  it('选择记忆和快捷切换不依赖默认分组', () => {
    expect(resolveGroupSelection(all, 'two')).toBe('two')
    expect(resolveAdjacentGroupId(all, 'two', 'next')).toBe('one')
    expect(resolveGroupSelection({ ...all, groups: [] }, 'two')).toBe('')
  })
  it('相同来源在不同组独立展示，搜索不跨组', () => {
    const first = buildDesktopGridEntries(all, 'one')
    const second = buildDesktopGridEntries(all, 'two')
    expect(first.map(item => item.id)).toEqual(['ref-one'])
    expect(second.map(item => item.id)).toEqual(['ref-two'])
    expect(filterDesktopGridEntries(all, [...first, ...second], 'two', 'EXAMPLE')).toEqual(second)
    expect(filterDesktopGridEntries(all, [...first, ...second], 'one', '手册')).toEqual(first)
  })
})
