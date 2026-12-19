package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRotationRechecksBeforeRequest(t *testing.T) {
	fake, _ := newRotateFake(t)
	base := rotateNpmrc()
	first := strings.Split(base, "\n")[1]
	for name, edit := range map[string]string{
		"different value":   strings.Replace(base, testOldToken, "glpat-changed", 1),
		"different host":    strings.Replace(base, "//git.example.com/api/v4/projects", "//other.example/api/v4/projects", 1),
		"different project": strings.Replace(base, "projects/1", "projects/9", 1),
		"environment":       strings.Replace(base, testOldToken, "$"+"{DEMO_PAT}", 1),
		"param":             strings.Replace(base, "_authToken", "_auth", 1),
		"duplicate":         base + "\n" + first,
		"shadowed":          base + "\n" + strings.Replace(first, testOldToken, "another", 1),
		"deleted":           strings.Replace(base, first, "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			path := writeTemp(t, base)
			plan := mustPlan(t, path, "", 0)
			if err := os.WriteFile(path, []byte(edit), 0600); err != nil {
				t.Fatal(err)
			}
			out := performRotation(path, plan, false)
			if !errors.Is(out.Err, errEntryChanged) || out.Rotated || fake.rotations != 0 || out.Backup != "" || out.Recovery != "" {
				t.Fatal("stale rotation was not rejected before POST")
			}
			if b, _ := os.ReadFile(path); string(b) != edit {
				t.Fatal("external edit lost")
			}
		})
	}
}

func TestRotationLockBlocksSecondRequest(t *testing.T) {
	fake, _ := newRotateFake(t)
	path := writeTemp(t, rotateNpmrc())
	plan := mustPlan(t, path, "", 0)
	if err := os.Mkdir(path+".rotate.lock", 0700); err != nil {
		t.Fatal(err)
	}
	if out := performRotation(path, plan, true); out.Err == nil || out.Rotated || fake.rotations != 0 {
		t.Fatal("duplicate request")
	}
}

func TestRotationRechecksAfterRequest(t *testing.T) {
	_, srv := newRotateFake(t)
	base := rotateNpmrc()
	path := writeTemp(t, base)
	plan := mustPlan(t, path, "", 0)
	edit := strings.Replace(base, "projects/2", "projects/999", 1)
	// The server succeeds while another editor replaces the second key.
	wrapper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			if err := os.WriteFile(path, []byte(edit), 0600); err != nil {
				t.Error(err)
			}
		}
		srv.Config.Handler.ServeHTTP(w, r)
	}))
	defer wrapper.Close()
	gitlabAPIBase = func(string) string { return wrapper.URL + "/api/v4" }
	out := performRotation(path, plan, true)
	if !out.Rotated || out.Err == nil || out.Updated != 0 || out.Backup != "" || out.Recovery == "" {
		t.Fatal("expected recovery only")
	}
	if b, _ := os.ReadFile(path); string(b) != edit {
		t.Fatal("external edit lost")
	}
	if b, _ := os.ReadFile(out.Recovery); string(b) != testNewToken+"\n" {
		t.Fatal("missing rotated token")
	}
}

func TestRotationFollowsKeysAndKeepsOtherBytes(t *testing.T) {
	newRotateFake(t)
	path := writeTemp(t, rotateNpmrc())
	plan := mustPlan(t, path, "", 0)
	lines := strings.Split(rotateNpmrc(), "\n")
	edit := "# edit\r\n" + lines[2] + "\r\n//other.example/:_authToken=untouched\n" + lines[3] + "\r\n" + lines[1] + "\n"
	if err := os.WriteFile(path, []byte(edit), 0600); err != nil {
		t.Fatal(err)
	}
	out := performRotation(path, plan, false)
	if out.Err != nil || out.Updated != 2 {
		t.Fatal(out.Err)
	}
	if b, _ := os.ReadFile(path); string(b) != strings.ReplaceAll(edit, testOldToken, testNewToken) {
		t.Fatal("wrong entry or formatting changed")
	}
	if b, _ := os.ReadFile(out.Backup); string(b) != edit {
		t.Fatal("backup not current")
	}
	if err := writeFileChecked(path, "bad", &edit); !errors.Is(err, errEntryChanged) {
		t.Fatal("stale snapshot replaced file")
	}
}

func TestNpmHDCheck(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(home, ".npmrc")
	if hdCheck() != hdUnknown {
		t.Fatal("missing")
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		if strings.Contains(r.URL.Path, "/projects/") {
			w.WriteHeader(403)
			return
		}
		switch r.Header.Get("PRIVATE-TOKEN") {
		case "glpat-valid":
			fmt.Fprint(w, `{"name":"private","active":true}`)
		case "glpat-soon":
			fmt.Fprintf(w, `{"active":true,"expires_at":%q}`, time.Now().UTC().AddDate(0, 0, 2).Format(dateLayout))
		case "glpat-old":
			fmt.Fprint(w, `{"active":true,"expires_at":"2001-01-01"}`)
		case "glpat-revoked":
			fmt.Fprint(w, `{"revoked":true}`)
		case "glpat-empty":
			fmt.Fprint(w, `{}`)
		case "glpat-deny":
			http.Error(w, "private", 403)
		case "glpat-bad":
			http.Error(w, "private", 401)
		case "glpat-down":
			http.Error(w, "private", 503)
		default:
			t.Error("unsupported token checked")
		}
	}))
	defer srv.Close()
	old := gitlabAPIBase
	defer func() { gitlabAPIBase = old }()
	gitlabAPIBase = func(string) string { return srv.URL }
	check := func(s string, want hdStatus) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if got := hdCheck(); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
		if b, _ := os.ReadFile(path); string(b) != s {
			t.Fatal("rewrote npmrc")
		}
	}
	check("//registry.npmjs.org/:_authToken=glpat-public\n//other.example/:_authToken=npm_other", hdUnknown)
	if calls.Load() != 0 {
		t.Fatal("contacted unsupported host")
	}
	for key, want := range map[string]hdStatus{"valid": hdOK, "soon": hdExpiring, "old": hdInvalid, "revoked": hdInvalid, "empty": hdUnknown, "deny": hdUnknown, "bad": hdInvalid, "down": hdUnknown} {
		check("//git.example/:_authToken=glpat-"+key, want)
	}
	check("//git.example/projects/7/:_authToken=glpat-valid", hdUnknown)
	check("//git.example/:_authToken=glpat-valid\n//other.example/:_authToken=glpat-down", hdUnknown)
	check("//git.example/:_authToken=glpat-soon\n//other.example/:_authToken=glpat-bad", hdInvalid)
}
