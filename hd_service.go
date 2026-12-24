package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type rpcRequest struct {
	Protocol int               `json:"protocol"`
	ID       any               `json:"id"`
	Method   string            `json:"method"`
	Args     []json.RawMessage `json:"args"`
}

type rpcResponse struct {
	Protocol int    `json:"protocol"`
	ID       any    `json:"id"`
	Value    any    `json:"value,omitempty"`
	Error    string `json:"error,omitempty"`
}

func runHDService(in io.Reader, out io.Writer) int {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{Protocol: 2, Error: "请求 JSON 无效"})
			continue
		}
		if req.Protocol != 2 {
			_ = enc.Encode(rpcResponse{Protocol: 2, ID: req.ID, Error: "不支持的协议版本"})
			continue
		}
		if req.Method == "$hello" {
			_ = enc.Encode(rpcResponse{Protocol: 2, ID: req.ID, Value: map[string]any{"protocol": 2, "id": "npm-token"}})
			continue
		}
		val, err := handleHDMethod(req.Method, req.Args)
		if err != nil {
			_ = enc.Encode(rpcResponse{Protocol: 2, ID: req.ID, Error: err.Error()})
			continue
		}
		_ = enc.Encode(rpcResponse{Protocol: 2, ID: req.ID, Value: val})
	}
	return 0
}

func runGlabCLI(ctx context.Context, stdin string, args ...string) ([]byte, []byte, int, error) {
	exe, err := glabExecutable()
	if err != nil {
		return nil, nil, -1, errors.New("未找到官方 glab CLI（可运行 winget install glab.glab 安装）")
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	env := make([]string, 0, len(os.Environ())+1)
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		key := strings.ToUpper(k)
		if key == "GLAB_CHECK_UPDATE" || (len(args) > 0 && args[0] == "api" && (strings.Contains(key, "TOKEN") || key == "GITLAB_HOST")) {
			continue
		}
		env = append(env, e)
	}
	cmd.Env = append(env, "GLAB_CHECK_UPDATE=false")
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			return stdout.Bytes(), stderr.Bytes(), -1, err
		}
	}
	return stdout.Bytes(), stderr.Bytes(), code, nil
}

