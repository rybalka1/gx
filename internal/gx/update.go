package gx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	latestReleaseURL = "https://api.github.com/repos/neurosnap/zmx/releases/latest"
	updateInterval   = 24 * time.Hour
	maxReleaseBody   = 1024 * 1024
)

type updateChecker struct {
	pinned    string
	url       string
	cachePath string
	client    *http.Client
	now       func() time.Time
	disabled  func() bool
	confirmed atomic.Value // string; Latest from this process's successful HTTP fetch
}

type updateCache struct {
	CheckedAt       time.Time `json:"checked_at"`
	Latest          string    `json:"latest"`
	NotifiedAt      time.Time `json:"notified_at,omitempty"`
	NotifiedVersion string    `json:"notified_version,omitempty"`
}

type githubRelease struct {
	TagName string `json:"tag_name"`
}

func newUpdateChecker(pinned string) *updateChecker {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(os.TempDir(), "gx-cache")
	}
	return &updateChecker{
		pinned:    pinned,
		url:       latestReleaseURL,
		cachePath: filepath.Join(cacheDir, "gx", "zmx-release.json"),
		client:    &http.Client{Timeout: 3 * time.Second},
		now:       time.Now,
		disabled:  func() bool { return os.Getenv("GX_NO_UPDATE_CHECK") != "" },
	}
}

func (u *updateChecker) notify(ctx context.Context, out io.Writer) {
	if u == nil || u.disabled() {
		return
	}
	cache, fresh, err := u.latest(ctx, false)
	if err != nil || !fresh || compareVersions(cache.Latest, u.pinned) <= 0 {
		return
	}
	now := u.now()
	if cache.NotifiedVersion == cache.Latest && now.Sub(cache.NotifiedAt) < updateInterval {
		return
	}
	fmt.Fprintf(out, "gx: zmx %s is available; pinned version is %s\n", cache.Latest, u.pinned)
	fmt.Fprintln(out, "gx: update gx, then run: gx upgrade [host]")
	cache.NotifiedAt = now
	cache.NotifiedVersion = cache.Latest
	_ = u.writeCache(cache)
}

func (u *updateChecker) cachedNotice() string {
	if u == nil || u.disabled() {
		return ""
	}
	latest, _ := u.confirmed.Load().(string)
	if latest == "" || compareVersions(latest, u.pinned) <= 0 {
		return ""
	}
	return fmt.Sprintf("gx: zmx %s is available; pinned version is %s\n", latest, u.pinned) +
		"gx: update gx, then run: gx upgrade [host]\n"
}

func (u *updateChecker) refreshInBackground() {
	if u == nil || u.disabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _, _ = u.latest(ctx, false)
	}()
}

func recordNotice(message string) {
	if message == "" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return
	}
	unlock, err := acquireCacheLock(context.Background(), filepath.Join(dir, ".notices.lock"))
	if err != nil {
		return
	}
	defer unlock()
	lastPath := filepath.Join(dir, "last-notice")
	if previous, err := os.ReadFile(lastPath); err == nil && string(previous) == message {
		return
	}
	logPath := filepath.Join(dir, "notices.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() >= 1024*1024 {
		_ = os.Remove(logPath + ".1")
		_ = os.Rename(logPath, logPath+".1")
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer file.Close()
	if _, err := fmt.Fprintf(file, "%s\n%s", time.Now().Format(time.RFC3339), message); err == nil {
		_ = os.WriteFile(lastPath, []byte(message), 0600)
	}
}

func (u *updateChecker) report(ctx context.Context, out io.Writer) {
	if u == nil || u.disabled() {
		fmt.Fprintln(out, "latest zmx: update check disabled")
		return
	}
	cache, _, err := u.latest(ctx, true)
	if err != nil {
		fmt.Fprintf(out, "latest zmx: unavailable (%v)\n", err)
		return
	}
	fmt.Fprintf(out, "latest zmx: %s\n", cache.Latest)
	if compareVersions(cache.Latest, u.pinned) > 0 {
		fmt.Fprintln(out, "zmx update: available; update gx to pin the new release")
	} else {
		fmt.Fprintln(out, "zmx update: pinned release is current")
	}
}

func (u *updateChecker) latest(ctx context.Context, force bool) (updateCache, bool, error) {
	cache, _ := u.readCache()
	now := u.now()
	if !force && cache.Latest != "" && now.Sub(cache.CheckedAt) < updateInterval {
		return cache, false, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.url, nil)
	if err != nil {
		return cache, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "gx-zmx-update-check")
	resp, err := u.client.Do(req)
	if err != nil {
		return cache, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cache, false, fmt.Errorf("GitHub API: %s", resp.Status)
	}
	var release githubRelease
	decoder := json.NewDecoder(io.LimitReader(resp.Body, maxReleaseBody))
	if err := decoder.Decode(&release); err != nil {
		return cache, false, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	if _, err := versionParts(latest); err != nil {
		return cache, false, fmt.Errorf("invalid GitHub release tag %q: %w", release.TagName, err)
	}
	u.confirmed.Store(latest)
	cache.CheckedAt = now
	cache.Latest = latest
	if err := u.writeCache(cache); err != nil {
		return cache, true, nil
	}
	return cache, true, nil
}

func (u *updateChecker) readCache() (updateCache, error) {
	data, err := os.ReadFile(u.cachePath)
	if err != nil {
		return updateCache{}, err
	}
	var cache updateCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return updateCache{}, err
	}
	return cache, nil
}

func (u *updateChecker) writeCache(cache updateCache) error {
	if err := os.MkdirAll(filepath.Dir(u.cachePath), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(u.cachePath), ".zmx-release-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, u.cachePath)
}

func compareVersions(a, b string) int {
	av, errA := versionParts(a)
	bv, errB := versionParts(b)
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	for i := range av {
		if av[i] < bv[i] {
			return -1
		}
		if av[i] > bv[i] {
			return 1
		}
	}
	return 0
}

func versionParts(version string) ([3]int, error) {
	var result [3]int
	parts := strings.Split(version, ".")
	if len(parts) != len(result) {
		return result, errors.New("expected major.minor.patch")
	}
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return result, errors.New("version component is not a non-negative integer")
		}
		result[i] = value
	}
	return result, nil
}
