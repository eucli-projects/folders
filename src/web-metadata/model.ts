import type { DirectClient } from '../types'

export type Fields = { title: boolean; icon: boolean }
export type MetadataIntent = { id?: string; fields?: Fields } | null
export type Plan = {
  id: string
  name: string
  group: string
  url: string
  ambiguous: boolean
  fields: Fields
  version: string
}
export type Progress = {
  id: string
  name: string
  state: 'pending' | 'done' | 'partial' | 'failed' | 'skipped'
  detail?: string
  retry: Fields
}
export type Choice = Pick<Plan, 'id' | 'fields' | 'version'>

export function initialChoices(rows: Plan[], fields?: Fields): Choice[] {
  return rows.map(row => ({ id: row.id, version: row.version, fields: {
    title: row.fields.title && !row.ambiguous && (fields?.title ?? true),
    icon: row.fields.icon && (fields?.icon ?? true),
  } }))
}

export function createProgressStore(client: DirectClient) {
  let snapshot: { rows: Progress[]; error?: string } = { rows: [] }
  return {
    snapshot: () => snapshot,
    subscribe(notify: () => void) {
      let current = 0
      const read = async () => {
        const seq = ++current
        try {
          const rows = await client.request<Progress[]>('collections.metadata.status')
          if (seq !== current) return
          snapshot = { rows }
        } catch (error) {
          if (seq !== current) return
          snapshot = { ...snapshot, error: String(error) }
        }
        notify()
      }
      const unsubscribe = client.onCollectionsChanged(read)
      void read()
      return () => { current++; unsubscribe() }
    },
  }
}
