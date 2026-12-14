// Regression check: GroupDialog with many groups must keep full row heights and scroll cleanly inside ScrollArea.
export async function verifyGroupDialogScroll(page) {
  await page.getByRole('button', { name: '编辑分组', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.waitFor()

  // Create enough groups to overflow the ScrollArea maxHeight cleanly.
  for (let index = 1; index <= 10; index += 1) {
    await dialog.getByRole('button', { name: '新建', exact: true }).click()
    await dialog.getByLabel('分组名称').fill(`滚动测试组-${String(index).padStart(2, '0')}`)
    await dialog.getByRole('button', { name: '保存', exact: true }).click()
    await dialog.waitFor({ state: 'hidden' })
    await page.getByRole('button', { name: '编辑分组', exact: true }).click()
    await dialog.waitFor()
  }

  const metrics = await page.evaluate(() => {
    const listRoot = document.querySelector('[aria-label="已有分组列表"]')
    if (!listRoot) return { error: '找不到已有分组列表容器' }
    const viewport = listRoot.firstElementChild
    const rows = Array.from(listRoot.querySelectorAll('[data-group-dialog-row]'))
    const heights = rows.map(row => Math.round(row.getBoundingClientRect().height))
    const minRowHeight = heights.length ? Math.min(...heights) : 0
    return {
      rowCount: rows.length,
      minRowHeight,
      maxRowHeight: heights.length ? Math.max(...heights) : 0,
      clientHeight: viewport ? viewport.clientHeight : 0,
      scrollHeight: viewport ? viewport.scrollHeight : 0,
    }
  })

  if (metrics.error) throw new Error(metrics.error)
  if (metrics.rowCount < 10) throw new Error(`已有分组数量不足：${JSON.stringify(metrics)}`)
  if (metrics.minRowHeight < 40) {
    throw new Error(`分组列表行被压扁（最小高度 ${metrics.minRowHeight}px < 40px）：${JSON.stringify(metrics)}`)
  }
  if (metrics.scrollHeight <= metrics.clientHeight + 20) {
    throw new Error(`分组列表未进入可滚动状态：${JSON.stringify(metrics)}`)
  }

  // Scroll to bottom and confirm last row can be clicked to select.
  await page.evaluate(() => {
    const viewport = document.querySelector('[aria-label="已有分组列表"]')?.firstElementChild
    if (viewport) viewport.scrollTop = viewport.scrollHeight
  })
  await dialog.getByRole('button', { name: /滚动测试组-10/ }).click()
  await page.waitForFunction(() => {
    const input = document.querySelector('.MuiDialog-root input.MuiInputBase-input')
    return input && input.value === '滚动测试组-10'
  })
  await page.screenshot({ path: 'group-dialog-scroll.png' })

  await page.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
}
