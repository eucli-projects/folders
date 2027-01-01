#!/usr/bin/env node
// verify-ui-light：folders 轻量快检档界面自动化验收原子（零外部依赖原生 CDP + 仓内自隔离会话）。
//
// 在临时隔离会话内编译（或复用）Go 侧车、拉起 dev-web-harness 与本机确定性测试站点，
// 用无头 Chromium/Edge 经原生 CDP 驱动真实页面，完成分类切换、分组创建持久化、外部控制与
// 真实 CLI 联动、网页元数据、悬浮提示、键盘导航、多分组弹窗滚动、四分类记忆、全部视图
// 编辑与批量图标预加载验收；结束后硬核验端口关闭、哨兵主目录全空与源码工作区零污染。
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'
import {
  addInitScript,
  attachPageTarget,
  captureScreenshot,
  collectDiagnostics,
  createSession,
  evaluate,
  launchHeadlessBrowser,
  navigate,
  reload,
  reserveLoopbackPorts,
  resolveBrowserExecutable,
  samePath,
  setViewport,
  waitForCondition,
  waitForPageTarget,
} from '../../common/node-cdp/index.mjs'
import { createCdpPage } from './cdp-page.mjs'
import { verifyCategoryMemoryAndAllEdit } from './category-memory-and-all-edit.mjs'
import { verifyExternalGroups } from './external-groups.mjs'
import { verifyFreeGridUnifiedDrag } from './free-grid-drag.mjs'
import { verifyGroupDialogScroll } from './group-scroll.mjs'
import { verifyIconPreloadOnGroupSwitch } from './icon-preload.mjs'
import { verifyKeyboardNavigation, verifyKeyboardOriginPersisted } from './keyboard-nav.mjs'
import { customAndRefresh, pasteURLs } from './metadata.mjs'
import { verifyToastGeometry } from './toast.mjs'

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url))
const REPO_ROOT = path.resolve(SCRIPT_DIR, '..', '..', '..')
const HARNESS_SCRIPT = path.join(REPO_ROOT, 'scripts', 'dev-web-harness.mjs')
const WEBSITE_SCRIPT = path.join(SCRIPT_DIR, 'website.mjs')
const IS_WINDOWS = process.platform === 'win32'

const DEV_ENDPOINT_ROUTE = '/__folders_dev_endpoint'
const SIDECAR_EXE_NAME = IS_WINDOWS ? 'folders-backend.exe' : 'folders-backend'
const REPORT_FILE = 'verify-ui-light.report.json'
const SCREENSHOT_FILE = 'ui-light-verified.png'
const GROUP_NAME = '烟测分组-01'
const VIEWPORT = { width: 1280, height: 800 }
const DEV_ENDPOINT_REQUEST_TIMEOUT_MS = 5_000
const WEBSITE_PROBE_TIMEOUT_MS = 3_000

const HELP_TEXT = `轻量快检档界面自动化验收（verify-ui-light）

用法：
  node .dev-tools/general-verification-tools/verify-ui-light/run.mjs [选项]

选项：
  --backend-exe <path>  复用指定 ${SIDECAR_EXE_NAME}；缺省在隔离临时目录现场编译
  -h, --help            显示本帮助
`

function log(message) {
  process.stdout.write(`[verify-ui-light] ${message}\n`)
}

function errorText(error) {
  return String(error?.message || error || '未知错误')
}

function parseArgs(argv) {
  const options = { backendExe: '', help: false }
  for (let index = 0; index < argv.length; index += 1) {
    const arg = argv[index]
    if (arg === '--backend-exe') {
      const value = argv[index + 1]
      if (!value || value.startsWith('-')) throw new Error('参数 --backend-exe 缺少取值')
      options.backendExe = value
      index += 1
      continue
    }
    if (arg === '-h' || arg === '--help') {
      options.help = true
      continue
    }
    throw new Error(`未知参数：${arg}；使用 --help 查看用法`)
  }
  return options
}

function buildBackend(tempDir) {
  const backendExe = path.join(tempDir, SIDECAR_EXE_NAME)
  log('编译最新 Go 侧车到临时目录')
  const result = spawnSync('go', ['-C', 'backend-go', 'build', '-o', backendExe, '.'], {
    cwd: REPO_ROOT,
    stdio: 'inherit',
    windowsHide: true,
  })
  if (result.error) throw new Error(`无法启动 go build：${result.error.message}`)
  if (result.status !== 0) throw new Error(`go build 失败（退出码 ${result.status}）`)
  if (!fs.existsSync(backendExe)) throw new Error(`go build 未产出侧车：${backendExe}`)
  return backendExe
}

