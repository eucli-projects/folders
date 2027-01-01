// End-to-end verification of:
// 1. Active category memory across reloads for all 4 categories (all / folder / url / file),
//    including rapid consecutive category switching without race poisoning.
// 2. Complete isomorphism of "全部" category:
//    - Right-click desktop blank -> "新建" enabled -> create folder item directly with type selector.
//    - Top-bar "新增" -> switch target type to "网址" -> create URL item directly.
//    - In-place clipboard paste of URL in "全部" stays in "全部" and auto-fetches metadata.
//    - Right-click container blank -> "新建" enabled -> create file item directly inside container.
//    - Right-click edit of desktop & container items in "全部" with group selector present.
//    - Auxiliary "选择图标" imports independent copies; editing/deleting in "全部" ("删除" / "确认删除")
//      never mutates or deletes the original item in the source category.
// Each browser step runs through the native CDP page driver.

import { sleep } from '../../common/node-cdp/index.mjs'

async function selectCategoryStep(page, { label }) {
  await page.locator(`button[aria-label="${label}"]`).click()
  await page.waitForFunction(
    expected => {
      const btn = document.querySelector(`button[aria-label="${expected}"]`)
      const main = document.querySelector('main')
      const addBtn = Array.from(document.querySelectorAll('button')).find(el => (el.textContent || '').trim() === '新增')
      const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
      if (alert) throw new Error(`切换分类出现错误提示：${(alert.textContent || '').trim()}`)
      return btn?.getAttribute('aria-pressed') === 'true'
        && main?.dataset.phase === 'ready'
        && Boolean(addBtn && !addBtn.disabled)
    },
    label,
  )
}

async function assertCategoryRememberedStep(page, { label }) {
  await page.waitForFunction(
    expected => {
      const btn = document.querySelector(`button[aria-label="${expected}"]`)
      const main = document.querySelector('main')
      const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
      if (alert) throw new Error(`重载后分类恢复出现错误提示：${(alert.textContent || '').trim()}`)
      return btn?.getAttribute('aria-pressed') === 'true' && main?.dataset.phase === 'ready'
    },
    label,
  )
}

async function rapidSwitchToCategoryStep(page, { sequence }) {
  for (const label of sequence) {
    await page.locator(`button[aria-label="${label}"]`).click()
  }
  const finalLabel = sequence[sequence.length - 1]
  await page.waitForFunction(
    expected => {
      const btn = document.querySelector(`button[aria-label="${expected}"]`)
      const main = document.querySelector('main')
      const addBtn = Array.from(document.querySelectorAll('button')).find(el => (el.textContent || '').trim() === '新增')
      const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
      if (alert) throw new Error(`快速切分类出现错误提示：${(alert.textContent || '').trim()}`)
      return btn?.getAttribute('aria-pressed') === 'true'
        && main?.dataset.phase === 'ready'
        && Boolean(addBtn && !addBtn.disabled)
    },
    finalLabel,
  )
}

