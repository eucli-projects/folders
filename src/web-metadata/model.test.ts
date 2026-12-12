import { describe, expect, it } from 'vitest'
import { initialChoices, type Plan } from './model'

const row: Plan = { id: 'a', version: 'v', name: 'example.com', url: 'https://example.com', group: '默认',
  fields: { title: true, icon: true }, ambiguous: true }

describe('网页补全的用户选择', () => {
  it('旧域名不能自动勾选，已有图标不可批量替换', () => {
    expect(initialChoices([row])[0].fields).toEqual({ title: false, icon: true })
    expect(initialChoices([{ ...row, ambiguous: false, fields: { title: true, icon: false } }])[0].fields)
      .toEqual({ title: true, icon: false })
  })
  it('单项重取仅预选请求字段', () => {
    const fields = { title: false, icon: true }
    expect(initialChoices([{ ...row, ambiguous: false }], fields)[0].fields).toEqual(fields)
  })
})
