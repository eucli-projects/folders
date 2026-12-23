import {
  VIEW_CATEGORY_ORDER,
  ensureGroup,
  ensureItem,
  ensureUIState,
  readDataDoc,
  writeDataDoc,
} from '../engine/data-io.mjs'
import { TestDataError } from '../engine/errors.mjs'
import { registerTopic } from '../engine/registry.mjs'
import {
  assertNonNegativeInteger,
  isNonEmptyString,
  isPlainObject,
} from '../engine/validation.mjs'

const TOP_LEVEL_KEYS = ['groups', 'items']
const GROUP_KEYS = ['categoryId', 'id', 'name']
const ITEM_KEYS = [
  'categoryId',
  'id',
  'name',
  'target',
  'groupId',
  'pageOrder',
  'layout',
  'containerId',
  'containerLayout',
  'icon',
]
const TARGET_KEYS = ['kind', 'path', 'url']

const SPEC_EXAMPLE = `{
  "groups": [{ "categoryId": "folder", "id": "custom-group-1", "name": "自定义分组" }],
  "items": [{
    "categoryId": "all",
    "id": "custom-item-1",
    "name": "自定义收藏",
    "target": { "kind": "folder", "path": "placeholder/custom/item-1" },
    "groupId": "default",
    "layout": { "x": 40, "y": 40 }
  }]
}`

function specError(message, cause) {
  return new TestDataError(`${message}\n示例：\n${SPEC_EXAMPLE}`, cause === undefined ? undefined : { cause })
}

function assertAllowedKeys(value, allowed, label) {
  const unknown = Object.keys(value).filter((key) => !allowed.includes(key))
  if (unknown.length > 0) {
    throw specError(`${label} 含未知字段：${unknown.join('、')}；仅允许 ${allowed.join('、')}。`)
  }
}

function readSpecArray(spec, key) {
  if (spec[key] === undefined) return []
  if (!Array.isArray(spec[key])) {
    throw specError(`custom-inject 规格的 ${key} 必须是数组。`)
  }
  spec[key].forEach((entry, index) => {
    if (!isPlainObject(entry)) {
      throw specError(`custom-inject 规格的 ${key}[${index}] 必须是对象。`)
    }
  })
  return spec[key]
}

function parseSpec(raw) {
  if (!isNonEmptyString(raw)) {
    throw specError('custom-inject 需要 JSON 规格：请通过 --custom-file 或 --custom-json 提供。')
  }
  let parsed
  try {
    parsed = JSON.parse(raw)
  } catch (error) {
    const detail = error instanceof Error ? error.message : String(error)
    throw specError(`custom-inject 规格不是合法 JSON：${detail}`, error)
  }
  if (!isPlainObject(parsed)) {
    throw specError('custom-inject 规格必须是 JSON 对象。')
  }
  assertAllowedKeys(parsed, TOP_LEVEL_KEYS, 'custom-inject 规格')

  const spec = {
    groups: readSpecArray(parsed, 'groups'),
    items: readSpecArray(parsed, 'items'),
  }
  if (spec.groups.length + spec.items.length === 0) {
    throw specError(`custom-inject 规格为空：${TOP_LEVEL_KEYS.join('、')} 至少需要一个非空数组。`)
  }
  return spec
}

function assertCategoryId(value, label) {
  if (!VIEW_CATEGORY_ORDER.includes(value)) {
    throw specError(`${label} 必须是 ${VIEW_CATEGORY_ORDER.join('、')} 之一。`)
  }
  return value
}

function buildGroupSpec(raw, index) {
  assertAllowedKeys(raw, GROUP_KEYS, `custom-inject 规格的 groups[${index}]`)
  assertCategoryId(raw.categoryId, `groups[${index}].categoryId`)
  return {
    categoryId: raw.categoryId,
    id: raw.id,
    name: raw.name,
  }
}

function buildItemSpec(raw, index, context) {
  const label = `custom-inject 规格的 items[${index}]`
  assertAllowedKeys(raw, ITEM_KEYS, label)
  const categoryId = assertCategoryId(raw.categoryId, `items[${index}].categoryId`)
  if (!isPlainObject(raw.target)) {
    throw specError(`${label}.target 必须是对象。`)
  }
  assertAllowedKeys(raw.target, TARGET_KEYS, `${label}.target`)
  // 缺省页序只由规格内位置派生：同一份规格反复追加会得到完全一致的记录，
  // 从而实现幂等去重共存（显式 pageOrder 则以调用方为准）。
  const pageOrder = raw.pageOrder === undefined ? index : raw.pageOrder
  assertNonNegativeInteger(pageOrder, `${label}.pageOrder`)
  return {
    categoryId,
    record: {
      id: raw.id,
      name: raw.name,
      target: raw.target,
      groupId: raw.groupId,
      pageOrder,
      createdAt: context.baseTimeISO,
      updatedAt: context.baseTimeISO,
      createdAtMs: context.baseTimeMs,
      updatedAtMs: context.baseTimeMs,
      layout: raw.layout,
      containerId: raw.containerId,
      containerLayout: raw.containerLayout,
      icon: raw.icon,
    },
  }
}

// 自定义条目以显式 ID 为身份：同 ID 且除批次时间戳外内容一致时幂等跳过，
// 这样同一规格跨批次重复注入不会失败，也绝不会静默覆盖既有内容。
function applyItem(doc, { categoryId, record }) {
  const normalized = { ...record }
  for (const key of ['layout', 'containerLayout', 'icon']) {
    if (normalized[key] === undefined) delete normalized[key]
  }
  if (normalized.containerId === undefined || normalized.containerId === '') {
    delete normalized.containerId
  }
  ensureItem(doc, categoryId, normalized, { compareWithoutTimestamps: true })
}

export const customInjectTopic = {
  name: 'custom-inject',
  category: 'custom',
  description: '参数化定向注入：按 JSON 规格追加自定义分组与条目（支持全部分类）',
  standaloneRaw: false,
  generate(context) {
    const spec = parseSpec(context.customSpecRaw)
    const doc = readDataDoc(context.outDir, context)

    const groups = spec.groups.map(buildGroupSpec)
    const items = spec.items.map((raw, index) => buildItemSpec(raw, index, context))

    for (const group of groups) {
      ensureGroup(doc, group.categoryId, { id: group.id, name: group.name })
    }
    for (const item of items) {
      applyItem(doc, item)
    }

    ensureUIState(doc)
    writeDataDoc(context.outDir, doc)

    const appliedSections = []
    if (groups.length > 0) appliedSections.push('groups')
    if (items.length > 0) appliedSections.push('items')

    return {
      counts: {
        groups: groups.length,
        items: items.length,
      },
      notes: [`已定向注入：${appliedSections.join('、')}`],
    }
  },
}

registerTopic(customInjectTopic)
