> 归属：[应用级验证插件](../README.md)

# verify-ui-light：轻量快检档界面验收

在仓内自隔离会话（`.dev-tools/common/node-cdp/`）中拉起 Go 侧车与 Vite 开发服务器（`scripts/dev-web-harness.mjs`），用无头 Chromium/Edge 经原生 CDP 驱动真实页面完成核心交互与持久化回环，无需任何外部租约服务或 Playwright 依赖。

## 怎么跑

```powershell
node .dev-tools/general-verification-tools/verify-ui-light/run.mjs
# 或通过仓根动作清单：
go -C .dev-tools run ./cmd/run-actions --root .. atom-ui-light
```

可选参数：`--backend-exe <path>`（复用已编译的 Go 侧车；缺省现场编译到临时隔离目录）、`-h/--help`。

## 校验项

1. 校验 `http://127.0.0.1:<webPort>/__ai_draw_dev_endpoint` 返回 `200`、`application/json`、`Cache-Control: no-store` 且 `dataDir` 与隔离会话一致；
2. 驱动无头浏览器等待绘图工作台就绪（无启动错误页）；
3. 写入提示词、打开提示词收藏夹、添加新条目并验证立即渲染；
4. 刷新页面后复查收藏词条目持久化；
5. 断言 0 控制台错误、0 未捕获页面异常，保存大于 1KB 的验证截图；
6. 停机后硬核验端口关闭、哨兵主目录全空、源码工作区 `git status` 零改动。
