package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestPublicOptionalAndDashboard(t *testing.T) {
	items := []tokenItem{
		{Entries: []authEntry{{Host: "git.example.com"}}, Rep: tokenReport{Kind: "gitlab-pat", Valid: boolPtr(true), Entries: []entryReport{{Access: "ok"}}}},
		{Entries: []authEntry{{Host: "registry.npmjs.org"}}, Rep: tokenReport{HTTP: 401, Valid: boolPtr(false)}},
	}
	if summarize(items).code() != 0 || len(privateOnly(items)) != 1 {
		t.Fatal("optional login blocked development")
	}
	useTempSettings(t)
	m := tuiModel{input: newTuiModel("test").input, items: items, width: 110, height: 28, state: tuiList, cursor: 1, accounts: accounts{NPM: account{Status: "unauthorized"}, Glab: []account{{Host: "git.example.com", Status: "authenticated", Source: "keyring"}}}}
	s := m.View()
	for _, v := range []string{"正常", "401", "keyring", "可选"} {
		if !strings.Contains(s, v) {
			t.Fatal(v)
		}
	}
	for i, want := range []string{"", "npmjs", "glab"} {
		m.cursor = i
		next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
		got := next.(tuiModel)
		if i == 0 {
			if got.state != tuiInput {
				t.Fatal("private replacement")
			}
			continue
		}
		if got.state != tuiLoginConfirm || got.loginKind != want {
			t.Fatal("wrong login")
		}
		back, cmd := got.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
		if back.(tuiModel).state != tuiList || cmd != nil {
			t.Fatal("cancel")
		}
	}
}
func TestProjectRoutesAndProtection(t *testing.T) {
	const base = "https://git.example.com/api/v4/projects/123/packages/npm/"
	f, err := parseNpmrc(writeTemp(t, "@team:registry="+base+"\n//git.example.com/api/v4/projects/123/packages/npm/:_authToken=private-fixture\n"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"@team/pkg":"1","@team/lib":"workspace:*","other":"2"}}`), 0600)
	before := probePackage
	defer func() { probePackage = before }()
	for _, tc := range []struct {
		line                string
		status, calls, exit int
	}{
		{"", 200, 1, 0}, {"", 403, 1, 1}, {"", 404, 1, 1}, {"", 503, 1, 2},
		{"@team:registry=https://untrusted.example.org/", 200, 0, 2},
		{"@team:registry=https://registry.npmjs.org/", 200, 0, 1},
		{"//git.example.com/:_authToken=project-secret", 200, 0, 2},
		{"@team:registry=https://secret@evil.example.org/", 200, 0, 2},
	} {
		calls := 0
		probePackage = func(target, name, token string) int {
			calls++
			if target != base || name != "@team/pkg" || token != "private-fixture" {
				t.Fatal("wrong credential route")
			}
			return tc.status
		}
		os.WriteFile(filepath.Join(root, ".npmrc"), []byte(tc.line), 0600)
		d := summarize(nil)
		d.project(root, f)
		b, _ := json.Marshal(d)
		if d.code() != tc.exit || calls != tc.calls || strings.Contains(string(b), "secret") || strings.Contains(string(b), "private-fixture") {
			t.Fatalf("unexpected result %s", b)
		}
	}
	if authFor(f.Auth, strings.Replace(base, "123", "1234", 1)) != nil {
		t.Fatal("sibling project matched")
	}
}
func TestDoctorStatusAndRedirect(t *testing.T) {
	status := 401
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status == 302 {
			http.Redirect(w, r, other.URL, 302)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/self") {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"active":true}`)
			return
		}
		w.WriteHeader(500)
	}))
	defer srv.Close()
	prev := gitlabAPIBase
	gitlabAPIBase = func(string) string { return srv.URL }
	defer func() { gitlabAPIBase = prev }()
	entries := []authEntry{entry("f", "//git.example.com/api/v4/projects/123/packages/npm/", "glpat-test")}
	for code, want := range map[int]int{401: 1, 403: 2, 200: 2, 302: 2, 500: 2} {
		status = code
		rep := checkToken(entries)
		if rep.HTTP != code || summarize([]tokenItem{{entries, rep}}).code() != want || hit {
			t.Fatalf("incorrect HTTP %d", code)
		}
	}
}
func TestAccountFilteringAndNotifications(t *testing.T) {
	data := glabRows([]byte(`{"hosts":[{"host":"git.example.com","state":"success","user":"example-user","token_source":"keyring","token":"sensitive"},{"host":"-attack","state":"success"}]}`))
	b, _ := json.Marshal(data)
	if len(data) != 1 || data[0].Source != "keyring" || data[0].Status != "authenticated" || strings.Contains(string(b), "sensitive") || strings.Contains(string(b), "example-user") {
		t.Fatal("unsafe glab output")
	}
	if _, err := official(context.Background(), "glab", "--show-token", "", true); err == nil {
		t.Fatal("unsafe host")
	}
	for days, want := range map[int]string{15: "", 14: "due14", 8: "due14", 7: "due7", 1: "due1", 0: "due1"} {
		d := summarize(nil)
		d.Private.Days = &days
		if strings.Join(reminders(d, false), "") != want {
			t.Fatal(days)
		}
	}
	if strings.Join(reminders(diagnosis{Development: "blocked"}, true), ",") != "refresh,access" {
		t.Fatal("missing reminders")
	}
	useTempSettings(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	file := filepath.Join(home, ".npmrc")
	recordRefresh(file, true)
	st, err := os.Stat(rotationMarker())
	if err != nil || st.Size() != 0 || time.Since(st.ModTime()) > time.Minute {
		t.Fatal("marker")
	}
	recordRefresh(file, false)
	if _, err = os.Stat(rotationMarker()); !os.IsNotExist(err) {
		t.Fatal("not cleared")
	}
}

func TestUTCExpiryAndCrossHostGrouping(t *testing.T) {
	r := tokenReport{Valid: boolPtr(true)}
	checkExpiry(&r, time.Now().UTC().Format(dateLayout))
	if !r.Expired || *r.Valid {
		t.Fatal("already expired at midnight UTC")
	}
	groups := groupByToken([]authEntry{{Host: "one.example.com", RawValue: "same"}, {Host: "two.example.com", RawValue: "same"}})
	if len(groups) != 2 {
		t.Fatal("must check different hosts separately")
	}
}
