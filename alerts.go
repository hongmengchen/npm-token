package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// Same private PAT scope as alerts. A project denial is not evidence that
// the credential itself has been revoked. Never launch npm/glab or rotate.
func hdCheck() hdStatus {
	path, err := defaultNpmrcPath()
	if err != nil {
		return hdUnknown
	}
	f, err := parseNpmrc(path)
	if err != nil {
		return hdUnknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), httpTimeout)
	defer cancel()
	var reports []tokenReport
	for _, g := range groupByToken(f.Auth) {
		first := g.Entries[0]
		if strings.EqualFold(first.Host, "registry.npmjs.org") || first.Param != "_authToken" || !strings.HasPrefix(first.Value, "glpat-") {
			continue
		}
		reports = append(reports, checkTokenContext(ctx, g.Entries))
		if ctx.Err() != nil {
			break
		}
	}
	return hdReports(reports)
}

func hdReports(reports []tokenReport) hdStatus {
	if len(reports) == 0 {
		return hdUnknown
	}
	unknown, expiring := false, false
	for _, r := range reports {
		if r.HTTP == 401 || r.Revoked || r.Expired || (r.HTTP == 200 && r.Valid != nil && !*r.Valid) {
			return hdInvalid
		}
		if r.HTTP != 200 || r.Valid == nil || r.Error != "" {
			unknown = true
			continue
		}
		for _, e := range r.Entries {
			if e.Access != "ok" {
				unknown = true
			}
		}
		if days, ok := daysLeft(r.ExpiresAt); ok && days >= 0 && days <= 14 {
			expiring = true
		}
	}
	if expiring {
		return hdExpiring
	}
	if unknown {
		return hdUnknown
	}
	return hdOK
}
