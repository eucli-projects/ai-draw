package cli

import (
	"fmt"
	"strings"
)

func (a *App) runHelp(sub []string) int {
	if len(sub) == 0 {
		a.writeText(a.out, rootHelpText())
		return ExitOK
	}
	a.writeText(a.out, groupHelpText(sub[0]))
	return ExitOK
}

func rootHelpText() string {
	return `fw-aidraw - ai-draw 独立外部控制命令行工具

用法:
  fw-aidraw [全局选项] <命令组> <子命令> [参数...]

全局选项（覆盖优先级：CLI > 环境变量 FW_AIDRAW_* > 配置文件 > 默认值）:
  --config <路径>       指定便携配置文件（Env: FW_AIDRAW_CONFIG，默认 <可执行文件目录>/config.json）
  --host <主机>         临时覆盖连接主机（Env: FW_AIDRAW_HOST，默认 127.0.0.1）
  --port <端口>         临时覆盖连接端口（Env: FW_AIDRAW_PORT，默认 18768）
  --key <Key>           临时覆盖访问 Key（Env: FW_AIDRAW_KEY）
  --timeout <秒>        HTTP 请求超时秒数
  -j, --json            输出结构化 JSON
  -v, --version         输出版本号
  -h, --help            显示帮助信息

命令组:
  config                管理本地连接配置（set / show / clear）
  health                探活并查看应用概览与资源计数（别名 ping）
  settings              读写全局绘图配置（get / set）
  provider              管理常规绘图供应商（list / get / add / update / use / duplicate / delete）
  comfy-provider        管理 ComfyUI 供应商与探活（list / get / add / update / use / delete / ping / object-info）
  workflow              管理 ComfyUI 工作流模板（list / get / import / update / set-param / use / delete）
  prompt-folder         管理提示词收藏夹（list / add / rename / use / delete）
  prompt                管理提示词库条目（list / search / add / update / move / delete）
  prompt-history        管理提示词历史（list / add / delete / clear）
  ref                   管理参考图库图片（list / import / export / save-to / delete）
  ref-folder            管理参考图收藏夹与收藏归类（list / add / rename / move / delete / assign / unassign / set-items / reorder）
  output                管理出图产物与目录（dir / set-dir / list / import / export / save-to / to-ref / delete）
  generate              调用客户端发起生图（normal / local-edit / comfy，支持 --wait 与 --save-to）
  task                  查询、阻塞等待与取消生图任务（list / get / wait / cancel）
  history               查看与清理生图任务历史（list / delete / clear）
  guide                 按主题阅读体系与工作流指南（无参数列目录，guide <主题> 读全文）
  version               输出版本号

退出码:
  0  成功
  1  业务、上游或通用失败
  2  参数或用法错误
  3  本地配置缺失或无法连接 ai-draw 外控服务
  4  访问 Key 鉴权失败（401/403）
  5  目标资源不存在（404）
  6  乐观锁版本冲突（409）

查看子命令帮助:
  fw-aidraw <命令组> --help    或    fw-aidraw help <命令组>
  fw-aidraw guide              查看多主题使用与自动化指南
`
}

