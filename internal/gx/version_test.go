package gx

import (
	"os"
	"strings"
	"testing"
)

func TestGXVersionMatchesReleaseTag(t *testing.T) {
	tag := strings.TrimSpace(os.Getenv("CI_COMMIT_TAG"))
	if tag == "" {
		t.Skip("CI_COMMIT_TAG is unset")
	}
	if GXVersion != tag {
		t.Fatalf("GXVersion = %q, CI_COMMIT_TAG = %q", GXVersion, tag)
	}
}
