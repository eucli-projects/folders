import { spawnSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import path from 'node:path'

// Each browser step runs through the native CDP page driver.
async function selectGroupOption(page, select, targetName) {
  await select.click()
  const option = page.getByRole('option', { name: targetName, exact: true })
  await option.waitFor()
  await option.click()
  try {
    await select.filter({ hasText: targetName }).waitFor()
  } catch (error) {
    const diag = await page.evaluate(() => {
      const combo = document.querySelector('[role="combobox"][aria-labelledby="folders-group-filter-label"]')
      const options = Array.from(document.querySelectorAll('[role="listbox"] [role="option"]')).map((el) =>
        (el.textContent || '').trim(),
      )
      return {
        comboboxText: combo ? (combo.textContent || '').trim() : null,
        openOptions: options,
      }
    })
    throw new Error(`${error.message}；诊断=${JSON.stringify(diag)}`)
  }
}

async function enableAndCreateGroup(page, { port, fixture, group }) {
  const button = name => page.getByRole('button', { name, exact: true })
  const dialog = page.getByRole('dialog')
  await button('设置').click()
  const access = dialog.getByLabel('启用外部控制')
  await access.waitFor()
  if (await access.isChecked()) throw new Error('空租约默认启用了外部访问')
  await access.check()
  await dialog.getByLabel('监听端口').fill(port)
  const key = dialog.getByLabel('访问 Key', { exact: true })
  const save = button('保存外部控制设置')
  if (await save.isEnabled()) throw new Error('空 Key 不应允许保存')
  await button('生成 Key').click()
  const toast = page.locator('[data-toast="settings"]')
  await toast.getByText('新 Key 保存后生效', { exact: false }).waitFor()
  const aboveDialog = await toast.evaluate(el => {
    const modal = document.querySelector('[role="dialog"]').closest('.MuiModal-root')
    return !el.closest('main') && Number(getComputedStyle(el.parentElement).zIndex) > Number(getComputedStyle(modal).zIndex)
  })
  if (!aboveDialog) throw new Error('设置提示未浮在弹窗上方')
  if (await key.getAttribute('type') !== 'password' || !(await key.evaluate(input => input.value.length >= 16))) {
    throw new Error('新 Key 未正确生成或未保持隐藏')
  }
  // Never export the generated value, even to a test report. Only the lease-local fixture is used.
  await key.fill(fixture)
  await save.click()
  await dialog.getByText(`运行中 · 127.0.0.1:${port}`, { exact: true }).waitFor()
  await button('完成').click()
  await dialog.waitFor({ state: 'hidden' })
  await page.locator('button[aria-label="全部"]').click()
  const select = page.getByRole('combobox', { name: '分组', exact: true })
  await select.filter({ hasText: '全部' }).waitFor()
  await button('编辑分组').click()
  await dialog.getByRole('button', { name: '新建', exact: true }).click()
  await dialog.getByLabel('分组名称').fill(group)
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
  await selectGroupOption(page, select, group)
}

async function verifyLiveIconAndSelection(page, { group, name }) {
  const select = page.getByRole('combobox', { name: '分组', exact: true })
  const icon = page.locator(`[aria-label="打开：${name}"]`).first()
  await icon.waitFor()
  await selectGroupOption(page, select, '全部')
  await icon.waitFor({ state: 'hidden' })
  await page.getByRole('button', { name: '选择图标', exact: true }).click()
  const check = page.getByLabel(`选择${name}`, { exact: true })
  await check.waitFor()
  if (await check.isChecked()) throw new Error('其他组的导入状态泄漏到当前组')
  await check.check()
  await page.getByRole('button', { name: '导入到当前分组', exact: true }).click()
  await page.getByRole('dialog').waitFor({ state: 'hidden' })
  await icon.waitFor()
  await selectGroupOption(page, select, group)
  await icon.waitFor()
}

async function verifyRestoredAndDisable(page, { group, name, containerName, port }) {
  await page.locator('button[aria-label="全部"][aria-pressed="true"]').waitFor()
  await page.getByRole('combobox', { name: '分组', exact: true }).filter({ hasText: group }).waitFor()
  await page.locator(`[aria-label="打开：${name}"]`).first().waitFor()
  await page.getByText(containerName, { exact: true }).first().waitFor()
  if (!(await page.getByRole('button', { name: '收纳夹', exact: true }).isEnabled())) {
    throw new Error('全部视图顶部收纳夹按钮未启用')
  }
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByText(`运行中 · 127.0.0.1:${port}`, { exact: true }).waitFor()
  await dialog.getByLabel('启用外部控制').uncheck()
  await dialog.getByRole('button', { name: '保存外部控制设置', exact: true }).click()
  await page.locator('[data-toast="settings"]').getByText('外部控制已关闭。', { exact: true }).waitFor()
  await dialog.getByRole('button', { name: '完成', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })
}

function sessionCLI(repo, tempDir, port, fixture, cliEnv) {
  const exe = path.join(tempDir, process.platform === 'win32' ? 'folders-cli.exe' : 'folders-cli')
  const buildOpts = { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 60_000 }
  const build = spawnSync('go', ['-C', 'cli', 'build', '-o', exe, './cmd/folders-cli'], buildOpts)
  if (build.status !== 0) throw new Error(`CLI 编译失败：${build.error ?? build.stderr}`)
  return (args, code = 0) => {
    const result = spawnSync(
      exe,
      ['--json', '--config', path.join(tempDir, 'test-connection.json'), '--key-file', '-', '--port', String(port), ...args],
      { ...buildOpts, env: cliEnv ?? process.env, input: fixture },
    )
    if (result.status !== code) throw new Error(`CLI ${args[0]} ${args[1] ?? ''} 退出码 ${result.status}，预期 ${code}`)
    const reply = JSON.parse(code ? result.stderr : result.stdout)
    if (reply.ok !== (code === 0)) throw new Error(`CLI 回执与退出码 ${code} 不符`)
    return reply
  }
}

export async function verifyExternalGroups({ driver, repo, tempDir, port, website, steps, reload, cliEnv }) {
  const fixture = randomUUID()
  const group = '混合收藏-联调'
  const name = '联调网址-01'
  const cli = sessionCLI(repo, tempDir, port, fixture, cliEnv)
  await driver.step(enableAndCreateGroup, { port: String(port), fixture, group })
  cli(['health'])
  steps.push('external-settings-enabled', 'all-group-created')
  const groups = cli(['group', 'list', '--category', 'all']).data
  const created = groups.find(g => g.name === group)
  if (!created) throw new Error('CLI 未读到界面创建的全部分组')
  const item = cli(['item', 'add', '--category', 'url', '--group', 'default', '--name', name, '--url', website + '/cli'])
  cli(['item', 'import', '--source', 'url', '--id', item.id, '--category', 'all', '--group', created.id])
  await driver.step(verifyLiveIconAndSelection, { group, name })
  const importedCopies = cli(['item', 'list', '-c', 'all']).data.filter(x => x.name === name)
  if (importedCopies.length !== 2 || new Set(importedCopies.map(x => x.groupId)).size !== 2) throw new Error('按组导入图标覆盖了其他分组')
  const containerName = '联调夹-01'
  cli(['container', 'add', '-c', 'all', '-g', group, '-n', containerName])
  steps.push('cli-live-refresh', 'all-selection-isolated', 'all-container-created')
  await reload()
  await driver.step(verifyRestoredAndDisable, { group, name, containerName, port: String(port) })
  cli(['health'], 3)
  steps.push('all-group-restored', 'external-settings-disabled')
}
