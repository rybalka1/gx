package gx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	maxAssetArchiveSize = 128 * 1024 * 1024
	cacheLockPoll       = 25 * time.Millisecond
	assetCacheDirPerm   = 0o700
	assetCacheFilePerm  = 0o600
	assetHTTPTimeout    = 60 * time.Second
)

type AssetCache struct {
	root    string
	client  *http.Client
	offline bool
}

type cacheVerification struct {
	Version      string `json:"version"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	URL          string `json:"url"`
	SHA256       string `json:"sha256"`
	BinarySHA256 string `json:"binary_sha256"`
}

// NewAssetCache creates a cache rooted at root/gx/zmx. An empty root uses
// os.UserCacheDir. The HTTP client is only used on cache misses.
func NewAssetCache(root string, client *http.Client, offline bool) (*AssetCache, error) {
	if root == "" {
		var err error
		root, err = os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("resolve user cache directory: %w", err)
		}
	}
	if client == nil {
		client = &http.Client{Timeout: assetHTTPTimeout}
	}
	return &AssetCache{
		root:    filepath.Join(root, "gx", "zmx"),
		client:  client,
		offline: offline,
	}, nil
}

func (c *AssetCache) Path() string {
	return c.root
}

func (c *AssetCache) Clear(ctx context.Context, keepVersion string) error {
	unlock, err := acquireCacheLock(ctx, c.root+".operation.lock")
	if err != nil {
		return err
	}
	defer unlock()

	entries, err := os.ReadDir(c.root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == keepVersion {
			continue
		}
		if err := os.RemoveAll(filepath.Join(c.root, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// Binary returns the verified cached zmx executable, downloading the pinned
// archive when necessary. Archive and extracted binary must match Asset SHA256
// values; verified.json cannot attest a different binary.
func (c *AssetCache) Binary(ctx context.Context, version string, platform Platform, asset Asset) (string, error) {
	entry, verification, err := c.entry(version, platform, asset)
	if err != nil {
		return "", err
	}
	if err := validateCacheEntry(entry, verification); err == nil {
		return filepath.Join(entry, "zmx"), nil
	}
	if c.offline {
		return "", fmt.Errorf("asset cache miss for zmx %s %s-%s while offline", version, platform.OS, platform.Arch)
	}

	unlockOperation, err := acquireCacheLock(ctx, c.root+".operation.lock")
	if err != nil {
		return "", err
	}
	defer unlockOperation()
	if err := validateCacheEntry(entry, verification); err == nil {
		return filepath.Join(entry, "zmx"), nil
	}

	unlock, err := acquireCacheLock(ctx, entry+".lock")
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := validateCacheEntry(entry, verification); err == nil {
		return filepath.Join(entry, "zmx"), nil
	}

	if err := os.MkdirAll(filepath.Dir(entry), assetCacheDirPerm); err != nil {
		return "", fmt.Errorf("create asset cache directory: %w", err)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(entry), ".download-")
	if err != nil {
		return "", fmt.Errorf("create asset cache temporary directory: %w", err)
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, assetCacheDirPerm); err != nil {
		return "", fmt.Errorf("set asset cache directory permissions: %w", err)
	}

	archivePath := filepath.Join(tmp, "zmx.tar.gz")
	if err := c.download(ctx, asset.URL, verification.SHA256, archivePath); err != nil {
		return "", err
	}
	if err := extractZMX(archivePath, filepath.Join(tmp, "zmx")); err != nil {
		return "", fmt.Errorf("extract zmx asset: %w", err)
	}
	gotBinary, err := fileSHA256(filepath.Join(tmp, "zmx"))
	if err != nil {
		return "", fmt.Errorf("hash extracted zmx: %w", err)
	}
	if gotBinary != verification.BinarySHA256 {
		return "", fmt.Errorf("zmx binary checksum mismatch: got %s, want %s", gotBinary, verification.BinarySHA256)
	}
	metadata, err := json.MarshalIndent(verification, "", "  ")
	if err != nil {
		return "", err
	}
	metadata = append(metadata, '\n')
	if err := os.WriteFile(filepath.Join(tmp, "verified.json"), metadata, assetCacheFilePerm); err != nil {
		return "", fmt.Errorf("write cache verification: %w", err)
	}
	if err := validateCacheEntry(tmp, verification); err != nil {
		return "", fmt.Errorf("validate downloaded cache entry: %w", err)
	}

	if err := os.RemoveAll(entry); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("replace invalid cache entry: %w", err)
	}
	if err := os.Rename(tmp, entry); err != nil {
		return "", fmt.Errorf("publish asset cache entry: %w", err)
	}
	return filepath.Join(entry, "zmx"), nil
}

func (c *AssetCache) entry(version string, platform Platform, asset Asset) (string, cacheVerification, error) {
	for name, value := range map[string]string{"version": version, "os": platform.OS, "arch": platform.Arch} {
		if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\\`) {
			return "", cacheVerification{}, fmt.Errorf("invalid asset %s %q", name, value)
		}
	}
	checksum, err := pinnedSHA256(asset.SHA256)
	if err != nil {
		return "", cacheVerification{}, fmt.Errorf("invalid asset SHA256 %q", asset.SHA256)
	}
	binaryChecksum, err := pinnedSHA256(asset.BinarySHA256)
	if err != nil {
		return "", cacheVerification{}, fmt.Errorf("invalid asset binary SHA256 %q", asset.BinarySHA256)
	}
	if asset.URL == "" {
		return "", cacheVerification{}, errors.New("asset URL is empty")
	}
	verification := cacheVerification{
		Version: version, OS: platform.OS, Arch: platform.Arch, URL: asset.URL,
		SHA256: checksum, BinarySHA256: binaryChecksum,
	}
	return filepath.Join(c.root, version, platform.OS+"-"+platform.Arch, checksum), verification, nil
}

