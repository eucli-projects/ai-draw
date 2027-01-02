> 归属：[仓库总入口](../README.md)

# `.dev-tools`：开发工具、纯 Go 治理底座与分支适配器

本目录与产品源码及正式发版链路物理隔离。通用测试与治理底座对齐 `eucli-test-base@0.11.1`（纯标准库 Go 模块 `ai-draw-devtools`，零第三方依赖）；前端/Rust 静态检查插槽、`ai-draw` 业务造数器、原生 CDP 界面与桌面实机验证插件及 `dev-preview` 挂载在同一隔离区内协同工作。

## 目录导航

| 模块 / 工具 / 配置 | 干嘛的 | 什么时候必读 |
| --- | --- | --- |
| `adapter.toml`（契约 4） | 声明 `eucli-cf` 开分支时由 `launch/launch.example.json` 渲染 `launch/launch.local.json` | 调整开分支自动生成规则时（详见 [launch/README.md](../launch/README.md)） |
| [common/](common/README.md) | 纯 Go 零依赖公共底座（自隔离、进程树、造数引擎、CI 路由、动作编排、预览与占位原语）与原生 CDP 支撑（`node-cdp/`） | 新增或扩展验证原子、业务造数主题与 CDP 脚本时 |
| [cmd/run-actions/](cmd/run-actions/README.md) | 跨平台读取 `eucli-run.json` 顺序或有界并行编排薄封装动作 | 本地或云端 CI 触发组合验证入口时 |
| [cmd/ci-route/](cmd/ci-route/README.md) | 将重型验证默认路由到云端 CI（结束后自动归档日志）并保留 `*-local` 离线兜底 | 触发 `verify-all` / `verify-instances` 时 |
| [cmd/ci-logs/](cmd/ci-logs/README.md) | 云端测试与发版运行日志本机 100 次滚动归档工具（`ci-logs-sync`） | 增量补拉最近 100 次云端日志与汇总索引用于定期复盘时 |
| [cmd/eucli-testdata/](cmd/eucli-testdata/README.md) | **推荐日常开发与排障使用**：纯 Go 通用造数底座命令（`list` / `generate` / `clean`） | 校验 Go 造数底座契约与路径守卫时 |
| [eucli-testdata/](eucli-testdata/README.md) | `ai-draw` 业务测试数据生成器（`fresh-empty` / `showcase` / `stress-gallery` / `custom-inject` / `corrupt-and-legacy`） | 铺设可复现业务客户端测试数据时 |
| [cmd/verify-doc-check/](cmd/verify-doc-check/README.md) | `edm` 严格一跳文档体检原子与双项负向反证 | 验证文档树零死链与一跳直达时 |
| [cmd/verify-secret-scan/](cmd/verify-secret-scan/README.md) | `gitleaks` 三模式脱敏密钥扫描原子与陷阱反证 | 验证工作区、暂存区与全历史零凭据泄露时 |
| [cmd/verify-static-lint/](cmd/verify-static-lint/README.md) | Go 静态门禁原子（`gofmt` + `go build` + `go vet` + `golangci-lint`） | 验证 `.dev-tools`、`backend-go` 与 `cli` Go 代码门禁时 |
| [cmd/verify-ssot/](cmd/verify-ssot/README.md) | 跨清单版本一致性通用基线与单一事实源按仓定制引导原子 | 校验多清单版本单一事实源并核查跨边界一致性时 |
| [cmd/verify-lint-baseline/](cmd/verify-lint-baseline/README.md) | 递归多栈（Rust/TS/Python）严格 Lint 配置基线（`LINT-09/10/11`）与定制引导原子 | 核对多栈严格 Lint 配置与扩展覆盖时 |
| [cmd/verify-timeout-baseline/](cmd/verify-timeout-baseline/README.md) | 全仓 Go 与 JS/TS 一刀切硬编码超时基线（`AP-01`）与定制引导原子 | 拦截裸写硬编码超时字面量并核查跨语言超时与活性管理时 |
| [cmd/verify-test-system/](cmd/verify-test-system/README.md) | 测试与治理体系合规元自检原子（含 `SIZE-01`、`CI-01/02`、`ISO-02`、`TPL-01`） | 校验仓库测试体系自身是否遵守全部硬规范时 |
| [cmd/verify-isolation/](cmd/verify-isolation/README.md) | 底座自隔离会话、并发、锁/端口冲突与孙进程树清零验收原子 | 校验 Go 隔离底座与零污染承诺时 |
| [cmd/verify-testdata/](cmd/verify-testdata/README.md) | 造数目录与确定性/增量/守卫/回收验收及模板基线定制引导原子（含 `--static` 快检与 `--json`） | 校验 Go 造数框架契约并在快检/全检中提醒接入业务造数主题时 |
| [cmd/verify-repro-build/](cmd/verify-repro-build/README.md) | 双目录独立缓存逐字节 SHA-256 可复现构建验收原子（默认核验 `backend-go` 侧车） | 校验构建可复现性与工作区零污染时 |
| [cmd/verify-benchmark/](cmd/verify-benchmark/README.md) | 预热多轮中位数/P95 与基线回归性能验收原子 | 验证绝对耗时上限或防止性能静默退化时 |
| [dev-preview/](dev-preview/README.md) | 按测试数据预设一键拉起隔离桌面预览、自动分配 CDP 端口与退出自动回收 | 需要快速看本地桌面效果或联调时 |
| [general-verification-tools/](general-verification-tools/README.md) | 前端/Rust 静态检查插槽、真实侧车/桌面隔离、真实侧车造数 RPC、原生 CDP 界面与静默桌面实机验收插件 | 单独调用应用级验证插件或扩展验收链路时 |

## 按仓保留的待落地占位入口

以下 3 个可运行占位入口接入 `verify-placeholders` 与 `verify-instances-local`，待对应专题落地自动化门禁后替换为正式实现：

| 占位入口 | 对应场景 |
| --- | --- |
| [cmd/verify-build-cache/](cmd/verify-build-cache/README.md) | 云端构建缓存配置与同仓互通 |
| [cmd/verify-path-centralization/](cmd/verify-path-centralization/README.md) | 路径与文件名函数化归口（去硬拼接） |
| [cmd/verify-visual-tokens/](cmd/verify-visual-tokens/README.md) | 视觉色号与间距设计令牌化（去硬编码） |

## 自测

```powershell
go -C .dev-tools test -count=1 ./...
go -C .dev-tools run ./cmd/run-actions --root .. atom-test-app-plugins
```

<!-- edm-dep: .dev-tools/adapter.toml @ 964d7297fc7e -->
