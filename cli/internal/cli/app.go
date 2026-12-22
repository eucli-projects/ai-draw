// Package cli 实现 fw-aidraw 的命令行解析、路由、双模输出与语义退出码。
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	release "fast-window-ai-draw-cli"
	"fast-window-ai-draw-cli/internal/client"
	"fast-window-ai-draw-cli/internal/config"
)

const (
	ExitOK       = 0
	ExitError    = 1
	ExitUsage    = 2
	ExitEnv      = 3
	ExitAuth     = 4
	ExitNotFound = 5
	ExitConflict = 6
)

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

type envError struct{ msg string }

func (e *envError) Error() string { return e.msg }

type globalOpts struct {
	configPath string
	host       string
	hostSet    bool
	port       int
	portSet    bool
	key        string
	keySet     bool
	jsonOut    bool
	timeoutSec int
}

type App struct {
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

func New(in io.Reader, out, errOut io.Writer) *App {
	return &App{in: in, out: out, errOut: errOut}
}

func (a *App) Run(args []string) int {
	opts, rest, err := extractGlobalOpts(args)
	if err != nil {
		return a.fail(opts.jsonOut, err)
	}
	if len(rest) == 0 {
		a.writeText(a.errOut, rootHelpText())
		return ExitUsage
	}
	cmd, sub := rest[0], rest[1:]
	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		return a.runHelp(sub)
	}
	if cmd == "-v" || cmd == "--version" || cmd == "version" {
		v, vErr := release.Version()
		if vErr != nil {
			return a.fail(opts.jsonOut, vErr)
		}
		if opts.jsonOut {
			return a.emitJSON(map[string]any{"ok": true, "name": "fw-aidraw", "version": v})
		}
		a.writeText(a.out, fmt.Sprintf("fw-aidraw %s\n", v))
		return ExitOK
	}
	if cmd == "guide" {
		return a.runGuide(opts.jsonOut, sub)
	}
	if cmd == "config" {
		if err := a.runConfig(opts, sub); err != nil {
			return a.fail(opts.jsonOut, err)
		}
		return ExitOK
	}
	if err := a.dispatchRemote(opts, cmd, sub); err != nil {
		return a.fail(opts.jsonOut, err)
	}
	return ExitOK
}

func (a *App) dispatchRemote(opts globalOpts, cmd string, sub []string) error {
	if hasHelpFlag(sub) {
		a.writeText(a.out, groupHelpText(cmd))
		return nil
	}
	switch cmd {
	case "health", "ping":
		return a.cmdHealth(opts, sub)
	case "settings":
		return a.cmdSettings(opts, sub)
	case "provider":
		return a.cmdProvider(opts, sub)
	case "comfy-provider":
		return a.cmdComfyProvider(opts, sub)
	case "workflow":
		return a.cmdWorkflow(opts, sub)
	case "prompt-folder":
		return a.cmdPromptFolder(opts, sub)
	case "prompt":
		return a.cmdPrompt(opts, sub)
	case "prompt-history":
		return a.cmdPromptHistory(opts, sub)
	case "ref":
		return a.cmdRef(opts, sub)
	case "ref-folder":
		return a.cmdRefFolder(opts, sub)
	case "output":
		return a.cmdOutput(opts, sub)
	case "generate":
		return a.cmdGenerate(opts, sub)
	case "task":
		return a.cmdTask(opts, sub)
	case "history":
		return a.cmdHistory(opts, sub)
	default:
		return usagef("未知命令: %s（运行 fw-aidraw --help 查看可用命令）", cmd)
	}
}

