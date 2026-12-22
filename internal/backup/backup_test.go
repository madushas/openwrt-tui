package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func archiveBytes(t *testing.T, files ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		_ = tw.WriteHeader(&tar.Header{Name: f, Mode: 0o600, Size: 3})
		_, _ = tw.Write([]byte("abc"))
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func archive(t *testing.T, files ...string) string {
	t.Helper()
	return "##b64\n" + base64.StdEncoding.EncodeToString(archiveBytes(t, files...))
}

func TestDecode(t *testing.T) {
	raw := base64.StdEncoding.EncodeToString(archiveBytes(t, "etc/config/network", "etc/passwd"))
	if _, err := Decode("##b64\n" + raw[:40] + "\n" + raw[40:]); err != nil {
		t.Fatal(err)
	}
	// A router without base64 sends hexdump output instead.
	if _, err := Decode("##hex\n" + hex.EncodeToString(archiveBytes(t, "etc/config/network"))); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(archive(t, "etc/passwd")); err == nil {
		t.Fatal("accepted an archive without /etc/config")
	}
	for _, bad := range []string{
		"",
		"!!!",
		"##b64\n!!!",
		"##b64\n" + base64.StdEncoding.EncodeToString([]byte("not gzip")),
		"##hex\nzz",
		"##hex\n" + hex.EncodeToString([]byte("not gzip")),
	} {
		if _, err := Decode(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSaveIsPrivateAndNeverOverwrites(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not portable to Windows")
	}
	root := t.TempDir()
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	p, err := Save(root, "root@192.168.1.1", []byte("x"), now)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(filepath.Dir(p)); st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", st.Mode().Perm())
	}
	if !strings.HasPrefix(p, root) || !strings.HasSuffix(p, "owrt-backup-20261029-120000.tar.gz") {
		t.Fatal(p)
	}
	if _, err := Save(root, "root@192.168.1.1", []byte("y"), now); err == nil {
		t.Fatal("overwrote an existing backup")
	}
	if q, err := Save(root, "../../evil", []byte("x"), now); err != nil || !strings.HasPrefix(q, root) {
		t.Fatalf("%v %s", err, q)
	}
}

func TestBackupsOfSimilarRoutersStayApart(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	a, err := Save(root, "router:1", []byte("x"), now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Save(root, "router_1", []byte("x"), now)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(a) == filepath.Dir(b) {
		t.Fatalf("two routers share %q", filepath.Dir(a))
	}
}
