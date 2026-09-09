package gx

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAssetCacheMissThenValidatedHit(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	root := t.TempDir()
	cache, err := NewAssetCache(root, server.Client(), false)
	if err != nil {
		t.Fatal(err)
	}
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	platform := Platform{OS: "linux", Arch: "x86_64"}
	first, err := cache.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil {
		t.Fatal(err)
	}
	second, err := cache.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil {
		t.Fatal(err)
	}
	if first != second || requests.Load() != 1 {
		t.Fatalf("paths = %q, %q; requests = %d", first, second, requests.Load())
	}
	if got, err := os.ReadFile(first); err != nil || string(got) != "binary" {
		t.Fatalf("binary = %q, %v", got, err)
	}
	wantDir := filepath.Join(root, "gx", "zmx", "0.7.0", "linux-x86_64", asset.SHA256)
	if filepath.Dir(first) != wantDir {
		t.Fatalf("entry path = %q, want %q", filepath.Dir(first), wantDir)
	}
	for _, name := range []string{"zmx", "zmx.tar.gz", "verified.json"} {
		if _, err := os.Stat(filepath.Join(wantDir, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestAssetCacheChecksumMismatchLeavesNoFinalEntry(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	root := t.TempDir()
	cache, _ := NewAssetCache(root, server.Client(), false)
	asset := Asset{URL: server.URL, SHA256: strings.Repeat("0", 64), BinarySHA256: strings.Repeat("1", 64)}
	_, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("error = %v", err)
	}
	entry := filepath.Join(root, "gx", "zmx", "0.7.0", "linux-x86_64", asset.SHA256)
	if _, err := os.Stat(entry); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("final entry exists or stat failed: %v", err)
	}
}

func TestAssetCacheOfflineHitAndMiss(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	root := t.TempDir()
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	platform := Platform{"linux", "x86_64"}
	online, _ := NewAssetCache(root, server.Client(), false)
	want, err := online.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()

	offline, _ := NewAssetCache(root, nil, true)
	got, err := offline.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil || got != want {
		t.Fatalf("offline hit = %q, %v", got, err)
	}
	_, err = offline.Binary(context.Background(), "0.8.0", platform, asset)
	if err == nil || !strings.Contains(err.Error(), "while offline") {
		t.Fatalf("offline miss error = %v", err)
	}
}

func TestAssetCacheConcurrentMissDownloadsOnce(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache, _ := NewAssetCache(t.TempDir(), server.Client(), false)
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))

	const callers = 12
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}
}

func TestAssetCacheRejectsInvalidPathAndMetadata(t *testing.T) {
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	valid := Asset{URL: "https://example.test/zmx.tar.gz", SHA256: strings.Repeat("a", 64), BinarySHA256: strings.Repeat("b", 64)}
	for _, tc := range []struct {
		version  string
		platform Platform
		asset    Asset
	}{
		{"../0.7.0", Platform{"linux", "x86_64"}, valid},
		{"0.7.0", Platform{"linux/other", "x86_64"}, valid},
		{"0.7.0", Platform{"linux", ".."}, valid},
		{"0.7.0", Platform{"linux", "x86_64"}, Asset{URL: valid.URL, SHA256: "bad", BinarySHA256: valid.BinarySHA256}},
		{"0.7.0", Platform{"linux", "x86_64"}, Asset{URL: valid.URL, SHA256: valid.SHA256, BinarySHA256: "bad"}},
	} {
		if _, err := cache.Binary(context.Background(), tc.version, tc.platform, tc.asset); err == nil {
			t.Errorf("Binary(%q, %#v, %#v) succeeded", tc.version, tc.platform, tc.asset)
		}
	}

	archive := testZMXArchive(t, []byte("binary"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	defer server.Close()
	root := t.TempDir()
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	online, _ := NewAssetCache(root, server.Client(), false)
	binary, err := online.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
	if err != nil {
		t.Fatal(err)
	}
	metadataPath := filepath.Join(filepath.Dir(binary), "verified.json")
	bad, _ := json.Marshal(cacheVerification{Version: "other"})
	if err := os.WriteFile(metadataPath, bad, 0644); err != nil {
		t.Fatal(err)
	}
	offline, _ := NewAssetCache(root, nil, true)
	if _, err := offline.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset); err == nil {
		t.Fatal("cache with mismatched metadata was accepted")
	}
}

func TestAssetCacheTamperedBinaryRedownloaded(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache, _ := NewAssetCache(t.TempDir(), server.Client(), false)
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	binary, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("tampered"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(binary)
	if err != nil || string(got) != "binary" || requests.Load() != 2 {
		t.Fatalf("binary = %q, err = %v, requests = %d", got, err, requests.Load())
	}
}

func TestAssetCacheTamperedBinaryAndMetadataRejected(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	root := t.TempDir()
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	platform := Platform{"linux", "x86_64"}
	cache, _ := NewAssetCache(root, server.Client(), false)
	binary, err := cache.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("trojan"), 0755); err != nil {
		t.Fatal(err)
	}
	metadataPath := filepath.Join(filepath.Dir(binary), "verified.json")
	metadata, err := os.ReadFile(metadataPath)
	if err != nil {
		t.Fatal(err)
	}
	var verification cacheVerification
	if err := json.Unmarshal(metadata, &verification); err != nil {
		t.Fatal(err)
	}
	verification.BinarySHA256 = testSHA256([]byte("trojan"))
	metadata, _ = json.Marshal(verification)
	if err := os.WriteFile(metadataPath, metadata, 0644); err != nil {
		t.Fatal(err)
	}

	offline, _ := NewAssetCache(root, nil, true)
	if _, err := offline.Binary(context.Background(), "0.7.0", platform, asset); err == nil {
		t.Fatal("coordinated binary and metadata tamper was accepted offline")
	}
	if _, err := cache.Binary(context.Background(), "0.7.0", platform, asset); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(binary)
	if err != nil || string(got) != "binary" || requests.Load() != 2 {
		t.Fatalf("binary = %q, err = %v, requests = %d", got, err, requests.Load())
	}
}

func TestAssetCacheExtractedBinaryPinMismatchLeavesNoFinalEntry(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	root := t.TempDir()
	cache, _ := NewAssetCache(root, server.Client(), false)
	asset := Asset{URL: server.URL, SHA256: testSHA256(archive), BinarySHA256: strings.Repeat("c", 64)}
	_, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
	if err == nil || !strings.Contains(err.Error(), "binary checksum mismatch") {
		t.Fatalf("error = %v", err)
	}
	entry := filepath.Join(root, "gx", "zmx", "0.7.0", "linux-x86_64", asset.SHA256)
	if _, err := os.Stat(entry); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("final entry exists or stat failed: %v", err)
	}
}

