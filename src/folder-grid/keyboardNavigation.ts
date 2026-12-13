import type { CollectionGridLayout, KeyboardNavOrigin } from '../types'

export type GridNavDirection = 'up' | 'down' | 'left' | 'right'

export type GridNavNode = {
  id: string
  x: number
  y: number
}

export const DEFAULT_KEYBOARD_NAV_ORIGIN: KeyboardNavOrigin = 'top-left'

export const KEYBOARD_NAV_ORIGIN_OPTIONS: ReadonlyArray<{
  value: KeyboardNavOrigin
  label: string
}> = [
  { value: 'top-left', label: '左上角' },
  { value: 'top-right', label: '右上角' },
  { value: 'bottom-left', label: '左下角' },
  { value: 'bottom-right', label: '右下角' },
]

export function normalizeKeyboardNavOrigin(raw: string | null | undefined): KeyboardNavOrigin {
  if (raw === 'top-right' || raw === 'bottom-left' || raw === 'bottom-right' || raw === 'top-left') {
    return raw
  }
  return DEFAULT_KEYBOARD_NAV_ORIGIN
}

export function resolveGridNavDirection(key: string): GridNavDirection | null {
  if (key === 'ArrowUp') return 'up'
  if (key === 'ArrowDown') return 'down'
  if (key === 'ArrowLeft') return 'left'
  if (key === 'ArrowRight') return 'right'
  return null
}

export function isGridActivateKey(key: string): boolean {
  return key === 'Enter' || key === ' '
}

export function collectGridNavNodes(
  ids: readonly string[],
  layouts: ReadonlyMap<string, CollectionGridLayout>,
): GridNavNode[] {
  const nodes: GridNavNode[] = []
  for (const id of ids) {
    const layout = layouts.get(id)
    if (!layout) continue
    nodes.push({ id, x: layout.x, y: layout.y })
  }
  return nodes
}

export function findGridNavOriginNode(nodes: readonly GridNavNode[], origin: KeyboardNavOrigin): GridNavNode | null {
  if (!nodes.length) return null
  const topFirst = origin === 'top-left' || origin === 'top-right'
  const leftFirst = origin === 'top-left' || origin === 'bottom-left'
  let best = nodes[0]
  for (let index = 1; index < nodes.length; index += 1) {
    const candidate = nodes[index]
    const yDiff = topFirst ? candidate.y - best.y : best.y - candidate.y
    if (yDiff !== 0) {
      if (yDiff < 0) best = candidate
      continue
    }
    const xDiff = leftFirst ? candidate.x - best.x : best.x - candidate.x
    if (xDiff < 0) best = candidate
  }
  return best
}

function primaryDelta(current: GridNavNode, candidate: GridNavNode, direction: GridNavDirection): number {
  if (direction === 'right') return candidate.x - current.x
  if (direction === 'left') return current.x - candidate.x
  if (direction === 'down') return candidate.y - current.y
  return current.y - candidate.y
}

function crossDelta(current: GridNavNode, candidate: GridNavNode, direction: GridNavDirection): number {
  if (direction === 'right' || direction === 'left') return Math.abs(candidate.y - current.y)
  return Math.abs(candidate.x - current.x)
}

export function findNextGridNavNode(
  nodes: readonly GridNavNode[],
  current: GridNavNode,
  direction: GridNavDirection,
): GridNavNode | null {
  let bestExact: { node: GridNavNode; primary: number } | null = null
  let bestFallback: { node: GridNavNode; distSq: number; primary: number; cross: number } | null = null

  for (const candidate of nodes) {
    if (candidate.id === current.id) continue
    const primary = primaryDelta(current, candidate, direction)
    if (primary <= 0) continue
    const cross = crossDelta(current, candidate, direction)

    if (cross === 0) {
      if (!bestExact || primary < bestExact.primary) {
        bestExact = { node: candidate, primary }
      }
      continue
    }

    const distSq = primary * primary + cross * cross
    if (
      !bestFallback ||
      distSq < bestFallback.distSq ||
      (distSq === bestFallback.distSq && primary < bestFallback.primary) ||
      (distSq === bestFallback.distSq && primary === bestFallback.primary && cross < bestFallback.cross) ||
      (
        distSq === bestFallback.distSq &&
        primary === bestFallback.primary &&
        cross === bestFallback.cross &&
        (candidate.y < bestFallback.node.y || (candidate.y === bestFallback.node.y && candidate.x < bestFallback.node.x))
      )
    ) {
      bestFallback = { node: candidate, distSq, primary, cross }
    }
  }

  return bestExact?.node || bestFallback?.node || null
}

export function stepGridNavSelection(
  nodes: readonly GridNavNode[],
  currentId: string | null,
  direction: GridNavDirection,
  origin: KeyboardNavOrigin = DEFAULT_KEYBOARD_NAV_ORIGIN,
): string | null {
  if (!nodes.length) return null

  const current = currentId ? nodes.find(node => node.id === currentId) || null : null
  if (!current) {
    const anchor = findGridNavOriginNode(nodes, origin)
    if (!anchor) return null
    const next = findNextGridNavNode(nodes, anchor, direction)
    return next ? next.id : anchor.id
  }

  const next = findNextGridNavNode(nodes, current, direction)
  return next ? next.id : current.id
}
