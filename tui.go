package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hongmengchen/tui/theme"
)

var styles = theme.Default

type tuiState int

const (
	tuiLoading tuiState = iota
	tuiDoctor
	tuiLoginConfirm
	tuiList
	tuiInput
	tuiConfirm
	tuiWorking
	tuiResult
	tuiConfig // .npmrc 全部条目
	tuiRotateConfirm
	tuiRotateResult
)

type tokenItem struct {
	Entries []authEntry
	Rep     tokenReport
}

type tuiModel struct {
	accounts
	diagnostic           []string
	loginKind, loginHost string
	loginFailed          bool

	path   string
	items  []tokenItem
	config []configLine
	state  tuiState

	cursor        int
	width, height int

	input textinput.Model
	spin  spinner.Model

	note   string
	failed string

	workText string

	// 自身版本检查与升级
	latest    string
	checkErr  string
	updatedTo string

	selected tokenItem
	skipped  int

	// 结果
	backup   string
	verify   tokenReport
	resultOK bool
	wrote    bool
	restored bool

	// 条目浏览与自动换新
	configScroll int
	rotatePlan   rotatePlan
	rotateOut    rotateOutcome

	// 自动换新开关（存在本机配置里，不含 token）
	auto      autoSettings
	autoOn    bool
	autoErr   string
	autoTried bool // 启动时只自动换一次，别每轮 reload 都换
}

type tuiLoadedMsg struct {
	accounts
	path   string
	items  []tokenItem
	config []configLine
	err    error
}

type tuiRotateDoneMsg struct{ out rotateOutcome }

type tuiApplyDoneMsg struct {
	backup   string
	verify   tokenReport
	wrote    bool
	restored bool
	skipped  int
	err      error
}

type versionCheckMsg struct {
	latest string
	err    error
}

type selfUpdateDoneMsg struct {
	version string
	changed bool
	err     error
}

func newTuiModel(path string) tuiModel {
	ti := textinput.New()
	ti.Placeholder = "粘贴新的 token"
	ti.CharLimit = 512
	ti.EchoMode = textinput.EchoPassword
	ti.Width = 60

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.Accent

	m := tuiModel{path: path, state: tuiLoading, input: ti, spin: sp}
	if s, err := loadAutoSettings(); err != nil {
		m.autoErr = err.Error()
	} else {
		m.auto = s
		m.autoOn = s.AutoRefresh
	}
	return m
}

// maybeAutoRotate 在列表第一次加载出来时看一眼开关：开着、管的是这个文件、
// 有 token 进了阈值，就直接让 GitLab 换一组（只换一组，剩下的留给下次启动或定时 refresh）。
func (m tuiModel) maybeAutoRotate() (tea.Model, tea.Cmd) {
	if inDesk() || m.autoTried || !m.autoOn || m.autoErr != "" || len(m.items) == 0 {
		return m, nil
	}
	if !m.auto.targets(m.path) {
		return m, nil
	}
	m.autoTried = true
	ifDays := clampIfDays(m.auto.IfDays)
	for _, it := range m.items {
		if autoDue(it, ifDays) == "" {
			continue
		}
		plan, err := buildRotationPlan(it.Entries, it.Rep, "", 0)
		if err != nil {
			// 开关开着但这条换不了（比如 token 被改过）：说清楚，别悄悄跳过
			m.note = "自动换新跳过 " + it.Rep.Masked + ": " + err.Error()
			continue
		}
		m.rotatePlan = plan
		m.state = tuiWorking
		m.workText = "自动换新 " + plan.Old.Masked + "…"
		return m, tea.Batch(m.spin.Tick, func() tea.Msg {
			out := performRotation(m.path, plan, false)
			recordRefresh(m.path, out.Err != nil)
			return tuiRotateDoneMsg{out: out}
		})
	}
	return m, nil
}

