import type { CollectionCategoryId } from '../types'

export type Fields = { title: boolean; icon: boolean }
export type MetadataIntent = { categoryId?: CollectionCategoryId; id?: string; fields?: Fields } | null
export type Plan = {
  categoryId?: CollectionCategoryId
  id: string
  name: string
  group: string
  url: string
  ambiguous: boolean
  fields: Fields
  version: string
}
export type Progress = {
  categoryId?: CollectionCategoryId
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
