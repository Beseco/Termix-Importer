package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v2.9.0", "2.8.0", true}, {"2.8.0", "2.8.0", false}, {"2.8.1", "2.8.0", true},
		{"2.10.0", "2.9.9", true}, {"v0.9.1", "2.8.0", false}, {"v3", "2.8.0", false}, {"x", "1.0", false},
	}
	for _, c := range cases {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%s,%s) != %v", c.a, c.b, c.want)
		}
	}
}

func TestCheckAndApply(t *testing.T) {
	payload := []byte(strings.Repeat("X", 2<<20))
	sum := sha256.Sum256(payload)
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/repos/"+Repo+"/releases", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `[
		 {"tag_name":"v3.0.0","prerelease":true,"assets":[{"name":"TermixExplorer.exe","browser_download_url":"%[1]s/x"}]},
		 {"tag_name":"v2.9.0","body":"Neu","assets":[{"name":"TermixExplorer.exe","browser_download_url":"%[1]s/exe"},
		   {"name":"TermixExplorer.exe.sha256","browser_download_url":"%[1]s/sum"}]},
		 {"tag_name":"v2.9.5","assets":[]},
		 {"tag_name":"v0.9.1","assets":[]}]`, base)
	})
	mux.HandleFunc("/exe", func(w http.ResponseWriter, r *http.Request) { w.Write(payload) })
	mux.HandleFunc("/sum", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  TermixExplorer.exe\n", hex.EncodeToString(sum[:]))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	base, APIBase = srv.URL, srv.URL

	rel, err := Check(context.Background(), "2.8.0")
	if err != nil || rel == nil || rel.Version != "2.9.0" || rel.SHA256 == "" {
		t.Fatalf("%+v %v", rel, err)
	}
	if r, _ := Check(context.Background(), "2.9.0"); r != nil {
		t.Fatal("no update when current")
	}

	exe := filepath.Join(t.TempDir(), AssetName)
	os.WriteFile(exe, []byte("alt"), 0o755)
	if err := Apply(context.Background(), *rel, exe, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); len(b) != len(payload) {
		t.Fatal("exe not replaced")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "alt" {
		t.Fatal("old exe must be kept until restart")
	}
	Cleanup(exe)

	bad := *rel
	bad.SHA256 = strings.Repeat("0", 64)
	if err := Apply(context.Background(), bad, exe, nil); err == nil || !strings.Contains(err.Error(), "Prüfsumme") {
		t.Fatalf("checksum mismatch must fail: %v", err)
	}
	if b, _ := os.ReadFile(exe); len(b) != len(payload) {
		t.Fatal("failed update must leave the exe untouched")
	}
}
