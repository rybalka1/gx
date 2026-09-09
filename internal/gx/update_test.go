package gx

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdateCheckerNotifiesAtMostOncePerDay(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		fmt.Fprint(w, `{"tag_name":"v0.8.0"}`)
	}))
	defer server.Close()

	now := time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)
	checker := testUpdateChecker(t, server, &now)
	var out bytes.Buffer

	checker.notify(context.Background(), &out)
	if requests != 1 || !strings.Contains(out.String(), "zmx 0.8.0 is available") {
		t.Fatalf("first check: requests=%d output=%q", requests, out.String())
	}

	out.Reset()
	checker.notify(context.Background(), &out)
	if requests != 1 || out.Len() != 0 {
		t.Fatalf("cached check: requests=%d output=%q", requests, out.String())
	}

	now = now.Add(25 * time.Hour)
	checker.notify(context.Background(), &out)
	if requests != 2 || !strings.Contains(out.String(), "zmx 0.8.0 is available") {
		t.Fatalf("next-day check: requests=%d output=%q", requests, out.String())
	}
}

func TestUpdateCheckerDoesNotNotifyForCurrentRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v0.7.0"}`)
	}))
	defer server.Close()
	now := time.Now()
	checker := testUpdateChecker(t, server, &now)
	var out bytes.Buffer

	checker.notify(context.Background(), &out)
	if out.Len() != 0 {
		t.Fatalf("unexpected notification: %q", out.String())
	}
}

func TestUpdateCheckerNetworkFailureIsSilent(t *testing.T) {
	now := time.Now()
	checker := &updateChecker{
		pinned:    "0.7.0",
		url:       "http://127.0.0.1:1/latest",
		cachePath: filepath.Join(t.TempDir(), "cache.json"),
		client:    &http.Client{Timeout: 100 * time.Millisecond},
		now:       func() time.Time { return now },
		disabled:  func() bool { return false },
	}
	var out bytes.Buffer

	checker.notify(context.Background(), &out)
	if out.Len() != 0 {
		t.Fatalf("network failure must be silent: %q", out.String())
	}
}

func TestUpdateCheckerReportAlwaysRefreshes(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		fmt.Fprint(w, `{"tag_name":"v0.8.0"}`)
	}))
	defer server.Close()
	now := time.Now()
	checker := testUpdateChecker(t, server, &now)
	var out bytes.Buffer

	checker.report(context.Background(), &out)
	checker.report(context.Background(), &out)
	if requests != 2 {
		t.Fatalf("doctor reports should refresh, requests=%d", requests)
	}
	if !strings.Contains(out.String(), "latest zmx: 0.8.0") || !strings.Contains(out.String(), "update gx") {
		t.Fatalf("unexpected report: %q", out.String())
	}
}

func TestCompareVersions(t *testing.T) {
	for _, test := range []struct {
		a, b string
		want int
	}{
		{a: "0.8.0", b: "0.7.0", want: 1},
		{a: "0.7.0", b: "0.7.0", want: 0},
		{a: "0.6.9", b: "0.7.0", want: -1},
		{a: "1.0.0", b: "0.99.0", want: 1},
	} {
		got := compareVersions(test.a, test.b)
		if got != test.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", test.a, test.b, got, test.want)
		}
	}
}

func TestRecordNoticeDeduplicatesAndRotates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	recordNotice("first notice\n")
	recordNotice("first notice\n")
	logPath := filepath.Join(home, ".local", "state", "gx", "notices.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "first notice") != 1 {
		t.Fatalf("notice was not deduplicated: %q", data)
	}
	if err := os.WriteFile(logPath, make([]byte, 1024*1024), 0600); err != nil {
		t.Fatal(err)
	}
	recordNotice("second notice\n")
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("rotated log missing: %v", err)
	}
}

func TestUpdateCheckerCachedNoticeIgnoresDisk(t *testing.T) {
	now := time.Now()
	checker := &updateChecker{
		pinned:    "0.7.0",
		url:       "http://127.0.0.1:1/latest",
		cachePath: filepath.Join(t.TempDir(), "zmx-release.json"),
		client:    &http.Client{Timeout: 50 * time.Millisecond},
		now:       func() time.Time { return now },
		disabled:  func() bool { return false },
	}
	fake := updateCache{CheckedAt: now.Add(-25 * time.Hour), Latest: "9.9.9"}
	if err := checker.writeCache(fake); err != nil {
		t.Fatal(err)
	}
	if notice := checker.cachedNotice(); notice != "" {
		t.Fatalf("unverified disk cache leaked notice: %q", notice)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v0.8.0"}`)
	}))
	defer server.Close()
	checker.url = server.URL
	checker.client = server.Client()
	var out bytes.Buffer
	checker.notify(context.Background(), &out)
	if !strings.Contains(out.String(), "zmx 0.8.0 is available") {
		t.Fatalf("notify = %q", out.String())
	}
	if notice := checker.cachedNotice(); !strings.Contains(notice, "zmx 0.8.0 is available") {
		t.Fatalf("confirmed notice = %q", notice)
	}
}

func testUpdateChecker(t *testing.T, server *httptest.Server, now *time.Time) *updateChecker {
	t.Helper()
	return &updateChecker{
		pinned:    "0.7.0",
		url:       server.URL,
		cachePath: filepath.Join(t.TempDir(), "gx", "zmx-release.json"),
		client:    server.Client(),
		now:       func() time.Time { return *now },
		disabled:  func() bool { return false },
	}
}
