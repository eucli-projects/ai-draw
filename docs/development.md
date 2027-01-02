> 归属：[文档总索引](README.md)

# 开发、构建与测试

本应用采用 Tauri v2（Rust）+ React/Vite（pnpm）+ Go sidecar + 独立 Go CLI（`fw-aidraw`）架构。完整脚本清单以 `package.json` 为准，应用声明以 `fw-app.json` 为准。

如需自定义输出目录或多实例并行调试，先看 [dev/README.md](../dev/README.md) 与 [launch/README.md](../launch/README.md)。

## 常用开发与构建入口

```powershell
pnpm run tauri:dev           # 开发启动（前端端口按 launch/launch.local.json 对齐）
pnpm run build:backend       # 编译 Go sidecar
pnpm run build:cli           # 编译独立外部控制 CLI（cli/fw-aidraw.exe）
pnpm run test:cli            # 运行独立 CLI 单元测试
pnpm run build:ui            # backend + vite + resources
pnpm run build:app:dev       # 装配开发态程序目录
pnpm run build:app           # 装配正式态程序目录
pnpm run apps:version:check  # 校验版本号一致性
```

## 自动化验证

本地与云端共享同一套基于仓根 `eucli-run.json` 的动作清单，既可以通过 `eucli-run` 调用，也可以直接通过仓库内置的纯 Go 跨平台动作执行器（[`.dev-tools/cmd/run-actions/`](../.dev-tools/cmd/run-actions/README.md)）运行：

| 命令 | 用途 |
| --- | --- |
| `go -C .dev-tools run ./cmd/run-actions --root .. --list` | 查看全部可用动作名 |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-static` | 静态门禁：先并行执行只读门禁 `verify-static-readonly`（Go Lint、密钥扫描、文档一跳门禁、SSOT/Lint/超时/`verify-testdata --static` 四颗基线原子、测试体系元自检与版本一致性），再串行执行前端/Rust Lint（`atom-app-lint`） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-unit` | 全量单测与属性测试（Go 治理底座、Go 侧车、独立 CLI 单测与集成测试、Rust、前端单测/属性测试及全部应用插件离线单测） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-fast` | 本地快速全检：`verify-static` → `verify-unit` |
| `go -C .dev-tools run ./cmd/run-actions --root .. dev-preview` | 一键拉起本地隔离桌面预览实例（详情见 [`.dev-tools/dev-preview/README.md`](../.dev-tools/dev-preview/README.md)） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-instances` | 默认路由到云端 CI 执行全量真机实例验收（未提交/未推送时拦截并提示） |
| `go -C .dev-tools run ./cmd/run-actions --root .. verify-instances-local` | 本机兜底：Go 底座自隔离/造数/可复现构建/性能基准 + 占位提示 + 应用真机隔离/造数 RPC/界面快检与属性探索/静默桌面实机 |
| `go -C .dev-tools run ./cmd/run-actions --root .. package` | 正式编译并装配 Windows 商店基础成品包（zip） |
| `go -C .dev-tools run ./cmd/run-actions --root .. ci-status` | 查看最近 5 次云端 CI 运行状态（`gh run list --limit 5`） |
| `go -C .dev-tools run ./cmd/run-actions --root .. ci-watch` | 以 30 秒间隔观察云端 CI 直到结束并透传退出码（`gh run watch --interval 30 --exit-status`） |
| `go -C .dev-tools run ./cmd/run-actions --root .. ci-logs-sync` | 增量同步最近 100 次云端测试与发版运行日志及耗时索引（单仓落 `.ci-logs/`，多分支开发空间落外层 `runtime/ci-logs/`） |
| `eucli-run run ai-draw verify-all` | 默认路由到云端 CI 执行整仓全量验收（复用已有结果或按 30 秒间隔接管） |
| `eucli-run run ai-draw verify-all-local` | 本机兜底：整仓全量验收（`verify-static` → `verify-unit` → `verify-instances-local`） |
| `eucli-run run ai-draw testdata-list` | 查看业务测试数据生成器预设与主题清单 |

底层 `atom-*` 原子可单独直调，上层 `verify-*` 只按动作名做自由叠层封装；真实契约与完整动作清单以 [eucli-run.json](../eucli-run.json) 为准。各组件的参数细节与产物说明由各工具自述，导航如下：

- [.dev-tools：开发工具、纯 Go 治理底座与分支适配器](../.dev-tools/README.md)
- [dev-preview：本地隔离预览启动器](../.dev-tools/dev-preview/README.md)
- [common：纯 Go 公共底座与原生 CDP 共享支撑](../.dev-tools/common/README.md)
- [ci-route：默认云端 CI 路由器](../.dev-tools/cmd/ci-route/README.md)
- [ci-logs：云端运行日志 100 次滚动归档工具](../.dev-tools/cmd/ci-logs/README.md)
- [general-verification-tools：应用级验证插件原子](../.dev-tools/general-verification-tools/README.md)
- [eucli-testdata：业务测试数据生成器](../.dev-tools/eucli-testdata/README.md)

## Windows 云端 CI 与分支协作流

仓库通过 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) 在 GitHub Actions `windows-latest` 上运行薄外壳云端验证（直接调用 `go -C .dev-tools run ./cmd/run-actions --root ..`）：

- **云端自动执行**：`verify-static` → `verify-unit` → `package`（Windows 正式编译、元数据核验与成品 zip 打包）→ `verify-instances-local`（底座自隔离/造数/可复现构建/性能基准 + 占位提示 + 应用真机双实例隔离、业务测试数据 RPC 验收、无头原生 CDP 界面快检与属性探索、静默桌面实机验收，避免触发 `ci-route` 防递归守卫）→ 上传 14 天构建产物。同时由独立轻量工作流 [`.github/workflows/doc-check.yml`](../.github/workflows/doc-check.yml) 调用 `eucli-doc-manager` 共享可复用工作流在十余秒内完成严格文档体检（纯 `**/*.md` 文档变更自动跳过重型 `ci.yml`）。
- **零外部租约依赖**：底座与实机验收直接由仓内零依赖隔离底座（Go `.dev-tools/common/localinst/` + Node `.dev-tools/common/node-cdp/`）驱动，本地与云端 CI 共享同一套入口与隔离边界。

推荐日常协作流程：

```powershell
# 1. 从最新 main 开独立开发分支（main 保持干净，不直接提交）
git switch main
git pull --ff-only
git switch -c feat/your-feature

# 2. 本地改完后推分支并向 main 发起 PR，自动触发云端 Windows CI 全检与打包
git push -u origin feat/your-feature
gh pr create --base main --head feat/your-feature
go -C .dev-tools run ./cmd/run-actions --root .. ci-status   # 查看最近 5 次云端运行
gh run watch --interval 30 --exit-status                     # 或运行 ci-watch

# 3. 确认云端全绿后经审阅合入 main 并删除分支
```

<!-- edm-dep: package.json @ e9c2c8273ad3 -->
<!-- edm-dep: fw-app.json @ 7a4f3f94c433 -->
<!-- edm-dep: eucli-run.json @ 90817a91ae23 -->
