package main

import (
	"strings"
	"testing"
)

func TestStripYAMLHostBlock(t *testing.T) {
	src := strings.Join([]string{
		"git_protocol: ssh",
		"hosts:",
		"    old.example.com:",
		"        api_protocol: https",
		"        # keep comment parsing safe",
		"        user: alice",
		"    keep.example.com:",
		"        api_protocol: https",
		"        user: bob",
		"last_seen_version: v1.0.0",
		"",
	}, "\n")

	got, changed := stripYAMLHostBlock(src, "old.example.com")
	if !changed {
		t.Fatal("expected old.example.com block to be removed")
	}
	if strings.Contains(got, "old.example.com") || strings.Contains(got, "alice") {
		t.Fatalf("removed host still present:\n%s", got)
	}
	if !strings.Contains(got, "keep.example.com") || !strings.Contains(got, "bob") || !strings.Contains(got, "last_seen_version: v1.0.0") {
		t.Fatalf("sibling host or trailing key lost:\n%s", got)
	}
}
