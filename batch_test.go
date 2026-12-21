package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckGroupsOrderedAndBounded(t *testing.T) {
	var active, calls atomic.Int32
	barrier := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if active.Add(1) > 4 {
			t.Error("worker limit exceeded")
		}
		defer active.Add(-1)
		if calls.Add(1) == 4 {
			close(barrier)
		}
		select {
		case <-barrier:
		case <-r.Context().Done():
			return
		}
		if r.Header.Get("PRIVATE-TOKEN") == "glpat-fixture2" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, "{\"active\":true}")
	}))
	defer server.Close()
	old := gitlabAPIBase
	gitlabAPIBase = func(string) string { return server.URL }
	defer func() { gitlabAPIBase = old }()
	var entries []authEntry
	for i := range 11 {
		v := fmt.Sprintf("glpat-fixture%d", i)
		entries = append(entries, authEntry{Host: "example.invalid", RawValue: v, Value: v, Param: "_authToken"})
	}
	groups := groupByToken(append(entries, entries[0]))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	items := checkGroupsContext(ctx, groups)
	if len(items) != 11 || calls.Load() != 11 || len(items[0].Rep.Entries) != 2 {
		t.Fatal("grouping or concurrency failure")
	}
	for i, it := range items {
		want := 200
		if i == 2 {
			want = 401
		}
		if it.Rep.Value != entries[i].Value || it.Rep.HTTP != want {
			t.Fatalf("wrong report for group %d", i)
		}
	}
	cancel()
	skipped := checkGroupsContext(ctx, groups)
	if len(skipped) != len(groups) || calls.Load() != 11 {
		t.Fatal("cancelled groups dropped or sent")
	}
	for _, it := range skipped {
		if hdReports([]tokenReport{{HTTP: 200, Valid: boolPtr(true)}, it.Rep}) != hdUnknown {
			t.Fatal("partial success")
		}
	}
}
