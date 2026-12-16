package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const publicRegistry = "https://registry.npmjs.org/"

var safeHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*(:[0-9]{1,5})?$`)
var safeUser = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,100}$`)

type account struct {
	Host   string `json:"host,omitempty"`
	Status string `json:"status"`
	Source string `json:"source,omitempty"`
	HTTP   int    `json:"httpStatus,omitempty"`
	User   string `json:"-"`
}
type accounts struct {
	Glab []account `json:"glab"`
	NPM  account   `json:"npmjs"`
}

// GUI processes can inherit the PATH from before the per-user installer ran.
// Never resolve a CLI relative to the active project.
func glabExecutable() (string, error) {
	name := "glab"
	if runtime.GOOS == "windows" {
		name = "glab.exe"
	}
	exe, err := exec.LookPath(name)
	if err == nil && filepath.IsAbs(exe) {
		return exe, nil
	}
	if runtime.GOOS == "windows" {
		local := os.Getenv("LOCALAPPDATA")
		for _, candidate := range []string{
			filepath.Join(local, "Programs", "glab", "glab.exe"),
			filepath.Join(local, "Microsoft", "WinGet", "Links", "glab.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "glab", "glab.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "glab", "glab.exe"),
		} {
			if filepath.IsAbs(candidate) {
				if info, e := os.Stat(candidate); e == nil && info.Mode().IsRegular() {
					return candidate, nil
				}
			}
		}
	}
	return "", exec.ErrNotFound
}

func public(it tokenItem) bool {
	return len(it.Entries) > 0 && strings.EqualFold(it.Entries[0].Host, "registry.npmjs.org")
}

// Keep login away from project configuration. Only the chosen user file is writable by npm.
func official(ctx context.Context, kind, host, file string, login bool) (*exec.Cmd, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var cmd *exec.Cmd
	switch kind {
	case "glab":
		exe, e := glabExecutable()
		if e != nil {
			return nil, e
		}
		if login {
			if !safeHost.MatchString(host) {
				return nil, errors.New("请指定有效的 GitLab 主机")
			}
			cmd = exec.CommandContext(ctx, exe, "auth", "login", "--hostname", host)
		} else {
			cmd = exec.CommandContext(ctx, exe, "auth", "status", "--all", "--output", "json")
		}
	case "npmjs":
		action := "whoami"
		if login {
			action = "login"
		}
		args := []string{action, "--registry=" + publicRegistry, "--logs-max=0", "--no-update-notifier", "--fetch-retries=0"}
		if runtime.GOOS == "windows" {
			shim, e := exec.LookPath("npm.cmd")
			if e != nil {
				return nil, e
			}
			cli := filepath.Join(filepath.Dir(shim), "node_modules", "npm", "bin", "npm-cli.js")
			if _, e = os.Stat(cli); e != nil {
				return nil, e
			}
			cmd = exec.CommandContext(ctx, "node", append([]string{cli}, args...)...)
		} else {
			cmd = exec.CommandContext(ctx, "npm", args...)
		}
	default:
		return nil, errors.New("未知登录方式")
	}
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	cmd.Dir = home
	for _, env := range os.Environ() {
		key, _, _ := strings.Cut(env, "=")
		switch strings.ToUpper(key) {
		case "NPM_CONFIG_SCOPE", "NPM_CONFIG_USERCONFIG", "GLAB_CHECK_UPDATE":
			continue
		}
		cmd.Env = append(cmd.Env, env)
	}
	cmd.Env = append(cmd.Env, "GLAB_CHECK_UPDATE=false")
	if kind == "npmjs" {
		abs, e := filepath.Abs(file)
		if e != nil {
			return nil, e
		}
		cmd.Env = append(cmd.Env, "NPM_CONFIG_USERCONFIG="+abs)
	}
	return cmd, nil
}