func TestAssetCacheOldMetadataInvalid(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	root := t.TempDir()
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	platform := Platform{"linux", "x86_64"}
	cache, _ := NewAssetCache(root, server.Client(), false)
	binary, err := cache.Binary(context.Background(), "0.7.0", platform, asset)
	if err != nil {
		t.Fatal(err)
	}
	metadataPath := filepath.Join(filepath.Dir(binary), "verified.json")
	metadata, err := os.ReadFile(metadataPath)
	if err != nil {
		t.Fatal(err)
	}
	var old cacheVerification
	if err := json.Unmarshal(metadata, &old); err != nil {
		t.Fatal(err)
	}
	old.BinarySHA256 = ""
	metadata, _ = json.Marshal(old)
	if err := os.WriteFile(metadataPath, metadata, 0644); err != nil {
		t.Fatal(err)
	}
	offline, _ := NewAssetCache(root, nil, true)
	if _, err := offline.Binary(context.Background(), "0.7.0", platform, asset); err == nil {
		t.Fatal("old metadata was accepted offline")
	}
	if _, err := cache.Binary(context.Background(), "0.7.0", platform, asset); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}
}

func TestAssetCacheClearWaitsForDownload(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache, _ := NewAssetCache(t.TempDir(), server.Client(), false)
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	downloadDone := make(chan error, 1)
	go func() {
		_, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
		downloadDone <- err
	}()
	<-started
	clearDone := make(chan error, 1)
	go func() { clearDone <- cache.Clear(context.Background(), "") }()
	select {
	case err := <-clearDone:
		t.Fatalf("Clear returned during download: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-downloadDone; err != nil {
		t.Fatal(err)
	}
	if err := <-clearDone; err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(cache.Path())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cache entries after clear = %d", len(entries))
	}
}

func TestAssetCacheClearKeep(t *testing.T) {
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	for _, version := range []string{"0.7.0", "0.8.0"} {
		if err := os.MkdirAll(filepath.Join(cache.Path(), version), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := cache.Clear(context.Background(), "0.8.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache.Path(), "0.8.0")); err != nil {
		t.Fatalf("kept version: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache.Path(), "0.7.0")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed version stat: %v", err)
	}
}

func TestCacheLockWaitCanBeCancelled(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "entry.lock")
	unlock, err := acquireCacheLock(context.Background(), lockPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = acquireCacheLock(ctx, lockPath)
	unlock()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lock error = %v", err)
	}
}

func TestNewAssetCacheNilClientUsesTimeout(t *testing.T) {
	cache, err := NewAssetCache(t.TempDir(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if cache.client == nil || cache.client.Timeout != assetHTTPTimeout {
		t.Fatalf("nil client timeout = %v, want %v", cache.client.Timeout, assetHTTPTimeout)
	}
}

func TestAssetCacheEntryPermissions(t *testing.T) {
	archive := testZMXArchive(t, []byte("binary"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cache, err := NewAssetCache(t.TempDir(), server.Client(), false)
	if err != nil {
		t.Fatal(err)
	}
	asset := testPinnedAsset(server.URL, archive, []byte("binary"))
	binary, err := cache.Binary(context.Background(), "0.7.0", Platform{"linux", "x86_64"}, asset)
	if err != nil {
		t.Fatal(err)
	}
	entry := filepath.Dir(binary)
	dirInfo, err := os.Stat(entry)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != assetCacheDirPerm {
		t.Fatalf("entry dir perm = %o, want %o", dirInfo.Mode().Perm(), assetCacheDirPerm)
	}
	for _, name := range []string{"zmx.tar.gz", "verified.json"} {
		info, err := os.Stat(filepath.Join(entry, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != assetCacheFilePerm {
			t.Fatalf("%s perm = %o, want %o", name, info.Mode().Perm(), assetCacheFilePerm)
		}
	}
	zmxInfo, err := os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	if zmxInfo.Mode().Perm() != 0o755 {
		t.Fatalf("zmx perm = %o, want 0755", zmxInfo.Mode().Perm())
	}
}

func TestAssetCacheClearRespectsContext(t *testing.T) {
	cache, err := NewAssetCache(t.TempDir(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := acquireCacheLock(context.Background(), cache.Path()+".operation.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err = cache.Clear(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Clear error = %v", err)
	}
}

func testZMXArchive(t *testing.T, binary []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "zmx", Mode: 0755, Size: int64(len(binary)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testPinnedAsset(url string, archive, binary []byte) Asset {
	return Asset{URL: url, SHA256: testSHA256(archive), BinarySHA256: testSHA256(binary)}
}
