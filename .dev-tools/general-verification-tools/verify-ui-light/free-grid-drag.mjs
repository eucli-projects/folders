// Real headless-browser E2E regression for Unified One-World Free-Grid & Seamless Folder Drag:
// 1. Free-grid move to empty cell (zero neighbor shift + origin ghost + drop indicator);
// 2. Free-grid 1-to-1 single-slot swap (zero domino cascade);
// 3. Ctrl-drag merge two desktop items into a new container;
// 4. Extract item from open container past 20px hysteresis (soft-close + portal surface morph);
// 5. Ctrl dwell hover-open container -> release Ctrl inside panel -> live slot drop & reload persistence.
import { sleep } from '../../common/node-cdp/index.mjs'

const DESKTOP_SECTION = '[aria-label="网址收藏图标布局"]'
const CONTAINER_DIALOG = '[role="dialog"][aria-labelledby="container-overlay-title"]'
const CTRL_MODIFIER = 2
const GROUP_NAME = '拖拽验收组'

async function dragSmoothly(page, from, to, { steps = 8, modifiers = 0, releaseModifiers = modifiers, dwellBeforeReleaseMs = 0, release = true } = {}) {
  await page.mouse.move(from.x, from.y, { buttons: 0, modifiers })
  await page.mouse.down(from.x, from.y, { modifiers })
  for (let step = 1; step <= steps; step += 1) {
    const ratio = step / steps
    const x = Math.round(from.x + (to.x - from.x) * ratio)
    const y = Math.round(from.y + (to.y - from.y) * ratio)
    await page.mouse.move(x, y, { buttons: 1, modifiers })
    await sleep(14)
  }
  if (dwellBeforeReleaseMs > 0) await sleep(dwellBeforeReleaseMs)
  if (release) {
    await page.mouse.move(to.x, to.y, { buttons: 1, modifiers: releaseModifiers })
    await page.mouse.up(to.x, to.y, { modifiers: releaseModifiers })
  }
}

async function listDesktopTiles(page) {
  return page.evaluate((selector) => {
    const section = document.querySelector(selector)
    if (!section) return []
    return Array.from(section.querySelectorAll('[data-entry-key]'))
      .map((el) => {
        const rect = el.getBoundingClientRect()
        return {
          key: el.dataset.entryKey || '',
          left: Math.round(rect.left),
          top: Math.round(rect.top),
          width: Math.round(rect.width),
          height: Math.round(rect.height),
          cx: Math.round(rect.left + rect.width / 2),
          cy: Math.round(rect.top + rect.height / 2),
        }
      })
      .filter((tile) => tile.key)
      .sort((a, b) => (Math.abs(a.top - b.top) > 10 ? a.top - b.top : a.left - b.left))
  }, DESKTOP_SECTION)
}

function tileByKey(tiles, key) {
  const found = tiles.find((tile) => tile.key === key)
  if (!found) throw new Error(`未找到桌面图标：${key}`)
  return found
}

function assertClose(actual, expected, tolerance, label) {
  if (Math.abs(actual - expected) > tolerance) {
    throw new Error(`${label} 坐标不符：expected=${expected}±${tolerance}, actual=${actual}`)
  }
}

