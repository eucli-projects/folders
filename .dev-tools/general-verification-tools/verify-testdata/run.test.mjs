import test from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import {
  assertAssetPngFiles,
  assertCategoryMatchesFixture,
  assertHealthPayload,
  assertMarkerPresent,
  assertWallpaperDeckPayload,
  isPngBuffer,
  parseJsonOutput,
} from './run.mjs'

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
const EXPECTED = { dataSchemaVersion: 1, dataVersion: 12 }
const ASSET_A = `wallpapers/${'a'.repeat(40)}.png`
const ASSET_B = `wallpapers/${'b'.repeat(40)}.png`
const ICON_ASSET = `icons/${'c'.repeat(40)}.png`

function createTempDir(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'eucli-verify-testdata-unit-'))
  t.after(() => {
    fs.rmSync(dir, { recursive: true, force: true })
  })
  return dir
}

function validPng() {
  return Buffer.concat([PNG_SIGNATURE, Buffer.from([0x00, 0x01, 0x02])])
}

function makeWallpaper(assetId) {
  return {
    activeId: 'wp-1',
    presets: [
      {
        id: 'wp-1',
        name: '壁纸一',
        assetId,
        view: { x: 50, y: 50, scale: 1 },
      },
    ],
  }
}

function makeDoc() {
  const folderWallpaper = makeWallpaper(ASSET_A)
  return {
    schemaVersion: 1,
    dataVersion: 12,
    categoryOrder: ['all', 'folder', 'url', 'file'],
    categories: [
      {
        id: 'all',
        groups: [{ id: 'default', name: '全部' }],
        items: [
          {
            id: 'all-item-1',
            name: '全部条目一',
            target: { kind: 'folder', path: 'placeholder/all-item-1' },
            groupId: 'default',
            pageOrder: 0,
            createdAt: '2026-01-02T00:00:00.000Z',
            updatedAt: '2026-01-02T00:00:00.000Z',
            createdAtMs: 1,
            updatedAtMs: 1,
            layout: { x: 2, y: 2 },
          },
          {
            id: 'all-item-2',
            name: '全部网址二',
            target: { kind: 'url', url: 'https://example.invalid/all-2' },
            groupId: 'default',
            pageOrder: 1,
            createdAt: '2026-01-02T00:00:00.000Z',
            updatedAt: '2026-01-02T00:00:00.000Z',
            createdAtMs: 1,
            updatedAtMs: 1,
            layout: { x: 4, y: 2 },
          },
        ],
        containers: [],
        desktop: { wallpaper: makeWallpaper(ASSET_B), iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 } },
      },
      {
        id: 'folder',
        groups: [{ id: 'default', name: '默认' }],
        items: [
          {
            id: 'item-1',
            name: '条目一',
            target: { kind: 'folder', path: 'placeholder/item-1' },
            groupId: 'default',
            pageOrder: 0,
            createdAt: '2026-01-02T00:00:00.000Z',
            updatedAt: '2026-01-02T00:00:00.000Z',
            createdAtMs: 1,
            updatedAtMs: 1,
            layout: { x: 0, y: 2 },
          },
        ],
        containers: [],
        desktop: { wallpaper: folderWallpaper, iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 } },
      },
      {
        id: 'url',
        groups: [],
        items: [],
        containers: [],
        desktop: { wallpaper: makeWallpaper(ASSET_B), iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 } },
      },
      {
        id: 'file',
        groups: [],
        items: [],
        containers: [],
        desktop: { wallpaper: makeWallpaper(ASSET_B), iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 } },
      },
    ],
    uiState: { activeCategoryId: 'all', groupIdByCategory: { all: 'default', folder: 'default', url: '', file: '' } },
  }
}

test('parseJsonOutput 解析单行与多行 JSON，空输出与坏 JSON 显式报错', () => {
  assert.deepEqual(parseJsonOutput('{"ok":true}\n', '单行输出'), { ok: true })
  assert.deepEqual(parseJsonOutput('{\n  "ok": true\n}\n', '多行输出'), { ok: true })

  assert.throws(() => parseJsonOutput('', '空输出'), /为空/u)
  assert.throws(() => parseJsonOutput('not-json', '坏输出'), /不是合法 JSON/u)
})

test('assertHealthPayload 校验基底字段与数据版本', () => {
  assert.deepEqual(
    assertHealthPayload({
      ok: true,
      dataDir: 'D:/data',
      data: { ok: true, schemaVersion: 1, dataVersion: 12 },
    }, EXPECTED),
    { dataDir: 'D:/data', schemaVersion: 1, dataVersion: 12 },
  )
  assert.throws(() => assertHealthPayload(null, EXPECTED), /不是对象/u)
  assert.throws(
    () => assertHealthPayload({ ok: false, dataDir: 'x', data: { ok: true, schemaVersion: 1, dataVersion: 12 } }, EXPECTED),
    /ok 应为 true/u,
  )
  assert.throws(
    () => assertHealthPayload({ ok: true, dataDir: 'x', data: { ok: false } }, EXPECTED),
    /data.ok 应为 true/u,
  )
  assert.throws(
    () => assertHealthPayload({ ok: true, dataDir: 'x', data: { ok: true, schemaVersion: 1, dataVersion: 8 } }, EXPECTED),
    /dataVersion 应为 12/u,
  )
})

