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

// fakeSource serves a release list at /api/repos/o/r/releases plus the files.
type fakeSource struct {
	srv      *httptest.Server
	list     string // %[1]s = server URL
	payload  []byte
	exeCalls int
	exeFails bool
}

func newFake(t *testing.T, list string, payload []byte) *fakeSource {
	f := &fakeSource{list: list, payload: payload}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/repos/o/r/releases", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, f.list, f.srv.URL)
	})
	mux.HandleFunc("/exe", func(w http.ResponseWriter, r *http.Request) {
		f.exeCalls++
		if f.exeFails {
			http.Error(w, "blocked", http.StatusForbidden)
			return
		}
		w.Write(f.payload)
	})
	mux.HandleFunc("/sum", func(w http.ResponseWriter, r *http.Request) {
		s := sha256.Sum256(f.payload)
		fmt.Fprintf(w, "%s  Raxoon.exe\n", hex.EncodeToString(s[:]))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSource) source(name string) Source {
	return Source{Name: name, API: f.srv.URL + "/api", Repo: "o/r"}
}

func withSources(t *testing.T, s ...Source) {
	old := Sources
	Sources = s
	t.Cleanup(func() { Sources = old })
}

const release29 = `[
 {"tag_name":"v3.0.0","prerelease":true,"assets":[{"name":"Raxoon.exe","browser_download_url":"%[1]s/x"}]},
 {"tag_name":"v2.9.0","body":"Neu","assets":[{"name":"Raxoon.exe","browser_download_url":"%[1]s/exe"},
   {"name":"Raxoon.exe.sha256","browser_download_url":"%[1]s/sum"}]},
 {"tag_name":"v2.9.5","assets":[]},
 {"tag_name":"v0.9.1","assets":[]}]`

func TestCheckAndApply(t *testing.T) {
	payload := []byte(strings.Repeat("X", 2<<20))
	src := newFake(t, release29, payload)
	withSources(t, src.source("A"))

	rel, err := Check(context.Background(), "2.8.0")
	if err != nil || rel == nil || rel.Version != "2.9.0" || rel.SHA256 == "" || rel.Source != "A" {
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

func TestCheckPrefersFirstSourceOnSameVersion(t *testing.T) {
	internal := newFake(t, release29, []byte(strings.Repeat("I", 2<<20)))
	github := newFake(t, release29, []byte(strings.Repeat("G", 2<<20)))
	withSources(t, internal.source("intern"), github.source("GitHub"))

	rel, err := Check(context.Background(), "2.8.0")
	if err != nil || rel == nil {
		t.Fatalf("%+v %v", rel, err)
	}
	if rel.Source != "intern" || len(rel.Mirrors) != 1 || rel.Mirrors[0].Source != "GitHub" {
		t.Fatalf("want intern first with GitHub as mirror: %+v", rel)
	}
}

func TestCheckTakesNewestAcrossSources(t *testing.T) {
	internal := newFake(t, release29, []byte(strings.Repeat("I", 2<<20)))
	github := newFake(t, strings.ReplaceAll(release29, "v2.9.0", "v2.9.1"), []byte(strings.Repeat("G", 2<<20)))
	withSources(t, internal.source("intern"), github.source("GitHub"))

	rel, _ := Check(context.Background(), "2.8.0")
	if rel == nil || rel.Version != "2.9.1" || rel.Source != "GitHub" {
		t.Fatalf("newest version must win: %+v", rel)
	}
}

func TestCheckSurvivesUnreachableSource(t *testing.T) {
	github := newFake(t, release29, []byte(strings.Repeat("G", 2<<20)))
	dead := Source{Name: "intern", API: "http://127.0.0.1:1/api", Repo: "o/r"}
	withSources(t, dead, github.source("GitHub"))

	rel, err := Check(context.Background(), "2.8.0")
	if err != nil || rel == nil || rel.Source != "GitHub" {
		t.Fatalf("unreachable source must be skipped: %+v %v", rel, err)
	}

	withSources(t, dead)
	if _, err := Check(context.Background(), "2.8.0"); err == nil || !strings.Contains(err.Error(), "intern") {
		t.Fatalf("all sources down must report an error naming them: %v", err)
	}
}

func TestApplyFallsBackToMirror(t *testing.T) {
	internal := newFake(t, release29, []byte(strings.Repeat("I", 2<<20)))
	github := newFake(t, release29, []byte(strings.Repeat("G", 2<<20)))
	internal.exeFails = true
	withSources(t, internal.source("intern"), github.source("GitHub"))

	rel, err := Check(context.Background(), "2.8.0")
	if err != nil || rel == nil {
		t.Fatalf("%+v %v", rel, err)
	}
	exe := filepath.Join(t.TempDir(), AssetName)
	os.WriteFile(exe, []byte("alt"), 0o755)
	if err := Apply(context.Background(), *rel, exe, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); b[0] != 'G' {
		t.Fatal("exe must come from the mirror")
	}
	if internal.exeCalls != 1 || github.exeCalls != 1 {
		t.Fatalf("calls intern=%d github=%d", internal.exeCalls, github.exeCalls)
	}
}

func TestDefaultSourcesInternalFirst(t *testing.T) {
	if len(Sources) != 2 || !strings.Contains(Sources[0].API, "git.lrafs.net") || Sources[0].Repo != "beubl/Termix-Explorer" ||
		Sources[1].API != "https://api.github.com" || Sources[1].Repo != "Beseco/Termix-Importer" {
		t.Fatalf("%+v", Sources)
	}
}

func TestLegacyInstallDetection(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if !InLegacyInstall(filepath.Join(LegacyInstallDir(), "TermixExplorer.exe")) {
		t.Error("alter Installationsordner nicht erkannt")
	}
	if InLegacyInstall(filepath.Join(InstallDir(), AssetName)) {
		t.Error("neuer Ordner darf nicht als alt gelten")
	}
	_ = os.MkdirAll(LegacyInstallDir(), 0o755)
	_ = os.WriteFile(filepath.Join(LegacyInstallDir(), "TermixExplorer.exe.old"), []byte("x"), 0o755)
	CleanLegacyInstall()
	if _, err := os.Stat(LegacyInstallDir()); err == nil {
		t.Error("leerer alter Ordner blieb")
	}
}

// The release also carries packages for the Zentrale. They must never be offered or installed as Raxoon.
func TestZentralePackagesAreNoRaxoonUpdate(t *testing.T) {
	const pakete = `{"name":"raxoon-zentrale-9.0.0.tar.gz","browser_download_url":"%[1]s/falsch"},
	 {"name":"raxoon-zentrale-9.0.0.tar.gz.sha256","browser_download_url":"%[1]s/falsch"},
	 {"name":"raxoon-zentrale-update-9.0.0.rxu","browser_download_url":"%[1]s/falsch"}`
	nur := newFake(t, `[{"tag_name":"v9.0.0","assets":[`+pakete+`]}]`, nil)
	withSources(t, nur.source("GitHub"))
	if rel, err := Check(context.Background(), "3.0.0"); err != nil || rel != nil {
		t.Fatalf("Zentrale-Paket als Raxoon-Update angeboten: %+v %v", rel, err)
	}
	beide := newFake(t, `[{"tag_name":"v9.0.0","assets":[`+pakete+`,{"name":"Raxoon.exe","browser_download_url":"%[1]s/exe"},`+pakete+`]}]`, nil)
	withSources(t, beide.source("GitHub"))
	rel, err := Check(context.Background(), "3.0.0")
	if err != nil || rel == nil || !strings.HasSuffix(rel.Download, "/exe") || rel.SHA256 != "" {
		t.Fatalf("falsche Datei gewählt: %+v %v", rel, err)
	}
}
