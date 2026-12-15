package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

func extractGlobalOpts(args []string) (globalOpts, []string, error) {
	var opts globalOpts
	rest := make([]string, 0, len(args))
	afterDash := false
	isConfigCmd := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDash {
			rest = append(rest, arg)
			continue
		}
		if arg == "--" {
			afterDash = true
			rest = append(rest, arg)
			continue
		}
		if len(rest) > 0 && rest[0] == "config" {
			isConfigCmd = true
		}
		consumed, err := consumeGlobalFlag(&opts, args, i, isConfigCmd)
		if err != nil {
			return opts, nil, err
		}
		if consumed > 0 {
			i += consumed - 1
			continue
		}
		rest = append(rest, arg)
	}
	return opts, rest, nil
}

func consumeGlobalFlag(opts *globalOpts, args []string, idx int, isConfigCmd bool) (int, error) {
	arg := args[idx]
	switch {
	case arg == "--json" || arg == "-j":
		opts.jsonOut = true
		return 1, nil
	case arg == "--config":
		val, err := nextValue(args, idx, "--config")
		if err != nil {
			return 0, err
		}
		opts.configPath = val
		return 2, nil
	case strings.HasPrefix(arg, "--config="):
		opts.configPath = strings.TrimPrefix(arg, "--config=")
		return 1, nil
	case arg == "--timeout":
		val, err := nextValue(args, idx, "--timeout")
		if err != nil {
			return 0, err
		}
		n, err := parsePositiveInt(val, "--timeout")
		if err != nil {
			return 0, err
		}
		opts.timeoutSec = n
		return 2, nil
	case strings.HasPrefix(arg, "--timeout="):
		n, err := parsePositiveInt(strings.TrimPrefix(arg, "--timeout="), "--timeout")
		if err != nil {
			return 0, err
		}
		opts.timeoutSec = n
		return 1, nil
	}
	if isConfigCmd {
		return 0, nil
	}
	return consumeConnOverrideFlag(opts, args, idx)
}

func consumeConnOverrideFlag(opts *globalOpts, args []string, idx int) (int, error) {
	arg := args[idx]
	switch {
	case arg == "--host":
		val, err := nextValue(args, idx, "--host")
		if err != nil {
			return 0, err
		}
		opts.host, opts.hostSet = val, true
		return 2, nil
	case strings.HasPrefix(arg, "--host="):
		opts.host, opts.hostSet = strings.TrimPrefix(arg, "--host="), true
		return 1, nil
	case arg == "--port":
		val, err := nextValue(args, idx, "--port")
		if err != nil {
			return 0, err
		}
		n, err := parsePositiveInt(val, "--port")
		if err != nil {
			return 0, err
		}
		opts.port, opts.portSet = n, true
		return 2, nil
	case strings.HasPrefix(arg, "--port="):
		n, err := parsePositiveInt(strings.TrimPrefix(arg, "--port="), "--port")
		if err != nil {
			return 0, err
		}
		opts.port, opts.portSet = n, true
		return 1, nil
	case arg == "--key":
		val, err := nextValue(args, idx, "--key")
		if err != nil {
			return 0, err
		}
		opts.key, opts.keySet = val, true
		return 2, nil
	case strings.HasPrefix(arg, "--key="):
		opts.key, opts.keySet = strings.TrimPrefix(arg, "--key="), true
		return 1, nil
	default:
		return 0, nil
	}
}

type flagSpec struct {
	boolFlags   map[string]bool
	multiFlags  map[string]bool
	shortAlias  map[string]string
}

type parsedFlags struct {
	values      map[string]string
	multi       map[string][]string
	bools       map[string]bool
	positionals []string
}

func (p *parsedFlags) str(name string) string { return p.values[name] }
func (p *parsedFlags) has(name string) bool   { _, ok := p.values[name]; return ok }
func (p *parsedFlags) flag(name string) bool  { return p.bools[name] }
func (p *parsedFlags) list(name string) []string {
	return p.multi[name]
}

func parseCommandFlags(args []string, spec flagSpec) (*parsedFlags, error) {
	out := &parsedFlags{
		values: map[string]string{},
		multi:  map[string][]string{},
		bools:  map[string]bool{},
	}
	afterDash := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDash {
			out.positionals = append(out.positionals, arg)
			continue
		}
		if arg == "--" {
			afterDash = true
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			out.positionals = append(out.positionals, arg)
			continue
		}
		key, inlineVal, hasInline := splitFlagToken(arg, spec.shortAlias)
		if spec.boolFlags[key] {
			if hasInline {
				b, err := parseBoolStrict(inlineVal, "--"+key)
				if err != nil {
					return nil, err
				}
				out.bools[key] = b
			} else {
				out.bools[key] = true
			}
			continue
		}
		val := inlineVal
		if !hasInline {
			var err error
			val, err = nextValue(args, i, arg)
			if err != nil {
				return nil, err
			}
			i++
		}
		if spec.multiFlags[key] {
			out.multi[key] = append(out.multi[key], val)
		} else {
			out.values[key] = val
		}
	}
	return out, nil
}

func splitFlagToken(arg string, aliases map[string]string) (string, string, bool) {
	trimmed := strings.TrimPrefix(arg, "--")
	if trimmed == arg {
		trimmed = strings.TrimPrefix(arg, "-")
	}
	key, val, hasInline := strings.Cut(trimmed, "=")
	if mapped, ok := aliases[key]; ok {
		key = mapped
	}
	return key, val, hasInline
}

func nextValue(args []string, idx int, flagName string) (string, error) {
	if idx+1 >= len(args) {
		return "", usagef("选项 %s 缺少参数值", flagName)
	}
	return args[idx+1], nil
}

func parsePositiveInt(raw, name string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0, usagef("选项 %s 需要正整数，收到 %q", name, raw)
	}
	return n, nil
}

func parseBoolStrict(raw, name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	default:
		return false, usagef("选项 %s 需要布尔值（true/false），收到 %q", name, raw)
	}
}

func (a *App) readTextFromFileOrStdin(path string) (string, error) {
	if strings.TrimSpace(path) == "-" {
		raw, err := io.ReadAll(a.in)
		if err != nil {
			return "", fmt.Errorf("读取标准输入失败: %w", err)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取文件 %s 失败: %w", path, err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (a *App) resolveTextInput(directVal, fileVal string, label string, required bool) (string, error) {
	if strings.TrimSpace(fileVal) != "" {
		text, err := a.readTextFromFileOrStdin(fileVal)
		if err != nil {
			return "", err
		}
		if required && text == "" {
			return "", usagef("%s 不能为空", label)
		}
		return text, nil
	}
	text := strings.TrimSpace(directVal)
	if required && text == "" {
		return "", usagef("缺少 %s", label)
	}
	return text, nil
}

func parseTypedParamValue(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.EqualFold(trimmed, "true") {
		return true
	}
	if strings.EqualFold(trimmed, "false") {
		return false
	}
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return f
	}
	return raw
}

func parseKeyValuePairs(items []string) (map[string]any, error) {
	out := map[string]any{}
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, usagef("参数格式应为 key=value，收到 %q", item)
		}
		out[k] = parseTypedParamValue(v)
	}
	return out, nil
}

func (a *App) loadJSONMapFromFile(path string) (map[string]any, error) {
	text, err := a.readTextFromFileOrStdin(path)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil || out == nil {
		return nil, usagef("文件 %s 不是合法的 JSON 对象", path)
	}
	return out, nil
}

func splitCSVFlags(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		for _, part := range strings.Split(item, ",") {
			if s := strings.TrimSpace(part); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
