import * as React from 'react'
import type { CategoryWorkspaceView, CollectionViewCategoryId, DirectClient } from './types'
import { errorMessage } from './utils'

// A paused subscription catches up on resubscribe. Drop snapshots that have been superseded
// by a newer event, an in-progress local edit, navigation or a client restart.
export function useCollectionChanges(client: DirectClient | null, categoryId: CollectionViewCategoryId,
  paused: boolean, onRefresh: (doc: CategoryWorkspaceView) => void) {
  const cursor = React.useMemo(() => ({ client, revision: 0 }), [client])
  const store = React.useMemo(() => {
    let error = ''
    return {
      snapshot: () => error,
      subscribe(notify: () => void) {
        const source = cursor.client
        if (paused || !source) return () => {}
        let active = true
        let fetching = false
        const refresh = async () => {
          if (fetching || !active || cursor.revision === source.collectionsRevision()) return
          fetching = true
          const revision = source.collectionsRevision()
          try {
            const next = await source.request<CategoryWorkspaceView>('collections.category.get', { categoryId })
            if (active && revision === source.collectionsRevision()) {
              cursor.revision = revision
              error = ''
              onRefresh(next)
              notify()
            }
          } catch (e) {
            if (active) { error = errorMessage(e, '同步收藏变更失败'); notify() }
          } finally {
            fetching = false
            if (active && revision !== source.collectionsRevision()) void refresh()
          }
        }
        const unsubscribe = source.onCollectionsChanged(refresh)
        void refresh()
        return () => { active = false; unsubscribe() }
      },
    }
  }, [cursor, categoryId, paused, onRefresh])
  return React.useSyncExternalStore(store.subscribe, store.snapshot)
}
