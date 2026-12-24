> 归属：[开发工具](../README.md)

# general-verification-tools：长期验证原子

本目录存放 `ai-draw` 的长期验证工具，一个工具一个子目录。全部工具可独立直调，并由仓根 `eucli-run.json` 的薄封装按动作名自由叠层：底层原子只做一件事，上层封装只做串行编排，支持任意多层嵌套。全部真机与界面验收直接基于仓内零依赖底座 [`.dev-tools/common/localinst/`](../common/README.md) 与原生 CDP 驱动，本机与云端 CI 共享同一套实现。

## 原子清单

| 原子 | 入口 | 职责 |
| --- | --- | --- |
| [`verify-static-lint`](verify-static-lint/README.md) | `node .dev-tools/general-verification-tools/verify-static-lint/run.mjs` | 三语言统一静态检查：`tsc --noEmit`、`eslint .`、Go `golangci-lint`、Rust `cargo clippy -- -D warnings`；`--rust-test` 复用同一零污染保护执行 Rust 单测 |
| [`verify-secret-scan`](verify-secret-scan/README.md) | `node .dev-tools/general-verification-tools/verify-secret-scan/run.mjs` | 静态密钥扫描：以仓根 `.gitleaks.toml`（继承上游默认规则集）扫描工作树、暂存区与全量历史，命中内容强制脱敏 |
| [`verify-doc-check`](verify-doc-check/README.md) | `node .dev-tools/general-verification-tools/verify-doc-check/run.mjs` | 静态文档体检：基于 `edm` 校验死链、野文档、根 `README.md` 一跳直达硬门禁（`depth-exceeded`）与全部 Git 依赖锚点 |
| [`verify-isolation`](verify-isolation/README.md) | `node .dev-tools/general-verification-tools/verify-isolation/run.mjs` | 完整隔离自检器：同机双实例并发隔离（侧车 + 桌面）、数据目录锁冲突、端口冲突、参数优先级（`CLI > Env > launch.local.json > 默认值`）、哨兵零越界与停机清零 |
| [`verify-testdata`](verify-testdata/README.md) | `node .dev-tools/general-verification-tools/verify-testdata/run.mjs` | 测试数据真机验收：仓内自隔离会话 + 真实 Go 本地侧车 + 真实 WebSocket RPC，覆盖 `showcase` 预设、增量注入、冻结异常样本反证与 `clean` 安全回收 |
| [`verify-ui-light`](verify-ui-light/README.md) | `node .dev-tools/general-verification-tools/verify-ui-light/run.mjs` | 轻量快检档界面验收：仓内自隔离会话拉起 Go 侧车与 Vite 开发服务器，无头原生 CDP 完成真实交互与持久化回环 |
| [`verify-ui-property`](verify-ui-property/README.md) | `node .dev-tools/general-verification-tools/verify-ui-property/run.mjs` | 界面级随机属性探索：确定性伪随机序列经无头原生 CDP 连续多步交互，逐步校验工作台挂载、批量计数与异常计数 |
| [`verify-desktop-silent`](verify-desktop-silent/README.md) | `node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs` | 完整静默实机档验收：隔离临时目录复制桌面副本，CLI 参数静默启动 Tauri + WebView2，原生 CDP 核验隐藏窗口、隔离目录与进程树清零 |

## `eucli-run` 封装入口

下列封装均通过 `node scripts/run-eucli-actions.mjs <动作名>` 直接驱动（与 GitHub Actions 云端 CI 共享同一入口），也可通过 `eucli-run` 调用：

| 封装 | 串行动作 | 用途 |
| --- | --- | --- |
| `verify-static` | `atom-static-lint` → `atom-secret-scan` → `atom-doc-check` → `atom-version-check` | 静态检查、密钥扫描、文档一跳门禁与版本一致性 |
| `verify-unit` | `atom-test-build` → `atom-test-unit` → `atom-test-go` → `atom-test-cli` → `atom-test-cli-integration` → `atom-test-rust` → `atom-test-property` → `atom-test-testdata` → `atom-test-secret-scan` → `atom-test-doc-check` → `atom-test-localinst` → `atom-test-ci-route` → `atom-test-dev-preview` | 全部单测（含独立 CLI 单测与集成测试、属性测试、测试数据、密钥扫描、文档体检、自隔离底座、`ci-route` 与 `dev-preview` 离线单测） |
| `verify-ui-fast` | `atom-ui-light` → `atom-ui-property` | 界面快检双档：确定性交互回环 + 随机属性探索 |
| `verify-instances` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 执行真机自隔离闭环验收 |
| `verify-instances-local` | `atom-verify-isolation` → `atom-inst-testdata` → `verify-ui-fast` → `atom-desktop-silent` | 本机兜底与 Windows 云端 CI 实际执行的真机自隔离闭环：双实例隔离自检、测试数据真机 RPC、界面快检双档与桌面静默实机 |
| `verify-fast` | `verify-static` → `atom-test-property` → `atom-test-cli` → `atom-test-cli-integration` → `atom-ui-light` | 提交前快检：静态检查、属性测试、CLI 端到端与界面快检 |
| `verify-all` | `ci-route`（默认路由至云端 CI） | 默认接管/触发云端 CI 执行整仓全量验收 |
| `verify-all-local` | `verify-static` → `verify-unit` → `verify-instances-local` | 本机兜底的整仓全量闭环：静态检查、全部单测与真机自隔离验收 |

自隔离与真机验收动作：

- `atom-test-localinst`：仓内自隔离底座（[`.dev-tools/common/localinst/`](../common/README.md)）与 `verify-isolation` 的单测；
- `atom-test-dev-preview`：本地隔离预览启动器（[`.dev-tools/dev-preview/`](../dev-preview/README.md)）离线单测；
- `dev-preview`：一键拉起本地隔离桌面预览实例（详见 [`dev-preview/README.md`](../dev-preview/README.md)）；
- `atom-verify-isolation`：同机双实例并发隔离、锁冲突、端口冲突与参数覆盖优先级自检；
- `atom-test-testdata`：`eucli-testdata` 生成器单测与 `verify-testdata` 辅助断言单测；
- `atom-inst-testdata`：仓内自隔离会话 + 真实本地侧车的测试数据端到端验收；
- `testdata-list`：列出生成器当前挂载的全部预设与主题；
- `atom-ui-light`：经 `scripts/dev-web-harness.mjs` 托管 Go 侧车与 Vite，无头原生 CDP 驱动真实页面完成交互与持久化回环；
- `atom-ui-property`：同一轻量档下以确定性伪随机序列连续执行多步界面动作，逐步校验硬不变量并留存动作轨迹；
- `atom-desktop-silent`：在隔离临时目录复制并静默启动真实 Tauri 客户端，完成隐藏窗口、真机原生 CDP、隔离目录与进程树清零核验。

在仓库根直接运行封装（本地与云端共享同一执行器）：

```powershell
node scripts/run-eucli-actions.mjs --list
node scripts/run-eucli-actions.mjs verify-static
node scripts/run-eucli-actions.mjs verify-unit
node scripts/run-eucli-actions.mjs verify-instances        # 默认路由至云端 CI
node scripts/run-eucli-actions.mjs verify-instances-local  # 显式本机兜底
```

封装统一由零依赖的 `scripts/run-eucli-actions.mjs` 驱动：只按动作名读取 `eucli-run.json` 顺序执行并透传退出码，支持多层嵌套封装并通过调用栈环境变量拒绝循环引用。

<!-- edm-dep: eucli-run.json @ aaca97daf823 -->
