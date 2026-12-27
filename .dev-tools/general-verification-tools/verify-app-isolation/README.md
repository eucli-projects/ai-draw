> 归属：[应用级验证插件](../README.md)

# verify-app-isolation：真实侧车与桌面双开隔离自检器

无需外部租约服务，直接基于仓内零依赖底座 `.dev-tools/common/node-cdp/` 同机并发拉起多份真实实例，自动验证 `ai-draw` 的自隔离能力与边界是否完整。本机与 GitHub Actions Windows CI 共用同一入口。

## 怎么跑

```powershell
node .dev-tools/general-verification-tools/verify-app-isolation/run.mjs
# 或通过仓根动作清单：
go -C .dev-tools run ./cmd/run-actions --root .. atom-app-isolation
```

可选参数：`--backend-exe <path>`、`--app-dir <dir>`、`--build-if-missing`、`--sidecar-only`、`-h/--help`。

## 校验的硬事实

1. **同机双实例并发隔离**：同时拉起双 Go 侧车（及 Windows 真机双桌面实例），校验动态端口独立、数据目录与输出目录独立、跨实例令牌返回 `401`、写操作零串扰、`single-instance.json` 与 `webview2/` 严格收口在各自 `--data-dir` 内且 0 可见窗口。
2. **数据目录锁冲突拒绝**：向运行中侧车的数据目录再启第二份实例，断言非零退出并输出 `AI_DRAW_DATA_DIR_IN_USE`。
3. **端口冲突显式拒绝**：向已占用端口启动侧车，断言非零退出且不输出 `ready` 帧。
4. **参数覆盖优先级**：验证 Go 侧车与桌面壳均严格遵循 `CLI > Env > launch.local.json > 默认值`。
5. **零越界与停机清零**：停机后所有端口关闭、残留进程归零、哨兵用户主目录（`HOME` / `XDG_*` / `APPDATA` / `LOCALAPPDATA`）全空、源码树 `git status` 与运行期目录零污染。
