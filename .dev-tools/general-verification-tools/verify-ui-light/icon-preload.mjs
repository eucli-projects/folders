// End-to-end verification of binary icon bundle preloading and zero-network instant group switching.
// Each browser step is self-contained: playwright-cli evaluates only scenario.toString().

async function seedUniqueIconInDefaultGroupStep(page, { base, itemName }) {
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')

  await page.locator('button[aria-label="网址"]').click()
  await page.waitForFunction(() => {
    const btn = document.querySelector('button[aria-label="网址"]')
    const main = document.querySelector('main')
    const addBtn = Array.from(document.querySelectorAll('button')).find(el => (el.textContent || '').trim() === '新增')
    return btn?.getAttribute('aria-pressed') === 'true' && main?.dataset.phase === 'ready' && Boolean(addBtn && !addBtn.disabled)
  })

  const groupSelect = page.locator('[role="combobox"][aria-labelledby="folders-group-filter-label"]')
  await groupSelect.click()
  await page.locator('li[role="option"]', { hasText: '默认' }).first().click()
  await page.locator('[role="listbox"]').waitFor({ state: 'hidden' })
  await page.waitForFunction(() => (document.querySelector('[role="combobox"][aria-labelledby="folders-group-filter-label"]')?.textContent || '').includes('默认'))

  await button('新增').click()
  await dialog.waitFor()
  await dialog.getByLabel('名称', { exact: true }).fill(itemName)
  await dialog.getByLabel('网址', { exact: true }).fill(`${base}/form`)
  await button('获取网页图标').click()
  const avatar = dialog.locator('[aria-label^="选择作者头像"]').first()
  await avatar.waitFor()
  await avatar.click()
  await dialog.locator('[aria-label^="选择作者头像"][aria-pressed="true"]').waitFor()
  await button('添加').click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${itemName}"] img`).first().waitFor()

  // Switch back to 烟测分组-01 so the cold reload starts on a different group that does not contain avatar.svg.
  await groupSelect.click()
  await page.locator('li[role="option"]', { hasText: '烟测分组-01' }).first().click()
  await page.locator('[role="listbox"]').waitFor({ state: 'hidden' })
  await page.waitForFunction(() => (document.querySelector('[role="combobox"][aria-labelledby="folders-group-filter-label"]')?.textContent || '').includes('烟测分组-01'))
}

async function verifyPreloadedGroupSwitchStep(page, { itemName }) {
  const desktopSection = '[aria-label="网址收藏图标布局"]'

  // Wait for active group icons to paint from blob URLs and background bundle preload for 默认 group to finish.
  await page.waitForFunction(selector => {
    const imgs = Array.from(document.querySelectorAll(`${selector} img`))
    if (!imgs.length) return false
    const allReady = imgs.every(img => img.src.startsWith('blob:') && img.complete && img.naturalWidth > 0 && img.decoding === 'sync')
    const bundleCalls = performance.getEntriesByType('resource').filter(entry => entry.name.includes('/assets/bundle')).length
    return allReady && bundleCalls >= 2
  }, desktopSection)

  const beforeSwitch = await page.evaluate(() => {
    const entries = performance.getEntriesByType('resource')
    return {
      assetRequests: entries.filter(entry => entry.name.includes('/assets/')).length,
      singleIconRequests: entries.filter(entry => entry.name.includes('/assets/icons/')).length,
      bundleRequests: entries.filter(entry => entry.name.includes('/assets/bundle')).length,
    }
  })
  if (beforeSwitch.bundleRequests < 2) {
    throw new Error(`期望启动后分批打包预加载当前组与后台组图标，实际 bundle 请求数：${beforeSwitch.bundleRequests}`)
  }
  if (beforeSwitch.singleIconRequests !== 0) {
    throw new Error(`图标应走批量二进制打包而不是逐张单图请求，实际单图请求数：${beforeSwitch.singleIconRequests}`)
  }

  // Switch to 默认 group and confirm the unique avatar icon is immediately ready from blob cache with 0 new network requests.
  const groupSelect = page.locator('[role="combobox"][aria-labelledby="folders-group-filter-label"]')
  await groupSelect.click()
  await page.locator('li[role="option"]', { hasText: '默认' }).first().click()
  await page.locator('[role="listbox"]').waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${itemName}"] img`).first().waitFor()

  const afterToDefault = await page.evaluate(name => {
    const img = document.querySelector(`[aria-label="打开：${name}"] img`)
    const assetRequests = performance.getEntriesByType('resource').filter(entry => entry.name.includes('/assets/')).length
    return {
      hasImg: Boolean(img),
      isBlob: Boolean(img?.src?.startsWith('blob:')),
      complete: Boolean(img?.complete),
      naturalWidth: img?.naturalWidth || 0,
      decoding: img?.decoding || '',
      assetRequests,
    }
  }, itemName)

  if (!afterToDefault.hasImg || !afterToDefault.isBlob || !afterToDefault.complete || afterToDefault.naturalWidth <= 0) {
    throw new Error(`切到未访问分组后图标未能直接就绪：${JSON.stringify(afterToDefault)}`)
  }
  if (afterToDefault.decoding !== 'sync') {
    throw new Error(`图标 img.decoding 应为 sync，实际：${afterToDefault.decoding}`)
  }
  if (afterToDefault.assetRequests !== beforeSwitch.assetRequests) {
    throw new Error(`切换分组触发了额外资产网络请求：切换前 ${beforeSwitch.assetRequests}，切换后 ${afterToDefault.assetRequests}`)
  }

  // Switch back to 烟测分组-01 and confirm icons remain hot in memory with 0 new network requests.
  await groupSelect.click()
  await page.locator('li[role="option"]', { hasText: '烟测分组-01' }).first().click()
  await page.locator('[role="listbox"]').waitFor({ state: 'hidden' })
  await page.waitForFunction(selector => document.querySelectorAll(`${selector} img`).length > 0, desktopSection)

  const afterBack = await page.evaluate(selector => {
    const imgs = Array.from(document.querySelectorAll(`${selector} img`))
    const assetRequests = performance.getEntriesByType('resource').filter(entry => entry.name.includes('/assets/')).length
    return {
      count: imgs.length,
      allBlobReady: imgs.every(img => img.src.startsWith('blob:') && img.complete && img.naturalWidth > 0 && img.decoding === 'sync'),
      assetRequests,
    }
  }, desktopSection)

  if (afterBack.count === 0 || !afterBack.allBlobReady) {
    throw new Error(`切回原分组后图标未能保持秒显：${JSON.stringify(afterBack)}`)
  }
  if (afterBack.assetRequests !== beforeSwitch.assetRequests) {
    throw new Error(`切回原分组触发了额外资产网络请求：切换前 ${beforeSwitch.assetRequests}，切换后 ${afterBack.assetRequests}`)
  }
}

export async function verifyIconPreloadOnGroupSwitch({ driver, reload, steps, website }) {
  const itemName = '预加载图标样本'
  driver.step(seedUniqueIconInDefaultGroupStep, { base: website, itemName })
  await reload()
  driver.step(verifyPreloadedGroupSwitchStep, { itemName })
  steps.push('icon-preload-zero-network-group-switch')
}
