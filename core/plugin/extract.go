package core

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/validate"
)

const (
	maxFiles         = 5000
	maxUnpackedBytes = 1 << 30 // 1 GiB, counted while copying, not from the (forgeable) zip header
)

// binaryPath is where a plugin's executable lives inside a version folder.
func binaryPath(versionDir string) string {
	return filepath.Join(versionDir, "bin", platform(), "plugin")
}

// platform is the folder name under bin/ that this server needs, e.g. "linux-amd64" or "darwin-arm64".
func platform() string { return runtime.GOOS + "-" + runtime.GOARCH }

func hasBinary(zr *zip.Reader) bool {
	want := "bin/" + platform() + "/plugin"
	for _, f := range zr.File {
		if f.Name == want {
			return true
		}
	}
	return false
}

// extractZip unpacks zr into dst. It refuses anything that could escape dst (zip slip), links
// and devices, and stops at the size limits. Files under bin/ become executable.
func extractZip(zr *zip.Reader, dst string) error {
	if len(zr.File) > maxFiles {
		return validate.Invalid("zip has too many files")
	}
	var written int64
	for _, f := range zr.File {
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) {
			return validate.Invalid(fmt.Sprintf("unsafe path in zip: %q", f.Name))
		}
		target := filepath.Join(dst, name)
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return validate.Invalid(fmt.Sprintf("zip contains a link or special file: %q", f.Name))
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if strings.HasPrefix(f.Name, "bin/") {
			perm = 0o755
		}
		n, err := copyFile(f, target, perm, maxUnpackedBytes-written)
		if err != nil {
			return err
		}
		written += n
	}
	return nil
}

func copyFile(f *zip.File, target string, perm os.FileMode, budget int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, budget+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, err
	}
	if n > budget {
		return n, validate.Invalid("plugin is too large once unpacked")
	}
	return n, nil
}
