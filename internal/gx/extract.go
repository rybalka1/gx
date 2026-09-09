package gx

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
)

const maxZMXBinarySize = 64 * 1024 * 1024

func extractZMX(archivePath, binaryPath string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	found := false
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if header.Name != "zmx" {
			continue
		}
		if header.Typeflag != tar.TypeReg {
			return errors.New("archive zmx entry is not a regular file")
		}
		if found {
			return errors.New("archive contains duplicate zmx entries")
		}
		out, err := os.OpenFile(binaryPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(tr, maxZMXBinarySize+1))
		if err != nil {
			out.Close()
			return err
		}
		if n > maxZMXBinarySize {
			out.Close()
			return fmt.Errorf("zmx binary exceeds size limit of %d bytes", maxZMXBinarySize)
		}
		if err := out.Close(); err != nil {
			return err
		}
		found = true
	}
	if found {
		return nil
	}
	return errors.New("archive does not contain zmx binary")
}