async function verifyAllIsomorphismStep(page, params) {
  const {
    website,
    rightClickDirName,
    rightClickDirPath,
    topBarUrlName,
    desktopEditedName,
    containerName,
    containerFileName,
    containerFilePath,
    containerEditedName,
    independentSrcName,
    independentSrcPath,
    independentAllRenamed,
  } = params

  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const waitCategory = async expected => {
    await page.waitForFunction(
      label => {
        const btn = document.querySelector(`button[aria-label="${label}"]`)
        const main = document.querySelector('main')
        const addBtn = Array.from(document.querySelectorAll('button')).find(el => (el.textContent || '').trim() === '新增')
        const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
        if (alert) throw new Error(`分类操作出现错误提示：${(alert.textContent || '').trim()}`)
        return btn?.getAttribute('aria-pressed') === 'true'
          && main?.dataset.phase === 'ready'
          && Boolean(addBtn && !addBtn.disabled)
      },
      expected,
    )
  }

  // Switch to "全部".
  await page.locator('button[aria-label="全部"]').click()
  await waitCategory('全部')

  // a. Right-click desktop blank in "全部" -> "新建" enabled -> create folder item directly.
  await page.evaluate(() => {
    const section = document.querySelector('section[aria-label="全部收藏图标布局"]')
    const surface = section?.firstElementChild || section || document.querySelector('main')
    if (!surface) throw new Error('未找到「全部」桌面空白画布')
    const rect = surface.getBoundingClientRect()
    const event = new MouseEvent('contextmenu', {
      bubbles: true,
      cancelable: true,
      button: 2,
      clientX: Math.max(rect.left + 20, rect.right - 32),
      clientY: Math.max(rect.top + 20, rect.bottom - 32),
    })
    surface.dispatchEvent(event)
  })
  const desktopNewMenuItem = page.getByRole('menuitem', { name: '新建', exact: true })
  await desktopNewMenuItem.waitFor()
  if (!(await desktopNewMenuItem.isEnabled())) {
    throw new Error('「全部」桌面空白右键菜单的「新建」被禁用')
  }
  await desktopNewMenuItem.click()
  await dialog.waitFor()
  await dialog.locator('[aria-label="收藏类型"]').waitFor()
  // 默认首位应为「网址」并默认选中
  await dialog.locator('[aria-label="收藏类型"] button[aria-label="网址"][aria-pressed="true"]').waitFor()
  const initialKindOrder = await page.evaluate(() =>
    Array.from(document.querySelectorAll('[aria-label="收藏类型"] button[data-target-kind-id]'))
      .map(el => el.getAttribute('data-target-kind-id')),
  )
  if (initialKindOrder.join(',') !== 'url,folder,file') {
    throw new Error(`「全部」默认收藏类型顺序应为 url,folder,file，实际 ${initialKindOrder.join(',')}`)
  }
  await dialog.locator('[aria-label="收藏类型"] button[aria-label="文件夹"]').click()
  await dialog.getByLabel('名称').fill(rightClickDirName)
  await dialog.getByLabel('路径').fill(rightClickDirPath)
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${rightClickDirName}"]`).first().waitFor()

  // b. Top-bar "新增" in "全部" -> 默认即为「网址」，同时验证拖拽重排收藏类型顺序并持久化。
  await button('新增').click()
  await dialog.waitFor()
  await dialog.locator('[aria-label="收藏类型"] button[aria-label="网址"][aria-pressed="true"]').waitFor()
  const pillCenters = await page.evaluate(() => {
    const read = (id) => {
      const rect = document.querySelector(`[aria-label="收藏类型"] button[data-target-kind-id="${id}"]`)?.getBoundingClientRect()
      return rect ? { x: Math.round(rect.left + rect.width / 2), y: Math.round(rect.top + rect.height / 2) } : null
    }
    return { url: read('url'), folder: read('folder') }
  })
  if (!pillCenters.url || !pillCenters.folder) {
    throw new Error('缺少收藏类型胶囊按钮坐标')
  }
  await page.mouse.move(pillCenters.folder.x, pillCenters.folder.y, { buttons: 0 })
  await page.mouse.down(pillCenters.folder.x, pillCenters.folder.y)
  for (let step = 1; step <= 8; step += 1) {
    const x = Math.round(pillCenters.folder.x + (pillCenters.url.x - pillCenters.folder.x) * (step / 8))
    await page.mouse.move(x, pillCenters.folder.y, { buttons: 1 })
    await sleep(16)
  }
  await page.mouse.up(pillCenters.url.x, pillCenters.folder.y)
  await page.waitForFunction(() => {
    const ids = Array.from(document.querySelectorAll('[aria-label="收藏类型"] button[data-target-kind-id]'))
      .map(el => el.getAttribute('data-target-kind-id'))
    return ids.join(',') === 'folder,url,file'
  })
  await dialog.locator('[aria-label="收藏类型"] button[aria-label="文件夹"][aria-pressed="true"]').waitFor()
  // 拖回「网址」到首位，恢复默认首位以便继续新增网址
  const updatedCenters = await page.evaluate(() => {
    const read = (id) => {
      const rect = document.querySelector(`[aria-label="收藏类型"] button[data-target-kind-id="${id}"]`)?.getBoundingClientRect()
      return rect ? { x: Math.round(rect.left + rect.width / 2), y: Math.round(rect.top + rect.height / 2) } : null
    }
    return { url: read('url'), folder: read('folder') }
  })
  await page.mouse.move(updatedCenters.url.x, updatedCenters.url.y, { buttons: 0 })
  await page.mouse.down(updatedCenters.url.x, updatedCenters.url.y)
  for (let step = 1; step <= 8; step += 1) {
    const x = Math.round(updatedCenters.url.x + (updatedCenters.folder.x - updatedCenters.url.x) * (step / 8))
    await page.mouse.move(x, updatedCenters.url.y, { buttons: 1 })
    await sleep(16)
  }
  await page.mouse.up(updatedCenters.folder.x, updatedCenters.url.y)
  await page.waitForFunction(() => {
    const ids = Array.from(document.querySelectorAll('[aria-label="收藏类型"] button[data-target-kind-id]'))
      .map(el => el.getAttribute('data-target-kind-id'))
    return ids.join(',') === 'url,folder,file'
  })
  await dialog.locator('[aria-label="收藏类型"] button[aria-label="网址"][aria-pressed="true"]').waitFor()
  await dialog.getByLabel('名称').fill(topBarUrlName)
  await dialog.locator('input[placeholder*="https://"]').fill(`${website}/one`)
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${topBarUrlName}"]`).first().waitFor()

  // c. In-place clipboard paste of URL while in "全部" -> stays in "全部" & auto-fetches metadata.
  await waitCategory('全部')
  await page.evaluate(url => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text/plain', url)
    const event = new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData })
    document.body.dispatchEvent(event)
    if (!event.defaultPrevented) throw new Error('「全部」中粘贴网址事件未被处理')
  }, `${website}/two`)
  await page.locator('button[aria-label="全部"][aria-pressed="true"]').waitFor()
  await page.locator('[aria-label="打开：网页乙"]').first().locator('img').waitFor()
  if (await page.locator('button[aria-label="全部"]').getAttribute('aria-pressed') !== 'true') {
    throw new Error('在「全部」中粘贴网址后意外跳转到了其他分类')
  }

  // d. Create container in "全部", open it, right-click container blank -> "新建" enabled -> add file item inside container.
  await button('收纳夹').click()
  await dialog.waitFor()
  await dialog.getByLabel('名称').fill(containerName)
  await dialog.getByRole('button', { name: '创建', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${containerName}"]`).first().waitFor()

  await page.locator(`[aria-label="打开：${containerName}"]`).first().click()
  const containerDialog = page.locator('[role="dialog"][aria-labelledby="container-overlay-title"]')
  await containerDialog.waitFor()
  await containerDialog.getByText('这个收纳夹还是空的', { exact: true }).click({ button: 'right' })
  const containerNewMenuItem = page.getByRole('menuitem', { name: '新建', exact: true })
  await containerNewMenuItem.waitFor()
  if (!(await containerNewMenuItem.isEnabled())) {
    throw new Error('「全部」收纳夹空白右键菜单的「新建」被禁用')
  }
  await containerNewMenuItem.click()

  const addInBoxDialog = page.getByRole('dialog').filter({ hasText: '保存常用' })
  await addInBoxDialog.waitFor()
  await addInBoxDialog.locator('[aria-label="收藏类型"] button[aria-label="文件"]').click()
  await addInBoxDialog.getByLabel('名称').fill(containerFileName)
  await addInBoxDialog.getByLabel('路径').fill(containerFilePath)
  await addInBoxDialog.getByRole('button', { name: '添加', exact: true }).click()
  await addInBoxDialog.waitFor({ state: 'hidden' })
  const inBoxFileTile = containerDialog.locator(`[aria-label="打开：${containerFileName}"]`).first()
  await inBoxFileTile.waitFor()

  // e. Edit container item & desktop item in "全部" — verify group selector (#folder-dialog-group-label) IS present.
  await inBoxFileTile.click({ button: 'right' })
  const editInBoxMenuItem = page.getByRole('menuitem', { name: '编辑', exact: true })
  await editInBoxMenuItem.waitFor()
  await editInBoxMenuItem.click()
  const editInBoxDialog = page.getByRole('dialog').filter({ hasText: '编辑文件' })
  await editInBoxDialog.waitFor()
  if ((await editInBoxDialog.locator('#folder-dialog-group-label').count()) !== 1) {
    throw new Error('「全部」夹内编辑弹窗缺少所属分类页选择器')
  }
  await editInBoxDialog.getByLabel('名称').fill(containerEditedName)
  await editInBoxDialog.getByRole('button', { name: '保存', exact: true }).click()
  await editInBoxDialog.waitFor({ state: 'hidden' })
  await containerDialog.locator(`[aria-label="打开：${containerEditedName}"]`).first().waitFor()
  await page.keyboard.press('Escape')
  await containerDialog.waitFor({ state: 'hidden' })

  const desktopTile = page.locator(`[aria-label="打开：${rightClickDirName}"]`).first()
  await desktopTile.click({ button: 'right' })
  const editDesktopMenuItem = page.getByRole('menuitem', { name: '编辑', exact: true })
  await editDesktopMenuItem.waitFor()
  await editDesktopMenuItem.click()
  await dialog.waitFor()
  if ((await dialog.locator('#folder-dialog-group-label').count()) !== 1) {
    throw new Error('「全部」桌面编辑弹窗缺少所属分类页选择器')
  }
  await dialog.getByLabel('名称').fill(desktopEditedName)
  await dialog.locator('button[aria-label^="使用颜色 "]').first().click()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${desktopEditedName}"]`).first().waitFor()

  // f. Import from "文件夹" via "选择图标" -> edit & delete in "全部" -> verify original in "文件夹" is completely untouched.
  await page.locator('button[aria-label="文件夹"]').click()
  await waitCategory('文件夹')
  await button('新增').click()
  await dialog.waitFor()
  await dialog.getByLabel('名称').fill(independentSrcName)
  await dialog.getByLabel('路径').fill(independentSrcPath)
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${independentSrcName}"]`).first().waitFor()

  await page.locator('button[aria-label="全部"]').click()
  await waitCategory('全部')
  await button('选择图标').click()
  await dialog.waitFor()
  const checkbox = dialog.getByLabel(`选择${independentSrcName}`, { exact: true })
  await checkbox.waitFor()
  await checkbox.check()
  await dialog.getByRole('button', { name: '导入到当前分组', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  const importedTile = page.locator(`[aria-label="打开：${independentSrcName}"]`).first()
  await importedTile.waitFor()

  await importedTile.click({ button: 'right' })
  await page.getByRole('menuitem', { name: '编辑', exact: true }).click()
  await dialog.waitFor()
  await dialog.getByLabel('名称').fill(independentAllRenamed)
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  const renamedImportedTile = page.locator(`[aria-label="打开：${independentAllRenamed}"]`).first()
  await renamedImportedTile.waitFor()

  await renamedImportedTile.click({ button: 'right' })
  const deleteMenuItem = page.getByRole('menuitem', { name: '删除', exact: true })
  await deleteMenuItem.waitFor()
  if ((await page.getByRole('menuitem', { name: '从全部移除', exact: true }).count()) > 0) {
    throw new Error('「全部」右键菜单仍残留旧版「从全部移除」文案')
  }
  await deleteMenuItem.click()
  await dialog.waitFor()
  await dialog.getByRole('button', { name: '确认删除', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await renamedImportedTile.waitFor({ state: 'hidden' })

  // Verify source item in "文件夹" kept its original name and was never modified or deleted.
  await page.locator('button[aria-label="文件夹"]').click()
  await waitCategory('文件夹')
  await page.locator(`[aria-label="打开：${independentSrcName}"]`).first().waitFor()

  // Switch back to "全部" for reload persistence check.
  await page.locator('button[aria-label="全部"]').click()
  await waitCategory('全部')
}

async function verifyAllRestoredAfterReloadStep(page, { desktopEditedName, containerName, containerEditedName }) {
  await page.waitForFunction(() => {
    const btn = document.querySelector('button[aria-label="全部"]')
    const main = document.querySelector('main')
    return btn?.getAttribute('aria-pressed') === 'true' && main?.dataset.phase === 'ready'
  })
  await page.locator(`[aria-label="打开：${desktopEditedName}"]`).first().waitFor()
  await page.locator(`[aria-label="打开：${containerName}"]`).first().click()
  const containerDialog = page.locator('[role="dialog"][aria-labelledby="container-overlay-title"]')
  await containerDialog.waitFor()
  await containerDialog.locator(`[aria-label="打开：${containerEditedName}"]`).first().waitFor()
  await page.keyboard.press('Escape')
  await containerDialog.waitFor({ state: 'hidden' })
}

export async function verifyCategoryMemoryAndAllEdit({ driver, reload, steps, website }) {
  // 1. Rapid switch across all 4 categories ending on "全部" -> reload -> must stay on "全部".
  await driver.step(rapidSwitchToCategoryStep, { sequence: ['网址', '文件夹', '文件', '全部'] })
  await reload()
  await driver.step(assertCategoryRememberedStep, { label: '全部' })

  // 2. Verify each remaining category persists across reload.
  for (const label of ['文件夹', '文件', '网址']) {
    await driver.step(selectCategoryStep, { label })
    await reload()
    await driver.step(assertCategoryRememberedStep, { label })
  }
  steps.push('category-memory-all-four-persisted')

  // 3. Verify complete isomorphism in "全部": direct create (desktop & container blank, top-bar, paste),
  //    edit with group selector, auxiliary import independence, and reload persistence.
  const params = {
    website,
    rightClickDirName: '全部右键目录',
    rightClickDirPath: 'E:\\FoldersVerify\\AllRightClickDir',
    topBarUrlName: '全部顶部网址',
    desktopEditedName: '全部桌面已编辑',
    containerName: '全部编辑测试夹',
    containerFileName: '全部夹内文件',
    containerFilePath: 'E:\\FoldersVerify\\AllInBoxFile.txt',
    containerEditedName: '全部夹内文件已改',
    independentSrcName: '独立原目录',
    independentSrcPath: 'E:\\FoldersVerify\\IndependentSrc',
    independentAllRenamed: '全部独立改名',
  }
  await driver.step(verifyAllIsomorphismStep, params)
  await reload()
  await driver.step(verifyAllRestoredAfterReloadStep, params)
  steps.push('all-category-isomorphism-verified')
}