func handleHDMethod(method string, args []json.RawMessage) (any, error) {
	switch method {
	case "check":
		path, err := defaultNpmrcPath()
		if err != nil {
			return nil, err
		}
		f, err := parseNpmrc(path)
		if err != nil {
			return nil, err
		}
		groups := groupByToken(f.Auth)
		items := checkGroups(groups)
		auto, _ := loadAutoSettings()
		ifDays := auto.IfDays
		if ifDays <= 0 {
			ifDays = 30
		}
		outItems := make([]map[string]any, 0, len(items))
		for _, it := range items {
			outItems = append(outItems, map[string]any{
				"report": it.Rep,
			})
		}
		return map[string]any{
			"version": version,
			"file":    path,
			"items":   outItems,
			"auto": map[string]any{
				"enabled": auto.AutoRefresh && auto.targets(path),
				"ifDays":  ifDays,
			},
		}, nil

	case "autoRefresh":
		return hdAutoRefresh()

	case "setToken":
		if len(args) == 0 {
			return nil, errors.New("缺少参数")
		}
		var input struct {
			Host     string `json:"host"`
			Token    string `json:"token"`
			NoVerify bool   `json:"noVerify"`
		}
		if err := json.Unmarshal(args[0], &input); err != nil {
			return nil, errors.New("参数格式无效")
		}
		tok := strings.TrimSpace(input.Token)
		if tok == "" {
			return nil, errors.New("token 不能为空")
		}
		path, err := defaultNpmrcPath()
		if err != nil {
			return nil, err
		}
		f, err := parseNpmrc(path)
		if err != nil {
			return nil, err
		}
		var targets []authEntry
		for _, e := range f.Auth {
			if e.EnvName != "" {
				continue
			}
			if input.Host == "" || strings.EqualFold(hostOf(e.Prefix), input.Host) {
				targets = append(targets, e)
			}
		}
		if len(targets) == 0 {
			return nil, errors.New("未找到匹配的可写 .npmrc 条目（环境变量条目请直接改环境变量）")
		}
		backup, err := rewriteAuth(path, targets, tok)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":          true,
			"backup":      backup,
			"tokenMasked": maskToken(tok),
			"updated":     len(targets),
		}, nil

	case "auto":
		auto, _ := loadAutoSettings()
		if len(args) > 0 {
			var patch struct {
				Enabled *bool `json:"enabled"`
				IfDays  *int  `json:"ifDays"`
			}
			if err := json.Unmarshal(args[0], &patch); err != nil {
				return nil, errors.New("参数格式无效")
			}
			if patch.Enabled != nil {
				path, err := defaultNpmrcPath()
				if err != nil {
					return nil, err
				}
				if *patch.Enabled {
					items, _, err := loadTokenItems(path)
					if err != nil {
						return nil, errors.New("无法检查 npm 配置")
					}
					private := privateOnly(items)
					if len(private) == 0 || len(checkRefreshable(private)) != 0 {
						return nil, errors.New("请先确认私有仓库的 GitLab PAT 有效，且具备 api 或 self_rotate 权限")
					}
					auto.File = path
				} else if !auto.targets(path) {
					return nil, errors.New("此面板只管理默认 npm 配置")
				}
				auto.AutoRefresh = *patch.Enabled
			}
			if patch.IfDays != nil {
				auto.IfDays = clampIfDays(*patch.IfDays)
			} else if auto.IfDays <= 0 {
				auto.IfDays = 30
			}
			auto.UpdatedAt = time.Now().Format(time.RFC3339)
			if err := saveAutoSettings(auto); err != nil {
				return nil, err
			}
		}
		ifDays := auto.IfDays
		if ifDays <= 0 {
			ifDays = 30
		}
		return map[string]any{
			"enabled": auto.AutoRefresh,
			"ifDays":  ifDays,
		}, nil

	case "doctor":
		path, err := defaultNpmrcPath()
		if err != nil {
			return nil, err
		}
		return diagnose(path, "", false), nil

	case "glabStatus":
		if _, err := glabExecutable(); err != nil {
			return map[string]any{"cliFound": false, "hosts": []any{}}, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, _, _, err := runGlabCLI(ctx, "", "auth", "status", "--all", "--output", "json")
		if err != nil {
			return nil, err
		}
		rows := glabRows(out)
		lookupCtx, stopLookup := context.WithTimeout(context.Background(), 12*time.Second)
		defer stopLookup()
		hosts := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			var expiry string
			if r.Status == "authenticated" && r.Source != "env" && lookupCtx.Err() == nil {
				ctx, done := context.WithTimeout(lookupCtx, 4*time.Second)
				expiry = glabExpiry(ctx, r.Host)
				done()
			}
			hosts = append(hosts, map[string]any{
				"host":      r.Host,
				"status":    r.Status,
				"user":      r.User,
				"source":    r.Source,
				"expiresAt": expiry,
			})
		}
		return map[string]any{"cliFound": true, "hosts": hosts}, nil

	case "glabLogin":
		if len(args) == 0 {
			return nil, errors.New("缺少参数")
		}
		var input struct {
			Host  string `json:"host"`
			Token string `json:"token"`
		}
		if err := json.Unmarshal(args[0], &input); err != nil {
			return nil, errors.New("参数格式无效")
		}
		host := strings.TrimSpace(input.Host)
		tok := strings.TrimSpace(input.Token)
		if !safeHost.MatchString(host) {
			return nil, errors.New("请填写有效的 GitLab 主机名（例如 gitlab.example.com）")
		}
		if tok == "" {
			return nil, errors.New("token 不能为空")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		// Pass PAT via stdin so it never appears in process args or history.
		_, stderr, code, err := runGlabCLI(ctx, tok+"\n", "auth", "login", "--hostname", host, "--stdin")
		if err != nil {
			return nil, err
		}
		if code != 0 {
			msg := strings.TrimSpace(string(stderr))
			if msg == "" {
				msg = fmt.Sprintf("glab 登录失败（退出码 %d）", code)
			}
			return nil, errors.New(msg)
		}
		return map[string]any{"ok": true, "host": host}, nil

	case "glabLogout":
		if len(args) == 0 {
			return nil, errors.New("缺少参数")
		}
		var input struct {
			Host string `json:"host"`
		}
		if err := json.Unmarshal(args[0], &input); err != nil {
			return nil, errors.New("参数格式无效")
		}
		host := strings.TrimSpace(input.Host)
		if !safeHost.MatchString(host) {
			return nil, errors.New("请指定有效的 GitLab 主机名")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, stderr, code, err := runGlabCLI(ctx, "", "auth", "logout", "--hostname", host)
		if err != nil {
			return nil, err
		}
		if code != 0 {
			msg := strings.TrimSpace(string(stderr))
			if msg == "" {
				msg = fmt.Sprintf("glab 退出登录失败（退出码 %d）", code)
			}
			return nil, errors.New(msg)
		}
		// glab auth logout removes credentials/keyring entries but leaves an empty
		// hosts.<host> stub in config.yml, so remove that stub cleanly if present.
		removedHost := removeGlabHostFromConfigs(host)
		return map[string]any{"ok": true, "host": host, "removedConfig": removedHost}, nil

	default:
		return nil, errors.New("不支持的方法: " + method)
	}
}

func glabConfigCandidates() []string {
	var paths []string
	if dir := strings.TrimSpace(os.Getenv("GLAB_CONFIG_DIR")); dir != "" {
		paths = append(paths, filepath.Join(dir, "config.yml"))
		return paths
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "glab-cli", "config.yml"))
	}
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			paths = append(paths, filepath.Join(local, "glab-cli", "config.yml"))
		}
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			paths = append(paths, filepath.Join(appdata, "glab-cli", "config.yml"))
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".config", "glab-cli", "config.yml"))
	}
	return paths
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func parseYAMLHostKey(line, target string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasSuffix(trimmed, ":") {
		return false
	}
	key := strings.TrimSpace(strings.TrimSuffix(trimmed, ":"))
	key = strings.Trim(key, `"'`)
	return strings.EqualFold(key, target)
}

