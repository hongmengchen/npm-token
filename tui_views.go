package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

func (m tuiModel) View() string {
	var body string
	switch m.state {
	case tuiLoginHost:
		body = styles.Title.Render("登录 GitLab CLI") + "\n\n  GitLab 主机名\n  " + m.hostInput.View() + "\n  " + styles.Warn.Render(m.note) + "\n\n" + tuiHints("Enter", "下一步", "Esc", "取消")
	case tuiLoginConfirm:
		prompt := "通过 glab 登录 " + m.loginHost + "，由 glab 保存登录状态。"
		if m.loginKind == "npmjs" {
			prompt = "通过 npm login 更新 " + displayPath(m.path) + " 的 npmjs 登录。"
		}
		body = styles.Title.Render("确认官方登录") + "\n\n  " + prompt + "\n\n" + tuiHints("Enter", "继续", "Esc", "取消")
	case tuiDoctor:
		body = styles.Title.Render("当前项目诊断") + "\n\n"
		for _, row := range m.diagnostic[m.configScroll:min(len(m.diagnostic), m.configScroll+m.configPageSize())] {
			body += "  " + theme.Truncate(row, m.contentWidth()) + "\n"
		}
		body += "\n" + tuiHints("↑↓", "滚动", "Esc", "返回")
	case tuiLoading, tuiWorking, tuiList:
		body = m.viewList()
	case tuiInput:
		body = m.viewInput()
	case tuiConfirm:
		body = m.viewConfirm()
	case tuiResult:
		body = m.viewResult()
	case tuiConfig:
		body = m.viewConfig()
	case tuiRotateConfirm:
		body = m.viewRotateConfirm()
	case tuiRotateResult:
		body = m.viewRotateResult()
	}
	return "\n" + body + "\n"
}

// autoStatus 在标题行里显示自动换新开关的状态
func (m tuiModel) autoStatus() string {
	if inDesk() {
		return styles.Dim.Render("  ·  仅手动换新")
	}
	switch {
	case m.autoErr != "":
		return styles.Warn.Render("  ·  自动开关读不了")
	case m.autoOn && !m.auto.targets(m.path):
		return styles.Dim.Render("  ·  自动换新管的是 " + displayPath(m.auto.File))
	case m.autoOn:
		return styles.Good.Render(fmt.Sprintf("  ·  自动换新开（≤%d 天）", clampIfDays(m.auto.IfDays)))
	default:
		return styles.Dim.Render("  ·  自动换新关")
	}
}

// updateStatus 显示当前版本之外的一小段状态：检查中 / 已是最新 / 可升级 / 已升级
func (m tuiModel) updateStatus() string {
	if inDesk() {
		return styles.Dim.Render("  ·  由 HD 管理版本")
	}
	switch {
	case m.updatedTo != "":
		return styles.Good.Render("  ·  已更新到 " + m.updatedTo + "，重开生效")
	case m.canUpdate():
		return styles.Warn.Render("  ·  最新 " + m.latest + "，按 U 升级")
	case m.latest != "":
		return styles.Dim.Render("  ·  已是最新")
	case m.checkErr != "":
		return styles.Dim.Render("  ·  检查更新失败")
	default:
		return styles.Dim.Render("  ·  检查更新中…")
	}
}

func (m tuiModel) viewInput() string {
	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + styles.Dim.Render("  换新 token"))
	b.WriteString("\n\n")
	b.WriteString(m.selectedSummary())
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Dim.Render("新 token") + "\n")
	b.WriteString("  " + m.input.View() + "\n\n")
	if m.note != "" {
		b.WriteString("  " + styles.Accent.Render(m.note) + "\n\n")
	} else {
		b.WriteString("  " + styles.Dim.Render("粘贴后回车；也可以按 ctrl+y 从剪贴板读取") + "\n\n")
	}
	b.WriteString(tuiHints("enter", "下一步", "ctrl+y", "读剪贴板", "esc", "返回"))
	return b.String()
}

