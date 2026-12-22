> 归属：[仓库总入口](../README.md)

# fw-aidraw

`ai-draw` 的独立外部控制命令行工具（纯 Go、零第三方依赖），通过本地回环 HTTP 接口管理运行中的 `ai-draw` 数据并发起生图。

**职责与安全边界**
- 负责：管理常规绘图供应商、ComfyUI 供应商与工作流、提示词库与历史、参考图库（导入/收藏夹归类/排序/导出）、出图目录与产物（一键收藏至参考图库），以及调用客户端执行普通生图、局部重绘与 ComfyUI 生图（支持阻塞等待与落盘下载）。
- 不负责：启动或托管 `ai-draw` 桌面应用；服务仅监听 `127.0.0.1` 且所有请求需携带访问 Key。

## 纯便携配置与自隔离参数

配置默认跟随可执行文件，不写入用户主目录或系统目录；优先级严格为 `CLI > Env > config.json > 默认值`：

1. 显式 `--config <路径>`（或环境变量 `FW_AIDRAW_CONFIG`）
2. `<可执行文件所在目录>/config.json`

连接参数也支持通过 `--host` / `--port` / `--key` 或环境变量 `FW_AIDRAW_HOST` / `FW_AIDRAW_PORT` / `FW_AIDRAW_KEY` 覆盖，方便并行指向多份隔离运行的 `ai-draw` 实例。

保存配置时目录权限收紧为 `0700`、文件权限为 `0600`；`config show` 对访问 Key 自动打码。

## 接入与使用入口

在 `ai-draw` 的「设置 → 外部控制」开启服务、生成并复制 Key 后写入配置：

```powershell
Get-Clipboard -Raw | fw-aidraw config set --port 18768 --key-file -
fw-aidraw health
```

- 操作手册与全量参数见 `fw-aidraw --help` 与 `fw-aidraw <命令组> --help`。
- 多主题概念与自动化工作流见 `fw-aidraw guide`。
- 默认输出人类可读文本；传入 `--json`（`-j`）输出稳定 JSON，退出码语义见 `--help`。

## 构建与自测

```powershell
pnpm run build:cli
pnpm run test:cli
go -C backend-go test -count=1 -tags integration -run ^TestCLIWithAiDraw$ ./...
```
