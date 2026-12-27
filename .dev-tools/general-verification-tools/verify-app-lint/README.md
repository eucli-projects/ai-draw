> 归属：[应用验证插件](../README.md)

# `verify-app-lint`：前端与 Rust 静态检查插槽

负责 `ai-draw` 前端与 Rust 桌面壳的静态检查与 Rust 单测（Go 模块静态门禁统一由 [verify-static-lint](../../cmd/verify-static-lint/README.md) 覆盖，自动覆盖 `.dev-tools`、`backend-go` 与 `cli`）。

## 入口

```powershell
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs
node .dev-tools/general-verification-tools/verify-app-lint/run.mjs --rust-test
```

## 覆盖范围

1. `pnpm run typecheck`（`tsc --noEmit -p tsconfig.json`）
2. `pnpm run lint`（ESLint v9 类型感知配置：禁空 `catch`、`@typescript-eslint/no-floating-promises` 及渲染层治理规则）
3. `cargo clippy --manifest-path src-tauri/Cargo.toml --all-targets -- -D warnings`（激活 `src-tauri/Cargo.toml` `[lints.clippy]` 全部 `deny` 规则，附 `src-tauri/gen/schemas/*.json` 零污染快照恢复、临时占位自动回收与 Windows MAX_PATH 自动规避）
4. `--rust-test`：复用同一套零污染保护执行 `cargo test --manifest-path src-tauri/Cargo.toml`