func (m tuiModel) viewConfirm() string {
	it := m.selected
	tok := strings.TrimSpace(m.input.Value())
	writable := 0
	for _, e := range it.Entries {
		if e.EnvName == "" {
			writable++
		}
	}

	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + styles.Dim.Render("  确认替换"))
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Label.Render("文件") + styles.Text.Render(displayPath(m.path)) + "\n")
	b.WriteString("  " + styles.Label.Render("主机") + styles.Text.Render(strings.Join(it.Rep.Hosts, ", ")) + "\n")
	b.WriteString("  " + styles.Label.Render("旧") + styles.Dim.Render(it.Rep.Masked) + "\n")
	b.WriteString("  " + styles.Label.Render("新") + styles.Accent.Render(maskToken(tok)) + "\n")
	b.WriteString("  " + styles.Label.Render("范围") + styles.Text.Render(fmt.Sprintf("%d 条认证配置", writable)) + "\n")
	if skipped := len(it.Entries) - writable; skipped > 0 {
		b.WriteString("  " + styles.Label.Render("") + styles.Dim.Render(fmt.Sprintf("另有 %d 条用环境变量，会跳过", skipped)) + "\n")
	}
	b.WriteString("\n")
	b.WriteString("  " + styles.Dim.Render("会先备份成 "+displayPath(m.path)+".bak.<时间戳>，写入后联网复验") + "\n")
	b.WriteString("\n")
	b.WriteString(tuiHints("enter", "写入并验证", "esc", "返回"))
	return b.String()
}

func (m tuiModel) viewResult() string {
	var head string
	switch {
	case m.restored:
		head = styles.Bad.Render("✗ 新 token 被拒绝，已自动还原")
	case m.resultOK:
		head = styles.Good.Render("✓ 已更新")
	case m.wrote && m.failed == "":
		head = styles.Warn.Render("! 已写入，但没能确认状态")
	case m.wrote:
		head = styles.Warn.Render("! 已写入，但验证未通过")
	default:
		head = styles.Bad.Render("✗ 替换失败")
	}

	writable := 0
	for _, e := range m.selected.Entries {
		if e.EnvName == "" {
			writable++
		}
	}

	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + "  " + head)
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Label.Render("文件") + styles.Text.Render(displayPath(m.path)) + "\n")
	b.WriteString("  " + styles.Label.Render("条目") + styles.Text.Render(fmt.Sprintf("%d 条", writable)) + "\n")
	if m.skipped > 0 {
		b.WriteString("  " + styles.Label.Render("") + styles.Dim.Render(fmt.Sprintf("跳过 %d 条环境变量条目", m.skipped)) + "\n")
	}
	if m.backup != "" {
		b.WriteString("  " + styles.Label.Render("备份") + styles.Dim.Render(displayPath(m.backup)) + "\n")
	}
	if m.failed != "" {
		b.WriteString("  " + styles.Label.Render("问题") + styles.Bad.Render(m.failed) + "\n")
	} else if m.restored {
		reason := firstNonEmpty(m.verify.Error, m.verify.ExpiresIn)
		if reason != "" {
			b.WriteString("  " + styles.Label.Render("原因") + styles.Bad.Render(reason) + "\n")
		}
		b.WriteString("  " + styles.Label.Render("") + styles.Dim.Render("文件已恢复成原来的 token，可以换个新值再试") + "\n")
	} else if m.verify.Masked != "" {
		label := "验证"
		style := styles.Good
		if m.verify.Valid == nil || !*m.verify.Valid {
			label, style = "问题", styles.Warn
		}
		b.WriteString("  " + styles.Label.Render(label) + style.Render(firstNonEmpty(m.verify.ExpiresIn, m.verify.Error, "状态未知")) + "\n")
		if m.backup != "" {
			b.WriteString("\n  " + styles.Dim.Render("要还原: cp "+displayPath(m.backup)+" "+displayPath(m.path)) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(tuiHints("任意键", "返回列表"))
	return b.String()
}

func (m tuiModel) viewConfig() string {
	page := m.configPageSize()
	start := m.configScroll
	if start > len(m.config)-page {
		start = len(m.config) - page
	}
	if start < 0 {
		start = 0
	}
	end := start + page
	if end > len(m.config) {
		end = len(m.config)
	}

	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + styles.Dim.Render("  .npmrc 条目  "+displayPath(m.path)))
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Dim.Render(fmt.Sprintf("%d 条配置，敏感值已打码", len(m.config))) + "\n")
	if len(m.config) == 0 {
		b.WriteString("  " + styles.Dim.Render("文件里没有 key=value 条目") + "\n")
	}
	w := m.contentWidth()
	for _, c := range m.config[start:end] {
		valStyle := styles.Text
		switch {
		case c.Secret:
			valStyle = styles.Dim
		case c.Kind == "registry":
			valStyle = styles.Accent
		}
		line := styles.Dim.Render(fmt.Sprintf("%4d", c.LineNo)) + "  " +
			styles.Text.Render(c.Key) + styles.Dim.Render(" = ") + valStyle.Render(c.Value)
		b.WriteString("  " + theme.Truncate(line, w) + "\n")
	}
	b.WriteString("\n")
	if len(m.config) > page {
		b.WriteString(tuiHints("↑↓", "滚动", "pgup/pgdn", "翻页", "esc", "返回") +
			styles.Dim.Render(fmt.Sprintf("   %d–%d / %d", start+1, end, len(m.config))) + "\n")
	} else {
		b.WriteString(tuiHints("esc", "返回") + "\n")
	}
	return b.String()
}

