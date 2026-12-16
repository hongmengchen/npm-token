package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type registrySummary struct {
	Entries    int  `json:"entries"`
	Accessible int  `json:"accessible"`
	Days       *int `json:"expiresInDays,omitempty"`
}
type diagnosis struct {
	Development string          `json:"development"`
	Private     registrySummary `json:"privateRegistry"`
	accounts
	Issues   []string `json:"issues"`
	Routes   []string `json:"routes"`
	Verified int      `json:"packagesVerified"`
}

func (d *diagnosis) issue(block bool, reason string) {
	if block {
		d.Development = "blocked"
	} else if d.Development != "blocked" {
		d.Development = "unknown"
	}
	d.Issues = appendUnique(d.Issues, reason)
}
func (d diagnosis) code() int {
	switch d.Development {
	case "ready":
		return 0
	case "blocked":
		return 1
	}
	return 2
}

func summarize(items []tokenItem) diagnosis {
	d := diagnosis{Development: "ready", Issues: []string{}, Routes: []string{}}
	for _, it := range items {
		if public(it) {
			continue
		}
		r := it.Rep
		d.Private.Entries += len(r.Entries)
		if days, ok := daysLeft(r.ExpiresAt); ok && (d.Private.Days == nil || days < *d.Private.Days) {
			d.Private.Days = &days
		}
		switch {
		case r.HTTP == 401:
			d.issue(true, "私有源认证失败 HTTP 401")
		case r.HTTP == 403:
			d.issue(false, "身份查询受限 HTTP 403，需核对权限")
		case r.Valid == nil:
			d.issue(false, "私有源无法验证，请检查网络与服务")
		case !*r.Valid || r.Revoked:
			d.issue(true, "私有凭据失效或未设置")
		}
		for _, e := range r.Entries {
			switch e.Access {
			case "ok":
				d.Private.Accessible++
			case "denied":
				d.issue(true, "私有项目访问失败，检查项目与权限 "+e.Note)
			case "unknown":
				if r.Valid != nil && *r.Valid {
					d.issue(false, "项目访问状态未知")
				}
			}
		}
	}
	return d
}

