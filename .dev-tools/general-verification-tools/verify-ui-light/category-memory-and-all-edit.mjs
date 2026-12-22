// End-to-end verification of:
// 1. Active category memory across reloads for all 4 categories (all / folder / url / file),
//    including rapid consecutive category switching without race poisoning.
// 2. Right-click editing of both desktop and container-member items in "全部" view,
//    verifying live sync to "全部" and the source category without corrupting placement.
// Each browser step runs through the native CDP page driver.

async function selectCategoryStep(page, { label }) {
  await page.locator(`button[aria-label="${label}"]`).click()
  await page.waitForFunction(
    expected => {
      const btn = document.querySelector(`button[aria-label="${expected}"]`)
      const main = document.querySelector('main')
      const addOrSelect = Array.from(document.querySelectorAll('button')).find(el => ['选择图标', '新增'].includes((el.textContent || '').trim()))
      const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
      if (alert) throw new Error(`切换分类出现错误提示：${(alert.textContent || '').trim()}`)
      return btn?.getAttribute('aria-pressed') === 'true'
        && main?.dataset.phase === 'ready'
        && Boolean(addOrSelect && !addOrSelect.disabled)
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
      const addOrSelect = Array.from(document.querySelectorAll('button')).find(el => ['选择图标', '新增'].includes((el.textContent || '').trim()))
      const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
      if (alert) throw new Error(`快速切分类出现错误提示：${(alert.textContent || '').trim()}`)
      return btn?.getAttribute('aria-pressed') === 'true'
        && main?.dataset.phase === 'ready'
        && Boolean(addOrSelect && !addOrSelect.disabled)
    },
    finalLabel,
  )
}