const INIT_ERROR_CAPTURE_SCRIPT = `
window.__foldersVerify = { consoleErrors: [], pageErrors: [], rejections: [] }
window.addEventListener('error', (event) => {
  const message = event && event.message ? event.message : '页面错误'
  window.__foldersVerify.pageErrors.push(String(message))
})
window.addEventListener('unhandledrejection', (event) => {
  const reason = event && event.reason
  window.__foldersVerify.rejections.push(String((reason && reason.message) || reason || '未处理的 Promise 拒绝'))
})
`

const READY_STATE_EXPRESSION = `(() => {
  const visible = (element) => Boolean(element && element.getClientRects().length > 0)
  const group = document.querySelector('[aria-label="收藏类别"]')
  const search = document.querySelector('input[placeholder="按名称或路径搜索"]')
  const settings = Array.from(document.querySelectorAll('button')).find((el) => (el.textContent || '').trim() === '设置')
  const statusChips = Array.from(document.querySelectorAll('.MuiChip-root')).map((el) => (el.textContent || '').trim())
  const blockingAlert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError, .MuiAlert-standardWarning, .MuiAlert-filledError, .MuiAlert-filledWarning')
  return {
    groupVisible: visible(group),
    searchVisible: visible(search),
    settingsVisible: visible(settings),
    starting: document.querySelector('main')?.dataset.phase !== 'ready' || statusChips.includes('启动中') || statusChips.includes('需处理') || statusChips.includes('数据异常'),
    blockingAlert: blockingAlert ? (blockingAlert.textContent || '').trim() : '',
    url: location.href,
  }
})()`

async function waitForDevEndpoint(webPort, dataDir, harness) {
  const url = `http://127.0.0.1:${webPort}${DEV_ENDPOINT_ROUTE}`
  return waitForCondition(
    'dev-web 开发桥接端点',
    async () => {
      if (harness.exited()) {
        throw new Error(`dev-web-harness 提前退出：\n${harness.stderr() || harness.stdout()}`)
      }
      let response
      try {
        response = await fetch(url, { cache: 'no-store', signal: AbortSignal.timeout(DEV_ENDPOINT_REQUEST_TIMEOUT_MS) })
      } catch {
        return null
      }
      if (response.status !== 200) return null
      const cacheControl = String(response.headers.get('cache-control') || '')
      const contentType = String(response.headers.get('content-type') || '')
      const payload = await response.json().catch(() => null)
      if (!/\bno-store\b/i.test(cacheControl)) {
        throw new Error(`开发桥接端点 Cache-Control 不是 no-store：${cacheControl}`)
      }
      if (!contentType.toLowerCase().includes('application/json')) {
        throw new Error(`开发桥接端点 Content-Type 不是 JSON：${contentType}`)
      }
      if (typeof payload?.url !== 'string' || !payload.url.startsWith('ws://127.0.0.1:')) {
        throw new Error(`开发桥接端点 url 不合法：${String(payload?.url)}`)
      }
      if (typeof payload?.token !== 'string' || !payload.token) {
        throw new Error('开发桥接端点 token 缺失')
      }
      if (typeof payload?.dataDir !== 'string' || !samePath(payload.dataDir, dataDir)) {
        throw new Error(`开发桥接端点 dataDir（${payload?.dataDir}）与隔离目录（${dataDir}）不同址`)
      }
      return { url: payload.url, dataDir: payload.dataDir, cacheControl }
    },
    { timeoutMs: 60_000, intervalMs: 250 },
  )
}

async function waitForWebsiteReady(websitePort, proc) {
  const readyUrl = `http://127.0.0.1:${websitePort}/ready`
  return waitForCondition(
    '本机测试站点就绪',
    async () => {
      if (proc.exited()) {
        throw new Error(`测试站点提前退出：\n${proc.stderr() || proc.stdout()}`)
      }
      try {
        const res = await fetch(readyUrl, { cache: 'no-store', signal: AbortSignal.timeout(WEBSITE_PROBE_TIMEOUT_MS) })
        return res.ok ? true : null
      } catch {
        return null
      }
    },
    { timeoutMs: 20_000, intervalMs: 150 },
  )
}

async function waitPageReady(connection, description) {
  return waitForCondition(
    description,
    async () => {
      const state = await evaluate(connection, READY_STATE_EXPRESSION)
      if (!state?.groupVisible || !state?.settingsVisible || !state?.searchVisible) return null
      if (state.blockingAlert) throw new Error(`主界面出现错误提示：${state.blockingAlert}`)
      if (state.starting) return null
      return state
    },
    { timeoutMs: 45_000, intervalMs: 200 },
  )
}

