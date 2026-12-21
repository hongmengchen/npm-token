package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// authEntry 是 .npmrc 里一行 `//host/path/:_authToken=值`
type authEntry struct {
	File      string
	LineNo    int    // 0 起
	Key       string // //host/path/:_authToken
	Prefix    string // //host/path/
	Host      string
	ProjectID string // GitLab 风格 URL 里 /projects/<id>/ 的 id
	Param     string // _authToken / _auth
	RawValue  string // 文件里的原样（可能是 ${VAR}）
	Value     string // 展开后的真实值
	EnvName   string // 非空说明值来自环境变量
}

// Registry 是该条目对应的 registry 地址（补上 https:）
func (e authEntry) Registry() string { return "https://" + strings.TrimPrefix(e.Prefix, "//") }

// registryLine 是 `registry=` / `@scope:registry=` 这类映射
type registryLine struct {
	Scope  string // 空表示默认 registry
	URL    string
	LineNo int
}

// configLine 是 .npmrc 里的一行 key=value，给「查看条目」用。
// 敏感值（token / password 之类）在解析时就打码，后面谁渲染都不会漏。
type configLine struct {
	LineNo int    `json:"line"` // 1 起
	Key    string `json:"key"`
	Value  string `json:"value"`           // 已打码
	Kind   string `json:"kind"`            // registry / auth / setting
	Scope  string `json:"scope,omitempty"` // @scope:registry 的 scope
	Secret bool   `json:"secret,omitempty"`
}

type npmrcFile struct {
	raw        string
	Path       string
	Lines      []string
	Auth       []authEntry
	Registries []registryLine
	Config     []configLine
}

// Settings 是除认证行之外的配置（registry 映射、strict-ssl 之类）
func (f *npmrcFile) Settings() []configLine {
	out := make([]configLine, 0, len(f.Config))
	for _, c := range f.Config {
		if c.Kind != "auth" {
			out = append(out, c)
		}
	}
	return out
}

// isSecretKey 判断一行配置的值要不要打码。`//host/:username` 不算，
// 但 `_password`、`_authToken`、带 token/secret 的自定义键都算。
func isSecretKey(key string) bool {
	k := strings.ToLower(key)
	for _, s := range []string{"_authtoken", "_auth", "_password", "_pass", "password", "token", "secret", "apikey", "api_key", "api-key"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// displaySetting 把值变成能安全打印的样子；`${VAR}` 本身没暴露秘密，原样留着
func displaySetting(v string) (shown string, secret bool) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") {
		return v, false
	}
	return maskToken(strings.Trim(v, `"'`)), true
}

func (f *npmrcFile) addConfig(lineNo int, key, val, kind, scope string) {
	shown := strings.TrimSpace(strings.Trim(val, `"'`))
	secret := false
	if isSecretKey(key) {
		shown, secret = displaySetting(val)
	}
	f.Config = append(f.Config, configLine{
		LineNo: lineNo + 1,
		Key:    key,
		Value:  shown,
		Kind:   kind,
		Scope:  scope,
		Secret: secret,
	})
}

// defaultNpmrcPath 是用户级 .npmrc
func defaultNpmrcPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".npmrc"), nil
}

func parseNpmrc(path string) (*npmrcFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &npmrcFile{Path: path, raw: string(data), Lines: strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")}

	for i, raw := range f.Lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)

		switch {
		case key == "registry":
			f.Registries = append(f.Registries, registryLine{URL: strings.TrimSpace(strings.Trim(val, `"'`)), LineNo: i})
			f.addConfig(i, key, val, "registry", "")
		case strings.HasPrefix(key, "@") && strings.HasSuffix(key, ":registry"):
			scope := strings.TrimSuffix(strings.TrimPrefix(key, "@"), ":registry")
			f.Registries = append(f.Registries, registryLine{Scope: scope, URL: strings.TrimSpace(strings.Trim(val, `"'`)), LineNo: i})
			f.addConfig(i, key, val, "registry", scope)
		case strings.HasPrefix(key, "//") && strings.Contains(key, ":"):
			idx := strings.LastIndex(key, ":")
			prefix, param := key[:idx], key[idx+1:]
			kind := "setting"
			if param == "_authToken" || param == "_auth" {
				kind = "auth"
			}
			f.addConfig(i, key, val, kind, "")
			if kind == "setting" {
				continue // username / email / password 之类，跟 token 状态无关
			}
			if !strings.HasSuffix(prefix, "/") {
				prefix += "/"
			}
			value, env := resolveValue(val)
			f.Auth = append(f.Auth, authEntry{
				File:      path,
				LineNo:    i,
				Key:       key,
				Prefix:    prefix,
				Host:      hostOf(prefix),
				ProjectID: projectIDOf(prefix),
				Param:     param,
				RawValue:  val,
				Value:     value,
				EnvName:   env,
			})
		default:
			f.addConfig(i, key, val, "setting", "")
		}
	}
	return f, nil
}

