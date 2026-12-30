package core

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		must(t, err)
		_, _ = w.Write([]byte(body))
	}
	must(t, zw.Close())
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	must(t, err)
	return zr
}

func TestExtractZipRejectsZipSlip(t *testing.T) {
	dst := t.TempDir()
	for _, name := range []string{"../evil", "a/../../evil", "/abs/evil"} {
		if err := extractZip(makeZip(t, map[string]string{name: "x"}), dst); err == nil {
			t.Errorf("%q: expected an error", name)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "evil")); err == nil {
		t.Error("a file was written outside the target folder")
	}
}

func TestExtractZipMakesBinariesExecutable(t *testing.T) {
	dst := t.TempDir()
	must(t, extractZip(makeZip(t, map[string]string{"bin/linux-amd64/plugin": "elf", "ui/entry.js": "x"}), dst))
	st, err := os.Stat(filepath.Join(dst, "bin/linux-amd64/plugin"))
	must(t, err)
	if st.Mode().Perm()&0o100 == 0 {
		t.Error("binary is not executable")
	}
	st, _ = os.Stat(filepath.Join(dst, "ui/entry.js"))
	if st.Mode().Perm()&0o111 != 0 {
		t.Error("ui file must not be executable")
	}
}
