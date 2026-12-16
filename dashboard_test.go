package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"strings"
	"testing"
)

func TestMixedGlabHosts(t *testing.T) {
	items := []tokenItem{{Entries: []authEntry{{Host: "work.example"}}, Rep: tokenReport{Kind: "gitlab-pat"}}}
	input := glabRows([]byte("{\"hosts\":[{\"host\":\"other.example\",\"state\":\"error\",\"token_source\":\"none\"},{\"host\":\"work.example\",\"state\":\"success\",\"token_source\":\"keyring\"}]}"))
	rows := projectHosts(input, items)
	if len(rows) != 2 || rows[0].Status != "authenticated" || rows[1].Status != "signed_out" {
		t.Fatal(rows)
	}
	rows = projectHosts([]account{{Status: "unavailable"}}, items)
	if len(rows) != 1 || rows[0].Host != "work.example" || rows[0].Status != "unavailable" {
		t.Fatal(rows)
	}
	m := tuiModel{state: tuiList, accounts: accounts{Glab: []account{{Status: "unknown"}}}}
	next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(tuiModel)
	if m.state != tuiLoginHost {
		t.Fatal("need host prompt")
	}
	m.hostInput.SetValue("--invalid")
	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if next.(tuiModel).state != tuiLoginHost {
		t.Fatal("accepted invalid host")
	}
	m.hostInput.SetValue("work.example")
	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if n := next.(tuiModel); n.state != tuiLoginConfirm || n.loginHost != "work.example" {
		t.Fatal("no confirmation")
	}
}

func TestSplitAndProgressiveRefresh(t *testing.T) {
	useTempSettings(t)
	path := writeTemp(t, "//work.example/api/v4/projects/99/packages/npm/:_authToken=glpat-synthetic-not-for-display\n")
	m := newTuiModel(path)
	m.width, m.height = 110, 28
	if s := m.View(); !strings.Contains(s, "work.example") || strings.Contains(s, "synthetic") {
		t.Fatal(s)
	}
	item := m.items[0]
	item.Rep.Kind = "gitlab-pat"
	item.Rep.Valid = boolPtr(true)
	item.Rep.Entries[0].Access = "ok"
	next, _ := m.Update(credentialsMsg{items: []tokenItem{item}})
	m = next.(tuiModel)
	if s := m.View(); !strings.Contains(s, "项目 99") || !strings.Contains(s, "可访问") || m.state != tuiLoading {
		t.Fatal(s)
	}
	next, _ = m.Update(accountsMsg{Glab: []account{{Status: "authenticated", Host: "work.example", Source: "keyring"}}})
	m = next.(tuiModel)
	if m.state != tuiList {
		t.Fatal("still loading")
	}
	for _, width := range []int{42, 72, 84, 110, 155} {
		m.width = width
		s := m.View()
		if strings.Contains(s, "│") != (width >= 84) || lipgloss.Width(s) > width || strings.Contains(s, "synthetic") {
			t.Fatalf("%d: %s", width, s)
		}
	}
	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(tuiModel)
	if s := m.View(); !strings.Contains(s, "glab auth login") || strings.Contains(s, "项目 99") {
		t.Fatal(s)
	}
	next, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	m = next.(tuiModel)
	if s := m.View(); !strings.Contains(s, "正在检查") || !strings.Contains(s, "glab auth login") || m.cursor != 1 {
		t.Fatal(s)
	}
}
func TestShortInputsStayMasked(t *testing.T) {
	for _, v := range []string{"x", "ab", "glpat-good", "123456789"} {
		if strings.Contains(strings.ReplaceAll(maskToken(v), "…", ""), v) {
			t.Fatal("short value visible")
		}
	}
}
