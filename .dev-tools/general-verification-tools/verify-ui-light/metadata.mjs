// Runs via native CDP page driver. Dispatch paste on the isolated document, never change the user's OS clipboard.
export async function pasteURLs(page, { base }) {
  await page.locator('button[aria-label="网址"]').click()
  await page.waitForFunction(() => {
    const btn = document.querySelector('button[aria-label="网址"]')
    const main = document.querySelector('main')
    const addBtn = Array.from(document.querySelectorAll('button')).find(el => (el.textContent || '').trim() === '新增')
    return btn?.getAttribute('aria-pressed') === 'true'
      && main?.dataset.phase === 'ready'
      && Boolean(addBtn && !addBtn.disabled)
  })
  await page.evaluate(urls => {
    for (const text of urls) {
      const clipboardData = new DataTransfer()
      clipboardData.setData('text/plain', text)
      const event = new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData })
      document.body.dispatchEvent(event)
      if (!event.defaultPrevented) throw new Error('网址粘贴事件未处理')
    }
  }, ['/one', '/two', '/partial'].map(route => base + route))
  const tile = title => page.locator(`[aria-label="打开：${title}"]`).first()
  await tile('网页甲 & 收藏').locator('img').waitFor()
  await tile('网页乙').locator('img').waitFor()
  await tile('图标待补').waitFor()
  await page.getByRole('button', { name: '详情与重试', exact: true }).waitFor()
  if (await tile('图标待补').locator('img').count()) throw new Error('头像被误用作自动图标')
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: '补全网页信息', exact: true }).click()
  const title = dialog.getByLabel('更新名称：图标待补', { exact: true })
  const icon = dialog.getByLabel('更新图标：图标待补', { exact: true })
  await icon.waitFor()
  if (await title.isEnabled() || !await icon.isChecked()) throw new Error('批量选项未保护已获取的标题')
  await dialog.getByRole('button', { name: '确认获取', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await tile('图标待补').locator('img').waitFor()
  await page.locator('[data-toast="metadata"][data-kind="success"]').waitFor()
  await page.locator('[data-toast="metadata"]').waitFor({ state: 'detached', timeout: 5000 })
}

export async function customAndRefresh(page, { base }) {
  const dialog = page.getByRole('dialog')
  const button = name => page.getByRole('button', { name, exact: true })
  const tile = name => page.locator(`[aria-label="打开：${name}"]`).first()

  // 1. Entering a URL automatically discovers icons without clicking "获取网页图标".
  await button('新增').click()
  await dialog.getByLabel('名称', { exact: true }).fill('我的专属名称')
  await dialog.getByLabel('网址', { exact: true }).fill(base + '/form')
  const favicon = dialog.locator('[aria-label^="选择Favicon"]').first()
  const avatar = dialog.locator('[aria-label^="选择作者头像"]').first()
  await avatar.waitFor()
  if (await favicon.getAttribute('aria-pressed') !== 'true') throw new Error('第一候选应当为标签图标')
  await avatar.click()
  await dialog.locator('[aria-label^="选择作者头像"][aria-pressed="true"]').waitFor()
  await button('添加').click()
  await dialog.waitFor({ state: 'hidden' })
  const custom = tile('我的专属名称')
  await custom.locator('img').waitFor()
  const imagePath = locator => locator.locator('img').first().evaluate(img => new URL(img.src).pathname)
  const picked = await imagePath(custom)
  const automatic = await imagePath(tile('网页乙'))
  if (picked === automatic) throw new Error('头像选择被默认图标替换')
  await custom.click({ button: 'right' })
  await page.getByText('仅更新网页名称', { exact: true }).click()
  await dialog.getByLabel('更新名称：我的专属名称').waitFor()
  if (await dialog.getByLabel('更新图标：我的专属名称').isChecked()) throw new Error('仅更新名称勾选了图标')
  await button('确认获取').click()
  await dialog.waitFor({ state: 'hidden' })
  const refreshed = tile('表单原名')
  await refreshed.locator('img').waitFor()
  if (await imagePath(refreshed) !== picked) throw new Error('仅更新名称覆盖了手选头像')
  await refreshed.click({ button: 'right' })
  await page.getByText('仅更新网页图标', { exact: true }).click()
  await dialog.getByLabel('更新图标：表单原名').waitFor()
  if (await dialog.getByLabel('更新名称：表单原名').isChecked()) throw new Error('仅更新图标勾选了名称')
  await button('确认获取').click()
  await dialog.waitFor({ state: 'hidden' })
  await page.waitForFunction(expected => {
    const img = document.querySelector('[aria-label="打开：表单原名"] img')
    return img && new URL(img.src).pathname === expected && img.complete && img.naturalWidth > 0
  }, automatic)

  // 2. Saving while auto-discovery is still loading is never blocked; default icon loads asynchronously.
  await button('新增').click()
  await dialog.getByLabel('名称', { exact: true }).fill('极速直存站')
  await dialog.getByLabel('网址', { exact: true }).fill(base + '/wait/4')
  await dialog.locator('[data-web-icon-status="loading"]').waitFor()
  if (!await dialog.getByRole('button', { name: '添加', exact: true }).isEnabled()) {
    throw new Error('自动解析图标期间添加按钮被不合理禁用')
  }
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  const fastSaved = tile('极速直存站')
  await fastSaved.waitFor()
  const release = await page.request.get(base + '/release/4')
  if (!release.ok()) throw new Error('测试站点释放 wait/4 失败')
  await fastSaved.locator('img').waitFor()
  await page.locator('[data-toast="metadata"]').waitFor({ state: 'detached', timeout: 5000 })

  // 3. A site with no loadable icon finishes quietly without error alerts and still saves cleanly.
  await button('新增').click()
  await dialog.getByLabel('名称', { exact: true }).fill('无图标站点')
  await dialog.getByLabel('网址', { exact: true }).fill(base + '/no-icon')
  await dialog.locator('[data-web-icon-status="empty"]').waitFor()
  if (await page.locator('[data-toast][data-kind="error"], .MuiAlert-standardError, .MuiAlert-filledError').count()) {
    throw new Error('无图标站点自动解析不应弹出错误提示')
  }
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await tile('无图标站点').waitFor()
  await page.locator('[data-toast="metadata"]').waitFor({ state: 'detached', timeout: 12000 })
}
