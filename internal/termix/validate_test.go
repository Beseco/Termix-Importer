package termix

import "testing"

func TestCleanFolder(t *testing.T) {
	for in, want := range map[string]string{`a\\b`: `a\b`, ` a / b/ `: `a\b`, `\\`: ``, "": ``} {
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
