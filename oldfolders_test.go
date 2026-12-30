package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

func TestLoadHostsNeverRenamesFolders(t *testing.T) {
	a, m, _ := tierApp(t, store.Settings{})
	m.Add(map[string]any{"name": "x", "ip": "10.0.0.9", "port": 22, "connectionType": "ssh", "folder": `Server\Linux`})
	m.Folders["Dup / X"], m.Folders[`Dup\X`], m.Folders[`Alt\Z`] = true, true, true
	load := func() []termix.FolderRename {
		t.Helper()
		r, err := a.LoadHosts()
		if err != nil {
			t.Fatal(err)
		}
		return r.OldFolders
	}
	old := load()
	if len(old) != 3 || !m.Folders[`Alt\Z`] {
		t.Fatalf("loading must only report: %+v %v", old, m.Folders)
	}
	if err := a.KeepOldFolders([]string{`Alt\Z`}); err != nil {
		t.Fatal(err)
	}
	if old = load(); len(old) != 2 {
		t.Fatalf("declined folder is offered again: %+v", old)
	}
	res, err := a.RenameOldFolders([]string{`Server\Linux`, `Dup\X`})
	if err != nil || len(res) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	folders := fmt.Sprint(termix.FolderNames(nil, a.mustFolders(t)))
	if folders != `[Alt\Z Dup / X Dup\X Server / Linux]` {
		t.Fatalf("folders: %s", folders)
	}
	if old = load(); len(old) != 0 {
		t.Fatalf("asked twice: %+v", old)
	}
}

func (a *App) mustFolders(t *testing.T) []string {
	t.Helper()
	s, err := a.store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	f, err := clientFor(s).ListFolders()
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A password typed for the target goes to a jump host with the same profile
// only after the user confirmed that jump host once.
func TestTypedPasswordNeedsConfirmationForJumpHost(t *testing.T) {
	a, _, _ := tierApp(t, store.Settings{})
	if _, err := a.store.SaveLoginProfiles([]logins.Profile{{Name: "Tier 0", User: "adm", Method: logins.MethodAsk}}); err != nil {
		t.Fatal(err)
	}
	tag := []string{logins.Tag("Tier 0")}
	a.hosts[60] = termix.Host{ID: 60, Name: "jump", IP: "10.6.6.6", Port: 22, ConnectionType: termix.SSH, Tags: tag}
	target := termix.Host{ID: 61, Name: "ziel", IP: "10.0.0.5", Port: 22, ConnectionType: termix.SSH, Tags: tag, JumpHostIDs: []int{60}}

	old := askTrust
	t.Cleanup(func() { askTrust = old })
	answer, asked := false, []string{}
	askTrust = func(_ context.Context, _, msg string) bool { asked = append(asked, msg); return answer }
	a.ctx = context.Background()
	hop := func() (string, string) {
		t.Helper()
		h, err := a.jumpChain(attempt{}, target, "getippt")
		if err != nil || len(h) != 1 {
			t.Fatalf("%v %v", h, err)
		}
		return h[0].Password, h[0].AuthHint
	}
	if pw, hint := hop(); pw != "" || !strings.Contains(hint, "nicht freigegeben") || len(asked) != 1 || !strings.Contains(asked[0], "10.6.6.6") {
		t.Fatalf("refused: %q %q %v", pw, hint, asked)
	}
	clear(trustDeny)
	answer = true
	if pw, _ := hop(); pw != "getippt" || len(asked) != 2 {
		t.Fatalf("confirmed: %q %v", pw, asked)
	}
	if pw, _ := hop(); pw != "getippt" || len(asked) != 2 {
		t.Fatalf("must ask only once: %v", asked)
	}
	j := a.hosts[60]
	j.IP = "10.6.6.7"
	a.hosts[60], answer = j, false
	if pw, _ := hop(); pw != "" || len(asked) != 3 {
		t.Fatalf("new address must ask again: %q %v", pw, asked)
	}
}

func TestRememberedPasswordsParallel(t *testing.T) {
	a, _, _ := tierApp(t, store.Settings{})
	const n = 30
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 1; i <= n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- a.hostVault().Remember("https://t", i, "ssh", "10.0.0.1", 22, "pw")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(errors.Join(err))
		}
	}
	if c := a.CountRememberedHostPasswords(); c != n {
		t.Fatalf("%d of %d entries left", c, n)
	}
}
