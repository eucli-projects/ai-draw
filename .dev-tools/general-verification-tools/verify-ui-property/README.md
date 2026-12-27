> 归属：[应用级验证插件](../README.md)

# verify-ui-property：界面级随机属性探索

在仓内自隔离会话（`.dev-tools/common/node-cdp/`）中拉起 Go 侧车与 Vite 开发服务器（`scripts/dev-web-harness.mjs`），以确定性 Mulberry32 伪随机序列驱动无头 Chromium/Edge（原生 CDP）连续执行界面动作，并在每一步后校验硬不变量。

## 怎么跑

```powershell
node .dev-tools/general-verification-tools/verify-ui-property/run.mjs
# 指定种子与步数复现：
node .dev-tools/general-verification-tools/verify-ui-property/run.mjs --seed 20261210 --steps 24
# 或通过仓根动作清单：
go -C .dev-tools run ./cmd/run-actions --root .. atom-ui-property
```

可选参数：`--seed <safeInt>`、`--steps <1..500>`、`--backend-exe <path>`、`-h/--help`。

## 动作空间与硬不变量

- 动作空间：输入提示词（`fill_prompt`）、增减批量计数（`nudge_batch_count`）、开关设置/任务面板（`toggle_settings_or_tasks_panel`）、方向与翻页按键（`press_navigation_key`）、视口缩放（`resize_viewport`）、刷新重载（`reload_page`）。
- 每步硬不变量：不回落 `.bootFallback`、绘图工作台持续挂载、批量计数严格位于 `1..20`、0 控制台错误、0 未捕获异常。
- 结束核验：终态截图 > 1KB、端口关闭、哨兵主目录全空、源码树零改动；失败时自动留存故障截图、动作轨迹报告与精确复现命令。