func (a *App) connect(opts globalOpts) (*client.Client, error) {
	cfgPath, err := config.ResolvePath(opts.configPath)
	if err != nil {
		return nil, &envError{msg: err.Error()}
	}
	host, hostSet := opts.host, opts.hostSet
	if !hostSet {
		if v := strings.TrimSpace(os.Getenv(config.EnvHost)); v != "" {
			host, hostSet = v, true
		}
	}
	port, portSet := opts.port, opts.portSet
	if !portSet {
		if raw := strings.TrimSpace(os.Getenv(config.EnvPort)); raw != "" {
			n, parseErr := strconv.Atoi(raw)
			if parseErr != nil || n < 1 || n > 65535 {
				return nil, &envError{msg: fmt.Sprintf("环境变量 %s 必须是 1 到 65535 之间的整数，收到 %q", config.EnvPort, raw)}
			}
			port, portSet = n, true
		}
	}
	key, keySet := opts.key, opts.keySet
	if !keySet {
		if v := strings.TrimSpace(os.Getenv(config.EnvKey)); v != "" {
			key, keySet = v, true
		}
	}

	cfg, loadErr := config.Load(cfgPath)
	if loadErr != nil {
		if !portSet || !keySet {
			return nil, &envError{
				msg: fmt.Sprintf("未找到可用连接配置（%s）。请先在 ai-draw 的「设置 → 外部控制」中开启服务并复制 Key，然后执行：\n  fw-aidraw config set --port 18768 --key-file -", cfgPath),
			}
		}
		cfg = config.Config{Host: config.DefaultHost}
	}
	if hostSet {
		cfg.Host = host
	}
	if portSet {
		cfg.Port = port
	}
	if keySet {
		cfg.APIKey = key
	}
	validated, err := config.Validate(cfg)
	if err != nil {
		return nil, &envError{msg: "连接配置无效: " + err.Error()}
	}
	timeout := 30 * time.Second
	if opts.timeoutSec > 0 {
		timeout = time.Duration(opts.timeoutSec) * time.Second
	}
	return client.New(validated.BaseURL(), validated.APIKey, timeout), nil
}

func (a *App) callJSON(opts globalOpts, method, path string, body any) (client.Envelope, error) {
	c, err := a.connect(opts)
	if err != nil {
		return client.Envelope{}, err
	}
	return c.DoJSON(context.Background(), method, path, body)
}

func (a *App) fail(jsonOut bool, err error) int {
	code := exitCodeForError(err)
	if jsonOut {
		payload := map[string]any{
			"ok":       false,
			"exitCode": code,
			"error":    err.Error(),
		}
		var apiErr *client.APIError
		if errors.As(err, &apiErr) {
			payload["statusCode"] = apiErr.StatusCode
			if apiErr.Code != "" {
				payload["code"] = apiErr.Code
			}
			if apiErr.CurrentVersion != "" {
				payload["currentVersion"] = apiErr.CurrentVersion
			}
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		a.writeText(a.errOut, string(raw)+"\n")
		return code
	}
	a.writeText(a.errOut, fmt.Sprintf("错误: %s\n", err.Error()))
	return code
}

func exitCodeForError(err error) int {
	var uErr *usageError
	if errors.As(err, &uErr) {
		return ExitUsage
	}
	var eErr *envError
	if errors.As(err, &eErr) {
		return ExitEnv
	}
	var reachErr *client.UnreachableError
	if errors.As(err, &reachErr) {
		return ExitEnv
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return ExitAuth
		case http.StatusNotFound:
			return ExitNotFound
		case http.StatusConflict:
			return ExitConflict
		case http.StatusBadRequest:
			return ExitUsage
		default:
			return ExitError
		}
	}
	return ExitError
}

func (a *App) writeText(w io.Writer, text string) {
	_, _ = io.WriteString(w, text)
}

func (a *App) emitJSON(v any) int {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		a.writeText(a.errOut, fmt.Sprintf("错误: 序列化输出失败: %v\n", err))
		return ExitError
	}
	a.writeText(a.out, string(raw)+"\n")
	return ExitOK
}

func hasHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

func requireSubcommand(group string, sub []string) (string, []string, error) {
	if len(sub) == 0 {
		return "", nil, usagef("%s 缺少子命令（运行 fw-aidraw %s --help 查看）", group, group)
	}
	if strings.HasPrefix(sub[0], "-") {
		return "", nil, usagef("%s 需要子命令而非选项 %s", group, sub[0])
	}
	return sub[0], sub[1:], nil
}