export async function verifyFreeGridUnifiedDrag({ driver, steps, website, reload }) {
  await driver.step(async (page) => {
    // 切换到「网址」分类并新建隔离测试分组
    await page.locator('button[aria-label="网址"]').click()
    await page.waitForFunction(() => document.querySelector('button[aria-label="网址"]')?.getAttribute('aria-pressed') === 'true')

    const editorLabel = await page.waitForFunction(() => {
      const labels = ['编辑分组', '新分组']
      const btn = Array.from(document.querySelectorAll('button')).find(
        (el) => labels.includes((el.textContent || '').trim()) && !el.disabled,
      )
      return btn ? (btn.textContent || '').trim() : null
    })
    await page.getByRole('button', { name: editorLabel, exact: true }).click()
    const groupDialog = page.getByRole('dialog')
    await groupDialog.waitFor()
    await groupDialog.getByRole('button', { name: '新建', exact: true }).click()
    await groupDialog.locator('input.MuiInputBase-input').first().fill(GROUP_NAME)
    await groupDialog.getByRole('button', { name: '保存', exact: true }).click()
    await groupDialog.waitFor({ state: 'hidden' })

    const combobox = page.locator('[aria-labelledby="folders-group-filter-label"]')
    await combobox.click()
    await page.locator('li[role="option"]', { hasText: GROUP_NAME }).first().click()
    await combobox.filter({ hasText: GROUP_NAME }).waitFor()

    // 粘贴 3 个本地确定性网址生成 3 个桌面图标
    await page.evaluate((urls) => {
      for (const url of urls) {
        const data = new DataTransfer()
        data.setData('text/plain', url)
        document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
      }
    }, [`${website}/one`, `${website}/two`, `${website}/cli`])

    await page.waitForFunction(
      (selector) => document.querySelectorAll(`${selector} [data-entry-key^="item:"]`).length === 3,
      DESKTOP_SECTION,
    )
    // 等待元数据与初始排布稳定
    await sleep(300)

    const initial = await listDesktopTiles(page)
    if (initial.length !== 3) throw new Error(`预期 3 个桌面图标，实际 ${initial.length}`)
    const [tileA, tileB, tileC] = initial
    const cellWidth = tileB.left - tileA.left
    if (cellWidth <= 20) throw new Error(`桌面网格列步距异常：${cellWidth}`)

    // 1. 自由网格拖到空位 (3, 0)：检查悬浮卡片/原位幽灵/空位提示，且松手后邻居纹丝不动
    const emptySlot3 = { x: tileC.cx + cellWidth, y: tileA.cy }
    await dragSmoothly(page, { x: tileA.cx, y: tileA.cy }, emptySlot3, { release: false })
    const midEmptyState = await page.evaluate(() => ({
      portal: Boolean(document.querySelector('[data-drag-portal-card="true"][data-drag-surface="desktop"]')),
      ghost: Boolean(document.querySelector('[data-drag-origin-ghost="true"]')),
      indicator: Boolean(document.querySelector('[data-drag-drop-indicator="empty-cell"]')),
    }))
    if (!midEmptyState.portal || !midEmptyState.ghost || !midEmptyState.indicator) {
      throw new Error(`自由拖向空位缺少必要视觉反馈：${JSON.stringify(midEmptyState)}`)
    }
    await page.mouse.up(emptySlot3.x, emptySlot3.y)
    await page.waitForFunction(
      ({ selector, key, targetLeft }) => {
        const el = document.querySelector(`${selector} [data-entry-key="${key}"]`)
        return Boolean(el && Math.abs(el.getBoundingClientRect().left - targetLeft) <= 4)
      },
      { selector: DESKTOP_SECTION, key: tileA.key, targetLeft: tileC.left + cellWidth },
    )
    const afterEmptyMove = await listDesktopTiles(page)
    assertClose(tileByKey(afterEmptyMove, tileB.key).left, tileB.left, 2, '空位移动后邻居 B 应保持原位')
    assertClose(tileByKey(afterEmptyMove, tileC.key).left, tileC.left, 2, '空位移动后邻居 C 应保持原位')
    steps.push('free-grid-empty-move')

    // 2. 自由网格单格对调：把 A 从 (3,0) 拖到已占的 B (1,0)，仅 A 与 B 互换，C 纹丝不动
    const currentA = tileByKey(afterEmptyMove, tileA.key)
    const currentB = tileByKey(afterEmptyMove, tileB.key)
    await dragSmoothly(page, { x: currentA.cx, y: currentA.cy }, { x: currentB.cx, y: currentB.cy }, { release: false })
    const swapHighlight = await page.evaluate(
      ({ selector, key }) => document.querySelector(`${selector} [data-entry-key="${key}"] [data-drag-target-state="swap"]`) !== null,
      { selector: DESKTOP_SECTION, key: tileB.key },
    )
    if (!swapHighlight) throw new Error('悬停已占格位时未出现单格对调高亮')
    await page.mouse.up(currentB.cx, currentB.cy)
    await sleep(280)
    const afterSwap = await listDesktopTiles(page)
    assertClose(tileByKey(afterSwap, tileA.key).left, currentB.left, 4, '对调后 A 应落到 B 的格位')
    assertClose(tileByKey(afterSwap, tileB.key).left, currentA.left, 4, '对调后 B 应互换到 A 的原格位')
    assertClose(tileByKey(afterSwap, tileC.key).left, tileC.left, 2, '对调后无关邻居 C 应纹丝不动')
    steps.push('free-grid-single-swap')

    // 3. Ctrl 拖拽合并 A 与 C -> 自动创建收纳夹并展开面板
    const swapA = tileByKey(afterSwap, tileA.key)
    const swapC = tileByKey(afterSwap, tileC.key)
    await dragSmoothly(page, { x: swapA.cx, y: swapA.cy }, { x: swapC.cx, y: swapC.cy }, { modifiers: CTRL_MODIFIER, release: false })
    const mergeHighlight = await page.evaluate(
      ({ selector, key }) => document.querySelector(`${selector} [data-entry-key="${key}"] [data-drag-target-state="merge"]`) !== null,
      { selector: DESKTOP_SECTION, key: tileC.key },
    )
    if (!mergeHighlight) throw new Error('Ctrl 悬停桌面图标时未出现合并光环')
    await page.mouse.up(swapC.cx, swapC.cy, { modifiers: CTRL_MODIFIER })
    await page.locator(CONTAINER_DIALOG).waitFor()
    await page.waitForFunction(
      (dialogSelector) => document.querySelectorAll(`${dialogSelector} [data-container-grid-item="true"]`).length === 2,
      CONTAINER_DIALOG,
    )
    steps.push('free-grid-ctrl-merge')

    // 4. 从展开的收纳夹把第 1 个图标拖出面板外 >20px 滞回带 -> 面板软关闭 + 浮卡变形为桌面态 -> 放到桌面 (0,0)
    const containerGeometry = await page.evaluate((dialogSelector) => {
      const dialog = document.querySelector(dialogSelector)
      const items = Array.from(dialog.querySelectorAll('[data-container-grid-item="true"]'))
      const first = items[0]
      const firstRect = first.getBoundingClientRect()
      const panel = first.closest('[role="dialog"] > div:last-child')
      const panelRect = panel.getBoundingClientRect()
      return {
        itemKey: first.dataset.entryKey,
        cx: Math.round(firstRect.left + firstRect.width / 2),
        cy: Math.round(firstRect.top + firstRect.height / 2),
        panelLeft: Math.round(panelRect.left),
        panelTop: Math.round(panelRect.top),
      }
    }, CONTAINER_DIALOG)

    // 目标点：桌面左侧 (0,0)（确保位于面板外 >20px，若面板太宽则取顶部面板上方 >30px 的安全桌面点）
    const extractTarget = {
      x: Math.max(24, Math.min(tileA.cx, containerGeometry.panelLeft - 36)),
      y: tileA.cy,
    }
    const safeExtractTarget = extractTarget.x > containerGeometry.panelLeft - 24
      ? { x: tileA.cx, y: Math.max(68, containerGeometry.panelTop - 36) }
      : extractTarget

    await dragSmoothly(page, { x: containerGeometry.cx, y: containerGeometry.cy }, safeExtractTarget, { steps: 10, release: false })
    const extractState = await page.evaluate((dialogSelector) => {
      const dialog = document.querySelector(dialogSelector)
      const portal = document.querySelector('[data-drag-portal-card="true"]')
      return {
        softClosed: dialog ? getComputedStyle(dialog).pointerEvents === 'none' : true,
        portalSurface: portal?.dataset.dragSurface || null,
      }
    }, CONTAINER_DIALOG)
    if (!extractState.softClosed || extractState.portalSurface !== 'desktop') {
      throw new Error(`拖出收纳夹未正确软关闭或切回桌面态：${JSON.stringify(extractState)}`)
    }
    await page.mouse.up(safeExtractTarget.x, safeExtractTarget.y)
    await page.locator(CONTAINER_DIALOG).waitFor({ state: 'hidden' })
    await page.waitForFunction(
      (selector) => document.querySelectorAll(`${selector} [data-entry-key^="item:"]`).length === 2,
      DESKTOP_SECTION,
    )
    steps.push('free-grid-extract-to-desktop')

    // 5. Ctrl 悬停收纳夹图标停留 >450ms 自动展开 -> 移入面板内并松开 Ctrl -> 仍可精确落位放入
    const desktopAfterExtract = await listDesktopTiles(page)
    const folderTile = desktopAfterExtract.find((tile) => tile.key.startsWith('container:'))
    const looseItem = desktopAfterExtract.find((tile) => tile.key === `item:${containerGeometry.itemKey}`)
    if (!folderTile || !looseItem) {
      throw new Error(`拖出后未找到收纳夹或已拖出图标：${JSON.stringify(desktopAfterExtract)}`)
    }

    await dragSmoothly(
      page,
      { x: looseItem.cx, y: looseItem.cy },
      { x: folderTile.cx, y: folderTile.cy },
      { modifiers: CTRL_MODIFIER, release: false },
    )
    const folderAccept = await page.evaluate(
      ({ selector, key }) => document.querySelector(`${selector} [data-entry-key="${key}"] [data-drag-target-state="folder-accept"]`) !== null,
      { selector: DESKTOP_SECTION, key: folderTile.key },
    )
    if (!folderAccept) throw new Error('Ctrl 悬停收纳夹图标时未出现接纳高亮环')

    // 停留等待 >400ms 自动展开收纳夹
    await page.locator(CONTAINER_DIALOG).waitFor({ timeout: 3000 })
    await sleep(120)

    const dropInsidePoint = await page.evaluate((dialogSelector) => {
      const dialog = document.querySelector(dialogSelector)
      const existing = dialog.querySelector('[data-container-grid-item="true"]')
      const rect = existing.getBoundingClientRect()
      return {
        x: Math.round(rect.left + rect.width * 1.5 + 24),
        y: Math.round(rect.top + rect.height / 2),
      }
    }, CONTAINER_DIALOG)

    // 移入面板内目标空位后主动松开 Ctrl（modifiers: 0），验证仍停留在容器落位态并成功放入
    await page.mouse.move(dropInsidePoint.x, dropInsidePoint.y, { buttons: 1, modifiers: CTRL_MODIFIER })
    await sleep(40)
    await page.mouse.move(dropInsidePoint.x + 2, dropInsidePoint.y, { buttons: 1, modifiers: 0 })
    await sleep(40)
    const insideDropState = await page.evaluate(() => ({
      portalSurface: document.querySelector('[data-drag-portal-card="true"]')?.dataset.dragSurface || null,
      indicator: Boolean(document.querySelector('[role="dialog"] [data-drag-drop-indicator="empty-cell"]')),
    }))
    if (insideDropState.portalSurface !== 'container' || !insideDropState.indicator) {
      throw new Error(`松开 Ctrl 后在停留展开的收纳夹内落位异常：${JSON.stringify(insideDropState)}`)
    }

    await page.mouse.up(dropInsidePoint.x + 2, dropInsidePoint.y, { modifiers: 0 })
    await page.waitForFunction(
      (dialogSelector) => document.querySelectorAll(`${dialogSelector} [data-container-grid-item="true"]`).length === 2,
      CONTAINER_DIALOG,
    )
    await page.keyboard.press('Escape')
    await page.locator(CONTAINER_DIALOG).waitFor({ state: 'hidden' })
    steps.push('free-grid-hover-open-release-ctrl-drop')
  })

  // 重载页面确认收纳结果已持久化到后端
  await reload()
  await driver.step(async (page) => {
    await page.locator('button[aria-label="网址"]').click()
    await page.waitForFunction(() => document.querySelector('button[aria-label="网址"]')?.getAttribute('aria-pressed') === 'true')
    const combobox = page.locator('[aria-labelledby="folders-group-filter-label"]')
    await combobox.click()
    await page.locator('li[role="option"]', { hasText: GROUP_NAME }).first().click()
    await combobox.filter({ hasText: GROUP_NAME }).waitFor()

    await page.waitForFunction(
      (selector) =>
        document.querySelectorAll(`${selector} [data-entry-key^="container:"]`).length === 1 &&
        document.querySelectorAll(`${selector} [data-entry-key^="item:"]`).length === 1,
      DESKTOP_SECTION,
    )
    steps.push('free-grid-drag-persisted')
  })
}