async function collectWindowFailures(connection) {
  const value = await evaluate(connection, `window.__foldersVerify || {}`)
  const pick = (name) => (Array.isArray(value?.[name]) ? value[name].map((item) => String(item)) : [])
  return {
    consoleErrors: pick('consoleErrors'),
    pageErrors: pick('pageErrors'),
    rejections: pick('rejections'),
  }
}

function mergeFailures(target, source) {
  target.consoleErrors.push(...source.consoleErrors)
  target.pageErrors.push(...source.pageErrors)
  target.rejections.push(...source.rejections)
}

async function verifyCoreGroupPersistence(page, { groupName }) {
  await page.locator('button[aria-label="网址"]').click()
  await page.waitForFunction(() => {
    const pressed = document.querySelector('button[aria-label="网址"]')?.getAttribute('aria-pressed') === 'true'
    const emptyTitle = (document.body.textContent || '').includes('暂无收藏网址')
    const alert = document.querySelector(
      '[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError, .MuiAlert-standardWarning, .MuiAlert-filledError, .MuiAlert-filledWarning',
    )
    if (alert) throw new Error(`切换分类后出现错误提示：${(alert.textContent || '').trim()}`)
    return pressed && emptyTitle
  })

  const editorLabel = await page.waitForFunction(() => {
    const labels = ['编辑分组', '新分组']
    const button = Array.from(document.querySelectorAll('button')).find(
      (el) => labels.includes((el.textContent || '').trim()) && !el.disabled,
    )
    return button ? (button.textContent || '').trim() : null
  })
  await page.getByRole('button', { name: editorLabel, exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.waitFor()
  await dialog.getByRole('button', { name: '新建', exact: true }).click()
  await dialog.getByText('创建分组', { exact: false }).waitFor()
  await dialog.locator('input.MuiInputBase-input').first().fill(groupName)
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await dialog.waitFor({ state: 'hidden' })

  const combobox = page.locator('[aria-labelledby="folders-group-filter-label"]')
  await combobox.click()
  await page.locator('li[role="option"]', { hasText: groupName }).first().click()
  await combobox.filter({ hasText: groupName }).waitFor()
}

async function verifyPersistedGroupAfterReload(page, { groupName }) {
  await page.locator('button[aria-label="网址"]').click()
  await page.waitForFunction(() => {
    const pressed = document.querySelector('button[aria-label="网址"]')?.getAttribute('aria-pressed') === 'true'
    const emptyTitle = (document.body.textContent || '').includes('暂无收藏网址')
    return pressed && emptyTitle
  })
  const combobox = page.locator('[aria-labelledby="folders-group-filter-label"]')
  await combobox.click()
  await page.locator('li[role="option"]', { hasText: groupName }).first().click()
  await combobox.filter({ hasText: groupName }).waitFor()
}

async function runVerification(options) {
  const session = createSession('folders-ui-light', { repoRoot: REPO_ROOT })
  let browser = null
  let connection = null
  let diagnostics = null
  let keepOnFailure = false

  const report = {
    ok: false,
    sessionId: session.id,
    webPort: null,
    dataDir: session.dataDir,
    evidenceDir: session.evidenceDir,
    endpoint: null,
    viewport: VIEWPORT,
    groupName: GROUP_NAME,
    consoleErrors: [],
    pageErrors: [],
    rejections: [],
    steps: [],
    screenshot: SCREENSHOT_FILE,
    startedAt: new Date().toISOString(),
    finishedAt: null,
    error: null,
  }

  try {
    let backendExe = options.backendExe ? path.resolve(options.backendExe) : ''
    if (backendExe) {
      if (!fs.existsSync(backendExe) || !fs.statSync(backendExe).isFile()) {
        throw new Error(`--backend-exe 指向的文件不存在：${backendExe}`)
      }
      log(`复用侧车：${backendExe}`)
    } else {
      backendExe = buildBackend(session.tempDir)
    }

    const [webPort, websitePort, externalPort] = await reserveLoopbackPorts(3)
    session.trackPort(webPort)
    session.trackPort(websitePort)
    session.trackPort(externalPort)
    report.webPort = webPort

    const websiteProc = session.spawn('fixture-website', process.execPath, [WEBSITE_SCRIPT, String(websitePort)], {
      cwd: REPO_ROOT,
      env: session.isolatedEnv(),
    })

    const harness = session.spawn(
      'dev-web-harness',
      process.execPath,
      [
        HARNESS_SCRIPT,
        '--web-port',
        String(webPort),
        '--data-dir',
        session.dataDir,
        '--temp-dir',
        session.tempDir,
        '--backend-exe',
        backendExe,
        '--vite-cache-dir',
        path.join(session.tempDir, 'vite-cache'),
      ],
      {
        cwd: REPO_ROOT,
        env: session.isolatedEnv(),
      },
    )

    const [endpoint] = await Promise.all([
      waitForDevEndpoint(webPort, session.dataDir, harness),
      waitForWebsiteReady(websitePort, websiteProc),
    ])
    const wsPort = Number(new URL(endpoint.url).port)
    if (Number.isInteger(wsPort) && wsPort > 0) session.trackPort(wsPort)
    report.endpoint = endpoint
    report.steps.push('endpoint-verified')
    log(`桥接端点校验通过：${endpoint.url}`)

    const browserPath = resolveBrowserExecutable()
    if (!browserPath) {
      throw new Error('未找到可用的 Chromium/Edge 可执行文件；可用 FAST_WINDOW_CDP_BROWSER 指定')
    }
    browser = await launchHeadlessBrowser({
      executablePath: browserPath,
      profileDir: path.join(session.tempDir, 'browser-profile'),
    })
    const targets = await waitForPageTarget(browser.port, { timeoutMs: 20_000 })
    connection = await attachPageTarget(targets[0])
    diagnostics = collectDiagnostics(connection)

    await setViewport(connection, VIEWPORT.width, VIEWPORT.height)
    await addInitScript(connection, INIT_ERROR_CAPTURE_SCRIPT)
    await navigate(connection, `http://127.0.0.1:${webPort}/`, { timeoutMs: 60_000 })

    const viewport = await evaluate(connection, `({ width: window.innerWidth, height: window.innerHeight })`)
    if (viewport.width !== VIEWPORT.width || viewport.height !== VIEWPORT.height) {
      throw new Error(`视口不是 ${VIEWPORT.width}x${VIEWPORT.height}：${viewport.width}x${viewport.height}`)
    }

    await waitPageReady(connection, '主界面就绪')
    report.steps.push('main-ui-ready')
    log('主界面就绪')

    const page = createCdpPage(connection, { evidenceDir: session.evidenceDir, defaultTimeoutMs: 15_000 })
    const driver = {
      async step(scenario, args) {
        page.setDefaultTimeout(15_000)
        await scenario(page, args)
      },
    }

    const doReload = async (label) => {
      mergeFailures(report, await collectWindowFailures(connection))
      await reload(connection, { ignoreCache: true })
      await waitPageReady(connection, label)
    }

    await driver.step(verifyCoreGroupPersistence, { groupName: GROUP_NAME })
    report.steps.push('category-switched', 'group-created', 'group-selected')
    log(`分组已创建并选中：${GROUP_NAME}`)

    await doReload('重载后主界面就绪')
    report.steps.push('reloaded')
    await driver.step(verifyPersistedGroupAfterReload, { groupName: GROUP_NAME })
    report.steps.push('persistence-verified')
    log('刷新后分组依然存在并可选中')

    const website = `http://127.0.0.1:${websitePort}`
    await verifyExternalGroups({
      website,
      driver,
      repo: REPO_ROOT,
      steps: report.steps,
      tempDir: session.tempDir,
      port: String(externalPort),
      cliEnv: session.isolatedEnv(),
      reload: () => doReload('外部控制与全部分组重载后主界面就绪'),
    })
    log('设置、真实 CLI、实时刷新、全部分组及重载恢复通过')

    await driver.step(pasteURLs, { base: website })
    report.steps.push('metadata-paste-burst', 'metadata-partial-recovery')
    await driver.step(customAndRefresh, { base: website })
    report.steps.push('metadata-favicon-first', 'metadata-manual-avatar', 'metadata-selective-refresh')
    log('网址连续粘贴、部分失败补全、标签图标优先、手选头像和单项重取通过')

    await driver.step(verifyToastGeometry, { base: website })
    report.steps.push('toast-position-stable', 'toast-progress-in-place', 'toast-auto-dismiss')
    log('悬浮提示原位更新、进度总数、自动消失、焦点和网格坐标不变通过')

    await driver.step(verifyKeyboardNavigation)
    await doReload('键盘导航重载后主界面就绪')
    await driver.step(verifyKeyboardOriginPersisted)
    report.steps.push('keyboard-nav-desktop', 'keyboard-nav-container', 'keyboard-nav-origin-persisted')
    log('桌面/收纳夹方向键选中、空格打开与四角起点持久化通过')

    await driver.step(verifyGroupDialogScroll)
    report.steps.push('group-dialog-scroll-verified')
    log('多分组编辑弹窗行高与滚动验收通过')

    await verifyCategoryMemoryAndAllEdit({
      driver,
      steps: report.steps,
      website,
      reload: () => doReload('分类记忆重载后主界面就绪'),
    })
    log('四分类切换记忆与「全部」桌面/收纳夹内图标编辑验收通过')

    await verifyIconPreloadOnGroupSwitch({
      driver,
      steps: report.steps,
      website,
      reload: () => doReload('图标预加载重载后主界面就绪'),
    })
    log('批量二进制图标预加载与跨分组零请求秒切验收通过')

    await verifyFreeGridUnifiedDrag({
      driver,
      steps: report.steps,
      website,
      reload: () => doReload('自由网格跨面拖拽重载后主界面就绪'),
    })
    log('自由网格空位定位、单格对调、Ctrl 合并、跨面拖出与停留展开松 Ctrl 落位持久化验收通过')

    mergeFailures(report, await collectWindowFailures(connection))
    report.consoleErrors.push(...diagnostics.consoleErrors)
    report.pageErrors.push(...diagnostics.pageErrors.map((e) => e.text || String(e)))

    const screenshotBytes = await captureScreenshot(connection, path.join(session.evidenceDir, SCREENSHOT_FILE))
    report.screenshotBytes = screenshotBytes
    if (screenshotBytes <= 1024) {
      throw new Error(`终态截图小于 1KB（${screenshotBytes} 字节）`)
    }

    if (report.consoleErrors.length || report.pageErrors.length || report.rejections.length) {
      throw new Error(
        [
          `控制台错误 ${report.consoleErrors.length} 条`,
          `页面未捕获异常 ${report.pageErrors.length} 条`,
          `未处理 Promise 拒绝 ${report.rejections.length} 条`,
          ...report.consoleErrors,
          ...report.pageErrors,
          ...report.rejections,
        ].join('\n'),
      )
    }

    diagnostics.dispose()
    diagnostics = null
    connection.close()
    connection = null
    await browser.close()
    browser = null

    await session.stopAll()
    await session.assertTrackedPortsClosed()
    session.assertSentinelClean('verify-ui-light')
    session.assertWorkspaceClean('verify-ui-light')

    report.ok = true
    report.finishedAt = new Date().toISOString()
    session.writeEvidenceJson(REPORT_FILE, report)
    log(`PASS：轻量快检档界面验收通过（session=${session.id}，screenshot=${screenshotBytes}B）`)
    return 0
  } catch (error) {
    keepOnFailure = true
    report.error = errorText(error)
    if (connection) {
      try {
        report.failureDom = await evaluate(
          connection,
          `(() => ({
            activeCategory: document.querySelector('[aria-label="收藏类别"] button[aria-pressed="true"]')?.getAttribute('aria-label') || null,
            groupText: document.querySelector('[role="combobox"][aria-labelledby="folders-group-filter-label"]')?.textContent?.trim() || null,
            tiles: Array.from(document.querySelectorAll('[aria-label^="打开："]')).map((el) => el.getAttribute('aria-label')),
            dialogs: Array.from(document.querySelectorAll('[role="dialog"]')).map((el) => (el.querySelector('h2, h3')?.textContent || el.textContent || '').trim().slice(0, 80)),
            toasts: Array.from(document.querySelectorAll('[data-toast]')).map((el) => (el.textContent || '').trim()),
          }))()`,
        )
      } catch {
        // 诊断采集失败不影响原始错误上报。
      }
    }
    report.finishedAt = new Date().toISOString()
    const reportPath = session.writeEvidenceJson(REPORT_FILE, report)
    process.stderr.write(`[verify-ui-light] 验收失败：${report.error}\n`)
    process.stderr.write(`[verify-ui-light] 已通过步骤：${JSON.stringify(report.steps)}\n`)
    if (report.failureDom) {
      process.stderr.write(`[verify-ui-light] 现场 DOM 诊断：${JSON.stringify(report.failureDom)}\n`)
    }
    process.stderr.write(`[verify-ui-light] 留证报告：${reportPath}\n`)
    return 1
  } finally {
    diagnostics?.dispose()
    connection?.close()
    if (browser) await browser.close()
    await session.close({ keepDir: keepOnFailure, verifyPorts: false })
  }
}

async function main(argv) {
  const options = parseArgs(argv)
  if (options.help) {
    process.stdout.write(HELP_TEXT)
    return 0
  }
  return await runVerification(options)
}

main(process.argv.slice(2))
  .then((code) => {
    process.exitCode = code
  })
  .catch((error) => {
    process.stderr.write(`[verify-ui-light] ${errorText(error)}\n`)
    process.exitCode = 2
  })
