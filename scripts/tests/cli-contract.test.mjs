import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const testsDir = path.dirname(fileURLToPath(import.meta.url))
const appDir = path.resolve(testsDir, '..', '..')

function readJson(relPath) {
  return JSON.parse(readFileSync(path.join(appDir, relPath), 'utf8'))
}

function readText(relPath) {
  return readFileSync(path.join(appDir, relPath), 'utf8')
}

test('fw-aidraw 发布清单符合 Eucli CLI 发布清单严格白名单', () => {
  assert.equal(existsSync(path.join(appDir, 'eucli-cli.json')), true, '根目录缺少 eucli-cli.json')
  const manifest = readJson('eucli-cli.json')
  assert.equal(manifest.id, 'fw-aidraw')
  assert.equal(manifest.name, 'fw-aidraw')
  assert.equal(typeof manifest.description, 'string')
  assert.ok(manifest.description.trim().length > 0)
  assert.equal(manifest.versionSource, 'cli/release.json')
  assert.equal(manifest.package?.windowsExecutable, 'fw-aidraw.exe')
  assert.ok(Array.isArray(manifest.package?.include))
  assert.ok(manifest.package.include.includes('cli/README.md'))
  assert.deepEqual(manifest.verify?.versionArgs, ['--version'])

  for (const rel of manifest.package.include) {
    assert.equal(existsSync(path.join(appDir, rel)), true, `eucli-cli.json 引用的文件不存在: ${rel}`)
  }

  const release = readJson(manifest.versionSource)
  assert.match(String(release.version || ''), /^\d+\.\d+\.\d+$/)
})

test('cli 模块保持纯 Go 零第三方依赖且具备严格 Lint 配置', () => {
  const goMod = readText('cli/go.mod')
  assert.equal(/^\s*require\b/m.test(goMod), false, 'cli/go.mod 不允许引入第三方依赖')
  assert.equal(existsSync(path.join(appDir, 'cli/.golangci.yml')), true, '缺少 cli/.golangci.yml')
  assert.equal(existsSync(path.join(appDir, 'cli/cmd/fw-aidraw/main.go')), true, '缺少 fw-aidraw 入口')
})

test('构建、静态门禁、验证编排与忽略规则已完整接入 fw-aidraw', () => {
  const pkg = readJson('package.json')
  assert.equal(typeof pkg.scripts?.['build:cli'], 'string')
  assert.match(pkg.scripts['build:cli'], /fw-aidraw\.exe/)
  assert.equal(typeof pkg.scripts?.['test:cli'], 'string')

  const runManifest = readJson('eucli-run.json')
  assert.ok(Object.hasOwn(runManifest.actions, 'atom-test-cli'), '缺少 atom-test-cli 动作')
  assert.ok(Object.hasOwn(runManifest.actions, 'atom-test-cli-integration'), '缺少 atom-test-cli-integration 动作')
  assert.match(String(runManifest.actions['verify-unit']), /atom-test-cli/)
  assert.match(String(runManifest.actions['verify-unit']), /atom-test-cli-integration/)

  assert.ok(Object.hasOwn(runManifest.actions, 'atom-static-lint'), '缺少 atom-static-lint 动作')
  assert.match(String(runManifest.actions['atom-static-lint']), /verify-static-lint/)

  const staticLint = readText('.dev-tools/cmd/verify-static-lint/main.go')
  assert.match(staticLint, /discoverGoModules|go\.mod/)
  assert.match(staticLint, /golangci-lint/)

  const gitignore = readText('.gitignore')
  assert.match(gitignore, /cli\/\*\.exe/)

  const eslint = readText('eslint.config.mjs')
  assert.match(eslint, /'cli\/\*\*'/)
})
