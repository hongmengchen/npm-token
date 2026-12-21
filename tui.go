package main

import (
	"fmt"
	"sort"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hongmengchen/tui/theme"
)

var styles = theme.Default

type tuiState int

const (
	tuiLoading tuiState = iota
	tuiDoctor
	tuiLoginHost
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
	diagnostic                    []string
	loginKind, loginHost          string
	loginFailed                   bool
	hostInput                     textinput.Model
	credentialsDone, accountsDone bool
	loadErr                       error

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
	detailScroll int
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
	// Paint local rows immediately while the first network checks are pending.
	if f, err := parseNpmrc(path); err == nil {
		m.config = f.Config
		for _, g := range groupByToken(f.Auth) {
			r := tokenReport{Masked: maskToken(g.Entries[0].Value), Hosts: uniqueHosts(g.Entries), Kind: "pending"}
			for _, e := range g.Entries {
				r.Entries = append(r.Entries, entryReport{Registry: e.Registry(), ProjectID: e.ProjectID})
			}
			m.items = append(m.items, tokenItem{Entries: g.Entries, Rep: r})
		}
		sort.SliceStable(m.items, func(i, j int) bool { return !public(m.items[i]) && public(m.items[j]) })
	}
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
