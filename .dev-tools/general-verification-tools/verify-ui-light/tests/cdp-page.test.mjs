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
