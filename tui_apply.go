package main

import (
	"errors"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

func tuiApplyCmd(path string, item tokenItem, token string) tea.Cmd {
	return func() tea.Msg {
		return applyToken(path, item, token)
	}
}

// applyToken 与 CLI 的 set-token 同一套动作：备份 → 原子写 → 复验 → 被拒自动还原
func applyToken(path string, item tokenItem, token string) tuiApplyDoneMsg {
	var targets []authEntry
	skipped := 0
	for _, e := range item.Entries {
		if e.EnvName != "" {
			skipped++
			continue
		}
		targets = append(targets, e)
	}
	if len(targets) == 0 {
		return tuiApplyDoneMsg{skipped: skipped, err: errors.New("这组条目都用环境变量取值，改环境变量本身更合适")}
	}

	backup, err := rewriteAuth(path, targets, token)
	if err != nil {
		return tuiApplyDoneMsg{backup: backup, skipped: skipped, err: err}
	}

	f, err := parseNpmrc(path)
	if err != nil {
		return tuiApplyDoneMsg{backup: backup, wrote: true, skipped: skipped, err: fmt.Errorf("写完了但重读失败: %w", err)}
	}
	var fresh []authEntry
	for _, e := range f.Auth {
		if e.Value == token {
			fresh = append(fresh, e)
		}
	}
	if len(fresh) == 0 {
		return tuiApplyDoneMsg{backup: backup, wrote: true, skipped: skipped, err: errors.New("写完了但在文件里找不到新值")}
	}

	rep := checkToken(fresh)
	if rep.Valid != nil && !*rep.Valid {
		if err := copyFile(backup, path); err == nil {
			return tuiApplyDoneMsg{backup: backup, verify: rep, restored: true, skipped: skipped}
		}
		return tuiApplyDoneMsg{backup: backup, verify: rep, wrote: true, skipped: skipped,
			err: errors.New("新 token 被拒绝，自动还原也失败了，请手动执行 cp " + backup + " " + path)}
	}
	return tuiApplyDoneMsg{backup: backup, verify: rep, wrote: true, skipped: skipped}
}

func (m *tuiModel) clampCursor() {
	if m.cursor >= m.rows() {
		m.cursor = m.rows() - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// configPageSize 是一屏能摆下的条目行数（标题和底部提示占掉几行）
func (m tuiModel) configPageSize() int {
	n := m.height - 9
	if n < 5 {
		n = 12 // 还没拿到窗口大小时给个合理默认
	}
	if n > 30 {
		n = 30
	}
	return n
}

func (m *tuiModel) clampConfigScroll(page int) {
	max := len(m.config) - page
	if max < 0 {
		max = 0
	}
	if m.configScroll > max {
		m.configScroll = max
	}
	if m.configScroll < 0 {
		m.configScroll = 0
	}
}

// ---------- 渲染 ----------
