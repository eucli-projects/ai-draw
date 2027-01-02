> 归属：[开发工具总索引](../README.md)

# general-verification-tools：应用级验证插件原子

本目录存放 `ai-draw` 的前端/Rust 静态检查插槽与原生 CDP 真机/桌面验收插件，一个插件一个子目录，与纯 Go 基础底座（[`.dev-tools/cmd/`](../README.md)）共同受仓根 `eucli-run.json` 编排。全部真机与界面验收直接基于仓内零依赖原生 CDP 支撑 [`.dev-tools/common/node-cdp/`](../common/README.md)，本机与云端 CI 共享同一套实现。

## 插件清单

| 插件原子 | 入口 | 职责 |
| --- | --- | --- |
| [`verify-app-lint`](verify-app-lint/README.md) | `node .dev-tools/general-verification-tools/verify-app-lint/run.mjs` | 前端与 Rust 静态检查插槽：`tsc --noEmit`、类型感知 `eslint .`、Rust `cargo clippy -- -D warnings`；`--rust-test` 复用零污染保护执行 Rust 单测 |
| [`verify-app-isolation`](verify-app-isolation/README.md) | `node .dev-tools/general-verification-tools/verify-app-isolation/run.mjs` | 真实侧车与桌面双开隔离自检器：同机双实例并发隔离、数据目录锁冲突（`AI_DRAW_DATA_DIR_IN_USE`）、端口冲突、参数优先级、哨兵零越界与停机清零 |
| [`verify-app-testdata`](verify-app-testdata/README.md) | `node .dev-tools/general-verification-tools/verify-app-testdata/run.mjs` | 业务测试数据真机验收：隔离会话 + 真实 Go 本地侧车 + 真实 WebSocket RPC，覆盖 `showcase` 预设、增量注入、冻结异常样本反证与 `clean` 安全回收 |
| [`verify-ui-light`](verify-ui-light/README.md) | `node .dev-tools/general-verification-tools/verify-ui-light/run.mjs` | 轻量快检档界面验收：仓内自隔离会话拉起 Go 侧车与 Vite 开发服务器，无头原生 CDP 完成真实交互与持久化回环 |
| [`verify-ui-property`](verify-ui-property/README.md) | `node .dev-tools/general-verification-tools/verify-ui-property/run.mjs` | 界面级随机属性探索：确定性伪随机序列经无头原生 CDP 连续多步交互，逐步校验工作台挂载、批量计数与异常计数 |
| [`verify-desktop-silent`](verify-desktop-silent/README.md) | `node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs` | 完整静默实机档验收：隔离临时目录复制桌面副本，CLI 参数静默启动 Tauri + WebView2，原生 CDP 核验隐藏窗口、隔离目录与进程树清零 |

## `eucli-run` 封装入口

下列封装均通过 `go -C .dev-tools run ./cmd/run-actions --root .. <动作名>` 直接驱动（与 GitHub Actions 云端 CI 共享同一入口），也可通过 `eucli-run` 调用：

| 封装 | 串行动作 | 用途 |
| --- | --- | --- |
| `verify-static-readonly` | 并行 `atom-static-lint`、`atom-secret-scan`、`atom-doc-check`、`atom-verify-ssot`、`atom-verify-lint-baseline`、`atom-verify-timeout-baseline`、`atom-verify-testdata-static`、`atom-test-system`、`atom-version-check` | 全栈只读静态门禁、密钥扫描、文档一跳门禁、四颗通用基线原子、元自检与版本一致性 |
| `verify-static` | `verify-static-readonly` → `atom-app-lint` | 先并行只读静态门禁，再串行执行前端与 Rust Lint |
| `verify-unit` | `atom-test-devtools` → `atom-test-go` → `atom-test-cli` → `atom-test-cli-integration` → `atom-test-rust` → `atom-test-build` → `atom-test-unit` → `atom-test-property` → `atom-test-app-plugins` | 全部单测（含 Go 治理底座、Go 侧车、独立 CLI 单测与集成测试、Rust、前端单测与属性测试及全部应用插件离线单测） |
| `verify-ui-fast` | `atom-ui-light` → `atom-ui-property` | 界面快检双档：确定性交互回环 + 随机属性探索 |
| `verify-fast` | `verify-static` → `verify-unit` | 本地快速全检：全栈静态治理门禁 + 全部单测与集成/属性测试 |
| `verify-placeholders` | `atom-verify-build-cache` → `atom-verify-path-centralization` → `atom-verify-visual-tokens` | 输出本仓保留的 3 个待落地专题占位引导清单 |
| `verify-instances` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 执行全量真机自隔离闭环验收 |
| `verify-instances-local` | `atom-verify-isolation` → `atom-verify-testdata` → `atom-verify-repro-build` → `atom-verify-benchmark` → `verify-placeholders` → `atom-app-isolation` → `atom-app-testdata` → `verify-ui-fast` → `atom-desktop-silent` | 本机兜底与 Windows 云端 CI 实际执行的底座 + 应用全量真机自隔离闭环 |
| `verify-all` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 执行整仓全量验收 |
| `verify-all-local` | `verify-static` → `verify-unit` → `verify-instances-local` | 本机兜底的整仓全量闭环：静态门禁、全部单测与全量真机自隔离验收 |

在仓库根直接运行封装（本地与云端共享同一执行器）：

```powershell
go -C .dev-tools run ./cmd/run-actions --root .. --list
go -C .dev-tools run ./cmd/run-actions --root .. verify-static
go -C .dev-tools run ./cmd/run-actions --root .. verify-unit
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
go -C .dev-tools run ./cmd/run-actions --root .. verify-instances        # 默认路由至云端 CI
go -C .dev-tools run ./cmd/run-actions --root .. verify-instances-local  # 显式本机兜底
```

<!-- edm-dep: eucli-run.json @ 90817a91ae23 -->