func validateCacheEntry(entry string, expected cacheVerification) error {
	metadata, err := os.ReadFile(filepath.Join(entry, "verified.json"))
	if err != nil {
		return err
	}
	var actual cacheVerification
	if err := json.Unmarshal(metadata, &actual); err != nil {
		return err
	}
	if actual.Version != expected.Version || actual.OS != expected.OS || actual.Arch != expected.Arch ||
		actual.URL != expected.URL || actual.SHA256 != expected.SHA256 || actual.BinarySHA256 != expected.BinarySHA256 {
		return errors.New("cache verification metadata does not match asset")
	}
	for _, name := range []string{"zmx", "zmx.tar.gz"} {
		info, err := os.Lstat(filepath.Join(entry, name))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cached %s is not a regular file", name)
		}
	}
	if err := verifyFileSHA256(filepath.Join(entry, "zmx.tar.gz"), expected.SHA256); err != nil {
		return err
	}
	return verifyFileSHA256(filepath.Join(entry, "zmx"), expected.BinarySHA256)
}

func pinnedSHA256(value string) (string, error) {
	checksum := strings.ToLower(value)
	decoded, err := hex.DecodeString(checksum)
	if err != nil || len(decoded) != sha256.Size {
		return "", errors.New("invalid SHA256")
	}
	return checksum, nil
}

func (c *AssetCache) download(ctx context.Context, url, expectedSHA, destination string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create asset request: %w", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("download zmx asset: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download zmx asset: HTTP %s", resp.Status)
	}
	if resp.ContentLength > maxAssetArchiveSize {
		return fmt.Errorf("zmx archive exceeds size limit of %d bytes", maxAssetArchiveSize)
	}

	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, assetCacheFilePerm)
	if err != nil {
		return fmt.Errorf("create cached archive: %w", err)
	}
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, maxAssetArchiveSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("download zmx asset: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close cached archive: %w", closeErr)
	}
	if n > maxAssetArchiveSize {
		return fmt.Errorf("zmx archive exceeds size limit of %d bytes", maxAssetArchiveSize)
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if actual != expectedSHA {
		return fmt.Errorf("zmx archive checksum mismatch: got %s, want %s", actual, expectedSHA)
	}
	return nil
}

func verifyFileSHA256(name, expected string) error {
	actual, err := fileSHA256(name)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("cached file checksum mismatch: got %s, want %s", actual, expected)
	}
	return nil
}

func fileSHA256(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func acquireCacheLock(ctx context.Context, lockPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), assetCacheDirPerm); err != nil {
		return nil, fmt.Errorf("create asset cache directory: %w", err)
	}
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open asset cache lock: %w", err)
	}
	for {
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
			}, nil
		} else if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			_ = file.Close()
			return nil, fmt.Errorf("acquire asset cache lock: %w", err)
		}
		timer := time.NewTimer(cacheLockPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = file.Close()
			return nil, fmt.Errorf("acquire asset cache lock: %w", ctx.Err())
		case <-timer.C:
		}
	}
}