// toggleAuto 是 TUI 里的 `a`：开之前逐组确认能自我轮换，和 CLI 的 auto on 一致
func (m tuiModel) toggleAuto() (tea.Model, tea.Cmd) {
	if m.autoOn {
		s := m.auto
		s.AutoRefresh = false
		if err := saveAutoSettings(s); err != nil {
			m.note = "关闭自动换新失败: " + err.Error()
			return m, nil
		}
		m.auto = s
		m.autoOn = false
		m.autoErr = ""
		m.note = "自动换新已关闭"
		return m, nil
	}
	candidates := privateOnly(m.items)
	if len(candidates) == 0 {
		m.note = "没有可自动换新的私有凭据"
		return m, nil
	}
	if problems := checkRefreshable(candidates); len(problems) > 0 {
		pr := problems[0]
		m.note = fmt.Sprintf("不能开启自动换新：%s %s", pr.Item.Rep.Masked, pr.Reason)
		if len(problems) > 1 {
			m.note += fmt.Sprintf("（还有 %d 组不行，详见 npm-token auto on）", len(problems)-1)
		}
		return m, nil
	}
	ifDays := clampIfDays(m.auto.IfDays)
	s := autoSettings{AutoRefresh: true, IfDays: ifDays, File: absPath(m.path)}
	if err := saveAutoSettings(s); err != nil {
		m.note = "开启自动换新失败: " + err.Error()
		return m, nil
	}
	m.auto = s
	m.autoOn = true
	m.autoErr = ""
	m.note = fmt.Sprintf("自动换新已开启：剩 %d 天以内时换", ifDays)
	return m, nil
}

func (m tuiModel) Init() tea.Cmd {
	if inDesk() {
		return tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))
	}
	return tea.Batch(m.spin.Tick, tuiLoadCmd(m.path), checkVersionCmd())
}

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

