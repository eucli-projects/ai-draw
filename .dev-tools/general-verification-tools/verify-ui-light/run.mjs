#!/usr/bin/env node
// verify-ui-light：轻量快检档界面验收原子（零外部依赖原生 CDP + 仓内自隔离会话）。
//
// 在临时隔离会话内编译（或复用）Go 侧车并拉起 dev-web-harness，用无头 Chromium/Edge
// 经原生 CDP 驱动真实页面，完成开发桥接端点校验、提示词输入、收藏夹保存、刷新持久化回环、
// 零控制台/未捕获异常校验与截图留证；结束后硬核验端口关闭、哨兵主目录全空与源码树零污染。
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
  reload,
  reserveLoopbackPort,
  resolveBrowserExecutable,
  samePath,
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
const REPORT_NAME = 'verify-ui-light.report.json'
const SCREENSHOT_NAME = 'ui-light-verified.png'

const HELP_TEXT = `轻量快检档界面自动化验收（verify-ui-light）

用法：
  node .dev-tools/general-verification-tools/verify-ui-light/run.mjs [选项]

选项：
  --backend-exe <path>  复用指定 ${SIDECAR_EXE_NAME}；缺省在临时隔离会话内现场编译
  -h, --help            显示本帮助
`

export function parseArgs(argv) {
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
  process.stdout.write('[verify-ui-light] 编译最新 Go 侧车到临时目录\n')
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
window.__aiDrawVerifyErrors = []
window.addEventListener('error', (event) => {
  window.__aiDrawVerifyErrors.push({ type: 'error', message: String(event.message || event.error || '') })
})
window.addEventListener('unhandledrejection', (event) => {
  window.__aiDrawVerifyErrors.push({ type: 'unhandledrejection', message: String(event.reason || '') })
})
`

const READY_EXPRESSION = `(() => {
  const alertFallback = document.querySelector('.bootFallback[role="alert"]')
  if (alertFallback) {
    return { error: String(alertFallback.innerText || '').slice(0, 600) }
  }
  const promptReady = !!document.querySelector('textarea')
  const settingsReady = !!document.querySelector('[aria-label="打开设置"]')
  const tasksReady = !!document.querySelector('[aria-label="打开任务列表"]')
  const loadingVisible = (document.body?.innerText || '').includes('加载中…')
  const ready = !document.querySelector('.bootFallback') && !loadingVisible && promptReady && settingsReady && tasksReady
  return { ready, promptReady, settingsReady, tasksReady }
})()`

const UNCAUGHT_ERRORS_EXPRESSION = `Array.isArray(window.__aiDrawVerifyErrors) ? window.__aiDrawVerifyErrors : []`

async function waitForWorkbenchReady(connection, label = '绘图工作台就绪') {
  return waitForCondition(
    label,
    async () => {
      const state = await evaluate(connection, READY_EXPRESSION)
      if (state?.error) throw new Error(`界面停留在启动错误页：${state.error}`)
      return state?.ready === true ? state : null
    },
    { timeoutMs: 60_000, intervalMs: 200 },
  )
}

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
      if (!response.ok) return null
      const contentType = String(response.headers.get('content-type') ?? '').toLowerCase()
      const cacheControl = String(response.headers.get('cache-control') ?? '')
      const endpoint = await response.json()
      const endpointUrl = String(endpoint?.url ?? '')
      const endpointToken = String(endpoint?.token ?? '')
      const endpointDataDir = String(endpoint?.dataDir ?? '')
      const valid =
        contentType.includes('application/json') &&
        cacheControl.toLowerCase().includes('no-store') &&
        endpointUrl.startsWith('ws://127.0.0.1:') &&
        endpointToken.length > 0 &&
        endpointDataDir.length > 0 &&
        samePath(endpointDataDir, dataDir)
      if (!valid) {
        throw new Error(`开发桥接端点校验失败：${JSON.stringify({ status: response.status, contentType, cacheControl, endpoint })}`)
      }
      return {
        status: response.status,
        contentType,
        cacheControl,
        url: endpointUrl,
        dataDir: endpointDataDir,
        tokenPresent: true,
      }
    },
    { timeoutMs: 60_000, intervalMs: 250 },
  )
}

async function runVerification(options) {
  const session = createSession('ai-draw-ui-light', { repoRoot: REPO_ROOT })
  let harness = null
  let browser = null
  let connection = null
  let diagnostics = null
  let keepOnFailure = false

  const marker = `ui-light-prompt-${session.id}`
  const report = {
    ok: false,
    sessionId: session.id,
    pageUrl: null,
    dataDir: session.dataDir,
    endpoint: null,
    checks: {},
    details: {},
    consoleErrors: [],
    uncaughtErrors: [],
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
      process.stdout.write(`[verify-ui-light] 复用侧车：${backendExe}\n`)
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

    const endpoint = await waitForDevEndpoint(webPort, session.dataDir, harness)
    const wsPort = Number(new URL(endpoint.url).port)
    if (Number.isInteger(wsPort) && wsPort > 0) session.trackPort(wsPort)
    report.endpoint = endpoint
    report.checks.devEndpoint = true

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
    await waitForWorkbenchReady(connection, '首次绘图工作台就绪')

    // 首次加载后执行一次 reload，等待 Vite optimizeDeps 预构建稳定后再开始交互
    diagnostics.consoleErrors.length = 0
    diagnostics.pageErrors.length = 0
    await reload(connection, { ignoreCache: true })
    report.details.boot = await waitForWorkbenchReady(connection, '重载后绘图工作台就绪')
    report.checks.bootReady = true

    // 输入提示词
    await fillSelector(connection, 'textarea', marker)
    const filledValue = await evaluate(connection, `document.querySelector('textarea')?.value ?? ''`)
    if (filledValue !== marker) throw new Error(`提示词输入框写入不一致：${filledValue}`)
    report.checks.promptFilled = true

    // 打开提示词收藏夹，等待初始 loadPromptLibrary 完成后原子点击添加按钮
    await clickByAriaLabel(connection, '打开提示词收藏夹')
    await waitForCondition(
      '提示词收藏夹加载完成并点击添加按钮',
      async () =>
        Boolean(
          await evaluate(
            connection,
            `(() => {
              const dialog = document.querySelector('[role="dialog"]')
              if (!dialog || (dialog.innerText || '').includes('加载中…')) return false
              const addBtn = dialog.querySelector('[aria-label="添加到当前收藏夹"]')
              const addFolderBtn = dialog.querySelector('[aria-label="新增收藏夹"]')
              if (!addBtn || !addFolderBtn) return false
              const folderPaper = addFolderBtn.closest('.MuiPaper-root')
              const folderButtons = folderPaper ? folderPaper.querySelectorAll('button:not([aria-label])') : []
              if (folderButtons.length === 0) return false
              addBtn.click()
              return true
            })()`,
          ),
        ),
      { timeoutMs: 20_000, intervalMs: 150 },
    )
    await waitForCondition(
      '新增收藏词输入框出现',
      async () => Boolean(await evaluate(connection, `!!document.querySelector('textarea[placeholder="输入要收藏的提示词…"]')`)),
      { timeoutMs: 15_000, intervalMs: 150 },
    )
    await fillSelector(connection, 'textarea[placeholder="输入要收藏的提示词…"]', marker)
    await waitForCondition(
      '添加按钮可点击并提交',
      async () =>
        Boolean(
          await evaluate(
            connection,
            `(() => {
              const btn = Array.from(document.querySelectorAll('button')).find(b => (b.textContent || '').trim() === '添加')
              if (!btn || btn.disabled) return false
              btn.click()
              return true
            })()`,
          ),
        ),
      { timeoutMs: 15_000, intervalMs: 150 },
    )
    await waitForCondition(
      '收藏词条目渲染',
      async () => Boolean(await evaluate(connection, `document.body.innerText.includes(${JSON.stringify(marker)})`)),
      { timeoutMs: 15_000, intervalMs: 150 },
    )
    report.checks.promptSaved = true

    // 刷新页面并复查持久化
    const uncaughtBeforeReload = await evaluate(connection, UNCAUGHT_ERRORS_EXPRESSION)
    await reload(connection, { ignoreCache: true })
    report.details.bootAfterReload = await waitForWorkbenchReady(connection, '刷新后绘图工作台就绪')
    await clickByAriaLabel(connection, '打开提示词收藏夹')
    await waitForCondition(
      '刷新后收藏词条目持久化',
      async () =>
        Boolean(
          await evaluate(
            connection,
            `(() => {
              const dialog = document.querySelector('[role="dialog"]')
              return !!dialog && !(dialog.innerText || '').includes('加载中…') && (dialog.innerText || '').includes(${JSON.stringify(marker)})
            })()`,
          ),
        ),
      { timeoutMs: 15_000, intervalMs: 150 },
    )
    report.checks.persistedAfterReload = true

    const uncaughtAfterReload = await evaluate(connection, UNCAUGHT_ERRORS_EXPRESSION)
    report.uncaughtErrors = [
      ...(Array.isArray(uncaughtBeforeReload) ? uncaughtBeforeReload : []),
      ...(Array.isArray(uncaughtAfterReload) ? uncaughtAfterReload : []),
      ...diagnostics.pageErrors,
    ]
    report.checks.noUncaughtErrors = report.uncaughtErrors.length === 0

    report.consoleErrors = diagnostics.consoleErrors.slice()
    report.checks.noConsoleErrors = report.consoleErrors.length === 0

    const screenshotBytes = await captureScreenshot(connection, path.join(session.evidenceDir, SCREENSHOT_NAME))
    report.screenshot = { file: SCREENSHOT_NAME, bytes: screenshotBytes }
    report.checks.screenshot = screenshotBytes > 1024

    const failedChecks = Object.entries(report.checks).filter(([, value]) => value !== true)
    if (failedChecks.length > 0) {
      throw new Error(`验收项未通过：${failedChecks.map(([name]) => name).join('、')}`)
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
    session.writeEvidenceJson(REPORT_NAME, report)
    process.stdout.write(
      `[verify-ui-light] 全部通过：session=${session.id} screenshot=${screenshotBytes}B\n`,
    )
    return 0
  } catch (error) {
    keepOnFailure = true
    report.error = String(error?.message || error)
    if (connection) {
      try {
        report.details.failureDom = await evaluate(
          connection,
          `({
            href: location.href,
            dialogCount: document.querySelectorAll('[role="dialog"]').length,
            ariaLabels: Array.from(document.querySelectorAll('[aria-label]')).map(el => el.getAttribute('aria-label')).slice(0, 40),
          })`,
        )
      } catch {}
    }
    if (harness) {
      report.details.harnessStderrTail = harness.stderr().slice(-1500)
    }
    report.finishedAt = new Date().toISOString()
    const reportPath = session.writeEvidenceJson(REPORT_NAME, report)
    process.stderr.write(`[verify-ui-light] 验收失败：${report.error}\n`)
    if (report.details.failureDom) {
      process.stderr.write(`[verify-ui-light] DOM 诊断：${JSON.stringify(report.details.failureDom)}\n`)
    }
    if (report.details.harnessStderrTail) {
      process.stderr.write(`[verify-ui-light] harness 日志尾部：\n${report.details.harnessStderrTail}\n`)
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

const isDirectRun =
  process.argv[1] !== undefined &&
  pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url

if (isDirectRun) {
  main(process.argv.slice(2))
    .then((code) => {
      process.exitCode = code
    })
    .catch((error) => {
      process.stderr.write(`[verify-ui-light] ${String(error?.message || error)}\n`)
      process.exitCode = 2
    })
}
