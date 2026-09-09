package gx

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractZMXRequiresExactRegularEntry(t *testing.T) {
	for _, test := range []struct {
		name    string
		headers []tar.Header
		wantErr string
	}{
		{name: "cleaned name", headers: []tar.Header{{Name: "./zmx", Typeflag: tar.TypeReg, Size: 1}}, wantErr: "does not contain"},
		{name: "symlink", headers: []tar.Header{{Name: "zmx", Typeflag: tar.TypeSymlink, Linkname: "/bin/sh"}}, wantErr: "not a regular"},
		{name: "duplicate", headers: []tar.Header{{Name: "zmx", Typeflag: tar.TypeReg, Size: 1}, {Name: "zmx", Typeflag: tar.TypeReg, Size: 1}}, wantErr: "duplicate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "zmx.tar.gz")
			writeArchiveHeaders(t, archive, test.headers)
			err := extractZMX(archive, filepath.Join(t.TempDir(), "zmx"))
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func writeArchiveHeaders(t *testing.T, name string, headers []tar.Header) {
	t.Helper()
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, header := range headers {
		header := header
		if err := tw.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg && header.Size > 0 {
			if _, err := tw.Write(make([]byte, header.Size)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
