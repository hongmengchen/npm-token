package main

import (
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m.handleKey(msg)

	case spinner.TickMsg:
		if m.state != tuiLoading && m.state != tuiWorking {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case diagnosis:
		m.state = tuiDoctor
		m.configScroll = 0
		m.diagnostic = strings.Split(msg.text(), "\n")
		return m, nil
	case loginResult:
		m.state = tuiLoading
		m.loginFailed = msg.err != nil
		m.workText = ""
		return m, tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))
	case credentialsMsg:
		m.credentialsDone = true
		m.items, m.config, m.loadErr = msg.items, msg.config, msg.err
		return m.finishChecks()
	case accountsMsg:
		m.accountsDone = true
		m.accounts = accounts(msg)
		return m.finishChecks()
	case tuiLoadedMsg:
		m.detailScroll = 0
		m.accounts = msg.accounts
		m.path = msg.path
		m.items = msg.items
		m.config = msg.config
		m.state = tuiList
		m.clampCursor()
		if msg.err != nil {
			m.note = msg.err.Error()
		} else {
			m.note = ""
		}
		if m.loginFailed {
			m.note = "登录取消或失败，已重新检查"
			m.loginFailed = false
		}
		return m.maybeAutoRotate()

	case versionCheckMsg:
		if msg.err != nil {
			m.checkErr = msg.err.Error()
		} else {
			m.latest = strings.TrimPrefix(msg.latest, "v")
		}
		return m, nil

	case selfUpdateDoneMsg:
		m.state = tuiList
		if msg.err != nil {
			m.note = "更新失败: " + msg.err.Error()
			return m, nil
		}
		m.latest = msg.version
		if msg.changed {
			m.updatedTo = msg.version
			m.note = ""
		} else {
			m.note = "已经是最新版本"
		}
		return m, nil

	case tuiApplyDoneMsg:
		m.state = tuiResult
		m.backup = msg.backup
		m.verify = msg.verify
		m.wrote = msg.wrote
		m.restored = msg.restored
		m.skipped = msg.skipped
		m.resultOK = msg.err == nil && msg.wrote && !msg.restored &&
			msg.verify.Valid != nil && *msg.verify.Valid
		if msg.err != nil {
			m.failed = msg.err.Error()
		} else {
			m.failed = ""
		}
		return m, nil

	case tuiRotateDoneMsg:
		m.rotateOut = msg.out
		m.state = tuiRotateResult
		return m, nil
	}

	return m, nil
}
