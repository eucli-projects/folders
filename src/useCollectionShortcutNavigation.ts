import * as React from 'react'
import { resolveAdjacentCategoryId, type CategoryNavigationDirection } from './categorySelection'
import { isGridActivateKey, resolveGridNavDirection, stepGridNavSelection, type GridNavNode } from './folder-grid/keyboardNavigation'
import { resolveAdjacentGroupId, type GroupNavigationBoundary, type GroupNavigationDirection } from './groupSelection'
import { advanceGroupShortcutWheelGesture, emptyGroupShortcutWheelGesture, normalizeGroupShortcutWheelDeltaY, resolveShortcutKeyNavigationCommand, type GroupShortcutWheelGesture } from './shortcutNavigation'
import type { CategoryWorkspaceView, CollectionViewCategoryId, KeyboardNavOrigin } from './types'

export type GridKeyboardNavigationOptions = {
  enabled: boolean
  selectedKey: string | null
  origin: KeyboardNavOrigin
  allowEscapeClear: boolean
  getNodes(): GridNavNode[]
  onSelect(key: string): void
  onActivate(key: string): void
  onClear(): void
}

type UseCollectionShortcutNavigationOptions = {
  enabled: boolean
  groupNavigationEnabled: boolean
  workspace: CategoryWorkspaceView
  activeCategoryId: CollectionViewCategoryId
  groupId: string
  onSelectCategory(categoryId: CollectionViewCategoryId): void
  onSelectGroup(groupId: string): void
  gridNavigation?: GridKeyboardNavigationOptions
}

function isEditableShortcutTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  return target.isContentEditable || Boolean(target.closest('input, textarea, select, [contenteditable="true"], [role="listbox"], [role="menu"], [role="slider"]'))
}

function hasOpenPopupMenu(): boolean {
  return Boolean(document.querySelector('[role="listbox"], [role="menu"]'))
}

export function useCollectionShortcutNavigation({ enabled, groupNavigationEnabled, workspace, activeCategoryId, groupId, onSelectCategory, onSelectGroup, gridNavigation }: UseCollectionShortcutNavigationOptions): void {
  const wheelGestureRef = React.useRef<GroupShortcutWheelGesture>(emptyGroupShortcutWheelGesture())
  const gridNavigationRef = React.useRef<GridKeyboardNavigationOptions | undefined>(gridNavigation)
  gridNavigationRef.current = gridNavigation

  const resolveGroupNavigationTarget = React.useCallback((direction: GroupNavigationDirection, boundary: GroupNavigationBoundary): string | null => {
    if (!enabled || !groupNavigationEnabled) return null
    return resolveAdjacentGroupId(workspace, groupId, direction, boundary)
  }, [enabled, groupId, groupNavigationEnabled, workspace])

  const navigateGroup = React.useCallback((direction: GroupNavigationDirection, boundary: GroupNavigationBoundary): boolean => {
    const nextGroupId = resolveGroupNavigationTarget(direction, boundary)
    if (!nextGroupId) return false

    onSelectGroup(nextGroupId)
    return true
  }, [onSelectGroup, resolveGroupNavigationTarget])

  const navigateCategory = React.useCallback((direction: CategoryNavigationDirection): boolean => {
    if (!enabled) return false

    const nextCategoryId = resolveAdjacentCategoryId(workspace.categoryOrder, activeCategoryId, direction, 'stop')
    if (!nextCategoryId) return false

    onSelectCategory(nextCategoryId)
    return true
  }, [activeCategoryId, enabled, onSelectCategory, workspace.categoryOrder])

  const canHandleWheelNavigation = React.useCallback((): boolean => (
    resolveGroupNavigationTarget('previous', 'stop') !== null || resolveGroupNavigationTarget('next', 'stop') !== null
  ), [resolveGroupNavigationTarget])

  React.useEffect(() => {
    wheelGestureRef.current = emptyGroupShortcutWheelGesture()
  }, [enabled, groupId, groupNavigationEnabled, workspace.id])

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing) return

      if (event.ctrlKey) {
        if (isEditableShortcutTarget(event.target)) return

        const command = resolveShortcutKeyNavigationCommand(event.key)
        if (!command) return

        const handled = command.scope === 'group'
          ? navigateGroup(command.direction, 'wrap')
          : navigateCategory(command.direction)
        if (!handled) return

        gridNavigationRef.current?.onClear()
        event.preventDefault()
        return
      }

      const gridNav = gridNavigationRef.current
      if (!gridNav?.enabled) return
      if (event.metaKey || event.altKey || event.shiftKey) return
      if (isEditableShortcutTarget(event.target) || hasOpenPopupMenu()) return

      if (event.key === 'Escape') {
        if (gridNav.selectedKey !== null && gridNav.allowEscapeClear) {
          event.preventDefault()
          gridNav.onClear()
        }
        return
      }

      const direction = resolveGridNavDirection(event.key)
      if (direction) {
        const nextKey = stepGridNavSelection(gridNav.getNodes(), gridNav.selectedKey, direction, gridNav.origin)
        if (!nextKey) return
        event.preventDefault()
        event.stopPropagation()
        if (document.activeElement instanceof HTMLElement && !isEditableShortcutTarget(document.activeElement)) {
          document.activeElement.blur()
        }
        gridNav.onSelect(nextKey)
        return
      }

      if (isGridActivateKey(event.key) && gridNav.selectedKey !== null) {
        event.preventDefault()
        event.stopPropagation()
        if (!event.repeat) gridNav.onActivate(gridNav.selectedKey)
      }
    }

    const clearOnInteraction = () => {
      if (gridNavigationRef.current?.selectedKey !== null) {
        gridNavigationRef.current?.onClear()
      }
    }

    const onVisibilityChange = () => {
      if (document.hidden && gridNavigationRef.current?.selectedKey !== null) {
        gridNavigationRef.current?.onClear()
      }
    }

    window.addEventListener('keydown', onKeyDown, true)
    window.addEventListener('pointerdown', clearOnInteraction, true)
    window.addEventListener('blur', clearOnInteraction)
    document.addEventListener('visibilitychange', onVisibilityChange)
    return () => {
      window.removeEventListener('keydown', onKeyDown, true)
      window.removeEventListener('pointerdown', clearOnInteraction, true)
      window.removeEventListener('blur', clearOnInteraction)
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  }, [navigateCategory, navigateGroup])

  React.useEffect(() => {
    const onWheel = (event: WheelEvent) => {
      if (event.defaultPrevented || !event.ctrlKey) return

      const deltaY = normalizeGroupShortcutWheelDeltaY(event.deltaY, event.deltaMode, window.innerHeight)
      if (!deltaY) return
      if (!canHandleWheelNavigation()) {
        wheelGestureRef.current = emptyGroupShortcutWheelGesture()
        return
      }

      event.preventDefault()
      const resolution = advanceGroupShortcutWheelGesture(wheelGestureRef.current, { deltaY, timeStamp: event.timeStamp })
      wheelGestureRef.current = resolution.gesture
      const direction = resolution.direction
      if (!direction) return

      navigateGroup(direction, 'stop')
    }

    window.addEventListener('wheel', onWheel, { passive: false })
    return () => window.removeEventListener('wheel', onWheel)
  }, [canHandleWheelNavigation, navigateGroup])
}