test('assertCategoryMatchesFixture 忽略键序并统一校验全部与具体分类', () => {
  const doc = makeDoc()
  const folderCategory = doc.categories.find((c) => c.id === 'folder')
  const folderView = {
    id: 'folder',
    schemaVersion: 1,
    dataVersion: 12,
    groups: [{ name: '默认', id: 'default' }],
    items: folderCategory.items.map((item) => ({
      id: item.id,
      name: item.name,
      target: { path: item.target.path, kind: item.target.kind },
      groupId: item.groupId,
      pageOrder: item.pageOrder,
      createdAt: item.createdAt,
      updatedAt: item.updatedAt,
      createdAtMs: item.createdAtMs,
      updatedAtMs: item.updatedAtMs,
      layout: item.layout,
    })),
    containers: [],
    desktop: {
      iconLayout: { rowGap: 0, columnGap: 0, iconScale: 0.75 },
      wallpaper: folderCategory.desktop.wallpaper,
    },
  }
  assert.deepEqual(assertCategoryMatchesFixture(folderView, folderCategory, EXPECTED), {
    categoryId: 'folder',
    groups: 1,
    items: 1,
    containers: 0,
  })

  const allCategory = doc.categories.find((c) => c.id === 'all')
  const allView = {
    id: 'all',
    schemaVersion: 1,
    dataVersion: 12,
    groups: allCategory.groups,
    items: allCategory.items,
    containers: allCategory.containers,
    desktop: allCategory.desktop,
  }
  assert.deepEqual(assertCategoryMatchesFixture(allView, allCategory, EXPECTED), {
    categoryId: 'all',
    groups: 1,
    items: 2,
    containers: 0,
  })

  assert.throws(
    () => assertCategoryMatchesFixture({ ...folderView, items: [] }, folderCategory, EXPECTED),
    /items 与生成数据不一致/u,
  )
  assert.throws(
    () => assertCategoryMatchesFixture({ ...folderView, schemaVersion: 2 }, folderCategory, EXPECTED),
    /schemaVersion/u,
  )
})

test('assertMarkerPresent 校验定向注入标记', () => {
  const view = {
    groups: [{ id: 'e2e-marker-group', name: '端到端标记分组' }],
    items: [{ id: 'e2e-marker-item', name: '端到端标记条目-verified-ok', groupId: 'e2e-marker-group' }],
  }
  assert.deepEqual(assertMarkerPresent(view), {
    groupId: 'e2e-marker-group',
    itemId: 'e2e-marker-item',
    name: '端到端标记条目-verified-ok',
  })
  assert.throws(() => assertMarkerPresent({ groups: [], items: [] }), /分组未出现/u)
  assert.throws(
    () => assertMarkerPresent({ groups: view.groups, items: [] }),
    /条目未出现/u,
  )
})

test('assertWallpaperDeckPayload 校验分类顺序、预设与素材引用', () => {
  const doc = makeDoc()
  const deck = {
    schemaVersion: 1,
    dataVersion: 12,
    categories: doc.categoryOrder.map((categoryId) => ({
      categoryId,
      wallpaper: doc.categories.find((category) => category.id === categoryId).desktop.wallpaper,
    })),
  }
  const summary = assertWallpaperDeckPayload(deck, doc)
  assert.deepEqual(summary.categoryIds, ['all', 'folder', 'url', 'file'])
  assert.deepEqual(summary.assetIds, [ASSET_A, ASSET_B])

  assert.throws(
    () => assertWallpaperDeckPayload({ ...deck, categories: deck.categories.slice(0, 2) }, doc),
    /分类数应为/u,
  )

  const brokenDoc = JSON.parse(JSON.stringify(doc))
  brokenDoc.categories[2].desktop.wallpaper.activeId = 'missing'
  const brokenDeck = {
    schemaVersion: 1,
    dataVersion: 12,
    categories: brokenDoc.categoryOrder.map((categoryId) => ({
      categoryId,
      wallpaper: brokenDoc.categories.find((category) => category.id === categoryId).desktop.wallpaper,
    })),
  }
  assert.throws(
    () => assertWallpaperDeckPayload(brokenDeck, brokenDoc),
    /activeId 不在预设中/u,
  )
})

test('isPngBuffer 与 assertAssetPngFiles 校验数量、文件名与 PNG 魔数', (t) => {
  const valid = validPng()
  assert.equal(isPngBuffer(valid), true)
  assert.equal(isPngBuffer(Buffer.from('not-a-png')), false)

  const dataDir = createTempDir(t)
  fs.mkdirSync(path.join(dataDir, 'assets', 'wallpapers'), { recursive: true })
  fs.mkdirSync(path.join(dataDir, 'assets', 'icons'), { recursive: true })
  const wallpaperName = ASSET_A.split('/')[1]
  const iconName = ICON_ASSET.split('/')[1]
  fs.writeFileSync(path.join(dataDir, 'assets', 'wallpapers', wallpaperName), valid)
  fs.writeFileSync(path.join(dataDir, 'assets', 'icons', iconName), valid)

  assert.deepEqual(assertAssetPngFiles(dataDir, [ASSET_A]), {
    wallpaperFiles: 1,
    iconFiles: 1,
  })

  assert.throws(() => assertAssetPngFiles(dataDir, [ASSET_B]), /壁纸素材文件不存在/u)
  fs.writeFileSync(path.join(dataDir, 'assets', 'icons', 'broken.png'), Buffer.from('nope'))
  assert.throws(() => assertAssetPngFiles(dataDir, [ASSET_A]), /文件名不符合/u)
})
