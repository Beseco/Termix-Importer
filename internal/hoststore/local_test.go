package hoststore

import (
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
	"testing"
)

func TestLocalRestart(t *testing.T) {
	c := t.Context()
	l := Local{t.TempDir()}
	h, e := l.CreateHost(c, termix.Host{Name: "A"}, termix.AuthEdit{})
	if e != nil {
		t.Fatal(e)
	}
	h.Name = "B"
	if e = l.UpdateHost(c, h); e != nil {
		t.Fatal(e)
	}
	if e = l.MoveHosts(c, []int{h.ID}, "Test"); e != nil {
		t.Fatal(e)
	}
	s, e := hostsource.Load(hostsource.Config{Source: "local", CacheDir: l.Dir})
	if e != nil || len(s.Hosts) != 1 || s.Hosts[0].Name != "B" || s.Hosts[0].Folder != "Test" {
		t.Fatal(s, e)
	}
	if l.Import(s.Snapshot) == nil {
		t.Fatal("Liste überschrieben")
	}
	if e = l.DeleteHost(c, h.ID); e != nil {
		t.Fatal(e)
	}
	r, e := (Local{l.Dir}).List(c)
	if e != nil || len(r.Hosts) != 0 {
		t.Fatal(r, e)
	}
	if _, e = l.CreateHost(c, h, termix.AuthEdit{Password: "secret"}); e == nil {
		t.Fatal("Passwort angenommen")
	}
	if e = l.Import(hostsource.Snapshot{Hosts: []termix.Host{{ID: 1, Notes: "secret", CredentialID: 2}}}); e != nil {
		t.Fatal(e)
	}
	r, e = l.List(c)
	if e != nil || len(r.Hosts) != 1 || r.Hosts[0].Notes != "" || r.Hosts[0].CredentialID != 0 || r.Hosts[0].ID == 1 {
		t.Fatal(r, e)
	}
}

func TestDeleteEmptyTree(t *testing.T) {
	ctx := t.Context()
	l := Local{t.TempDir()}
	for _, f := range []string{"A", "A / B", "AB"} {
		if err := l.CreateFolder(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	h, err := l.CreateHost(ctx, termix.Host{Name: "Server", Folder: "A / B"}, termix.AuthEdit{})
	if err != nil {
		t.Fatal(err)
	}
	if l.DeleteFolder(ctx, "A") == nil {
		t.Fatal("Ordner mit Server gelöscht")
	}
	if err = l.DeleteHost(ctx, h.ID); err != nil {
		t.Fatal(err)
	}
	if err = l.DeleteFolder(ctx, "A"); err != nil {
		t.Fatal(err)
	}
	s, err := l.List(ctx)
	if err != nil || len(s.Folders) != 1 || s.Folders[0] != "AB" {
		t.Fatal(s, err)
	}
}