// resolveValue 支持 ${NPM_TOKEN} 这种环境变量写法
func resolveValue(v string) (value, envName string) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") {
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "${"), "}"))
		if name != "" && !strings.ContainsAny(name, "${}") {
			return os.Getenv(name), name
		}
	}
	return strings.Trim(v, `"'`), ""
}

func hostOf(prefix string) string {
	p := strings.TrimPrefix(prefix, "//")
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// projectIDOf 从 /api/v4/projects/<id>/packages/npm/ 里取出 id
func projectIDOf(prefix string) string {
	const marker = "/projects/"
	i := strings.Index(prefix, marker)
	if i < 0 {
		return ""
	}
	rest := prefix[i+len(marker):]
	j := strings.IndexByte(rest, '/')
	if j < 0 {
		j = len(rest)
	}
	id := rest[:j]
	for _, c := range id {
		if c < '0' || c > '9' {
			return "" // 也可能是 path 形式，暂不处理
		}
	}
	return id
}

var errEntryChanged = errors.New("认证条目已变化或不唯一，请重新加载 .npmrc 再操作")

// A line number is a display hint, never an identity. Reorderings and comment
// edits are safe, but a missing, shadowed or replaced credential aborts the group.
func (f *npmrcFile) matchTargets(targets []authEntry) ([]authEntry, error) {
	if len(targets) == 0 {
		return nil, errEntryChanged
	}
	type identity struct{ prefix, param string }
	index := make(map[identity][]authEntry)
	for _, e := range f.Auth {
		id := identity{e.Prefix, e.Param}
		index[id] = append(index[id], e)
	}
	matched := make([]authEntry, 0, len(targets))
	for _, t := range targets {
		id := identity{t.Prefix, t.Param}
		values := index[id]
		if len(values) != 1 {
			return nil, errEntryChanged
		}
		delete(index, id)
		t.LineNo = values[0].LineNo
		if t != values[0] {
			return nil, errEntryChanged
		}
		matched = append(matched, values[0])
	}
	return matched, nil
}

func loadTargets(path string, targets []authEntry) (*npmrcFile, []authEntry, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, errors.New("只允许修改普通 .npmrc 文件")
	}
	f, err := parseNpmrc(path)
	if err != nil {
		return nil, nil, err
	}
	matched, err := f.matchTargets(targets)
	return f, matched, err
}

func rewriteAuth(path string, targets []authEntry, token string) (backup string, err error) {
	f, matched, err := loadTargets(path, targets)
	if err != nil {
		return "", err
	}
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", errors.New("新值格式不合法")
	}
	// Preserve all unrelated bytes, including mixed CRLF and LF endings.
	changed := strings.Split(f.raw, "\n")
	for _, t := range matched {
		line := changed[t.LineNo]
		prefix, _, _ := strings.Cut(line, "=")
		changed[t.LineNo] = prefix + "=" + token
		if strings.HasSuffix(line, "\r") {
			changed[t.LineNo] += "\r"
		}
	}
	b, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".bak."+timestamp()+"-*")
	if err != nil {
		return "", fmt.Errorf("备份失败: %w", err)
	}
	backup = b.Name()
	if _, err = b.WriteString(f.raw); err == nil {
		err = b.Sync()
	}
	if closeErr := b.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(backup)
		return "", fmt.Errorf("备份失败: %w", err)
	}
	if err := writeFileChecked(path, strings.Join(changed, "\n"), &f.raw); err != nil {
		return backup, fmt.Errorf("写入失败: %w", err)
	}
	return backup, nil
}
