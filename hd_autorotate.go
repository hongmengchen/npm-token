package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type hdRotationResult struct {
	Checked bool `json:"checked"`
	Rotated int  `json:"rotated"`
	Failed  int  `json:"failed"`
}

func hdAutoRefresh() (hdRotationResult, error) {
	var result hdRotationResult
	settings, err := loadAutoSettings()
	if err != nil || !settings.AutoRefresh {
		return result, err
	}
	path, err := defaultNpmrcPath()
	if err != nil || !settings.targets(path) {
		return result, err
	}
	items, _, err := loadTokenItems(path)
	if err != nil {
		return result, errors.New("无法读取 npm 配置或检查凭据")
	}
	result.Checked = true
	for _, item := range items {
		if autoDue(item, clampIfDays(settings.IfDays)) == "" {
			continue
		}
		plan, err := buildRotationPlan(item.Entries, item.Rep, "", 0)
		if err != nil || len(item.Rep.Scopes) == 0 {
			result.Failed++
			continue
		}
		out := performRotation(path, plan, false)
		if out.Err != nil {
			result.Failed++
		} else if out.Rotated {
			result.Rotated++
		}
	}
	if result.Failed > 0 || result.Rotated > 0 {
		recordRefresh(path, result.Failed > 0)
	}
	return result, nil
}

func glabExpiry(ctx context.Context, host string) string {
	out, _, code, err := runGlabCLI(ctx, "", "api", "--hostname", host, "personal_access_tokens/self")
	if err != nil || code != 0 {
		return ""
	}
	var data struct {
		ExpiresAt string `json:"expires_at"`
	}
	if json.Unmarshal(out, &data) != nil {
		return ""
	}
	date, err := time.Parse(dateLayout, data.ExpiresAt)
	if err != nil {
		return ""
	}
	return date.Format(dateLayout)
}
