> 归属：[应用级验证插件](../README.md)

# verify-app-testdata：业务测试数据端到端验收

把 `eucli-testdata` 生成的数据灌入仓内自隔离会话（`.dev-tools/common/node-cdp/`），拉起真实编译的 `backend-go` 本地侧车与 `dev-web-harness` 轻量托管实例，经真实 WebSocket RPC 逐项核验四个数据分片、参考图与输出图；再用冻结异常样本对真实侧车做反证，最后验证 `clean` 的安全回收与普通目录拒绝。

## 怎么跑

```powershell
node .dev-tools/general-verification-tools/verify-app-testdata/run.mjs
# 或通过仓根动作清单：
go -C .dev-tools run ./cmd/run-actions --root .. atom-app-testdata
```

## 校验流程

1. 在临时隔离会话内现场编译最新 `backend-go` 侧车（不写入源码工作区）。
2. 向会话 `data/` 目录写入两批测试数据：
   - `--preset showcase --seed 20261211`
   - `--append --topics custom-inject` 追加定向提示词、收藏夹与设置字段
3. 拉起 `scripts/dev-web-harness.mjs`，读取 `http://127.0.0.1:<webPort>/__ai_draw_dev_endpoint` 取得侧车 WebSocket 地址、会话令牌与 `dataDir`。
4. 经真实 WebSocket RPC 依次核验 `protocol.hello`、`settings.read`、`promptLibrary.read`、`taskHistory.read`、`referenceImages.list/read`、`referenceLibrary.read`、`outputImages.list/read`（含 PNG 魔数）。
5. 停止托管进程后断言端口关闭，再生成 `corrupt-and-legacy` 变体反证真实侧车（`future-version`、`corrupt-prompt-library`、`corrupt-migrations`）并校验 `clean` 拒绝普通目录与安全回收。
6. 结束前核验哨兵主目录全空、源码树 `git status` 零改动。