func groupHelpText(group string) string {
	table := map[string]string{
		"config": `fw-aidraw config - 管理便携连接配置

子命令:
  config set [--host 127.0.0.1] --port <端口> (--key <Key> | --key-file <路径|->)
  config show
  config clear
`,
		"health": `fw-aidraw health - 检查 ai-draw 外部控制服务连通性与概览

用法:
  fw-aidraw health [--json]
`,
		"ping": `fw-aidraw ping - health 的别名

用法:
  fw-aidraw ping [--json]
`,
		"settings": `fw-aidraw settings - 读写全局绘图设置

子命令:
  settings get [--reveal-secrets]
  settings set [--auto-save true|false] [--shrink-ref true|false] [--debug-mode true|false]
               [--ui-mode normal|local-edit|comfyui] [--prompt-history-limit N]
               [--task-history-limit N] [--request-timeout N]
               [--expected-version <版本>]
`,
		"provider": `fw-aidraw provider - 管理常规绘图供应商（OpenAI images / chat）

子命令:
  provider list [--reveal-secrets]
  provider get <ID|名称|active> [--reveal-secrets]
  provider add --name <名称> --base-url <URL> [--api-key <Key>|--api-key-file <路径|->]
               [--protocol images|chat] [--model <模型>] [--models m1,m2] [--custom-model <模型>]
               [--chat-system-prompt <文本>|--chat-system-prompt-file <路径|->] [--set-active]
  provider update <ID|名称|active> [--name ...] [--base-url ...] [--api-key ...] [--protocol ...]
                  [--model ...] [--models ...] [--custom-model ...] [--expected-version <版本>]
  provider use <ID|名称> [--expected-version <版本>]
  provider duplicate <ID|名称|active> [--name <新名称>] [--set-active]
  provider delete <ID|名称|active> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"comfy-provider": `fw-aidraw comfy-provider - 管理 ComfyUI 供应商与连通探活

子命令:
  comfy-provider list [--reveal-secrets]
  comfy-provider get <ID|名称|active> [--reveal-secrets]
  comfy-provider add --name <名称> --base-url <URL> [--api-key <Key>|--api-key-file <路径|->] [--set-active]
  comfy-provider update <ID|名称|active> [--name ...] [--base-url ...] [--api-key ...] [--expected-version <版本>]
  comfy-provider use <ID|名称>
  comfy-provider delete <ID|名称|active> (--expected-version <版本> | -f/--force) [--dry-run]
  comfy-provider ping [ID|名称|active]
  comfy-provider object-info [ID|名称|active] [--node-types KSampler,CheckpointLoaderSimple]
`,
		"workflow": `fw-aidraw workflow - 管理 ComfyUI 工作流模板

子命令:
  workflow list [--include-raw]
  workflow get <ID|名称|active>
  workflow import --workflow-file <路径|-> [--name <名称>] [--description <说明>] [--set-active]
  workflow update <ID|名称|active> [--name <名称>] [--description <说明>]
                  [--param key=val ...] [--params-file <JSON文件|->] [--replace-values]
                  [--expected-version <版本>]
  workflow set-param <ID|名称|active> <参数键> <参数值> [--expected-version <版本>]
  workflow use <ID|名称>
  workflow delete <ID|名称|active> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"prompt-folder": `fw-aidraw prompt-folder - 管理提示词收藏夹

子命令:
  prompt-folder list
  prompt-folder add --name <名称> [--set-active]
  prompt-folder rename <ID|名称|active> --name <新名称> [--expected-version <版本>]
  prompt-folder use <ID|名称>
  prompt-folder delete <ID|名称|active> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"prompt": `fw-aidraw prompt - 管理提示词库条目

子命令:
  prompt list [--folder <ID|名称>]
  prompt search <关键词> [--folder <ID|名称>]
  prompt add (--text <正文> | --text-file <路径|->) [--folder <ID|名称|active>]
  prompt update <提示词ID> (--text <正文> | --text-file <路径|->) [--expected-version <版本>]
  prompt move <提示词ID> --to <目标文件夹ID|名称> [--expected-version <版本>]
  prompt delete <提示词ID> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"prompt-history": `fw-aidraw prompt-history - 管理提示词历史

子命令:
  prompt-history list
  prompt-history add (--text <正文> | --text-file <路径|->)
  prompt-history delete <正文...> (--expected-version <版本> | -f/--force)
  prompt-history clear (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"ref": `fw-aidraw ref - 管理参考图库图片

子命令:
  ref list [--folder <ID|名称|all|unfiled>] [--q <筛选关键词>]
  ref import <本地图片路径...> [--folder <收藏夹ID|名称>] [--from-output <出图相对路径>]
  ref export <参考图路径...> --target-dir <导出目录>
  ref save-to <参考图路径> --out <本地输出文件路径>
  ref delete <参考图路径...> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"ref-folder": `fw-aidraw ref-folder - 管理参考图收藏夹与收藏归类

子命令:
  ref-folder list
  ref-folder add --name <名称> [--parent <父收藏夹ID|名称>]
  ref-folder rename <ID|名称> --name <新名称> [--expected-version <版本>]
  ref-folder move <ID|名称> --parent <父收藏夹ID|名称|root> [--expected-version <版本>]
  ref-folder delete <ID|名称> (--expected-version <版本> | -f/--force) [--dry-run]
  ref-folder assign <收藏夹ID|名称> <参考图路径...>     将参考图收藏/归入指定文件夹
  ref-folder unassign <收藏夹ID|名称> <参考图路径...>   将参考图移出指定文件夹
  ref-folder set-items <收藏夹ID|名称> <参考图路径...>  全量覆盖该文件夹内收藏图片
  ref-folder reorder <收藏夹ID|名称> <参考图路径...>    调整该文件夹内参考图顺序
`,
		"output": `fw-aidraw output - 管理出图目录与产物图库

子命令:
  output dir
  output set-dir <绝对目录路径>
  output list
  output import <本地图片路径...>
  output export <出图路径...> --target-dir <导出目录>
  output save-to <出图路径> --out <本地输出文件路径>
  output to-ref <出图路径...> [--folder <参考图收藏夹ID|名称>]   一键收藏出图到参考图库
  output delete <出图路径...> (--expected-version <版本> | -f/--force) [--dry-run]
`,
		"generate": `fw-aidraw generate - 调用运行中的 ai-draw 发起生图任务

子命令:
  generate normal (--prompt <正文> | --prompt-file <路径|->)
                  [--provider <ID|名称|active>] [--model <模型覆盖>]
                  [--ref <参考图库路径> ...] [--ref-file <本地图片文件> ...]
                  [--batch <1-20>] [--auto-save true|false] [--debug true|false]
                  [--request-timeout <秒>] [--wait] [--wait-timeout <秒>]
                  [--save-to <本地文件路径>] [--dry-run]

  generate local-edit (--prompt <正文> | --prompt-file <路径|->) --crop-file <本地选区图>
                      [--provider <ID|名称|active>] [--model <模型覆盖>]
                      [--ref <参考图库路径> ...] [--ref-file <本地图片文件> ...]
                      [--auto-save true|false] [--wait] [--wait-timeout <秒>]
                      [--save-to <本地文件路径>] [--dry-run]

  generate comfy [--workflow <ID|名称|active>] [--comfy-provider <ID|名称|active>]
                 [--param key=value ...] [--params-file <JSON文件|->]
                 [--upload-image nodeId.inputName=本地文件路径 ...]
                 [--upload-ref nodeId.inputName=参考图库路径 ...]
                 [--summary <任务摘要>] [--auto-save true|false]
                 [--preserve-subfolder true|false] [--wait] [--wait-timeout <秒>]
                 [--save-to <本地文件路径>] [--dry-run]
`,
		"task": `fw-aidraw task - 查询、等待与取消生图任务

子命令:
  task list [--limit <N>]
  task get <任务ID> [--include-image]
  task wait <任务ID> [--wait-timeout <秒>] [--save-to <本地文件路径>]
  task cancel <任务ID>
`,
		"history": `fw-aidraw history - 查看与管理生图任务历史

子命令:
  history list [--limit <N>] [--status pending|succeeded|failed|canceled] [--mode normal|local-edit|comfyui]
  history delete <历史ID或任务ID...> (--expected-version <版本> | -f/--force)
  history clear (--expected-version <版本> | -f/--force) [--dry-run]
`,
	}
	if text, ok := table[strings.TrimSpace(group)]; ok {
		return text
	}
	return fmt.Sprintf("未知命令组: %s\n\n%s", group, rootHelpText())
}
