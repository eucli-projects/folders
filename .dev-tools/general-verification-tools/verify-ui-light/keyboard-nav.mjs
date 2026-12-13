// End-to-end verification of plain arrow-key icon selection, Enter/Space activation,
// starting-corner persistence in Settings, mouse-click non-persistence, and ContainerOverlay grid navigation.
export async function verifyKeyboardNavigation(page) {
  const selectedSelector = '[data-entry-key][data-keyboard-selected="true"]'
  const desktopSection = '[aria-label="网址收藏图标布局"]'
  const containerDialog = '[role="dialog"][aria-labelledby="container-overlay-title"]'

  const listDesktopTiles = () => page.evaluate(sectionSelector => {
    const section = document.querySelector(sectionSelector)
    if (!section) return []
    return Array.from(section.querySelectorAll('[data-entry-key]'))
      .map(el => {
        const rect = el.getBoundingClientRect()
        return {
          key: el.dataset.entryKey || '',
          label: el.querySelector('button')?.getAttribute('aria-label') || '',
          x: Math.round(rect.left),
          y: Math.round(rect.top),
        }
      })
      .filter(item => item.key)
      .sort((a, b) => (Math.abs(a.y - b.y) > 10 ? a.y - b.y : a.x - b.x))
  }, desktopSection)

  const selectedKey = () => page.evaluate(selector => {
    const all = Array.from(document.querySelectorAll(selector))
    return { count: all.length, key: all[0]?.dataset.entryKey || null }
  }, selectedSelector)

  // 1. Idle state must have NO keyboard highlight.
  const idle = await selectedKey()
  if (idle.count !== 0) throw new Error(`平时不应存在键盘选中高亮：${JSON.stringify(idle)}`)

  const desktopTiles = await listDesktopTiles()
  if (desktopTiles.length < 3) {
    throw new Error(`网址视图图标数量不足以验收方向键导航：${desktopTiles.length}`)
  }

  // 2. Default start corner is top-left: pressing ArrowRight from idle selects the 2nd icon on row 0.
  await page.keyboard.press('ArrowRight')
  await page.waitForFunction(
    ({ selector, expected }) => document.querySelector(selector)?.dataset.entryKey === expected,
    { selector: selectedSelector, expected: desktopTiles[1].key },
  )

  // Pressing ArrowLeft moves to the 1st icon on row 0.
  await page.keyboard.press('ArrowLeft')
  await page.waitForFunction(
    ({ selector, expected }) => document.querySelector(selector)?.dataset.entryKey === expected,
    { selector: selectedSelector, expected: desktopTiles[0].key },
  )

  // Clicking blank area clears highlight immediately and never remembers it.
  await page.locator(desktopSection).click({ position: { x: 10, y: 10 } })
  await page.waitForFunction(selector => document.querySelectorAll(selector).length === 0, selectedSelector)

  // Pressing ArrowLeft from idle clamps to the top-left corner icon.
  await page.keyboard.press('ArrowLeft')
  await page.waitForFunction(
    ({ selector, expected }) => document.querySelector(selector)?.dataset.entryKey === expected,
    { selector: selectedSelector, expected: desktopTiles[0].key },
  )

  // Pressing Escape clears desktop highlight.
  await page.keyboard.press('Escape')
  await page.waitForFunction(selector => document.querySelectorAll(selector).length === 0, selectedSelector)

  // 3. Create a container, move 2 items into it, open it via keyboard Space, and test in-container arrow navigation.
  const containerName = '键盘测试夹'
  await page.getByRole('button', { name: '收纳夹', exact: true }).click()
  const createDialog = page.getByRole('dialog')
  await createDialog.getByLabel('名称').fill(containerName)
  await createDialog.getByRole('button', { name: '创建', exact: true }).click()
  await createDialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${containerName}"]`).first().waitFor()

  for (let i = 0; i < 2; i += 1) {
    const firstItem = page.locator(`${desktopSection} [data-entry-key^="item:"]`).first()
    await firstItem.click({ button: 'right' })
    await page.locator('[aria-labelledby="context-container-label"]').click()
    await page.getByRole('option', { name: containerName, exact: true }).click()
    await page.locator('[role="menu"]').waitFor({ state: 'hidden' })
  }

  // Click blank space to ensure idle state, then navigate with arrow keys to the container tile.
  await page.locator(desktopSection).click({ position: { x: 10, y: 10 } })
  await page.waitForFunction(selector => document.querySelectorAll(selector).length === 0, selectedSelector)

  const tilesWithContainer = await listDesktopTiles()
  const targetTile = tilesWithContainer.find(tile => tile.label === `打开：${containerName}`)
  if (!targetTile) throw new Error('未能定位新建收纳夹图标')

  await page.keyboard.press('ArrowLeft')
  let reached = false
  for (let step = 0; step < 24; step += 1) {
    const current = await selectedKey()
    if (current.key === targetTile.key) {
      reached = true
      break
    }
    const currentTile = tilesWithContainer.find(tile => tile.key === current.key)
    if (!currentTile) break
    if (targetTile.y - currentTile.y > 10) await page.keyboard.press('ArrowDown')
    else if (currentTile.y - targetTile.y > 10) await page.keyboard.press('ArrowUp')
    else if (targetTile.x > currentTile.x) await page.keyboard.press('ArrowRight')
    else await page.keyboard.press('ArrowLeft')
  }
  if (!reached) throw new Error(`未能用方向键选中收纳夹 ${targetTile.key}`)

  // Press Space to open the highlighted container!
  await page.keyboard.press('Space')
  await page.locator(containerDialog).waitFor()
  await page.locator(`${containerDialog} [data-container-grid-item="true"]`).first().waitFor()

  // Inside newly opened container, no item is highlighted initially.
  const containerIdleCount = await page.locator(`${containerDialog} [data-keyboard-selected="true"]`).count()
  if (containerIdleCount !== 0) throw new Error(`收纳夹刚打开时不应存在高亮：${containerIdleCount}`)

  const containerItems = await page.evaluate(dialogSelector => {
    const root = document.querySelector(dialogSelector)
    if (!root) return []
    return Array.from(root.querySelectorAll('[data-container-grid-item="true"]'))
      .map(el => {
        const rect = el.getBoundingClientRect()
        return { key: el.dataset.entryKey || '', x: Math.round(rect.left), y: Math.round(rect.top) }
      })
      .sort((a, b) => (Math.abs(a.y - b.y) > 10 ? a.y - b.y : a.x - b.x))
  }, containerDialog)
  if (containerItems.length < 2) throw new Error(`收纳夹内图标数量不足：${containerItems.length}`)

  // ArrowRight from idle inside container -> highlights 2nd item; ArrowLeft -> highlights 1st item.
  await page.keyboard.press('ArrowRight')
  await page.waitForFunction(
    ({ dialogSelector, expected }) => document.querySelector(`${dialogSelector} [data-container-grid-item="true"][data-keyboard-selected="true"]`)?.dataset.entryKey === expected,
    { dialogSelector: containerDialog, expected: containerItems[1].key },
  )
  await page.keyboard.press('ArrowLeft')
  await page.waitForFunction(
    ({ dialogSelector, expected }) => document.querySelector(`${dialogSelector} [data-container-grid-item="true"][data-keyboard-selected="true"]`)?.dataset.entryKey === expected,
    { dialogSelector: containerDialog, expected: containerItems[0].key },
  )

  // Escape closes container and leaves no highlight on desktop.
  await page.keyboard.press('Escape')
  await page.locator(containerDialog).waitFor({ state: 'hidden' })
  await page.waitForFunction(selector => document.querySelectorAll(selector).length === 0, selectedSelector)

  // 4. Settings: switch starting corner to bottom-right and verify behavior.
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settingsDialog = page.getByRole('dialog')
  const topLeftBtn = settingsDialog.locator('[data-keyboard-nav-origin="top-left"]')
  const bottomRightBtn = settingsDialog.locator('[data-keyboard-nav-origin="bottom-right"]')
  await topLeftBtn.waitFor()
  if (await topLeftBtn.getAttribute('aria-pressed') !== 'true') {
    throw new Error('设置页键盘选中起始位置默认不是左上角')
  }
  await bottomRightBtn.click()
  await page.waitForFunction(() => document.querySelector('[data-keyboard-nav-origin="bottom-right"]')?.getAttribute('aria-pressed') === 'true')
  await settingsDialog.getByRole('button', { name: '完成', exact: true }).click()
  await settingsDialog.waitFor({ state: 'hidden' })

  // Press ArrowDown from idle with bottom-right origin -> clamps to bottom-rightmost icon!
  const updatedTiles = await listDesktopTiles()
  const bottomRightTile = updatedTiles[updatedTiles.length - 1]
  await page.keyboard.press('ArrowDown')
  await page.waitForFunction(
    ({ selector, expected }) => document.querySelector(selector)?.dataset.entryKey === expected,
    { selector: selectedSelector, expected: bottomRightTile.key },
  )
  await page.keyboard.press('Escape')
  await page.waitForFunction(selector => document.querySelectorAll(selector).length === 0, selectedSelector)
}

export async function verifyKeyboardOriginPersisted(page) {
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settingsDialog = page.getByRole('dialog')
  const bottomRightBtn = settingsDialog.locator('[data-keyboard-nav-origin="bottom-right"]')
  await bottomRightBtn.waitFor()
  if (await bottomRightBtn.getAttribute('aria-pressed') !== 'true') {
    throw new Error('重载后键盘选中起始位置（右下角）未持久化')
  }
  await settingsDialog.locator('[data-keyboard-nav-origin="top-left"]').click()
  await page.waitForFunction(() => document.querySelector('[data-keyboard-nav-origin="top-left"]')?.getAttribute('aria-pressed') === 'true')
  await settingsDialog.getByRole('button', { name: '完成', exact: true }).click()
  await settingsDialog.waitFor({ state: 'hidden' })
}
