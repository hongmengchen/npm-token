package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHDAutoRefreshOnlyRotatesEnabledDuePAT(t *testing.T) {
	fake, _ := newRotateFake(t)
	fake.expiresAt = time.Now().AddDate(0, 0, 10).Format(dateLayout)
	useTempSettings(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	file := filepath.Join(home, ".npmrc")
	if err := os.WriteFile(file, []byte(rotateNpmrc()), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := handleHDMethod("autoRefresh", nil); err != nil || fake.rotations != 0 {
		t.Fatal("disabled automation must not rotate")
	}
	if err := saveAutoSettings(autoSettings{AutoRefresh: true, IfDays: 30, File: file}); err != nil {
		t.Fatal(err)
	}
	result, err := handleHDMethod("autoRefresh", nil)
	if err != nil || fake.rotations != 1 {
		t.Fatalf("eligible GitLab PAT was not rotated: %v", err)
	}
	data, _ := json.Marshal(result)
	if strings.Contains(string(data), testOldToken) || strings.Contains(string(data), testNewToken) {
		t.Fatal("rotation result contains a raw token")
	}
	content, err := os.ReadFile(file)
	if err != nil || strings.Contains(string(content), testOldToken) || strings.Count(string(content), testNewToken) != 2 {
		t.Fatal("rotation did not update both matching entries")
	}
}