var packageName = regexp.MustCompile(`^(@[a-zA-Z0-9_.-]+/)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
var scopeName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func registryURL(raw string) string {
	value, _ := resolveValue(raw)
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.User != nil || !safeHost.MatchString(u.Host) || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "..") || u.RawPath != "" {
		return ""
	}
	return "https://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/") + "/"
}

// A project can select an existing user route. It cannot supply authentication
// or direct a network request to a new registry.
func (d *diagnosis) project(dir string, user *npmrcFile) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		d.issue(false, "项目目录不可用")
		return
	}
	local := &npmrcFile{}
	file := filepath.Join(dir, ".npmrc")
	if !sameFile(file, user.Path) {
		if st, e := os.Lstat(file); e == nil {
			if !st.Mode().IsRegular() || st.Size() > 1<<20 {
				d.issue(false, "项目配置不是普通小文件")
				return
			}
			local, err = parseNpmrc(file)
			if err != nil {
				d.issue(false, "无法读取项目配置")
				return
			}
		} else if !os.IsNotExist(e) {
			d.issue(false, "无法读取项目配置")
			return
		}
	}
	routes := map[string]string{"": publicRegistry}
	trusted := map[string]bool{}
	for _, r := range user.Registries {
		target := registryURL(r.URL)
		routes[r.Scope] = target
		if target != "" {
			trusted[target] = true
		}
	}
	for _, e := range user.Auth {
		if target := registryURL(e.Registry()); target != "" {
			trusted[target] = true
		}
	}
	source := map[string]string{}
	for _, r := range local.Registries {
		if r.Scope != "" && !scopeName.MatchString(r.Scope) {
			d.issue(false, "无法识别项目 scope")
			continue
		}
		if strings.Contains(r.URL, "${") {
			d.issue(false, "项目源使用环境变量，未展开")
			routes[r.Scope] = ""
			continue
		}
		target := registryURL(r.URL)
		source[r.Scope] = "项目"
		if old := routes[r.Scope]; old != "" && old != target {
			source[r.Scope] = "项目覆盖用户配置"
			if old != publicRegistry && target == publicRegistry {
				d.issue(true, "私有路由被覆盖到公共源")
			}
		}
		routes[r.Scope] = target
	}
	env := os.Getenv("npm_config_registry")
	if env == "" {
		env = os.Getenv("NPM_CONFIG_REGISTRY")
	}
	if env != "" {
		if old := routes[""]; old != "" && old != publicRegistry && registryURL(env) == publicRegistry {
			d.issue(true, "环境变量将默认私有源覆盖到公共源")
		}
		routes[""] = registryURL(env)
		source[""] = "环境变量"
	}
	for scope, target := range routes {
		if scope != "" && !scopeName.MatchString(scope) {
			continue
		}
		name := "默认"
		if scope != "" {
			name = "@" + scope
		}
		if target != "" && target != publicRegistry && !trusted[target] {
			d.issue(false, name+" 的源未在用户配置登记")
		}
		src := source[scope]
		if src == "" {
			src = "用户或默认"
		}
		if target == "" {
			d.issue(false, name+" 源地址无效或不是 HTTPS")
			continue
		}
		u, _ := url.Parse(target)
		d.Routes = append(d.Routes, name+" → "+u.Host+" · "+src)
	}
	sort.Strings(d.Routes)
	pkg := filepath.Join(dir, "package.json")
	if stat, e := os.Lstat(pkg); os.IsNotExist(e) {
		return
	} else if e != nil || !stat.Mode().IsRegular() || stat.Size() > 4<<20 {
		d.issue(false, "无法读取 package.json")
		return
	}
	var manifest struct{ Dependencies, DevDependencies, OptionalDependencies map[string]string }
	b, e := os.ReadFile(pkg)
	if e != nil || json.Unmarshal(b, &manifest) != nil {
		d.issue(false, "无法解析 package.json")
		return
	}
	var names []string
	for _, deps := range []map[string]string{manifest.Dependencies, manifest.DevDependencies, manifest.OptionalDependencies} {
		for name, v := range deps {
			if !packageName.MatchString(name) || strings.HasPrefix(v, "workspace:") || strings.HasPrefix(v, "link:") || strings.HasPrefix(v, "file:") || strings.Contains(v, "://") {
				continue
			}
			names = appendUnique(names, name)
		}
	}
	sort.Strings(names)
	probes := 0
	for _, name := range names {
		scope := ""
		if prefix, _, scoped := strings.Cut(name, "/"); scoped {
			scope = strings.TrimPrefix(prefix, "@")
		}
		target, ok := routes[scope]
		if !ok {
			target = routes[""]
		}
		if target == publicRegistry || target == "" {
			continue
		}
		if !trusted[target] {
			d.issue(false, name+" · 项目源未在用户配置中登记，未发送请求")
			continue
		}
		if authFor(local.Auth, target) != nil {
			d.issue(false, name+" · 项目凭据覆盖用户配置，未发送请求")
			continue
		}
		auth := authFor(user.Auth, target)
		if auth == nil || auth.Param != "_authToken" || auth.Value == "" {
			d.issue(false, name+" · 缺少匹配路径的用户凭据")
			continue
		}
		if probes >= 12 {
			d.issue(false, "本次最多验证 12 个私有包")
			break
		}
		probes++
		status := probePackage(target, name, auth.Value)
		switch status {
		case 200:
			d.Verified++
		case 401, 403:
			d.issue(true, fmt.Sprintf("%s · HTTP %d，检查认证与读包权限", name, status))
		case 404:
			d.issue(true, name+" · HTTP 404，检查路由、包名与可见权限")
		default:
			d.issue(false, name+" · 包元数据无法验证")
		}
	}
}
func authFor(entries []authEntry, target string) *authEntry {
	var best *authEntry
	n := 0
	for i, e := range entries {
		prefix := registryURL(e.Registry())
		if prefix != "" && strings.HasPrefix(target, prefix) && len(prefix) >= n {
			best = &entries[i]
			n = len(prefix)
		}
	}
	return best
}

var probePackage = func(target, name, value string) int {
	body, code, err := httpJSON("GET", target+strings.ReplaceAll(name, "/", "%2f"), "Authorization", "Bearer "+value, nil)
	if err != nil {
		return 0
	}
	if code == 200 {
		var p struct{ Name string }
		if json.Unmarshal(body, &p) != nil || p.Name != name {
			return 0
		}
	}
	return code
}

func runDoctor(args []string, alerts bool) int {
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("project", ".", "项目")
	file := flags.String("file", "", "用户配置")
	asJSON := flags.Bool("json", false, "JSON")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "用法：npm-token doctor [--project DIR] [--file PATH] [--json]")
		return 2
	}
	path, err := resolvePath(*file)
	if err != nil {
		return 2
	}
	d := diagnose(path, *dir, alerts)
	if alerts {
		return emitAlerts(d)
	}
	if *asJSON {
		if json.NewEncoder(os.Stdout).Encode(d) != nil {
			return 2
		}
	} else {
		fmt.Println(d.text())
	}
	return d.code()
}
func diagnose(path, dir string, alerts bool) diagnosis {
	f, err := parseNpmrc(path)
	if err != nil {
		if !os.IsNotExist(err) {
			d := summarize(nil)
			d.issue(false, "无法读取用户配置")
			return d
		}
		f = &npmrcFile{Path: path}
	}
	var items []tokenItem
	for _, g := range groupByToken(f.Auth) {
		if strings.EqualFold(g.Entries[0].Host, "registry.npmjs.org") {
			continue
		}
		if alerts && !strings.HasPrefix(g.Entries[0].Value, "glpat-") {
			continue
		}
		items = append(items, tokenItem{g.Entries, checkToken(g.Entries)})
	}
	d := summarize(items)
	if alerts {
		return d
	}
	d.accounts = checkAccounts(path, items)
	d.project(dir, f)
	return d
}
func (d diagnosis) text() string {
	lines := []string{fmt.Sprintf("开发环境 · %s    私有源 %d/%d    已验证私有包 %d", devLabel(d.Development), d.Private.Accessible, d.Private.Entries, d.Verified)}
	for _, g := range d.Glab {
		lines = append(lines, "glab · "+g.Host+" "+g.label())
	}
	lines = append(lines, "npmjs（可选）· "+d.NPM.label())
	lines = append(lines, d.Routes...)
	lines = append(lines, d.Issues...)
	return strings.Join(lines, "\n")
}
func devLabel(status string) string {
	return map[string]string{"ready": "正常", "unknown": "待核实", "blocked": "受阻"}[status]
}
func (a account) label() string {
	label := map[string]string{"unknown": "无法验证", "unavailable": "未找到 CLI", "timeout": "连接超时", "authenticated": "已登录", "unauthorized": "登录失效 · HTTP 401", "forbidden": "访问受限 · HTTP 403", "signed_out": "未登录", "check_failed": "检查失败", "unconfigured": "无登录记录"}[a.Status]
	if a.User != "" {
		label += " · " + a.User
	}
	if a.Source != "" {
		label += " · " + a.Source
	}
	return label
}
