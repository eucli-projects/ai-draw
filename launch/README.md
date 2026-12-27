> 归属：[仓库总入口](../README.md)

# launch：启动配置与自隔离参数

让同一个 App 在一台机器上同时跑多份、互不干扰，无需外部租约服务。

## 文件

- `launch.example.json`：示例，进 git。开分支时由 `eucli-cf` 替换占位并渲染为 `launch.local.json`。
- `launch.local.json`：本机生效文件，不进 git，也不进正式发版包。

## 参数化自隔离（优先级：`CLI > Env > launch.local.json > 默认值`）

### 桌面客户端（`ai-draw-app.exe`）

| 能力 | CLI 参数 | 环境变量 | `launch.local.json` 键 | 默认值 / 说明 |
| --- | --- | --- | --- | --- |
| 实例名 | `--instance <name>` | `AI_DRAW_INSTANCE` | `instance` | 无；指定后区分桌面标识与独立托盘 |
| 实例根目录 | `--data-dir <abs-path>` | `AI_DRAW_DATA_DIR` | `dataDir` | 程序本体旁边；指定后 `data/`、`webview2/` 与 `single-instance.json` 全部收口在此目录内 |
| 侧车端口 | `--backend-port <port>` | `AI_DRAW_BACKEND_PORT` | `backendPort` | `0`（动态分配）；或 `1024-65535` |
| WebView2 调试端口 | `--cdp-port <port>` | `AI_DRAW_CDP_PORT` | `cdpPort` | 无；指定 `1024-65535` 时经 Host API 注入 `--remote-debugging-port`，兼容提权环境 |

### Go 侧车（`ai-draw-backend.exe`）

| 能力 | CLI 参数 | 环境变量 | 默认值 / 说明 |
| --- | --- | --- | --- |
| 数据目录 | `-data-dir <path>` | `FW_APP_DATA_DIR` | 必填；持独占文件锁 `.ai-draw.lock`，双开冲突报 `AI_DRAW_DATA_DIR_IN_USE` |
| 会话令牌 | `-token <secret>` | `FW_APP_SESSION_TOKEN` | 必填；WebSocket 鉴权凭据 |
| 监听端口 | `-port <port>` | `FW_APP_PORT` | `0`（动态分配）；或 `1024-65535`，端口占用显式失败 |

### 独立外部控制 CLI（`fw-aidraw.exe`）

| 能力 | CLI 参数 | 环境变量 | 默认值 / 说明 |
| --- | --- | --- | --- |
| 配置文件 | `--config <path>` | `FW_AIDRAW_CONFIG` | `<可执行文件目录>/config.json`（纯便携，不写用户主目录） |
| 连接主机 / 端口 / Key | `--host` / `--port` / `--key` | `FW_AIDRAW_HOST` / `FW_AIDRAW_PORT` / `FW_AIDRAW_KEY` | 覆盖 `config.json` 中对应连接参数 |

### 前端开发服务

| 能力 | 环境变量 | `launch.local.json` 键 | 默认值 |
| --- | --- | --- | --- |
| 开发服务器端口 | `AI_DRAW_DEV_SERVER_PORT` | `devServerPort` | `1439` |
| Vite 预构建缓存目录 | `AI_DRAW_VITE_CACHE_DIR` / `AI_DRAW_DEV_CACHE_DIR` | — | `node_modules/.vite` |

## 生效路径

- `pnpm run build:resources`（开发启动与开发构建都会执行）把 `launch.local.json` 复制到开发程序本体旁边；本地没有这份文件时，同时清掉本体旁边残留的旧副本。
- `pnpm run dev`（vite 配置）与 `pnpm run tauri:dev` 都按 `devServerPort`（或 `AI_DRAW_DEV_SERVER_PORT`）对齐前端开发服务器端口。
- 正式发版包从不包含 `launch.local.json`。
- 自动化隔离验收由仓内零依赖底座 `.dev-tools/common/node-cdp/` 驱动，见 [verify-app-isolation](../.dev-tools/general-verification-tools/verify-app-isolation/README.md) 与 [应用级验证插件](../.dev-tools/general-verification-tools/README.md)。

<!-- edm-dep: launch/launch.example.json @ 964d7297fc7e -->
