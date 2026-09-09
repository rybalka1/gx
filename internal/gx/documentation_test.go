package gx

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestEveryGoFileHasMarkdownCompanion(t *testing.T) {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot determine documentation checker source path")
	}
	root := filepath.Join(filepath.Dir(source), "..", "..")
	var violations []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".idea", "dist", "bin":
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}

		companion := strings.TrimSuffix(path, ".go") + ".md"
		info, err := os.Lstat(companion)
		if err == nil && info.Mode().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, companion)
		if err != nil {
			return err
		}
		violations = append(violations, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		t.Fatalf("walk Go documentation companions: %v", err)
	}
	if len(violations) == 0 {
		return
	}
	sort.Strings(violations)
	t.Fatalf("Go documentation companions are missing or non-regular: %s", strings.Join(violations, ", "))
}
