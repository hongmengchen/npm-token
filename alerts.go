package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// No identifiers, URLs or errors cross the desktop notification boundary.
func rotationMarker() string {
	cfg, err := settingsPath()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(cfg), "last-refresh-failed")
}
func recordRefresh(path string, failed bool) {
	def, err := defaultNpmrcPath()
	if err != nil || !sameFile(path, def) {
		return
	}
	file := rotationMarker()
	if file == "" {
		return
	}
	if !failed {
		_ = os.Remove(file)
		return
	}
	if os.MkdirAll(filepath.Dir(file), 0700) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(file), ".refresh-")
	if err != nil {
		return
	}
	f.Close()
	if os.Rename(f.Name(), file) != nil {
		os.Remove(f.Name())
	}
}
func reminders(d diagnosis, failed bool) []string {
	codes := []string{}
	if failed {
		codes = append(codes, "refresh")
	}
	if d.Development == "blocked" {
		codes = append(codes, "access")
	}
	if d.Development == "unknown" && d.Private.Entries > 0 {
		codes = append(codes, "offline")
	}
	if n := d.Private.Days; n != nil && *n >= 0 {
		for _, limit := range []int{1, 7, 14} {
			if *n <= limit {
				codes = append(codes, fmt.Sprintf("due%d", limit))
				break
			}
		}
	}
	return codes
}
func emitAlerts(d diagnosis) int {
	st, err := os.Lstat(rotationMarker())
	failed := err == nil && st.Mode().IsRegular() && time.Since(st.ModTime()) < 24*time.Hour
	if json.NewEncoder(os.Stdout).Encode(reminders(d, failed)) != nil {
		return 2
	}
	return 0
}