func stripYAMLHostBlock(content, host string) (string, bool) {
	newline := "\n"
	if strings.Contains(content, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	inHosts := false
	skipIndent := -1
	hostIndent := -1
	removed := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		indent := leadingSpaces(line)

		if skipIndent >= 0 {
			if trimmed == "" || indent > skipIndent {
				continue
			}
			skipIndent = -1
		}
		if !inHosts {
			if indent == 0 && trimmed == "hosts:" {
				inHosts = true
			}
			out = append(out, line)
			continue
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") && indent == 0 {
			inHosts = false
			out = append(out, line)
			continue
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") && indent > 0 {
			if hostIndent < 0 {
				hostIndent = indent
			}
			if indent == hostIndent && parseYAMLHostKey(line, host) {
				skipIndent = indent
				removed = true
				continue
			}
		}
		out = append(out, line)
	}
	if !removed {
		return content, false
	}
	return strings.Join(out, newline), true
}

func removeGlabHostFromConfigs(host string) bool {
	removedAny := false
	seen := map[string]bool{}
	for _, p := range glabConfigCandidates() {
		if seen[p] {
			continue
		}
		seen[p] = true
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		updated, changed := stripYAMLHostBlock(string(data), host)
		if !changed {
			continue
		}
		if err := os.WriteFile(p, []byte(updated), 0o600); err == nil {
			removedAny = true
		}
	}
	return removedAny
}