func (m tuiModel) viewRotateConfirm() string {
	plan := m.rotatePlan
	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + styles.Dim.Render("  GitLab token 自动换新"))
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Label.Render("文件") + styles.Text.Render(displayPath(m.path)) + "\n")
	b.WriteString("  " + styles.Label.Render("主机") + styles.Text.Render(plan.Host) + "\n")
	b.WriteString("  " + styles.Label.Render("旧") + styles.Dim.Render(plan.Old.Masked) + "   " +
		styles.Dim.Render(kindLabel(plan.Old.Kind)) + "   " + styles.Good.Render("✓ 有效") + "\n")
	scope := fmt.Sprintf("%d 条认证配置", len(plan.Entries))
	if plan.Skipped > 0 {
		scope += fmt.Sprintf("，跳过 %d 条环境变量", plan.Skipped)
	}
	b.WriteString("  " + styles.Label.Render("范围") + styles.Text.Render(scope) + "\n")
	exp := plan.ExpiresAt
	if exp == "" {
		exp = "不设"
	}
	b.WriteString("  " + styles.Label.Render("新到期") + styles.Text.Render(exp) +
		styles.Dim.Render("（"+plan.ExpiryNote+"）") + "\n")
	b.WriteString("\n")
	b.WriteString("  " + styles.Warn.Render("! 换完旧 token 立刻失效") + "\n")
	b.WriteString("  " + styles.Dim.Render("别的机器、CI 变量里还用着同一串的话，那边会一起断；") + "\n")
	b.WriteString("  " + styles.Dim.Render("GitLab 发现旧 token 再被使用，会把同一家族的新 token 也撤销") + "\n")
	b.WriteString("\n")
	b.WriteString(tuiHints("enter", "开始换新", "esc", "返回"))
	return b.String()
}

