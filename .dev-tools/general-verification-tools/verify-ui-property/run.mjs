#!/usr/bin/env node
// verify-ui-property：folders 界面级随机属性探索原子（零外部依赖原生 CDP + 仓内自隔离会话）。
//
// 以纯确定性 Mulberry32 伪随机序列驱动无头 Chromium/Edge 对真实页面连续执行多步加权动作
// （切分类、搜索、清空搜索、开关分组/设置弹窗、导航按键、调整视口、整页重载），每一步校验硬不变量；
// 任意一步失守立即截取故障截图、写出含完整轨迹的失败报告并打印可直接复现的命令；
// 全部通过时核验端口关闭、哨兵主目录全空与源码工作区零污染。
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import {
  addInitScript,
  attachPageTarget,
  captureScreenshot,
  clickSelector,
  collectDiagnostics,
  createSession,
  evaluate,
  fillSelector,
  launchHeadlessBrowser,
  navigate,
  pressKey,
  reload,
  reserveLoopbackPort,
  resolveBrowserExecutable,
  setViewport,
  waitForCondition,
  waitForPageTarget,
} from '../../common/node-cdp/index.mjs'

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url))
const REPO_ROOT = path.resolve(SCRIPT_DIR, '..', '..', '..')
const HARNESS_SCRIPT = path.join(REPO_ROOT, 'scripts', 'dev-web-harness.mjs')
const REPRODUCE_REL = '.dev-tools/general-verification-tools/verify-ui-property/run.mjs'
const IS_WINDOWS = process.platform === 'win32'

const DEV_ENDPOINT_ROUTE = '/__folders_dev_endpoint'
const SIDECAR_EXE_NAME = IS_WINDOWS ? 'folders-backend.exe' : 'folders-backend'
const REPORT_FILE = 'verify-ui-property.report.json'
const FINAL_SCREENSHOT_FILE = 'ui-property-final.png'
const FAILURE_SCREENSHOT_FILE = 'ui-property-failure.png'
const DEFAULT_SEED = 20261210
const DEFAULT_STEPS = 24
const MIN_STEPS = 1
const MAX_STEPS = 500
const INITIAL_VIEWPORT = { width: 1280, height: 800 }
const VIEWPORT_PRESETS = [
  { width: 1280, height: 800 },
  { width: 1180, height: 760 },
  { width: 1024, height: 720 },
  { width: 1440, height: 900 },
]
const SEARCH_TEXTS = ['收藏', '示例条目', '项目', 'zzz-不存在', 'note', '工作 归档']
const NAVIGATION_KEYS = ['Escape', 'Tab', 'ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']
const ACTIONS = [
  { name: 'switch_category_tab', weight: 6 },
  { name: 'fill_search', weight: 4 },
  { name: 'clear_search', weight: 2 },
  { name: 'open_and_close_group_or_settings_dialog', weight: 4 },
  { name: 'press_navigation_key', weight: 4 },
  { name: 'resize_viewport', weight: 2 },
  { name: 'reload_page', weight: 1 },
]
const SEARCH_INPUT_SELECTOR = 'input[placeholder="按名称或路径搜索"]'
const DEV_ENDPOINT_REQUEST_TIMEOUT_MS = 5_000

const HELP_TEXT = `界面级随机属性探索（verify-ui-property）

用法：
  node .dev-tools/general-verification-tools/verify-ui-property/run.mjs [选项]

选项：
  --seed <safeInt>      非负安全整数伪随机种子，默认 ${DEFAULT_SEED}
  --steps <1..${MAX_STEPS}>  随机交互步数，默认 ${DEFAULT_STEPS}
  --backend-exe <path>  复用指定 ${SIDECAR_EXE_NAME}；缺省在隔离临时目录现场编译
  -h, --help            显示本帮助
`

function log(message) {
  process.stdout.write(`[verify-ui-property] ${message}\n`)
}

function errorText(error) {
  return String(error?.message || error || '未知错误')
}

function reproduceCommand(seed, steps) {
  return `node ${REPRODUCE_REL} --seed ${seed} --steps ${steps}`
}

