package termix

import (
	"strings"
	"testing"
)

func TestCleanFolder(t *testing.T) {
	for in, want := range map[string]string{`a\\b`: `a / b`, ` a / b/ `: `a / b`, `x\y/z`: `x / y / z`, `\\`: ``, "": ``} {
		if got, err := CleanFolder(in); err != nil || got != want {
			t.Errorf("%q -> %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := CleanFolder("a\nb"); err == nil {
		t.Error("Zeilenumbruch erlaubt")
	}
}

func TestCleanTags(t *testing.T) {
	got, err := CleanTags([]string{" a ", "a", "", "b"})
	if err != nil || len(got) != 2 {
		t.Errorf("%v %v", got, err)
	}
	if _, err := CleanTags([]string{"a,b"}); err == nil {
		t.Error("Komma erlaubt")
	}
}

func TestCleanHostEdit(t *testing.T) {
	ok := Host{Name: " x ", IP: "1.2.3.4", Port: 22, Notes: "a\nb"}
	h, err := CleanHostEdit(ok)
	if err != nil || h.Name != "x" {
		t.Fatalf("%v %v", h, err)
	}
	bad := []Host{
		{Name: "", IP: "a", Port: 22},
		{Name: "x", IP: "a", Port: 0},
		{Name: "x\ny", IP: "a", Port: 22},
		{Name: "x", IP: "a\x00", Port: 22},
		{Name: string(make([]rune, 300)), IP: "a", Port: 22},
		{Name: "x", IP: "a", Port: 22, Username: "u\nv"},
	}
	for i, b := range bad {
		if _, err := CleanHostEdit(b); err == nil {
			t.Errorf("bad[%d] akzeptiert", i)
		}
	}
}

func TestEditKeepsUnchangedLegacyValues(t *testing.T) {
	longTag := strings.Repeat("t", 80)
	orig := Host{Name: "a", IP: "1.1.1.1", Port: 22, Folder: "Server / Linux",
		Notes: strings.Repeat("n", 12000), Tags: []string{longTag, "anmeldung:" + strings.Repeat("p", 100)}}
	edit := orig
	edit.Port = 2222
	got, err := CleanHostEditFrom(orig, edit)
	if err != nil {
		t.Fatalf("unchanged legacy values must stay savable: %v", err)
	}
	if got.Folder != "Server / Linux" || got.Notes != orig.Notes || !sameList(got.Tags, orig.Tags) {
		t.Fatalf("unchanged values must stay verbatim: %+v", got)
	}
	edit.Name = "b"
	if got, err = CleanHostEditFrom(orig, edit); err != nil || got.Folder != "Server / Linux" {
		t.Fatalf("rename must keep the folder verbatim: %v %q", err, got.Folder)
	}
}

func TestEditChecksNewValues(t *testing.T) {
	orig := Host{Name: "a", IP: "1.1.1.1", Port: 22, Notes: "ok", Tags: []string{"x"}}
	e := orig
	e.Notes = strings.Repeat("n", 10001)
	if _, err := CleanHostEditFrom(orig, e); err == nil {
		t.Fatal("new overlong notes must fail")
	}
	e = orig
	e.Tags = []string{"x", strings.Repeat("t", 65)}
	if _, err := CleanHostEditFrom(orig, e); err == nil {
		t.Fatal("new overlong tag must fail")
	}
	e = orig
	e.Folder = "A/B"
	if got, err := CleanHostEditFrom(orig, e); err != nil || got.Folder != `A / B` {
		t.Fatalf("changed folder is normalized: %v %q", err, got.Folder)
	}
	if _, err := CleanHostEdit(Host{Name: "a", IP: "i", Port: 22, Notes: strings.Repeat("n", 10001)}); err == nil {
		t.Fatal("create keeps full check")
	}
}
