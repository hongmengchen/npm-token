package main

import (
	"fmt"
	"runtime"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func glabHelp() string {
	if runtime.GOOS == "windows" {
		return "安装 glab：winget install glab.glab   ·   安装后按 r 检查"
	}
	return "安装 GitLab CLI 后按 r 检查 · https://gitlab.com/gitlab-org/cli"
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (m tuiModel) detailHeight() int {
	if m.height == 0 {
		return 15
	}
	if m.width < 84 {
		if m.height < 20 {
			return max(3, m.height-10)
		}
		return max(3, m.height-15)
	}
	return max(4, m.height-11)
}

func (m tuiModel) details() []string {
	var out []string
	n := m.cursor - len(m.items)
	if n >= 0 && n < len(m.Glab) {
		a := m.Glab[n]
		out = []string{styles.Title.Render("GitLab CLI  ·  glab"), a.Host, a.label(), ""}
		switch a.Status {
		case "unavailable":
			out = append(out, glabHelp())
		case "authenticated":
			out = append(out, "可供 Agent 调用 GitLab CLI。", "登录由 glab 独立管理。")
		case "timeout", "check_failed", "unknown":
			out = append(out, "无法核实登录，请检查网络后按 r 重试。")
		default:
			out = append(out, "按 Enter 通过 glab 交互登录。")
		}
		if a.Host != "" && a.Status != "unavailable" {
			out = append(out, "", styles.Dim.Render("glab auth login --hostname "+a.Host))
		}
		return out
	}
	if n >= 0 || public(m.items[m.cursor]) {
		out = []string{styles.Title.Render("npm 官方登录  ·  可选"), "registry.npmjs.org", firstNonEmpty(m.NPM.label(), "等待检查"), "", "按 Enter 交给 npm login 登录。", "不影响私有依赖及 CI 的 OIDC 发布。"}
		if n >= 0 {
			return out
		}
	}
	it := m.items[m.cursor]
	r := it.Rep
	status, style := tuiStatus(r)
	if r.Kind == "pending" {
		out = []string{styles.Title.Render("正在检查访问权限…")}
	} else if !public(it) {
		out = []string{styles.Title.Render(kindLabel(r.Kind)+"  "+r.Masked) + "    " + style.Render(status)}
		if date := expiryLine(r); date != "" {
			out = append(out, date)
		}
		for _, v := range r.Details {
			out = append(out, styles.Dim.Render(plain(v)))
		}
		if r.Error != "" {
			out = append(out, styles.Warn.Render("按 r 重试，按 D 检查项目路由和权限"))
		}
	}
	out = append(out, "", styles.Title.Render("关联条目")+"   "+styles.Dim.Render(entrySummary(r)))
	for i, e := range r.Entries {
		mark := styles.Dim.Render("? 未验证")
		if e.Access == "ok" {
			mark = styles.Good.Render("✓ 可访问")
		} else if e.Access == "denied" {
			mark = styles.Bad.Render("× 不可用")
			if _, code, ok := strings.Cut(e.Note, "HTTP "); ok && (code == "401" || code == "403" || code == "404") {
				mark = styles.Bad.Render("× " + code + "   ")
			}
		}
		target := strings.TrimPrefix(registryURL(e.Registry), "https://")
		if target == "" {
			target = "地址无效或含敏感参数"
		}
		if e.ProjectID != "" {
			if i < len(it.Entries) && strings.HasPrefix(target, it.Entries[i].Host+"/") {
				target = strings.TrimPrefix(target, it.Entries[i].Host)
			}
			target = "项目 " + plain(e.ProjectID) + "  ·  " + target
		}
		line := ""
		if i < len(it.Entries) {
			line = fmt.Sprintf("L%-3d ", it.Entries[i].LineNo+1)
		}
		out = append(out, mark+"  "+styles.Dim.Render(line)+plain(target))
	}
	return out
}

func (m tuiModel) viewList() string {
	w := m.width
	if w == 0 {
		w = 96
	}
	w = max(10, w-2)
	wide := m.width >= 84
	left := w
	if wide {
		left = min(43, w*36/100)
	}
	right := w
	if wide {
		right = w - left - 5
	}
	short := m.height > 0 && m.height < 20
	headline := devLabel(summarize(m.items).Development)
	if len(privateOnly(m.items)) == 0 {
		headline = "未配置私有凭据"
	}
	initial := m.state == tuiLoading && len(m.items) == 0 && m.NPM.Host == "" && len(m.Glab) == 0
	if initial || m.state == tuiLoading && len(m.items) > 0 && m.items[0].Rep.Kind == "pending" {
		headline = "检查中"
	}
	stats := styles.Dim.Render(fmt.Sprintf("%s · %d 条配置", plain(displayPath(m.path)), len(m.config))) + m.autoStatus() + m.updateStatus()
	title := styles.Title.Render("npm-token") + styles.Dim.Render("  v"+version) + "    开发认证 · " + headline
	header := brandHeader(w, 0, ansi.Truncate(title, max(1, w-8), "…"), ansi.Truncate(stats, max(1, w-8), "…"))
	if short {
		header = ansi.Truncate(title, w, "…") + "\n"
	}
	var rows []string
	npmLabel := firstNonEmpty(m.NPM.label(), "等待检查")
	var selected int
	add := func(label, status string) {
		i := len(rows) / 3
		cursor := "  "
		style := styles.Text
		if i == m.cursor {
			selected = len(rows)
			cursor = styles.Accent.Render("❯ ")
			style = styles.Accent.Bold(true)
		}
		rows = append(rows, cursor+style.Render(ansi.Truncate(plain(label), left-2, "…")), "  "+ansi.Truncate(status, left-2, "…"), "")
	}
	for _, it := range m.items {
		if public(it) {
			add("npmjs · 官方登录 · 可选", npmLabel)
			continue
		}
		label, style := tuiStatus(it.Rep)
		host := strings.Join(it.Rep.Hosts, ", ")
		if host == "" && len(it.Entries) > 0 {
			host = it.Entries[0].Host
		}
		if !safeHost.MatchString(host) {
			host = "私有依赖"
		}
		kind := kindLabel(it.Rep.Kind)
		if it.Rep.Kind == "pending" {
			label = "检查中"
			kind = "私有凭据"
		}
		add(firstNonEmpty(host, "私有依赖")+" · "+kind, it.Rep.Masked+"  "+style.Render(label))
	}
	for _, a := range m.Glab {
		add("glab · "+firstNonEmpty(a.Host, "GitLab CLI"), a.label())
	}
	if m.state == tuiLoading && len(m.Glab) == 0 && m.hasPublic() {
		add("glab · GitLab CLI", "等待检查")
	}
	if !m.hasPublic() {
		add("npmjs · 官方登录 · 可选", npmLabel)
	}
	detail := m.details()
	if initial {
		rows = []string{"  私有依赖", "  等待配置", "", "  glab · GitLab CLI", "  等待检查", "", "  npmjs · 官方登录", "  等待检查"}
		detail = []string{styles.Title.Render("关联条目"), "正在读取用户配置…"}
	}
	height := m.detailHeight()
	count := height
	if !wide {
		count = 5
		if short {
			count = 2
		}
	}
	start := max(0, min(selected-3, len(rows)-count))
	if !wide && count >= 5 {
		start = max(0, selected-3)
	}
	if selected+2 > start+count {
		start = selected + 2 - count
	}
	rows = rows[start:min(start+count, len(rows))]
	offset := max(0, min(m.detailScroll, len(detail)-height))
	more := len(detail) > height
	detail = detail[offset:min(offset+height, len(detail))]
	var lines []string
	if wide {
		// Keep actions anchored while switching between a credential and a CLI account.
		block := max(10, len(rows), len(detail))
		for _, it := range m.items {
			block = max(block, len(it.Rep.Details)+len(it.Rep.Entries)+5)
		}
		for i := 0; i < min(height, block); i++ {
			var l, r string
			if i < len(rows) {
				l = rows[i]
			}
			if i < len(detail) {
				r = detail[i]
			}
			lines = append(lines, l+strings.Repeat(" ", max(0, left-lipgloss.Width(l)))+styles.Dim.Render("  │  ")+ansi.Truncate(r, right, "…"))
		}
	} else {
		lines = append(lines, rows...)
		lines = append(lines, styles.Dim.Render(strings.Repeat("─", w)))
		for _, r := range detail {
			lines = append(lines, ansi.Truncate(r, right, "…"))
		}
	}
	hints := []string{"↑↓", "选择", "Enter", "登录"}
	if m.cursor < len(m.items) && !public(m.items[m.cursor]) {
		hints = []string{"↑↓", "选择", "Enter", "替换"}
		if m.items[m.cursor].Rep.Kind == "gitlab-pat" {
			hints = append(hints, "R", "换新", "L", "登录")
		}
	}
	if more {
		hints = append(hints, "←→", "条目滚动")
	}
	hints = append(hints, "D", "诊断", "e", "全部配置", "r", "刷新")
	if !inDesk() {
		hints = append(hints, "a", "自动开关")
	}
	if m.canUpdate() {
		hints = append(hints, "U", "升级")
	}
	hints = append(hints, "q", exitHint())
	status := styles.Accent.Render(plain(m.note))
	switch m.state {
	case tuiLoading:
		scope := "私有源、glab 和 npm 官方账号"
		if m.credentialsDone {
			scope = "glab 和 npm 官方账号"
		} else if m.accountsDone {
			scope = "私有源"
		}
		status = m.spin.View() + "  正在检查" + scope + "…"
		hints = []string{"↑↓", "选择", "q", exitHint()}
	case tuiWorking:
		status = m.spin.View() + "  " + firstNonEmpty(m.workText, "正在写入并验证新 token…")
		hints = nil
	}
	footer := ""
	for i := 0; i < len(hints); i += 2 {
		pair := tuiHints(hints[i : i+2]...)
		if lipgloss.Width(footer[strings.LastIndex(footer, "\n")+1:])+lipgloss.Width(pair) > w {
			footer += "\n"
		}
		footer += ansi.Truncate(pair, w, "…")
	}
	return header + "\n" + strings.Join(lines, "\n") + "\n" + ansi.Truncate(status, w, "…") + "\n" + footer
}
