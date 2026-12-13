import { describe, expect, it } from 'vitest'
import {
  collectGridNavNodes,
  findGridNavOriginNode,
  findNextGridNavNode,
  isGridActivateKey,
  normalizeKeyboardNavOrigin,
  resolveGridNavDirection,
  stepGridNavSelection,
  type GridNavNode,
} from './keyboardNavigation'

const dense3x2: GridNavNode[] = [
  { id: 'a', x: 0, y: 0 },
  { id: 'b', x: 1, y: 0 },
  { id: 'c', x: 2, y: 0 },
  { id: 'd', x: 0, y: 1 },
  { id: 'e', x: 1, y: 1 },
  { id: 'f', x: 2, y: 1 },
]

describe('folder-grid keyboard navigation', () => {
  it('maps arrow keys and activation keys cleanly', () => {
    expect(resolveGridNavDirection('ArrowUp')).toBe('up')
    expect(resolveGridNavDirection('ArrowDown')).toBe('down')
    expect(resolveGridNavDirection('ArrowLeft')).toBe('left')
    expect(resolveGridNavDirection('ArrowRight')).toBe('right')
    expect(resolveGridNavDirection('Enter')).toBeNull()

    expect(isGridActivateKey('Enter')).toBe(true)
    expect(isGridActivateKey(' ')).toBe(true)
    expect(isGridActivateKey('Escape')).toBe(false)
  })

  it('normalizes keyboard nav origin with top-left default', () => {
    expect(normalizeKeyboardNavOrigin(undefined)).toBe('top-left')
    expect(normalizeKeyboardNavOrigin('')).toBe('top-left')
    expect(normalizeKeyboardNavOrigin('center')).toBe('top-left')
    expect(normalizeKeyboardNavOrigin('top-right')).toBe('top-right')
    expect(normalizeKeyboardNavOrigin('bottom-left')).toBe('bottom-left')
    expect(normalizeKeyboardNavOrigin('bottom-right')).toBe('bottom-right')
  })

  it('finds all four corner anchor nodes on dense and ragged grids', () => {
    expect(findGridNavOriginNode(dense3x2, 'top-left')?.id).toBe('a')
    expect(findGridNavOriginNode(dense3x2, 'top-right')?.id).toBe('c')
    expect(findGridNavOriginNode(dense3x2, 'bottom-left')?.id).toBe('d')
    expect(findGridNavOriginNode(dense3x2, 'bottom-right')?.id).toBe('f')

    const ragged: GridNavNode[] = [
      { id: 'r0-0', x: 0, y: 0 },
      { id: 'r0-3', x: 3, y: 0 },
      { id: 'r1-1', x: 1, y: 1 },
      { id: 'r1-2', x: 2, y: 1 },
    ]
    expect(findGridNavOriginNode(ragged, 'top-left')?.id).toBe('r0-0')
    expect(findGridNavOriginNode(ragged, 'top-right')?.id).toBe('r0-3')
    expect(findGridNavOriginNode(ragged, 'bottom-left')?.id).toBe('r1-1')
    expect(findGridNavOriginNode(ragged, 'bottom-right')?.id).toBe('r1-2')
  })

  it('steps from implicit top-left anchor on first arrow press when nothing is selected', () => {
    // Nothing selected, origin = top-left (anchor is 'a' at 0,0):
    // Right -> second item on first row ('b')
    expect(stepGridNavSelection(dense3x2, null, 'right', 'top-left')).toBe('b')
    // Down -> first item on second row ('d')
    expect(stepGridNavSelection(dense3x2, null, 'down', 'top-left')).toBe('d')
    // Left / Up -> no further item in that direction, clamps to corner anchor ('a')
    expect(stepGridNavSelection(dense3x2, null, 'left', 'top-left')).toBe('a')
    expect(stepGridNavSelection(dense3x2, null, 'up', 'top-left')).toBe('a')
  })

  it('supports top-right, bottom-left, and bottom-right starting corners on first press', () => {
    expect(stepGridNavSelection(dense3x2, null, 'left', 'top-right')).toBe('b')
    expect(stepGridNavSelection(dense3x2, null, 'down', 'top-right')).toBe('f')
    expect(stepGridNavSelection(dense3x2, null, 'right', 'top-right')).toBe('c')
    expect(stepGridNavSelection(dense3x2, null, 'up', 'top-right')).toBe('c')

    expect(stepGridNavSelection(dense3x2, null, 'right', 'bottom-left')).toBe('e')
    expect(stepGridNavSelection(dense3x2, null, 'up', 'bottom-left')).toBe('a')
    expect(stepGridNavSelection(dense3x2, null, 'left', 'bottom-left')).toBe('d')
    expect(stepGridNavSelection(dense3x2, null, 'down', 'bottom-left')).toBe('d')

    expect(stepGridNavSelection(dense3x2, null, 'left', 'bottom-right')).toBe('e')
    expect(stepGridNavSelection(dense3x2, null, 'up', 'bottom-right')).toBe('c')
    expect(stepGridNavSelection(dense3x2, null, 'right', 'bottom-right')).toBe('f')
    expect(stepGridNavSelection(dense3x2, null, 'down', 'bottom-right')).toBe('f')
  })

  it('skips empty slots on the same row or column before falling back to off-axis neighbors', () => {
    const sparse: GridNavNode[] = [
      { id: 'a', x: 0, y: 0 },
      { id: 'b', x: 3, y: 0 }, // gap at (1,0) and (2,0)
      { id: 'c', x: 1, y: 1 },
      { id: 'd', x: 0, y: 2 }, // gap at (0,1)
    ]

    // Same-row gap skipped: (0,0) -> (3,0) instead of (1,1)
    expect(findNextGridNavNode(sparse, sparse[0], 'right')?.id).toBe('b')
    // Same-column gap skipped: (0,0) -> (0,2) instead of (1,1)
    expect(findNextGridNavNode(sparse, sparse[0], 'down')?.id).toBe('d')
    // Off-axis fallback: from (3,0) going down -> nearest lower item is (1,1)
    expect(findNextGridNavNode(sparse, sparse[1], 'down')?.id).toBe('c')
    // Boundary stop: from (3,0) going right -> null, selection stays on 'b'
    expect(stepGridNavSelection(sparse, 'b', 'right', 'top-left')).toBe('b')
  })

  it('handles empty, single-item, and stale-selection grids gracefully', () => {
    expect(stepGridNavSelection([], null, 'right', 'top-left')).toBeNull()

    const single: GridNavNode[] = [{ id: 'only', x: 0, y: 0 }]
    expect(stepGridNavSelection(single, null, 'right', 'top-left')).toBe('only')
    expect(stepGridNavSelection(single, null, 'down', 'bottom-right')).toBe('only')
    expect(stepGridNavSelection(single, 'only', 'left', 'top-left')).toBe('only')

    // If previous selection vanished, treats as fresh start from configured corner
    expect(stepGridNavSelection(dense3x2, 'deleted-id', 'right', 'top-left')).toBe('b')
  })

  it('collects only nodes present in the layout map', () => {
    const layouts = new Map([
      ['item:1', { x: 0, y: 0 }],
      ['container:2', { x: 2, y: 1 }],
    ])
    expect(collectGridNavNodes(['item:1', 'item:missing', 'container:2'], layouts)).toEqual([
      { id: 'item:1', x: 0, y: 0 },
      { id: 'container:2', x: 2, y: 1 },
    ])
  })
})