func tuiLoadCmd(path string) tea.Cmd {
	return func() tea.Msg {
		items, config, err := loadTokenItems(path)
		if os.IsNotExist(err) {
			err = nil
		}
		sort.SliceStable(items, func(i, j int) bool { return !public(items[i]) && public(items[j]) })
		return tuiLoadedMsg{path: path, items: items, config: config, err: err, accounts: checkAccounts(path, items)}
	}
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
	case tuiLoadedMsg:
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

func (m tuiModel) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.state {
	case tuiLoading, tuiWorking:
		if k.String() == "esc" || k.String() == "q" {
			if m.state == tuiLoading {
				return m, tea.Quit
			}
		}
		return m, nil
	case tuiLoginConfirm:
		if k.String() == "enter" {
			cmd, err := official(context.Background(), m.loginKind, m.loginHost, m.path, true)
			if err != nil {
				m.state = tuiList
				m.note = "未找到官方 CLI 或主机名无效"
				return m, nil
			}
			m.state = tuiWorking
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
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < m.rows()-1 {
				m.cursor++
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
					if m.loginHost == "" {
						m.note = "请选择私有凭据或使用 login glab --host 指定实例"
						return m, nil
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
		if m.restored {
			// 文件已经回到旧内容，直接把列表重读一遍
			return m, tea.Batch(m.spin.Tick, tuiLoadCmd(m.path))
		}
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

func (m tuiModel) View() string {
	var body string
	switch m.state {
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
	case tuiLoading:
		body = m.viewLoading()
	case tuiList:
		body = m.viewList()
	case tuiInput:
		body = m.viewInput()
	case tuiConfirm:
		body = m.viewConfirm()
	case tuiWorking:
		body = m.viewWorking()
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

func (m tuiModel) viewLoading() string {
	return styles.Title.Render("npm-token") + styles.Dim.Render("  v"+version+"  检查中") + "\n\n" +
		"  " + m.spin.View() + "  " + styles.Dim.Render("正在检查私有源、glab 和 npm 官方账号…")
}

func (m tuiModel) viewList() string {
	var b strings.Builder

	stats := styles.Dim.Render(fmt.Sprintf("%s · %d 个 token · %d 条配置", displayPath(m.path), len(m.items), len(m.config)))

	b.WriteString("\n")

	summary := summarize(m.items)
	headline := devLabel(summary.Development)
	if summary.Private.Entries == 0 {
		headline = "未配置私有凭据"
	}
	b.WriteString(styles.Title.Render("开发认证  ·  "+headline) + "\n")
	rows := []string{}
	for i, it := range m.items {
		rows = append(rows, m.renderCard(it, i == m.cursor))
	}
	add := func(title string, a account) {
		style := styles.CardOff
		if len(rows) == m.cursor {
			style = styles.CardOn
		}
		rows = append(rows, style.Render(theme.Truncate(title+"   "+a.label(), m.contentWidth())))
	}
	for _, a := range m.Glab {
		add("glab · "+a.Host, a)
	}
	if !m.hasPublic() {
		add("npmjs（可选）", m.NPM)
	}
	// Keep the selected row visible even in a compact embedded terminal.
	start, end := max(0, m.cursor), min(len(rows), m.cursor+1)
	height := max(3, m.height-11)
	if start < len(rows) {
		height -= lipgloss.Height(rows[start])
	}
	for start > 0 && height >= lipgloss.Height(rows[start-1]) {
		start--
		height -= lipgloss.Height(rows[start])
	}
	for end < len(rows) && height >= lipgloss.Height(rows[end]) {
		height -= lipgloss.Height(rows[end])
		end++
	}
	b.WriteString(strings.Join(rows[start:end], "\n") + "\n")
	if start > 0 || end < len(rows) {
		b.WriteString(styles.Dim.Render(fmt.Sprintf("  %d / %d", m.cursor+1, len(rows))) + "\n")
	}
	if m.note != "" {
		b.WriteString("\n  " + styles.Accent.Render(m.note) + "\n")
	}

	b.WriteString("\n")
	hints := []string{"↑↓", "选择", "Enter", "操作", "L", "登录", "D", "诊断", "r", "检查", "e", "条目"}
	if m.cursor < len(m.items) {
		hints = append(hints, "m", "替换")
		if m.items[m.cursor].Rep.Kind == "gitlab-pat" {
			hints = append(hints, "R", "换新")
		}
	}
	if !inDesk() {
		hints = append(hints, "a", "自动开关")
	}
	if m.canUpdate() {
		hints = append(hints, "U", "升级")
	}
	hints = append(hints, "q", exitHint())
	b.WriteString(tuiHints(hints...))
	return brandHeader(m.width, m.height-lipgloss.Height(b.String())-5,
		styles.Title.Render("npm-token")+styles.Dim.Render("  v"+version+"  开发环境"),
		stats+m.autoStatus()+m.updateStatus(),
	) + b.String()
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

func (m tuiModel) renderCard(it tokenItem, selected bool) string {
	w := m.contentWidth()
	label, style := tuiStatus(it.Rep)

	if public(it) {
		style := styles.CardOff
		if selected {
			style = styles.CardOn
		}
		return style.Render(theme.Truncate("npmjs · 官方登录（可选）   "+m.NPM.label(), w) + "\n" + styles.Dim.Render(theme.Truncate(it.Rep.Masked+"  "+label+" · 不影响 OIDC 发布", w)))
	}
	head := styles.Text.Render(it.Rep.Masked) + "   " + styles.Dim.Render(kindLabel(it.Rep.Kind)) + "   " + style.Render(label)

	meta := append([]string{}, it.Rep.Hosts...)
	meta = append(meta, it.Rep.Details...)
	metaLine := styles.Dim.Render(theme.Truncate(strings.Join(meta, " · "), w))

	last := []string{}
	if line := expiryLine(it.Rep); line != "" {
		last = append(last, line)
	}
	if it.Rep.Error != "" {
		last = []string{"按 r 重试，按 D 检查项目路由和权限"}
	} else {
		last = append(last, entrySummary(it.Rep))
	}

	body := head + "\n" + metaLine + "\n" + styles.Dim.Render(theme.Truncate(strings.Join(last, " · "), w))
	if selected {
		return styles.CardOn.Render(body)
	}
	return styles.CardOff.Render(body)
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

func (m tuiModel) viewWorking() string {
	text := m.workText
	if text == "" {
		text = "正在写入并验证新 token…"
	}
	return styles.Title.Render("npm-token") + styles.Dim.Render("  v"+version+"  处理中") + "\n\n" +
		"  " + m.spin.View() + "  " + styles.Dim.Render(text)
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