func (m tuiModel) viewRotateResult() string {
	out := m.rotateOut
	var head string
	switch {
	case out.Err == nil:
		head = styles.Good.Render("✓ 已换新 token")
	case !out.Rotated:
		head = styles.Bad.Render("✗ 换新失败，什么都没改")
	default:
		head = styles.Warn.Render("! 新 token 已生效，但收尾没走完")
	}

	var b strings.Builder
	b.WriteString(styles.Title.Render("npm-token") + "  " + head)
	b.WriteString("\n\n")
	b.WriteString("  " + styles.Label.Render("文件") + styles.Text.Render(displayPath(m.path)) + "\n")
	if out.Host != "" {
		b.WriteString("  " + styles.Label.Render("主机") + styles.Text.Render(out.Host) + "\n")
	}
	if out.Rotated {
		exp := out.NewExpiry
		if exp == "" {
			exp = "不设"
		}
		b.WriteString("  " + styles.Label.Render("新到期") + styles.Text.Render(exp) + "\n")
	}
	if out.Updated > 0 {
		line := fmt.Sprintf("%d 条", out.Updated)
		if out.Skipped > 0 {
			line += fmt.Sprintf("，跳过 %d 条环境变量", out.Skipped)
		}
		b.WriteString("  " + styles.Label.Render("更新") + styles.Text.Render(line) + "\n")
	}
	if out.Backup != "" {
		b.WriteString("  " + styles.Label.Render("备份") + styles.Dim.Render(displayPath(out.Backup)) + "\n")
	}
	if out.Verify.Masked != "" {
		label, style := "验证", styles.Good
		if out.Verify.Valid == nil || !*out.Verify.Valid {
			label, style = "验证", styles.Warn
		}
		b.WriteString("  " + styles.Label.Render(label) +
			style.Render(firstNonEmpty(expiryLine(out.Verify), out.Verify.Error, "状态未知")) + "\n")
	}
	if out.Err != nil {
		b.WriteString("  " + styles.Label.Render("问题") + styles.Bad.Render(out.Err.Error()) + "\n")
	}
	if out.Recovery != "" {
		b.WriteString("  " + styles.Label.Render("恢复") + styles.Dim.Render(displayPath(out.Recovery)) + "\n")
	}
	if out.Rotated && out.Err != nil {
		b.WriteString("\n")
		b.WriteString("  " + styles.Warn.Render("旧 token 已经被 GitLab 撤销，不能回滚") + "\n")
		if out.Recovery != "" {
			b.WriteString("  " + styles.Dim.Render("新 token 同时写在 .npmrc 和恢复文件里，确认无误后可以删掉恢复文件") + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(tuiHints("任意键", "返回列表"))
	return b.String()
}

func (m tuiModel) selectedSummary() string {
	label, style := tuiStatus(m.selected.Rep)
	var b strings.Builder
	b.WriteString("  " + styles.Label.Render("文件") + styles.Text.Render(displayPath(m.path)) + "\n")
	b.WriteString("  " + styles.Label.Render("token") + styles.Text.Render(m.selected.Rep.Masked) +
		"   " + styles.Dim.Render(kindLabel(m.selected.Rep.Kind)) + "   " + style.Render(label) + "\n")
	b.WriteString("  " + styles.Label.Render("主机") + styles.Text.Render(strings.Join(m.selected.Rep.Hosts, ", ")) + "\n")
	b.WriteString("  " + styles.Label.Render("条目") + styles.Dim.Render(entrySummary(m.selected.Rep)))
	return b.String()
}

func (m tuiModel) contentWidth() int {
	w := m.width - 4
	if w < 40 {
		w = 40
	}
	if w > 110 {
		w = 110
	}
	return w
}

func tuiHints(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, styles.Key.Render(pairs[i])+styles.Dim.Render(" "+pairs[i+1]))
	}
	return "  " + strings.Join(parts, styles.Dim.Render("  ·  "))
}

func tuiStatus(r tokenReport) (string, lipgloss.Style) {
	switch {
	case r.HTTP == 401:
		return "认证失败 · HTTP 401", styles.Bad
	case r.HTTP == 403:
		return "权限受限 · HTTP 403", styles.Warn
	case r.HTTP >= 400:
		return fmt.Sprintf("待核实 · HTTP %d", r.HTTP), styles.Warn
	case r.Valid == nil && r.HTTP == 0 && r.Error != "":
		return "网络或响应异常", styles.Warn
	case r.Revoked:
		return "✗ 已撤销", styles.Bad
	case r.Expired:
		return "✗ 已过期", styles.Bad
	case r.Valid != nil && !*r.Valid:
		return "✗ 无效", styles.Bad
	case r.Valid != nil && *r.Valid && strings.Contains(r.ExpiresIn, "该换了"):
		return "! 快到期了", styles.Warn
	case r.Valid != nil && *r.Valid:
		return "✓ 有效", styles.Good
	default:
		return "? 判断不了", styles.Warn
	}
}

func entrySummary(r tokenReport) string {
	ok, denied, unknown := 0, 0, 0
	for _, e := range r.Entries {
		switch e.Access {
		case "ok":
			ok++
		case "denied":
			denied++
		default:
			unknown++
		}
	}
	switch {
	case denied > 0:
		return fmt.Sprintf("%d/%d 个条目不可访问", denied, len(r.Entries))
	case unknown == len(r.Entries):
		return "条目状态未验证"
	case unknown > 0:
		return fmt.Sprintf("%d 个条目可用，%d 个未验证", ok, unknown)
	default:
		return fmt.Sprintf("%d 个条目全部可访问", ok)
	}
}

type loginResult struct{ err error }

func (m tuiModel) hasPublic() bool {
	for _, it := range m.items {
		if public(it) {
			return true
		}
	}
	return false
}
func (m tuiModel) rows() int {
	n := len(m.items) + len(m.Glab)
	if !m.hasPublic() {
		n++
	}
	return n
}
