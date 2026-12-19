package main

import (
	"os"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func checkVersionCmd() tea.Cmd {
	return func() tea.Msg {
		rel, err := fetchLatestRelease()
		if err != nil {
			return versionCheckMsg{err: err}
		}
		return versionCheckMsg{latest: rel.TagName}
	}
}

func (m tuiModel) canUpdate() bool {
	return !inDesk() && m.updatedTo == "" && m.latest != "" && isNewer(m.latest, version)
}

// selfUpdateCmd 下载并替换当前可执行文件；替换后要重开程序才会用上新版本
func selfUpdateCmd() tea.Cmd {
	return func() tea.Msg {
		rel, err := fetchLatestRelease()
		if err != nil {
			return selfUpdateDoneMsg{err: err}
		}
		latest := strings.TrimPrefix(rel.TagName, "v")
		if !isNewer(latest, version) {
			return selfUpdateDoneMsg{version: latest}
		}
		if _, err := applyRelease(rel); err != nil {
			return selfUpdateDoneMsg{err: err}
		}
		return selfUpdateDoneMsg{version: latest, changed: true}
	}
}

type credentialsMsg struct {
	items  []tokenItem
	config []configLine
	err    error
}
type accountsMsg accounts

func tuiLoadCmd(path string) tea.Cmd {
	return tea.Batch(func() tea.Msg {
		items, config, err := loadTokenItems(path)
		if os.IsNotExist(err) {
			err = nil
		}
		sort.SliceStable(items, func(i, j int) bool { return !public(items[i]) && public(items[j]) })
		return credentialsMsg{items, config, err}
	}, func() tea.Msg { return accountsMsg(checkAccounts(path, nil)) })
}

// Show whichever source completed first. Mutating actions stay locked until
// both sets of checks finish and the visible row can be resolved unambiguously.
func (m tuiModel) finishChecks() (tea.Model, tea.Cmd) {
	m.clampCursor()
	if !m.accountsDone || !m.credentialsDone {
		return m, nil
	}
	m.credentialsDone, m.accountsDone = false, false
	m.Glab = projectHosts(m.Glab, m.items)
	return m.Update(tuiLoadedMsg{accounts: m.accounts, path: m.path, items: m.items, config: m.config, err: m.loadErr})
}

func loadTokenItems(path string) ([]tokenItem, []configLine, error) {
	f, err := parseNpmrc(path)
	if err != nil {
		return nil, nil, err
	}
	var items []tokenItem
	for _, g := range groupByToken(f.Auth) {
		items = append(items, tokenItem{Entries: g.Entries, Rep: checkToken(g.Entries)})
	}
	return items, f.Config, nil
}
