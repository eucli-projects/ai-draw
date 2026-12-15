package cli

import (
	"fmt"
	"strings"
)

type guideTopic struct {
	Name    string
	Title   string
	Summary string
	Body    string
}

var guideTopics = []guideTopic{
	{
		Name:    "overview",
		Title:   "体系定位与职责边界",
		Summary: "讲清 fw-aidraw 与 ai-draw 桌面端的分工、安全边界与同步机制",
		Body: `# fw-aidraw 体系定位与职责边界

fw-aidraw 是 ai-draw 的独立 Go 薄客户端，只通过本地回环 HTTP（127.0.0.1）操作运行中的 ai-draw 后端。

- **独立拆离**：fw-aidraw 不包含服务端逻辑，也不会在后台私自拉起 ai-draw 桌面端；服务未开启时直接给出错误与开启指引。
- **实时同步**：通过 CLI 修改供应商、工作流、提示词库、参考图库、出图目录或发起生图时，ai-draw 界面会通过内部事件自动刷新。
- **配置便携**：连接信息默认保存在可执行文件同目录的 config.json，支持 --config 指向独立实例配置，不污染系统目录。
`,
	},
	{
		Name:    "setup",
		Title:   "首次接入与连接配置",
		Summary: "如何在 ai-draw 中开启外部控制并安全导入 Key",
		Body: `# 首次接入与连接配置

1. 打开 ai-draw，进入「设置 → 外部控制」。
2. 点击「生成 Key」，确认监听端口（默认 18768），打开「启用外部控制」并保存。
3. 复制访问 Key，通过标准输入写入便携配置（避免 Key 留在命令行历史中）：

   Get-Clipboard -Raw | fw-aidraw config set --port 18768 --key-file -
   fw-aidraw health

4. 如需查看当前配置（Key 自动打码）：fw-aidraw config show
`,
	},
	{
		Name:    "generate",
		Title:   "通过 CLI 调用生图",
		Summary: "普通文生图/图生图、局部重绘与同步等待下载成图",
		Body: `# 通过 CLI 调用生图

fw-aidraw 直接复用 ai-draw 内已保存的供应商与密钥，无需在命令行重复传上游 API Key。

- **异步提交**：fw-aidraw generate normal --prompt "雪山日出"
- **同步等待并保存到本地文件**：
  fw-aidraw generate normal --prompt "雪山日出" --ref sample.png --wait --save-to ./out.png
- **长提示词走 stdin / 文件**：
  Get-Content prompt.txt -Raw | fw-aidraw generate normal --prompt-file - --wait
- **局部重绘**：
  fw-aidraw generate local-edit --prompt "把帽子改成红色" --crop-file ./crop.png --wait
- **任务追踪与取消**：fw-aidraw task list / task wait <id> / task cancel <id>
`,
	},
	{
		Name:    "libraries",
		Title:   "提示词库、参考图库与出图收藏",
		Summary: "自由导入图片、建嵌套收藏夹、归类排序与一键收藏出图",
		Body: `# 提示词库、参考图库与出图收藏

- **提示词库**：支持 prompt-folder 建夹/切换，prompt add/search/move/update 管理条目。
- **参考图导入与收藏**：
  fw-aidraw ref-folder add --name "角色参考"
  fw-aidraw ref import ./hero.png --folder "角色参考"
  fw-aidraw ref-folder assign "角色参考" <已有参考图路径>
- **出图一键收藏到参考图库**：
  fw-aidraw output list
  fw-aidraw output to-ref <出图路径> --folder "角色参考"
- **导出与落盘**：ref export / output export 可批量导出到指定目录，save-to 可拉取单图到任意文件。
`,
	},
	{
		Name:    "comfyui",
		Title:   "ComfyUI 供应商与工作流自动化",
		Summary: "配置 ComfyUI 节点、导入 API 工作流并覆盖参数出图",
		Body: `# ComfyUI 供应商与工作流自动化

1. 添加并探活 ComfyUI 服务：
   fw-aidraw comfy-provider add --name "本地Comfy" --base-url http://127.0.0.1:8188 --set-active
   fw-aidraw comfy-provider ping active
2. 导入 ComfyUI「导出 (API)」格式 JSON（自动拦截非 API 画布格式）：
   fw-aidraw workflow import --name "写实人像" --workflow-file ./workflow_api.json --set-active
3. 调用生图并临时覆盖参数（不污染保存的模板默认值，seed=-1 自动随机）：
   fw-aidraw generate comfy --workflow "写实人像" --param 3.seed=-1 --param 6.text="cinematic portrait" --wait
`,
	},
	{
		Name:    "automation",
		Title:   "脚本与 AI 代理集成约定",
		Summary: "双模输出、退出码语义、乐观锁防误伤与 --dry-run 预览",
		Body: `# 脚本与 AI 代理集成约定

- **机器消费**：全局传 --json（或 -j），成功结果写 stdout，错误详情写 stderr。
- **退出码语义**：0 成功、1 业务/上游错、2 参数错、3 配置/连不上服务、4 鉴权错、5 不存在、6 版本冲突。
- **并发防误伤**：查询结果附带 version；破坏性操作（delete / clear）需传 --expected-version <完整值或8位以上前缀> 或显式 --force (-f)。
- **预览演练**：支持在 generate 与 delete 命令加 --dry-run 仅预览最终请求而不真正写入。
`,
	},
}

func (a *App) runGuide(jsonOut bool, sub []string) int {
	if len(sub) == 0 {
		if jsonOut {
			items := make([]map[string]string, 0, len(guideTopics))
			for _, t := range guideTopics {
				items = append(items, map[string]string{"name": t.Name, "title": t.Title, "summary": t.Summary})
			}
			return a.emitJSON(map[string]any{"ok": true, "topics": items})
		}
		var b strings.Builder
		b.WriteString("# fw-aidraw 主题指南目录\n\n")
		for _, t := range guideTopics {
			fmt.Fprintf(&b, "- %s（%s）：%s\n", t.Name, t.Title, t.Summary)
		}
		b.WriteString("\n用法：fw-aidraw guide <主题名>\n")
		a.writeText(a.out, b.String())
		return ExitOK
	}
	name := strings.ToLower(strings.TrimSpace(sub[0]))
	for _, t := range guideTopics {
		if t.Name == name {
			if jsonOut {
				return a.emitJSON(map[string]any{"ok": true, "topic": t.Name, "title": t.Title, "content": t.Body})
			}
			a.writeText(a.out, t.Body)
			return ExitOK
		}
	}
	return a.fail(jsonOut, usagef("未知指南主题: %s（运行 fw-aidraw guide 查看全部主题）", sub[0]))
}
