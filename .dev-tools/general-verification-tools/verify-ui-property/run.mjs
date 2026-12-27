#!/usr/bin/env node
// verify-ui-property：界面级随机属性探索原子（零外部依赖原生 CDP + 仓内自隔离会话）。
//
// 以确定性 Mulberry32 伪随机序列驱动无头 Chromium/Edge 连续执行加权界面动作
// （输入提示词、调节批量数、开关设置/任务面板、导航按键、调整视口、刷新页面），
// 每一步后校验硬不变量；失败时保留故障截图、完整动作轨迹与可复现命令。
import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import {
  addInitScript,
  attachPageTarget,
  captureScreenshot,
  clickByAriaLabel,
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
const IS_WINDOWS = process.platform === 'win32'

const DEV_ENDPOINT_ROUTE = '/__ai_draw_dev_endpoint'
const DEV_ENDPOINT_REQUEST_TIMEOUT_MS = 5_000
const SIDECAR_EXE_NAME = IS_WINDOWS ? 'ai-draw-backend.exe' : 'ai-draw-backend'
const REPORT_NAME = 'verify-ui-property.report.json'
const FINAL_SCREENSHOT = 'ui-property-final.png'
const FAILURE_SCREENSHOT = 'ui-property-failure.png'

const DEFAULT_SEED = 20261210
const DEFAULT_STEPS = 24
const MAX_STEPS = 500
const MAX_BATCH_COUNT = 20

const ACTIONS = [
  { name: 'fill_prompt', weight: 18 },
  { name: 'nudge_batch_count', weight: 22 },
  { name: 'toggle_settings_or_tasks_panel', weight: 22 },
  { name: 'press_navigation_key', weight: 10 },
  { name: 'resize_viewport', weight: 10 },
  { name: 'reload_page', weight: 8 },
]

const NAVIGATION_KEYS = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', 'Tab']
const VIEWPORTS = [
  [1280, 800],
  [1024, 720],
  [1440, 900],
  [900, 700],
  [1180, 860],
]
const PROMPT_ALPHABET = 'abcdefghijklmnopqrstuvwxyz0123456789'

const HELP_TEXT = `界面级随机属性探索（verify-ui-property）

用法：
  node .dev-tools/general-verification-tools/verify-ui-property/run.mjs [选项]

选项：
  --seed <safeInt>      伪随机种子，默认 ${DEFAULT_SEED}
  --steps <1..${MAX_STEPS}>  随机交互步数，默认 ${DEFAULT_STEPS}
  --backend-exe <path>  复用指定 ${SIDECAR_EXE_NAME}；缺省在临时隔离会话内现场编译
  -h, --help            显示本帮助
`

function parseSeed(raw) {
  const text = String(raw ?? '').trim()
  if (!/^-?\d+$/.test(text)) throw new Error(`--seed 必须是安全整数：${raw}`)
  const value = Number(text)
  if (!Number.isSafeInteger(value)) throw new Error(`--seed 超出安全整数范围：${raw}`)
  return value
}

function parseSteps(raw) {
  const text = String(raw ?? '').trim()
  if (!/^\d+$/.test(text)) throw new Error(`--steps 必须是整数：${raw}`)
  const value = Number(text)
  if (!Number.isInteger(value) || value < 1 || value > MAX_STEPS) {
    throw new Error(`--steps 必须在 1..${MAX_STEPS} 内：${raw}`)
  }
  return value
}

export function parseArgs(argv) {
  const options = { seed: DEFAULT_SEED, steps: DEFAULT_STEPS, backendExe: '', help: false }
  for (let index = 0; index < argv.length; index += 1) {
    const arg = argv[index]
    if (arg === '--seed' || arg === '--steps' || arg === '--backend-exe') {
      const value = argv[index + 1]
      if (!value || value.startsWith('-')) throw new Error(`参数 ${arg} 缺少取值`)
      if (arg === '--seed') options.seed = parseSeed(value)
      if (arg === '--steps') options.steps = parseSteps(value)
      if (arg === '--backend-exe') options.backendExe = value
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
  process.stdout.write('[verify-ui-property] 编译最新 Go 侧车到临时目录\n')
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

export function mulberry32(seed) {
  let state = seed >>> 0
  return () => {
    state = (state + 0x6d2b79f5) >>> 0
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function pickFrom(rng, list) {
  return list[Math.floor(rng() * list.length)]
}

function pickWeightedAction(rng) {
  const total = ACTIONS.reduce((sum, action) => sum + action.weight, 0)
  let roll = rng() * total
  for (const action of ACTIONS) {
    roll -= action.weight
    if (roll < 0) return action.name
  }
  return ACTIONS[ACTIONS.length - 1].name
}

function randomToken(rng, length) {
  let token = ''
  for (let index = 0; index < length; index += 1) {
    token += PROMPT_ALPHABET[Math.floor(rng() * PROMPT_ALPHABET.length)]
  }
  return token
}

const INIT_ERROR_CAPTURE_SCRIPT = `
window.__aiDrawPropertyErrors = []
window.addEventListener('error', (event) => {
  window.__aiDrawPropertyErrors.push({ type: 'error', message: String(event.message || event.error || '') })
})
window.addEventListener('unhandledrejection', (event) => {
  window.__aiDrawPropertyErrors.push({ type: 'unhandledrejection', message: String(event.reason || '') })
})
`

const READY_EXPRESSION = `(() => {
  const alertFallback = document.querySelector('.bootFallback[role="alert"]')
  if (alertFallback) return { error: String(alertFallback.innerText || '').slice(0, 600) }
  const ready = !document.querySelector('.bootFallback') &&
    !(document.body?.innerText || '').includes('加载中…') &&
    !!document.querySelector('textarea') &&
    !!document.querySelector('[aria-label="打开设置"]') &&
    !!document.querySelector('[aria-label="打开任务列表"]')
  return { ready }
})()`

const SNAPSHOT_EXPRESSION = `(() => {
  const fallback = document.querySelector('.bootFallback')
  const batchInput = document.querySelector('input[inputmode="numeric"]')
  return {
    bootFallback: !!fallback,
    bootFallbackText: fallback ? String(fallback.innerText || '').slice(0, 600) : '',
    workbenchMounted: !!document.querySelector('textarea') &&
      !!document.querySelector('[aria-label="打开设置"]') &&
      !!document.querySelector('[aria-label="打开任务列表"]'),
    batchValue: batchInput ? String(batchInput.value) : null,
    uncaughtErrors: Array.isArray(window.__aiDrawPropertyErrors) ? window.__aiDrawPropertyErrors.slice(0, 20) : [],
  }
})()`

async function waitForReady(connection) {
  return waitForCondition(
    '绘图工作台就绪',
    async () => {
      const state = await evaluate(connection, READY_EXPRESSION)
      if (state?.error) throw new Error(`界面停留在启动错误页：${state.error}`)
      return state?.ready === true ? state : null
    },
    { timeoutMs: 60_000, intervalMs: 200 },
  )
}

function validateInvariants(snapshot, diagnostics, label) {
  if (!snapshot || typeof snapshot !== 'object') throw new Error(`${label}：缺少不变量快照`)
  if (snapshot.bootFallback) throw new Error(`${label}：界面回落到 .bootFallback：${snapshot.bootFallbackText}`)
  if (!snapshot.workbenchMounted) throw new Error(`${label}：绘图工作台未持续挂载`)
  const batchText = String(snapshot.batchValue ?? '')
  if (!/^\d+$/.test(batchText)) throw new Error(`${label}：批量计数不是正整数文本：${JSON.stringify(batchText)}`)
  const batchCount = Number(batchText)
  if (!Number.isSafeInteger(batchCount) || batchCount < 1 || batchCount > MAX_BATCH_COUNT) {
    throw new Error(`${label}：批量计数不在合法范围：${batchText}`)
  }
  const uncaught = [
    ...(Array.isArray(snapshot.uncaughtErrors) ? snapshot.uncaughtErrors : []),
    ...diagnostics.pageErrors,
  ]
  if (uncaught.length > 0) throw new Error(`${label}：页面未捕获异常不为 0：${JSON.stringify(uncaught)}`)
  if (diagnostics.consoleErrors.length > 0) {
    throw new Error(`${label}：控制台错误不为 0：${JSON.stringify(diagnostics.consoleErrors)}`)
  }
}

async function runTogglePanel(connection, panel) {
  const openLabel = panel === 'settings' ? '打开设置' : '打开任务列表'
  await clickByAriaLabel(connection, openLabel)
  const isOpenExpr =
    panel === 'settings'
      ? `Array.from(document.querySelectorAll('[role="dialog"]')).some(d => (d.textContent || '').includes('设置'))`
      : `Array.from(document.querySelectorAll('button')).some(b => (b.textContent || '').trim() === '关闭')`
  await waitForCondition(
    `${panel} 面板打开`,
    async () => Boolean(await evaluate(connection, isOpenExpr)),
    { timeoutMs: 15_000, intervalMs: 100 },
  )
  await evaluate(
    connection,
    panel === 'settings'
      ? `(() => { const d = Array.from(document.querySelectorAll('[role="dialog"]')).find(x => (x.textContent || '').includes('设置')); (d?.querySelector('button') || d)?.focus?.(); return true })()`
      : `(() => { const b = Array.from(document.querySelectorAll('button')).find(x => (x.textContent || '').trim() === '关闭'); b?.focus?.(); return true })()`,
  )
  await pressKey(connection, 'Escape')
  await waitForCondition(
    `${panel} 面板关闭`,
    async () => !(await evaluate(connection, isOpenExpr)),
    { timeoutMs: 15_000, intervalMs: 100 },
  )
  return { kind: 'toggle_settings_or_tasks_panel', panel, opened: true, closed: true }
}

async function runVerification(options) {
  const { seed, steps } = options
  const reproduceCommand = `node .dev-tools/general-verification-tools/verify-ui-property/run.mjs --seed ${seed} --steps ${steps}`
  const session = createSession('ai-draw-ui-property', { repoRoot: REPO_ROOT })
  let harness = null
  let browser = null
  let connection = null
  let diagnostics = null
  let keepOnFailure = false

  const report = {
    ok: false,
    seed,
    steps,
    sessionId: session.id,
    pageUrl: null,
    dataDir: session.dataDir,
    reproduceCommand,
    trace: [],
    failedStep: null,
    consoleErrorCount: 0,
    screenshot: null,
    startedAt: new Date().toISOString(),
    finishedAt: null,
    error: null,
  }

  const rng = mulberry32(seed)

  try {
    let backendExe = options.backendExe ? path.resolve(options.backendExe) : ''
    if (backendExe) {
      if (!fs.existsSync(backendExe) || !fs.statSync(backendExe).isFile()) {
        throw new Error(`--backend-exe 指向的文件不存在：${backendExe}`)
      }
      process.stdout.write(`[verify-ui-property] 复用侧车：${backendExe}\n`)
    } else {
      backendExe = buildBackend(session.tempDir)
    }

    const webPort = session.trackPort(await reserveLoopbackPort())
    const pageUrl = `http://127.0.0.1:${webPort}/`
    report.pageUrl = pageUrl

    harness = session.spawn(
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

    await setViewport(connection, 1280, 800)
    await addInitScript(connection, INIT_ERROR_CAPTURE_SCRIPT)
    await navigate(connection, pageUrl, { timeoutMs: 60_000 })
    await waitForReady(connection)

    // 首次加载后执行一次 reload，确保 Vite optimizeDeps 预构建稳定后再进入随机交互
    diagnostics.consoleErrors.length = 0
    diagnostics.pageErrors.length = 0
    await reload(connection, { ignoreCache: true })
    await waitForReady(connection)

    const initialSnapshot = await evaluate(connection, SNAPSHOT_EXPRESSION)
    validateInvariants(initialSnapshot, diagnostics, '初始加载')

    for (let step = 1; step <= steps; step += 1) {
      const action = pickWeightedAction(rng)
      const label = `第 ${step} 步 ${action}`
      const traceEntry = { step, action, params: null, result: null, invariants: null }
      try {
        if (action === 'fill_prompt') {
          const text = `属性探索 ${step} ${randomToken(rng, 8)}`
          traceEntry.params = { text }
          await fillSelector(connection, 'textarea', text)
          const value = await evaluate(connection, `document.querySelector('textarea')?.value ?? ''`)
          if (value !== text) throw new Error('提示词输入框写入后值不一致')
          traceEntry.result = { kind: 'fill_prompt', text }
        } else if (action === 'nudge_batch_count') {
          const direction = rng() < 0.5 ? -1 : 1
          traceEntry.params = { direction }
          await clickByAriaLabel(connection, direction > 0 ? '批量加一' : '批量减一')
          traceEntry.result = { kind: 'nudge_batch_count', direction }
        } else if (action === 'toggle_settings_or_tasks_panel') {
          const panel = rng() < 0.5 ? 'settings' : 'tasks'
          traceEntry.params = { panel }
          traceEntry.result = await runTogglePanel(connection, panel)
        } else if (action === 'press_navigation_key') {
          const key = pickFrom(rng, NAVIGATION_KEYS)
          traceEntry.params = { key }
          await pressKey(connection, key)
          traceEntry.result = { kind: action, key }
        } else if (action === 'resize_viewport') {
          const [width, height] = pickFrom(rng, VIEWPORTS)
          traceEntry.params = { width, height }
          await setViewport(connection, width, height)
          traceEntry.result = { kind: action, width, height }
        } else if (action === 'reload_page') {
          traceEntry.params = {}
          await reload(connection, { ignoreCache: true })
          traceEntry.result = await waitForReady(connection)
        } else {
          throw new Error(`未知动作：${action}`)
        }

        traceEntry.invariants = await evaluate(connection, SNAPSHOT_EXPRESSION)
        validateInvariants(traceEntry.invariants, diagnostics, label)
        report.trace.push(traceEntry)
      } catch (error) {
        traceEntry.error = String(error?.message || error)
        report.trace.push(traceEntry)
        report.failedStep = step
        throw error
      }
    }

    const screenshotBytes = await captureScreenshot(
      connection,
      path.join(session.evidenceDir, FINAL_SCREENSHOT),
    )
    report.screenshot = { file: FINAL_SCREENSHOT, bytes: screenshotBytes }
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
    session.writeEvidenceJson(REPORT_NAME, report)
    process.stdout.write(
      `[verify-ui-property] 全部通过：seed=${seed} steps=${steps} session=${session.id} screenshot=${screenshotBytes}B\n`,
    )
    return 0
  } catch (error) {
    keepOnFailure = true
    report.error = String(error?.message || error)
    if (connection) {
      try {
        const bytes = await captureScreenshot(
          connection,
          path.join(session.evidenceDir, FAILURE_SCREENSHOT),
        )
        report.screenshot = { file: FAILURE_SCREENSHOT, bytes }
      } catch (shotError) {
        process.stderr.write(`[verify-ui-property] 故障截图失败：${String(shotError?.message || shotError)}\n`)
      }
    }
    if (harness) {
      report.harnessStderrTail = harness.stderr().slice(-1500)
    }
    report.finishedAt = new Date().toISOString()
    const reportPath = session.writeEvidenceJson(REPORT_NAME, report)
    process.stderr.write(`[verify-ui-property] 探索失败：${report.error}\n`)
    if (report.harnessStderrTail) {
      process.stderr.write(`[verify-ui-property] harness 日志尾部：\n${report.harnessStderrTail}\n`)
    }
    process.stderr.write(`[verify-ui-property] 故障留证：${reportPath}\n`)
    process.stderr.write(`[verify-ui-property] 复现命令：${reproduceCommand}\n`)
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
      process.stderr.write(`[verify-ui-property] ${String(error?.message || error)}\n`)
      process.exitCode = 2
    })
}
