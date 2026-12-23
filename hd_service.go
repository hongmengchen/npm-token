package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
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
				"enabled": auto.AutoRefresh,
				"ifDays":  ifDays,
			},
		}, nil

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

	default:
		return nil, errors.New("不支持的方法: " + method)
	}
}
