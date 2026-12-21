package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m tuiModel) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.state {
	case tuiLoading, tuiWorking:
		if m.state == tuiLoading && (k.String() == "up" || k.String() == "down") {
			if k.String() == "up" {
				m.cursor--
			} else {
				m.cursor++
			}
			m.clampCursor()
			m.detailScroll = 0
			return m, nil
		}
		if k.String() == "esc" || k.String() == "q" {
			if m.state == tuiLoading {
				return m, tea.Quit
			}
		}
		return m, nil
	case tuiLoginHost:
		switch k.String() {
		case "esc":
			m.state = tuiList
		case "enter":
			host := strings.TrimSpace(m.hostInput.Value())
			if safeHost.MatchString(host) {
				m.loginHost = host
				m.state = tuiLoginConfirm
				m.note = ""
			} else {
				m.note = "请输入有效的主机名，可包含端口"
			}
		default:
			var cmd tea.Cmd
			m.hostInput, cmd = m.hostInput.Update(k)
			return m, cmd
		}
		return m, nil
	case tuiLoginConfirm:
		if k.String() == "enter" {
			cmd, err := official(context.Background(), m.loginKind, m.loginHost, m.path, true)
			if err != nil {
				m.state = tuiList
				if m.loginKind == "glab" {
					m.note = glabHelp()
				} else {
					m.note = "请先安装 npm CLI"
				}
				return m, nil
			}
			m.state = tuiWorking
			m.workText = "等待官方 CLI 登录…"
			return m, tea.ExecProcess(cmd, func(e error) tea.Msg { return loginResult{e} })
		}
		m.state = tuiList
		return m, nil
	case tuiDoctor:
		switch k.String() {
		case "down", "j":
			m.configScroll++
		case "up", "k":
			m.configScroll--
		default:
			m.state = tuiList
			m.configScroll = 0
		}
		m.configScroll = max(0, min(m.configScroll, len(m.diagnostic)-m.configPageSize()))
		return m, nil

	case tuiList:
		switch k.String() {
		case "pgdown", "right":
			m.detailScroll = min(m.detailScroll+1, max(0, len(m.details())-m.detailHeight()))
		case "pgup", "left":
			m.detailScroll = max(0, m.detailScroll-1)
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
				m.detailScroll = 0
			}
		case "down", "j":
			if m.cursor < m.rows()-1 {
				m.cursor++
				m.detailScroll = 0
			}
		case "d", "D":
			m.state = tuiWorking
			m.workText = "诊断当前项目依赖…"
			return m, tea.Batch(m.spin.Tick, func() tea.Msg { return diagnose(m.path, ".", false) })
		case "enter", "l", "L", "m":
			if k.String() != "m" && (m.cursor >= len(m.items) || public(m.items[m.cursor]) || k.String() != "enter") {
				m.loginKind, m.loginHost = "npmjs", "registry.npmjs.org"
				if m.cursor < len(m.items) && !public(m.items[m.cursor]) {
					if m.items[m.cursor].Rep.Kind != "gitlab-pat" {
						m.note = "请选择 npm 或 GitLab 账号"
						return m, nil
					}
					m.loginKind = "glab"
					m.loginHost = m.items[m.cursor].Entries[0].Host
				} else if n := m.cursor - len(m.items); n >= 0 && n < len(m.Glab) {
					m.loginKind = "glab"
					m.loginHost = m.Glab[n].Host
					if m.Glab[n].Status == "unavailable" {
						if _, err := glabExecutable(); err != nil {
							m.note = glabHelp()
							return m, nil
						}
					}
					if m.loginHost == "" {
						m.hostInput = textinput.New()
						m.hostInput.Placeholder = "gitlab.example.com"
						m.hostInput.CharLimit = 255
						m.hostInput.Width = min(60, m.contentWidth()-4)
						m.note = ""
						m.state = tuiLoginHost
						return m, m.hostInput.Focus()
					}
				}
				m.state = tuiLoginConfirm
				return m, nil
			}
			if m.cursor < len(m.items) {
				m.selected = m.items[m.cursor]
				m.input.SetValue("")
				m.input.Focus()
				m.note = ""
				m.state = tuiInput
				return m, textinput.Blink
			}
		case "e":
			m.configScroll = 0
			m.state = tuiConfig
		case "R":
			if m.cursor < len(m.items) {
				it := m.items[m.cursor]
				plan, err := buildRotationPlan(it.Entries, it.Rep, "", 0)
				if err != nil {
					m.note = err.Error()
					return m, nil
				}
				m.rotatePlan = plan
				m.note = ""
				m.state = tuiRotateConfirm
			}
		case "a":
			if inDesk() {
				m.note = "请在独立工具中管理自动换新"
				return m, nil
			}
			return m.toggleAuto()
		case "r":
			m.state = tuiLoading
			m.note = ""
			return m, tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))
		case "U":
			if m.canUpdate() {
				m.note = ""
				m.state = tuiWorking
				m.workText = "正在更新到 " + m.latest + "…"
				return m, tea.Batch(m.spin.Tick, selfUpdateCmd())
			}
		case "q", "esc":
			return m, tea.Quit
		}

	case tuiInput:
		switch k.String() {
		case "esc":
			m.input.Blur()
			m.state = tuiList
			return m, nil
		case "ctrl+y":
			if s, err := readClipboard(); err != nil {
				m.note = err.Error()
			} else if s == "" {
				m.note = "剪贴板是空的"
			} else {
				m.input.SetValue(s)
				m.input.CursorEnd()
				m.note = fmt.Sprintf("已从剪贴板读取 %d 个字符", len(s))
			}
			return m, nil
		case "enter":
			tok := strings.TrimSpace(m.input.Value())
			if err := validateToken(tok); err != nil {
				m.note = err.Error()
				return m, nil
			}
			m.input.Blur()
			m.state = tuiConfirm
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		return m, cmd

	case tuiConfirm:
		switch k.String() {
		case "esc":
			m.state = tuiInput
			m.input.Focus()
			return m, textinput.Blink
		case "enter":
			tok := strings.TrimSpace(m.input.Value())
			m.state = tuiWorking
			m.workText = ""
			return m, tea.Batch(m.spin.Tick, tuiApplyCmd(m.path, m.selected, tok))
		}

	case tuiResult:
		m.state = tuiLoading
		m.note = ""
		return m, tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))

	case tuiConfig:
		page := m.configPageSize()
		switch k.String() {
		case "up", "k":
			m.configScroll--
		case "down", "j":
			m.configScroll++
		case "pgup":
			m.configScroll -= page
		case "pgdown", " ":
			m.configScroll += page
		case "home", "g":
			m.configScroll = 0
		case "end", "G":
			m.configScroll = len(m.config) - page
		case "esc", "q", "enter", "e":
			m.state = tuiList
			return m, nil
		}
		m.clampConfigScroll(page)
		return m, nil

	case tuiRotateConfirm:
		switch k.String() {
		case "esc", "q":
			m.state = tuiList
			return m, nil
		case "enter":
			plan, path := m.rotatePlan, m.path
			m.state = tuiWorking
			m.workText = "正在让 GitLab 换新 " + plan.Old.Masked + "…"
			return m, tea.Batch(m.spin.Tick, func() tea.Msg {
				return tuiRotateDoneMsg{out: performRotation(path, plan, false)}
			})
		}

	case tuiRotateResult:
		m.state = tuiLoading
		m.note = ""
		return m, tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))
	}
	return m, nil
}
