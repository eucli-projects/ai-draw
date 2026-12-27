> 归属：[应用级验证插件](../README.md)

# verify-desktop-silent：完整静默实机档桌面验收

基于仓内零依赖底座 `.dev-tools/common/node-cdp/` 在临时隔离目录复制已装配桌面包，直接以 CLI 参数（`--instance`、`--data-dir`、`--cdp-port`、`--fw-launched --fw-action hide`）静默拉起真实 Tauri 客户端（`ai-draw-app.exe`）与 WebView2 远程调试端口，再通过原生 CDP 与 Win32 进程/窗口探针做真机运行时断言。

## 怎么跑

```powershell
node .dev-tools/general-verification-tools/verify-desktop-silent/run.mjs
# 或通过仓根动作清单：
go -C .dev-tools run ./cmd/run-actions --root .. atom-desktop-silent
```

可选参数：`--app-dir <dir>`、`--build-if-missing`、`-h/--help`。默认自动探测 `dist-app/v5-windows/package` 或 `dist-app/v5-windows-dev/package`。

## 校验项

1. 源应用目录只读，副本、数据、临时与证据目录全部落在隔离临时会话；
2. 毒化 `WEBVIEW2_USER_DATA_FOLDER` 环境变量，断言 `msedgewebview2.exe` 仅使用 `<dataDir>/webview2` 且毒化目录未被创建；
3. Win32 探针断言顶层可见应用窗口为 0、`Tauri Window` 隐藏且进程无可见主窗口句柄；
4. 原生 CDP 接入 WebView2，验证 `window.__TAURI_INTERNALS__`、绘图工作台就绪、0 控制台错误、0 未捕获异常；
5. 验证 `single-instance.json` 收口在 `<dataDir>/single-instance.json`，哨兵主目录零越界；
6. 停机后硬核验残留进程归零、CDP 端口关闭、源码树零改动。