async function verifyAllViewEditStep(page, { initialName, desktopEditedName, containerEditedName, containerName, folderPath }) {
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  const waitCategory = async expected => {
    await page.waitForFunction(
      label => {
        const btn = document.querySelector(`button[aria-label="${label}"]`)
        const main = document.querySelector('main')
        const addOrSelect = Array.from(document.querySelectorAll('button')).find(el => ['选择图标', '新增'].includes((el.textContent || '').trim()))
        const alert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError')
        if (alert) throw new Error(`分类操作出现错误提示：${(alert.textContent || '').trim()}`)
        return btn?.getAttribute('aria-pressed') === 'true'
          && main?.dataset.phase === 'ready'
          && Boolean(addOrSelect && !addOrSelect.disabled)
      },
      expected,
    )
  }

  // 1. Add a folder item in "文件夹" category so we can test editing it from "全部".
  await page.locator('button[aria-label="文件夹"]').click()
  await waitCategory('文件夹')
  await button('新增').click()
  await dialog.waitFor()
  await dialog.getByLabel('名称').fill(initialName)
  await dialog.getByLabel('路径').fill(folderPath)
  await dialog.getByRole('button', { name: '添加', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${initialName}"]`).first().waitFor()

  // 2. Switch to "全部", select the item into current group via "选择图标".
  await page.locator('button[aria-label="全部"]').click()
  await waitCategory('全部')
  await button('选择图标').click()
  await dialog.waitFor()
  const checkbox = dialog.getByLabel(`选择${initialName}`, { exact: true })
  await checkbox.waitFor()
  await checkbox.check()
  await dialog.getByRole('button', { name: '保存选择', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  const desktopTile = page.locator(`[aria-label="打开：${initialName}"]`).first()
  await desktopTile.waitFor()

  // 3. Right-click desktop icon in "全部" -> click "编辑" -> edit name and pick a color icon.
  await desktopTile.click({ button: 'right' })
  const editMenuItem = page.getByRole('menuitem', { name: '编辑', exact: true })
  await editMenuItem.waitFor()
  await editMenuItem.click()
  await dialog.waitFor()
  await dialog.getByText('编辑文件夹', { exact: true }).waitFor()
  await dialog.getByText('同步更新原「文件夹」分类及「全部」中的引用', { exact: false }).waitFor()
  if (await dialog.locator('#folder-dialog-group-label').count()) {
    throw new Error('「全部」视图编辑弹窗不应展示具体分类的所属分类页选择器')
  }
  await dialog.getByLabel('名称').fill(desktopEditedName)
  await dialog.locator('button[aria-label^="使用颜色 "]').first().click()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  const editedDesktopTile = page.locator(`[aria-label="打开：${desktopEditedName}"]`).first()
  await editedDesktopTile.waitFor()

  // 4. Create a container in "全部", move the icon into it, open the container, and edit from inside.
  await button('收纳夹').click()
  await dialog.waitFor()
  await dialog.getByLabel('名称').fill(containerName)
  await dialog.getByRole('button', { name: '创建', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator(`[aria-label="打开：${containerName}"]`).first().waitFor()

  await editedDesktopTile.click({ button: 'right' })
  await page.locator('[aria-labelledby="context-container-label"]').click()
  await page.getByRole('option', { name: containerName, exact: true }).click()
  await page.locator('[role="menu"]').waitFor({ state: 'hidden' })

  await page.locator(`[aria-label="打开：${containerName}"]`).first().click()
  const containerDialog = page.locator('[role="dialog"][aria-labelledby="container-overlay-title"]')
  await containerDialog.waitFor()
  const inBoxTile = containerDialog.locator(`[aria-label="打开：${desktopEditedName}"]`).first()
  await inBoxTile.waitFor()

  await inBoxTile.click({ button: 'right' })
  const editInBoxMenuItem = page.getByRole('menuitem', { name: '编辑', exact: true })
  await editInBoxMenuItem.waitFor()
  await editInBoxMenuItem.click()

  const editDialog = page.getByRole('dialog').filter({ hasText: '编辑文件夹' })
  await editDialog.waitFor()
  await editDialog.getByLabel('名称').fill(containerEditedName)
  await editDialog.getByRole('button', { name: '保存', exact: true }).click()
  await editDialog.waitFor({ state: 'hidden' })

  // Container overlay stays open and immediately shows the updated item name.
  await containerDialog.locator(`[aria-label="打开：${containerEditedName}"]`).first().waitFor()
  await page.keyboard.press('Escape')
  await containerDialog.waitFor({ state: 'hidden' })

  // 5. Switch to source category "文件夹" and verify the edit synced back to source item.
  await page.locator('button[aria-label="文件夹"]').click()
  await waitCategory('文件夹')
  await page.locator(`[aria-label="打开：${containerEditedName}"]`).first().waitFor()

  // Switch back to "全部" for final reload persistence check.
  await page.locator('button[aria-label="全部"]').click()
  await waitCategory('全部')
}

async function verifyAllViewRestoredContainerItemStep(page, { containerName, containerEditedName }) {
  await page.waitForFunction(() => {
    const btn = document.querySelector('button[aria-label="全部"]')
    const main = document.querySelector('main')
    return btn?.getAttribute('aria-pressed') === 'true' && main?.dataset.phase === 'ready'
  })
  await page.locator(`[aria-label="打开：${containerName}"]`).first().click()
  const containerDialog = page.locator('[role="dialog"][aria-labelledby="container-overlay-title"]')
  await containerDialog.waitFor()
  await containerDialog.locator(`[aria-label="打开：${containerEditedName}"]`).first().waitFor()
  await page.keyboard.press('Escape')
  await containerDialog.waitFor({ state: 'hidden' })
}

export async function verifyCategoryMemoryAndAllEdit({ driver, reload, steps }) {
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

  // 3. Verify right-click edit in "全部" for desktop and container items + source sync + reload.
  const names = {
    initialName: '全部编辑原目录',
    desktopEditedName: '全部桌面已编辑',
    containerEditedName: '全部夹内已编辑',
    containerName: '全部编辑测试夹',
    folderPath: 'E:\\FoldersVerify\\AllEditDemo',
  }
  await driver.step(verifyAllViewEditStep, names)
  await reload()
  await driver.step(verifyAllViewRestoredContainerItemStep, names)
  steps.push('all-view-item-edit-desktop-and-container')
}
