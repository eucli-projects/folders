// The local website releases responses on demand, so even a fast machine must
// display every intermediate state. Never write to the OS clipboard.
export async function verifyToastGeometry(page, { base }) {
  const bubble = page.locator('[data-toast="metadata"]')
  await page.locator('[data-toast]').waitFor({ state: 'detached' })
  const geometry = () => page.evaluate(() => {
    const rect = selector => {
      const { x, y, width, height } = document.querySelector(selector).getBoundingClientRect()
      return [x, y, width, height]
    }
    return { grid: rect('[aria-label="网址收藏图标布局"]'), tile: rect('[aria-label="打开：网页甲 & 收藏"]') }
  })
  const reference = page.locator('[aria-label="打开：网页甲 & 收藏"]').first()
  await reference.focus()
  const before = await geometry()
  const assertStationary = async label => {
    const after = await geometry()
    if (JSON.stringify(after) !== JSON.stringify(before)) {
      throw new Error(`${label} 引起布局位移：${JSON.stringify({before, after})}`)
    }
  }
  await page.evaluate(base => {
    window.__toastFocus = document.activeElement
    for (let i = 1; i <= 3; i++) {
      const data = new DataTransfer()
      data.setData('text/plain', `${base}/wait/${i}`)
      document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
    }
  }, base)
  await bubble.getByText('0 / 3', { exact: true }).waitFor()
  await bubble.getByRole('progressbar').waitFor()
  await page.waitForFunction(() => {
    const toast = document.querySelector('[data-toast="metadata"]')
    return toast && getComputedStyle(toast).opacity === '1'
  })
  await bubble.evaluate(el => {
    window.__progressBubble = el
    const box = el.getBoundingClientRect()
    if (Math.abs(box.x + box.width / 2 - innerWidth / 2) > 1 || innerHeight - box.bottom < 40 || innerHeight - box.bottom > 75) {
      throw new Error(`Toast 未水平居中或底距不符：${JSON.stringify(box)}`)
    }
    if (document.activeElement !== window.__toastFocus) throw new Error('进度出现时原图标丢失焦点')
    if (el.closest('main')) throw new Error('Toast 进入了页面布局')
    if (getComputedStyle(el).pointerEvents !== 'none') throw new Error('Toast 阻断鼠标')
  })
  await assertStationary('进度出现')
  for (let i = 1; i <= 3; i++) {
    const result = await page.request.get(`${base}/release/${i}`)
    if (!result.ok()) throw new Error('测试站点释放请求失败')
    await bubble.getByText(i === 3 ? '已收藏 3 个网址' : `${i} / 3`, { exact: true }).waitFor()
    if (await page.locator('[data-toast]').count() !== 1 || !await bubble.evaluate(el => el === window.__progressBubble)) {
      throw new Error('进度更新时创建了多条提示或重新挂载 Toast')
    }
    await assertStationary(`进度 ${i}`)
  }
  await bubble.waitFor({ state: 'detached', timeout: 5000 })
  await assertStationary('成功消息消失')
  if (!await reference.evaluate(el => document.activeElement === el)) throw new Error('提示消失时原图标丢失焦点')
  await page.evaluate(() => { delete window.__progressBubble; delete window.__toastFocus })
}