export function mulberry32(seed) {
  let state = seed >>> 0
  return function next() {
    state = (state + 0x6d2b79f5) >>> 0
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function createRandom(seed) {
  const next = mulberry32(seed)
  return {
    next,
    int(maxExclusive) {
      return Math.floor(next() * maxExclusive)
    },
    pick(list) {
      return list[this.int(list.length)]
    },
    weighted(actions) {
      const total = actions.reduce((sum, action) => sum + action.weight, 0)
      let cursor = next() * total
      for (const action of actions) {
        cursor -= action.weight
        if (cursor < 0) return action
      }
      return actions[actions.length - 1]
    },
  }
}

function parseSafeInt(raw, flag) {
  const value = Number(raw)
  if (!Number.isSafeInteger(value) || value < 0) {
    throw new Error(`${flag} 需要安全非负整数，收到：${JSON.stringify(raw)}`)
  }
  return value
}

export function parseArgs(argv) {
  const options = { backendExe: '', seed: DEFAULT_SEED, steps: DEFAULT_STEPS, help: false }
  for (let index = 0; index < argv.length; index += 1) {
    const arg = argv[index]
    if (arg === '--seed' || arg === '--steps' || arg === '--backend-exe') {
      const value = argv[index + 1]
      if (!value || value.startsWith('-')) throw new Error(`参数 ${arg} 缺少取值`)
      if (arg === '--seed') options.seed = parseSafeInt(value, '--seed')
      else if (arg === '--steps') {
        const steps = parseSafeInt(value, '--steps')
        if (steps < MIN_STEPS || steps > MAX_STEPS) {
          throw new Error(`--steps 必须在 ${MIN_STEPS}..${MAX_STEPS} 范围内，收到：${value}`)
        }
        options.steps = steps
      } else options.backendExe = value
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
window.__foldersUiProperty = { consoleErrors: [], pageErrors: [], rejections: [] }
window.addEventListener('error', (event) => {
  const message = event && event.message ? event.message : '页面错误'
  window.__foldersUiProperty.pageErrors.push(String(message))
})
window.addEventListener('unhandledrejection', (event) => {
  const reason = event && event.reason
  window.__foldersUiProperty.rejections.push(String((reason && reason.message) || reason || '未处理的 Promise 拒绝'))
})
`

const HEALTH_STATE_EXPRESSION = `(() => {
  const visible = (element) => Boolean(element && element.getClientRects().length > 0)
  const group = document.querySelector('[aria-label="收藏类别"]')
  const search = document.querySelector('input[placeholder="按名称或路径搜索"]')
  const pressed = group ? Array.from(group.querySelectorAll('button[aria-pressed="true"]')) : []
  const blockingAlert = document.querySelector('[data-toast][role="alert"], [data-toast] [role="alert"], .MuiAlert-standardError, .MuiAlert-standardWarning, .MuiAlert-filledError, .MuiAlert-filledWarning')
  const chips = Array.from(document.querySelectorAll('.MuiChip-root')).map((element) => (element.textContent || '').trim())
  return {
    groupMounted: Boolean(group),
    groupVisible: visible(group),
    searchMounted: Boolean(search),
    searchVisible: visible(search),
    activeCount: pressed.length,
    activeLabel: pressed[0] ? (pressed[0].getAttribute('aria-label') || '') : '',
    starting: document.querySelector('main')?.dataset.phase !== 'ready' || chips.includes('启动中') || chips.includes('需处理') || chips.includes('数据异常'),
    blockingAlert: blockingAlert ? (blockingAlert.textContent || '').trim() : '',
    readyState: document.readyState,
    href: location.href,
  }
})()`

const ERROR_STATE_EXPRESSION = `(() => {
  const state = window.__foldersUiProperty || {}
  const pick = (name) => Array.isArray(state[name]) ? state[name].map((item) => String(item)) : []
  return { consoleErrors: pick('consoleErrors'), pageErrors: pick('pageErrors'), rejections: pick('rejections') }
})()`

async function waitReady(connection, description) {
  return waitForCondition(
    description,
    async () => {
      const state = await evaluate(connection, HEALTH_STATE_EXPRESSION)
      if (state?.blockingAlert) throw new Error(`界面出现错误提示：${state.blockingAlert}`)
      if (!state?.groupVisible || !state?.searchVisible || state?.starting) return null
      if (state.activeCount !== 1) return null
      return state
    },
    { timeoutMs: 45_000, intervalMs: 200 },
  )
}

async function hasVisibleDialog(connection) {
  return Boolean(
    await evaluate(
      connection,
      `Array.from(document.querySelectorAll('.MuiDialog-root')).some((el) => el.getClientRects().length > 0)`,
    ),
  )
}

async function collectFailures(connection, diagnostics) {
  const value = await evaluate(connection, ERROR_STATE_EXPRESSION)
  return {
    consoleErrors: [...(value?.consoleErrors || []), ...diagnostics.consoleErrors],
    pageErrors: [...(value?.pageErrors || []), ...diagnostics.pageErrors.map((e) => e.text || String(e))],
    rejections: value?.rejections || [],
  }
}

function assertNoPageErrors(failures) {
  if (!failures.consoleErrors.length && !failures.pageErrors.length && !failures.rejections.length) return
  throw new Error(
    [
      `控制台错误 ${failures.consoleErrors.length} 条`,
      `页面未捕获异常 ${failures.pageErrors.length} 条`,
      `未处理 Promise 拒绝 ${failures.rejections.length} 条`,
      ...failures.consoleErrors,
      ...failures.pageErrors,
      ...failures.rejections,
    ].join('\n'),
  )
}

function assertHealthyState(state) {
  if (!state?.groupMounted || !state?.groupVisible) throw new Error('收藏类别切换组未健康挂载')
  if (!state?.searchMounted || !state?.searchVisible) throw new Error('搜索框未健康挂载')
  if (state.activeCount !== 1) throw new Error(`激活类别数量应为 1，实际 ${state.activeCount}`)
  if (state.blockingAlert) throw new Error(`出现错误提示横幅：${state.blockingAlert}`)
  if (state.starting) throw new Error('界面仍处于启动或异常状态，未恢复就绪')
  if (state.readyState !== 'complete') throw new Error(`页面 readyState 非 complete：${state.readyState}`)
}

async function switchCategoryTab(connection, random) {
  const labels = await evaluate(
    connection,
    `Array.from(document.querySelectorAll('[aria-label="收藏类别"] button[aria-label]')).map((el) => el.getAttribute('aria-label') || '').filter(Boolean)`,
  )
  if (!Array.isArray(labels) || !labels.length) throw new Error('未找到收藏类别切换按钮')
  const label = random.pick(labels)
  await clickSelector(connection, `[aria-label="收藏类别"] button[aria-label=${JSON.stringify(label)}]`)
  await waitForCondition(
    `类别「${label}」激活`,
    async () => {
      const state = await evaluate(connection, HEALTH_STATE_EXPRESSION)
      return state?.activeCount === 1 && state?.activeLabel === label && !state?.starting ? state : null
    },
    { timeoutMs: 20_000, intervalMs: 150 },
  )
  return `切换到类别「${label}」`
}

async function fillSearch(connection, random) {
  const text = random.pick(SEARCH_TEXTS)
  await fillSelector(connection, SEARCH_INPUT_SELECTOR, text)
  await waitForCondition(
    `搜索框写入「${text}」`,
    async () => {
      const value = await evaluate(
        connection,
        `document.querySelector(${JSON.stringify(SEARCH_INPUT_SELECTOR)})?.value ?? null`,
      )
      return value === text ? value : null
    },
    { timeoutMs: 20_000, intervalMs: 100 },
  )
  return `搜索框写入「${text}」`
}

async function clearSearch(connection) {
  await fillSelector(connection, SEARCH_INPUT_SELECTOR, '')
  await waitForCondition(
    '搜索框清空',
    async () => {
      const value = await evaluate(
        connection,
        `document.querySelector(${JSON.stringify(SEARCH_INPUT_SELECTOR)})?.value ?? null`,
      )
      return value === '' ? true : null
    },
    { timeoutMs: 20_000, intervalMs: 100 },
  )
  return '清空搜索框'
}

async function openAndCloseDialog(connection, random) {
  const groupButtonLabel = await evaluate(
    connection,
    `(() => {
      const labels = ['新分组', '编辑分组']
      const button = Array.from(document.querySelectorAll('button')).find((el) => labels.includes((el.textContent || '').trim()) && !el.disabled)
      return button ? (button.textContent || '').trim() : null
    })()`,
  )
  const useGroupDialog = Boolean(groupButtonLabel) && random.next() < 0.5
  const triggerLabel = useGroupDialog ? groupButtonLabel : '设置'
  const expectedTitle = useGroupDialog ? /^(创建分组|编辑分组)$/ : /^设置$/

  const clicked = await evaluate(
    connection,
    `(() => {
      const btn = Array.from(document.querySelectorAll('button')).find((el) => (el.textContent || '').trim() === ${JSON.stringify(triggerLabel)} && !el.disabled)
      if (!btn) return false
      btn.click()
      return true
    })()`,
  )
  if (!clicked) throw new Error(`未找到可点击按钮：${triggerLabel}`)

  const title = await waitForCondition(
    '目标弹窗打开',
    async () => {
      const currentTitle = await evaluate(
        connection,
        `(() => {
          const dialog = Array.from(document.querySelectorAll('.MuiDialog-root')).find((el) => el.getClientRects().length > 0)
          if (!dialog) return ''
          const heading = dialog.querySelector('h2, h3')
          return heading ? (heading.textContent || '').trim() : ''
        })()`,
      )
      return expectedTitle.test(String(currentTitle || '')) ? currentTitle : null
    },
    { timeoutMs: 20_000, intervalMs: 150 },
  )
  await pressKey(connection, 'Escape')
  await waitForCondition(
    '目标弹窗关闭',
    async () => (!(await hasVisibleDialog(connection)) ? true : null),
    { timeoutMs: 20_000, intervalMs: 150 },
  )
  return `打开并关闭「${title}」弹窗`
}

async function pressNavigationKey(connection, random) {
  const key = random.pick(NAVIGATION_KEYS)
  await pressKey(connection, key)
  return `按下导航键 ${key}`
}

async function resizeViewport(connection, random) {
  const preset = random.pick(VIEWPORT_PRESETS)
  await setViewport(connection, preset.width, preset.height)
  await waitForCondition(
    `视口调整为 ${preset.width}x${preset.height}`,
    async () => {
      const viewport = await evaluate(connection, `({ width: window.innerWidth, height: window.innerHeight })`)
      return Math.abs(viewport.width - preset.width) <= 1 && Math.abs(viewport.height - preset.height) <= 1
        ? viewport
        : null
    },
    { timeoutMs: 15_000, intervalMs: 100 },
  )
  return `视口调整为 ${preset.width}x${preset.height}`
}

async function reloadPage(connection, _random, diagnostics) {
  const before = await collectFailures(connection, diagnostics)
  assertNoPageErrors(before)
  await reload(connection, { ignoreCache: true })
  await waitReady(connection, '重载后界面就绪')
  return '页面重载并恢复就绪'
}

const ACTION_EXECUTORS = {
  switch_category_tab: switchCategoryTab,
  fill_search: fillSearch,
  clear_search: clearSearch,
  open_and_close_group_or_settings_dialog: openAndCloseDialog,
  press_navigation_key: pressNavigationKey,
  resize_viewport: resizeViewport,
  reload_page: reloadPage,
}

async function runVerification(options) {
  const { seed, steps } = options
  const repro = reproduceCommand(seed, steps)
  const session = createSession('folders-ui-property', { repoRoot: REPO_ROOT })
  let browser = null
  let connection = null
  let diagnostics = null
  let keepOnFailure = false

  const random = createRandom(seed)
  const report = {
    ok: false,
    seed,
    steps,
    sessionId: session.id,
    pageUrl: null,
    dataDir: session.dataDir,
    actionSpace: ACTIONS.map((action) => ({ name: action.name, weight: action.weight })),
    reproduceCommand: repro,
    trace: [],
    failedStep: null,
    consoleErrors: [],
    pageErrors: [],
    rejections: [],
    screenshot: null,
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

    const webPort = session.trackPort(await reserveLoopbackPort())
    const pageUrl = `http://127.0.0.1:${webPort}/`
    report.pageUrl = pageUrl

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

    const endpoint = await waitForCondition(
      'dev-web 开发桥接端点',
      async () => {
        if (harness.exited()) {
          throw new Error(`dev-web-harness 提前退出：\n${harness.stderr() || harness.stdout()}`)
        }
        try {
          const response = await fetch(`http://127.0.0.1:${webPort}${DEV_ENDPOINT_ROUTE}`, {
            cache: 'no-store',
            signal: AbortSignal.timeout(DEV_ENDPOINT_REQUEST_TIMEOUT_MS),
          })
          return response.ok ? await response.json() : null
        } catch {
          return null
        }
      },
      { timeoutMs: 60_000, intervalMs: 250 },
    )
    const wsPort = Number(new URL(String(endpoint.url)).port)
    if (Number.isInteger(wsPort) && wsPort > 0) session.trackPort(wsPort)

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

    await setViewport(connection, INITIAL_VIEWPORT.width, INITIAL_VIEWPORT.height)
    await addInitScript(connection, INIT_ERROR_CAPTURE_SCRIPT)
    await navigate(connection, pageUrl, { timeoutMs: 60_000 })
    await waitReady(connection, '主界面就绪')
    log(`主界面就绪，开始随机属性探索（seed=${seed}，steps=${steps}）`)

    for (let step = 1; step <= steps; step += 1) {
      const action = random.weighted(ACTIONS)
      let detail = ''
      try {
        detail = await ACTION_EXECUTORS[action.name](connection, random, diagnostics)
        const health = await evaluate(connection, HEALTH_STATE_EXPRESSION)
        assertHealthyState(health)
        const failures = await collectFailures(connection, diagnostics)
        assertNoPageErrors(failures)
        report.trace.push({
          step,
          action: action.name,
          detail,
          ok: true,
          activeCategory: health.activeLabel,
          invariants: {
            groupVisible: health.groupVisible,
            searchVisible: health.searchVisible,
            activeCategoryCount: health.activeCount,
            blockingAlert: health.blockingAlert,
            consoleErrors: failures.consoleErrors.length,
            pageErrors: failures.pageErrors.length,
            rejections: failures.rejections.length,
          },
        })
        log(`步骤 ${step}/${steps} 通过：${action.name}（${detail}）`)
      } catch (error) {
        report.trace.push({ step, action: action.name, detail, ok: false, error: errorText(error) })
        report.failedStep = step
        throw error
      }
    }

    const screenshotBytes = await captureScreenshot(
      connection,
      path.join(session.evidenceDir, FINAL_SCREENSHOT_FILE),
    )
    report.screenshot = { file: FINAL_SCREENSHOT_FILE, bytes: screenshotBytes }
    if (screenshotBytes <= 1024) {
      throw new Error(`终态截图小于 1KB（${screenshotBytes} 字节）`)
    }

    diagnostics.dispose()
    diagnostics = null
    connection.close()
    connection = null
    await browser.close()
    browser = null

    await session.stopAll()
    await session.assertTrackedPortsClosed()
    session.assertSentinelClean('verify-ui-property')
    session.assertWorkspaceClean('verify-ui-property')

    report.ok = true
    report.finishedAt = new Date().toISOString()
    session.writeEvidenceJson(REPORT_FILE, report)
    log(`PASS：${steps} 步随机属性探索全部通过（seed=${seed}，session=${session.id}，screenshot=${screenshotBytes}B）`)
    return 0
  } catch (error) {
    keepOnFailure = true
    report.error = errorText(error)
    if (connection) {
      try {
        const bytes = await captureScreenshot(
          connection,
          path.join(session.evidenceDir, FAILURE_SCREENSHOT_FILE),
        )
        report.screenshot = { file: FAILURE_SCREENSHOT_FILE, bytes }
      } catch (screenshotError) {
        process.stderr.write(`[verify-ui-property] 故障截图失败：${errorText(screenshotError)}\n`)
      }
    }
    report.finishedAt = new Date().toISOString()
    const reportPath = session.writeEvidenceJson(REPORT_FILE, report)
    process.stderr.write(`[verify-ui-property] 探索失败：${report.error}\n`)
    process.stderr.write(`[verify-ui-property] 故障留证：${reportPath}\n`)
    process.stderr.write(`[verify-ui-property] 复现命令：${repro}\n`)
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

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main(process.argv.slice(2))
    .then((code) => {
      process.exitCode = code
    })
    .catch((error) => {
      process.stderr.write(`[verify-ui-property] ${errorText(error)}\n`)
      process.exitCode = 2
    })
}