func glabRows(out []byte) []account {
	var data struct {
		Hosts []struct {
			Host, State, User string
			Source            string `json:"token_source"`
		}
	}
	if json.Unmarshal(out, &data) != nil {
		return nil
	}
	var rows []account
	for _, r := range data.Hosts {
		if !safeHost.MatchString(r.Host) {
			continue
		}
		a := account{Host: r.Host, Status: "unknown"}
		switch r.State {
		case "success":
			a.Status = "authenticated"
		case "failed", "failure", "error":
			a.Status = "check_failed"
			if r.Source == "none" {
				a.Status = "signed_out"
			}
		}
		if safeUser.MatchString(r.User) {
			a.User = r.User
		}
		switch r.Source {
		case "keyring", "config", "env":
			a.Source = r.Source
		case "GITLAB_TOKEN", "GITLAB_ACCESS_TOKEN", "OAUTH_TOKEN":
			a.Source = "env"
		}
		rows = append(rows, a)
	}
	return rows
}

func checkAccounts(file string, items []tokenItem) accounts {
	ctx, cancel := context.WithTimeout(context.Background(), 14*time.Second)
	defer cancel()
	gl := make(chan []account, 1)
	go func() {
		cmd, err := official(ctx, "glab", "", "", false)
		if err != nil {
			gl <- []account{{Status: "unavailable"}}
			return
		}
		out, runErr := cmd.Output()
		rows := glabRows(out)
		if len(rows) == 0 {
			status := "unknown"
			if ctx.Err() != nil {
				status = "timeout"
			} else if runErr != nil {
				status = "check_failed"
			}
			rows = []account{{Status: status}}
		}
		gl <- rows
	}()
	a := account{Host: "registry.npmjs.org", Status: "unknown"}
	cmd, err := official(ctx, "npmjs", "", file, false)
	if err != nil {
		a.Status = "unavailable"
	} else {
		out, e := cmd.Output()
		var ex *exec.ExitError
		switch {
		case e == nil && safeUser.MatchString(strings.TrimSpace(string(out))):
			a.Status = "authenticated"
			a.User = strings.TrimSpace(string(out))
		case errors.As(e, &ex):
			switch msg := string(ex.Stderr); {
			case strings.Contains(msg, "E401"):
				a.Status = "unauthorized"
				a.HTTP = 401
			case strings.Contains(msg, "E403"):
				a.Status = "forbidden"
				a.HTTP = 403
			case strings.Contains(msg, "ENEEDAUTH"):
				a.Status = "signed_out"
			}
		}
	}
	return accounts{projectHosts(<-gl, items), a}
}

// Keep a successful host even if another host made glab exit non-zero.
func projectHosts(rows []account, items []tokenItem) []account {
	var result []account
	used := map[string]bool{}
	for _, it := range items {
		if it.Rep.Kind != "gitlab-pat" || len(it.Entries) == 0 {
			continue
		}
		host := it.Entries[0].Host
		key := strings.ToLower(host)
		if !safeHost.MatchString(host) || used[key] {
			continue
		}
		entry := account{Host: host, Status: "unconfigured"}
		for _, row := range rows {
			if strings.EqualFold(host, row.Host) {
				entry = row
				break
			}
			if row.Host == "" {
				entry.Status = row.Status
			}
		}
		result = append(result, entry)
		used[key] = true
	}
	for _, row := range rows {
		if row.Host == "" && len(result) > 0 || used[strings.ToLower(row.Host)] {
			continue
		}
		result = append(result, row)
	}
	return result
}

func runLogin(args []string) int {
	host := ""
	if len(args) == 3 && args[0] == "glab" && args[1] == "--host" {
		host = args[2]
	} else if len(args) != 1 || args[0] != "npmjs" {
		fmt.Fprintln(os.Stderr, "用法：npm-token login npmjs | login glab --host HOST")
		return 2
	}
	if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		fmt.Fprintln(os.Stderr, "登录需要交互式终端")
		return 2
	}
	file, err := defaultNpmrcPath()
	if err != nil {
		return 2
	}
	cmd, err := official(context.Background(), args[0], host, file, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "请核对主机名及官方 CLI 安装")
		return 2
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if cmd.Run() != nil {
		return 1
	}
	return 0
}
