package filexfer

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

// newFS connects a client to an in-memory SFTP server.
func newFS(t *testing.T) *FS {
	t.Helper()
	cs, ss := net.Pipe()
	srv := sftp.NewRequestServer(ss, sftp.InMemHandler())
	go srv.Serve() //nolint:errcheck
	c, err := sftp.NewClientPipe(cs, cs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); srv.Close() })
	return New(c)
}

func TestTransferRoundTrip(t *testing.T) {
	fs := newFS(t)
	local := t.TempDir()
	// a folder with a file and a subfolder
	src := filepath.Join(local, "config")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("hallo"), 0o644)
	os.WriteFile(filepath.Join(src, "sub", "b.txt"), []byte(strings.Repeat("x", 100000)), 0o644)

	var last int64
	if err := fs.Upload(src, "/", func(_ string, done, _ int64) { last = done }); err != nil {
		t.Fatal(err)
	}
	if last == 0 {
		t.Fatal("no progress reported")
	}
	if err := fs.Mkdir("/", "leer"); err != nil {
		t.Fatal(err)
	}
	dir, list, err := fs.List("/")
	if err != nil || dir != "/" || len(list) != 2 || !list[0].Dir {
		t.Fatalf("%v %+v", err, list)
	}
	_, sub, _ := fs.List("/config")
	if len(sub) != 2 || sub[0].Name != "sub" || !sub[0].Dir || sub[1].Name != "a.txt" || sub[1].Size != 5 {
		t.Fatalf("dirs first, then files: %+v", sub)
	}

	dst := filepath.Join(local, "b-kopie.txt")
	if err := fs.Download("/config/sub/b.txt", dst, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); len(b) != 100000 {
		t.Fatalf("download size %d", len(b))
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Fatal("temporary file must be gone")
	}
	if err := fs.Download("/config", dst, nil); err == nil {
		t.Fatal("folders can't be downloaded")
	}

	if err := fs.Rename("/config/a.txt", "umbenannt.txt"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Rename("/config/umbenannt.txt", "../ausbruch"); err == nil {
		t.Fatal("names with slashes must be refused")
	}
	if err := fs.Remove("/config"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Remove("/"); err == nil {
		t.Fatal("root must never be deleted")
	}
	_, list, _ = fs.List("/")
	if len(list) != 1 || list[0].Name != "leer" {
		t.Fatalf("after remove: %+v", list)
	}
}
