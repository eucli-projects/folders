import assert from 'node:assert/strict'
import test from 'node:test'
import { createCdpPage, serializeMatcher } from '../cdp-page.mjs'

test('cdp-page: serializeMatcher supports exact strings, substring strings, and RegExp', () => {
  assert.deepEqual(serializeMatcher('设置', true), { kind: 'string', value: '设置', exact: true })
  assert.deepEqual(serializeMatcher('滚动测试组', false), { kind: 'string', value: '滚动测试组', exact: false })
  assert.deepEqual(serializeMatcher(/滚动测试组-10/i), {
    kind: 'regex',
    source: '滚动测试组-10',
    flags: 'i',
  })
  assert.equal(serializeMatcher(undefined), null)
})

test('cdp-page: chains locator descriptors cleanly and dispatches Space key event', async () => {
  const sent = []
  const fakeConnection = {
    async send(method, params) {
      sent.push({ method, params })
      return { result: { value: true } }
    },
  }
  const page = createCdpPage(fakeConnection)
  const loc = page
    .getByRole('dialog')
    .filter({ hasText: '编辑文件夹' })
    .getByLabel('名称', { exact: true })
    .first()

  assert.equal(loc.steps.length, 4)
  assert.equal(loc.steps[0].type, 'role')
  assert.equal(loc.steps[1].type, 'filter')
  assert.equal(loc.steps[2].type, 'label')
  assert.equal(loc.steps[3].type, 'first')

  await page.keyboard.press('Space')
  assert.equal(sent.length, 2)
  assert.equal(sent[0].method, 'Input.dispatchKeyEvent')
  assert.equal(sent[0].params.key, ' ')
  assert.equal(sent[0].params.code, 'Space')
  assert.equal(sent[1].params.type, 'keyUp')
})

test('cdp-page: click retries when target is animating or occluded and succeeds once stable', async () => {
  let evalCalls = 0
  const mouseEvents = []
  const fakeConnection = {
    async send(method, params) {
      if (method === 'Runtime.evaluate') {
        evalCalls += 1
        if (evalCalls === 1) {
          return { result: { value: { ok: false, reason: '元素位置或尺寸仍在动画变化中' } } }
        }
        if (evalCalls === 2) {
          return { result: { value: { ok: false, reason: '点击目标被遮挡（hit=DIV.MuiBackdrop-root）' } } }
        }
        return { result: { value: { ok: true, x: 120, y: 240 } } }
      }
      mouseEvents.push({ method, params })
      return { result: {} }
    },
  }
  const page = createCdpPage(fakeConnection)
  await page.getByRole('button', { name: '选择图标', exact: true }).click({ timeout: 2_000 })
  assert.equal(evalCalls, 3)
  assert.equal(mouseEvents.length, 3)
  assert.equal(mouseEvents[1].params.type, 'mousePressed')
  assert.equal(mouseEvents[1].params.x, 120)
  assert.equal(mouseEvents[1].params.y, 240)
})

test('cdp-page: fill uses native Ctrl+A, Backspace, and Input.insertText and verifies resulting value', async () => {
  const calls = []
  let evalIndex = 0
  const fakeConnection = {
    async send(method, params) {
      calls.push({ method, params })
      if (method === 'Runtime.evaluate') {
        evalIndex += 1
        if (evalIndex === 1) return { result: { value: { ok: true, focused: true } } }
        return { result: { value: { matched: true, actual: '全部桌面已编辑' } } }
      }
      return { result: {} }
    },
  }
  const page = createCdpPage(fakeConnection)
  await page.getByLabel('名称').fill('全部桌面已编辑', { timeout: 2_000 })
  const methods = calls.map((c) => c.method)
  assert.ok(methods.includes('Input.insertText'))
  const insertCall = calls.find((c) => c.method === 'Input.insertText')
  assert.equal(insertCall.params.text, '全部桌面已编辑')
  assert.equal(evalIndex, 2)
})

test('cdp-page: mouse helpers dispatch native CDP pointer drag events with modifiers', async () => {
  const sent = []
  const fakeConnection = {
    async send(method, params) {
      sent.push({ method, params })
      return { result: {} }
    },
  }
  const page = createCdpPage(fakeConnection)
  await page.mouse.down(100, 120, { modifiers: 2 })
  await page.mouse.move(260, 180, { buttons: 1, modifiers: 2 })
  await page.mouse.up(260, 180, { modifiers: 0 })

  assert.equal(sent.length, 3)
  assert.equal(sent[0].params.type, 'mousePressed')
  assert.equal(sent[0].params.modifiers, 2)
  assert.equal(sent[1].params.type, 'mouseMoved')
  assert.equal(sent[1].params.buttons, 1)
  assert.equal(sent[2].params.type, 'mouseReleased')
  assert.equal(sent[2].params.modifiers, 0)
})
