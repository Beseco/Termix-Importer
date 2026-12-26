package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/zentrale"
)

const teamToken = "betreiber-test-token-1234"

// teamWorld talks to a Zentrale as its operator and signs in colleagues.
// "netz" may use the team logins, "verb" may only connect.
type teamWorld struct {
	t     *testing.T
	url   string
	group int
	apps  int
}

func (w *teamWorld) call(method, path string, body any) map[string]any {
	w.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, w.url+"/api/v1/"+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+teamToken)
	c := http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: 10 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode > 299 {
		w.t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, out)
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	return m
}

func (w *teamWorld) id(path string, body map[string]any) int {
	w.t.Helper()
	return int(w.call("POST", path, body)["id"].(float64))
}

func newTeamWorld(t *testing.T, url string) *teamWorld {
	w := &teamWorld{t: t, url: url}
	w.id("folders", map[string]any{"path": "Netz"})
	all := w.id("groups", map[string]any{"name": "Verbinder"})
	w.group = w.id("groups", map[string]any{"name": "Netzteam"})
	w.id("grants", map[string]any{"groupId": all, "folder": "Netz", "perm": "connect"})
	for _, u := range []string{"netz", "verb"} {
		id := w.id("users", map[string]any{"account": u})
		w.call("POST", "groups/"+itoa(all)+"/members", map[string]any{"userId": id})
		if u == "netz" {
			w.call("POST", "groups/"+itoa(w.group)+"/members", map[string]any{"userId": id})
		}
	}
	return w
}

// spySecrets counts what is written to the secret store.
type spySecrets struct {
	secrets.Store
	written int
}

func (s *spySecrets) Set(k, v string) error { s.written++; return s.Store.Set(k, v) }

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (w *teamWorld) cred(name, kind, user, secret, pass string) int {
	w.t.Helper()
	return w.id("credentials", map[string]any{"name": name, "kind": kind, "username": user, "secret": secret, "passphrase": pass, "groups": []int{w.group}})
}

// host adds a server with team login cred (0 = none).
func (w *teamWorld) host(name, proto, ip string, port, cred int, jumps ...int) int {
	w.t.Helper()
	id := w.id("hosts", map[string]any{"name": name, "ip": ip, "port": port, "folder": "Netz", "tags": []string{"tier3"}, "connectionType": proto, "jumpHostIds": append([]int{}, jumps...)})
	if cred != 0 {
		w.call("PUT", "hosts/"+itoa(id)+"/credential", map[string]any{"credentialId": cred})
	}
	return id
}

// app is Raxoon on the PC of account, with the host list loaded.
func (w *teamWorld) app(account string) *App {
	w.t.Helper()
	w.t.Setenv("USERDOMAIN", "FIRMA")
	w.t.Setenv("USERNAME", account)
	w.t.Setenv("HOME", w.t.TempDir())
	st := &store.Store{Dir: w.t.TempDir(), Secrets: &spySecrets{Store: secrets.NewMemory()}}
	if err := st.SaveSettings(store.Settings{HostSource: "central", CentralURL: w.url}); err != nil {
		w.t.Fatal(err)
	}
	a := NewApp(st)
	w.load(a)
	return a
}

func (w *teamWorld) load(a *App) {
	w.t.Helper()
	fp, err := a.CentralProbe(w.url)
	if err == nil {
		err = a.TrustCentral(w.url, fp)
	}
	if err != nil {
		w.t.Fatal(err)
	}
	if r, err := a.LoadHosts(); err != nil || r.Mode != "central" || len(r.Hosts) == 0 {
		w.t.Fatalf("%+v %v", r, err)
	}
}

// trusting answers the questions for unknown servers.
func trusting(f func(trust string) SSHResult) (r SSHResult) {
	trust := ""
	for range 4 {
		if r = f(trust); r.Code != "hostkey-unknown" {
			break
		}
		trust = r.Fingerprint
	}
	return r
}

func terminal(a *App, id int) SSHResult {
	return trusting(func(trust string) SSHResult { return a.SSHOpen("s", id, "", "", trust, 80, 24, false) })
}

func captureLog(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

// nothingKept: no secret in files, secret store or log of this PC.
func nothingKept(t *testing.T, a *App, logged *bytes.Buffer, words ...string) {
	t.Helper()
	check := func(where string, b []byte) {
		for i, w := range words {
			if bytes.Contains(b, []byte(w)) {
				t.Errorf("Geheimnis Nr. %d in %s", i, where)
			}
		}
	}
	files := 0
	_ = filepath.WalkDir(a.store.Dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			check(p, b)
			files++
		}
		return nil
	})
	if files == 0 {
		t.Error("keine Dateien geprüft")
	}
	check("Protokoll", logged.Bytes())
	if n := a.store.Secrets.(*spySecrets).written; n != 0 {
		t.Errorf("%d Einträge im Secret-Store", n)
	}
}

// teamServer is a Zentrale of this process; without a key its team logins are off.
func teamServer(t *testing.T, file string, key bool) (*httptest.Server, *atomic.Bool) {
	db, err := zentrale.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg := zentrale.DefaultConfig()
	cfg.DataDir, cfg.TrustTest, cfg.AdminToken = t.TempDir(), true, teamToken
	if key {
		cfg.MasterKey = bytes.Repeat([]byte{7}, 32)
	}
	h, hang := zentrale.New(db, cfg), &atomic.Bool{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang.Load() {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, hang
}

func wantTeam(t *testing.T, r SSHResult, host int, text string) {
	t.Helper()
	if r.OK || r.Code != codeTeam || r.TeamHost != host || !strings.Contains(r.Message, text) || r.User != "" {
		t.Errorf("erwartet „%s“ für Host %d: %+v", text, host, r)
	}
}

func TestTeamLogin(t *testing.T) {
	logged := captureLog(t)
	file := t.TempDir() + "/z.db"
	srv, hang := teamServer(t, file, true)
	w := newTeamWorld(t, srv.URL)
	port, _ := sshServer(t)
	vncPort, _, _ := vncServer(t, 2, 0)
	cred := w.cred("Switche", "password", "tux", "geheim", "")
	key := w.cred("Schlüssel", "key", "tux", keyFor(t), "")
	rdpCred := w.cred("Windows", "password", `FIRMA\admin`, "streng-geheim", "")
	sw := w.host("Switch", "ssh", "127.0.0.1", port, cred)
	win := w.host("Win", "rdp", "192.0.2.5", 3389, rdpCred)
	winKey := w.host("WinKey", "rdp", "192.0.2.6", 3389, key)
	screen := w.host("Bild", "vnc", "127.0.0.1", vncPort, cred)
	plain := w.host("Ohne", "ssh", "127.0.0.1", port, 0)
	behind := w.host("Hinten", "ssh", "192.0.2.9", 22, 0, sw)

	t.Run("nicht berechtigt", func(t *testing.T) {
		a := w.app("verb")
		if c := a.access[sw].Credential; c == nil || c.Usable || c.Reason == "" || c.Username != "" {
			t.Errorf("Liste: %+v", c)
		}
		wantTeam(t, terminal(a, sw), sw, "in keiner Gruppe")
		wantTeam(t, a.FilesOpen("f", sw, "", "", "", false), sw, "in keiner Gruppe")
		wantTeam(t, a.LiveOpen("l", sw, "", "", "", false).Login, sw, "in keiner Gruppe")
		wantTeam(t, a.VNCOpen("v", screen, "", "", false, false), screen, "in keiner Gruppe")
		if r := terminal(a, behind); r.Code != codeTeam || r.TeamHost != sw { // the jump host's login
			t.Errorf("Sprung-Host: %+v", r)
		}
		if err := a.RDPOpen("r", win, 800, 600, 100, "", "", false); err == nil || !strings.HasPrefix(err.Error(), "team-login:"+itoa(win)+":Team-Zugang „Windows“") {
			t.Errorf("RDP: %v", err)
		}
		if err := a.SetHostTeamLogin(plain, cred); err == nil {
			t.Error("Zuordnen ohne Recht")
		}
		// Only the user's choice leads to another login, and only in that tab and for that host.
		a.UseOwnLogin("s", sw)
		if r := terminal(a, sw); r.Code != "auth-required" || r.User != "verb" {
			t.Errorf("eigene Anmeldung: %+v", r)
		}
		wantTeam(t, a.FilesOpen("f", sw, "", "", "", false), sw, "in keiner Gruppe")
		if r := trusting(func(tr string) SSHResult { return a.SSHOpen("t", sw, "tux", "geheim", tr, 80, 24, false) }); !r.OK {
			t.Errorf("getippt: %+v", r)
		}
		nothingKept(t, a, logged, "geheim", "PRIVATE")
	})

	a := w.app("netz")
	t.Run("verbinden", func(t *testing.T) {
		if c := a.access[sw].Credential; c == nil || !c.Usable || c.Username != "tux" {
			t.Errorf("Liste: %+v", c)
		}
		// The secret only goes where the Zentrale says now, not to the address of an older list.
		h := a.hosts[sw]
		h.IP, h.Username = "192.0.2.99", "alt"
		a.hosts[sw] = h
		if r := terminal(a, sw); !r.OK || r.User != "" {
			t.Fatalf("%+v", r)
		}
		a.SSHClose("s")
		if r := a.VNCOpen("v", screen, "", "", false, false); !r.OK {
			t.Errorf("VNC: %+v", r)
		}
		a.VNCClose("v")
		o, pw, err := a.rdpOptions(attempt{}, mustHost(t, a, win), "", "")
		if err != nil || pw != "streng-geheim" || o.User != "admin" || o.Domain != "FIRMA" || o.Server != "192.0.2.5" {
			t.Errorf("RDP: %+v %v", o, err)
		}
		if _, _, err := a.rdpOptions(attempt{}, mustHost(t, a, winKey), "", ""); err == nil || !strings.Contains(err.Error(), "gilt nicht für Remote Desktop") {
			t.Errorf("Schlüssel für RDP: %v", err)
		}
		if _, err := a.ConnectHost(sw); err == nil || !strings.Contains(err.Error(), "als Tab") {
			t.Errorf("eigenes Fenster: %v", err)
		}
		// The key applies alone: neither agent nor ~/.ssh.
		tgt, _, ok := a.sshTarget(attempt{}, mustHost(t, a, winKey), "", "", "")
		if !ok || !tgt.KeyOnly || !strings.Contains(tgt.Key, "PRIVATE") || tgt.Password != "" {
			t.Error("Schlüssel nicht verwendet")
		}
		nothingKept(t, a, logged, "geheim", "PRIVATE")
	})
	t.Run("gerät lehnt ab", func(t *testing.T) {
		w.call("PUT", "credentials/"+itoa(cred), map[string]any{"name": "Switche", "kind": "password", "username": "tux", "secret": "neues-passwort"})
		wantTeam(t, terminal(a, sw), sw, "abgelehnt")
		wantTeam(t, trusting(func(tr string) SSHResult { return a.SSHOpen("s", behind, "", "", tr, 80, 24, false) }), sw, "„Sprung-Host Switch“ hat das Passwort")
	})
	t.Run("zeitgrenze und abbrechen", func(t *testing.T) {
		hang.Store(true)
		defer hang.Store(false)
		old := teamLimit
		defer func() { teamLimit = old }()
		go func() { time.Sleep(200 * time.Millisecond); a.SSHClose("s") }()
		if r := terminal(a, sw); r.Code != "cancelled" {
			t.Errorf("Abbrechen: %+v", r)
		}
		teamLimit = 300 * time.Millisecond
		wantTeam(t, terminal(a, sw), sw, "nicht erreichbar")
	})
	t.Run("gelöscht", func(t *testing.T) {
		w.call("DELETE", "credentials/"+itoa(cred), nil)
		wantTeam(t, terminal(a, sw), sw, "gelöscht")
		if has, err := a.HostHasTeamLogin(sw); err != nil || has || a.teamLoginAt(sw) != nil {
			t.Errorf("%v %v", has, err)
		}
	})
	t.Run("ohne Hauptschlüssel", func(t *testing.T) {
		off, _ := teamServer(t, file, false)
		w2 := &teamWorld{t: t, url: off.URL}
		b := w2.app("netz")
		if c := b.access[win].Credential; c == nil || c.Usable || !strings.Contains(c.Reason, "Hauptschlüssel") {
			t.Errorf("%+v", c)
		}
		wantTeam(t, b.LiveOpen("l", win, "", "", "", false).Login, win, "Hauptschlüssel")
	})
	t.Run("Zentrale aus", func(t *testing.T) {
		srv.CloseClientConnections()
		srv.Close()
		start := time.Now()
		wantTeam(t, a.LiveOpen("l", win, "", "", "", false).Login, win, "nicht erreichbar. Ohne sie gibt es keinen Team-Zugang")
		if d := time.Since(start); d > 8*time.Second {
			t.Errorf("dauert %v", d)
		}
	})
	t.Run("mit Termix oder Einzelplatz", func(t *testing.T) {
		for _, src := range []string{"", "local"} {
			if err := a.store.SaveSettings(store.Settings{HostSource: src}); err != nil {
				t.Fatal(err)
			}
			if a.teamLoginAt(win) != nil || a.SetHostTeamLogin(win, 1) == nil {
				t.Errorf("Quelle %q: Team-Zugang angeboten", src)
			}
		}
	})
	nothingKept(t, a, logged, "geheim", "neues-passwort", "PRIVATE")
}

// Printing the value by accident never shows the secret.
func TestTeamLoginString(t *testing.T) {
	v := hoststore.TeamLogin{ID: 3, Secret: "geheim", Passphrase: "geheim"}
	var b bytes.Buffer
	log.New(&b, "", 0).Printf("%v %+v %#v %s", v, v, v, &v)
	if strings.Contains(b.String(), "geheim") {
		t.Error(b.String())
	}
}

func keyFor(t *testing.T) string {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	return keyText(t, priv, "")
}

// Against a real Zentrale and real OpenSSH servers, see tools/test-teamzugaenge.sh.
func TestTeamLoginReal(t *testing.T) {
	url := os.Getenv("RAXOON_TEAM_ZENTRALE")
	if url == "" {
		t.Skip("nur mit tools/test-teamzugaenge.sh")
	}
	logged := captureLog(t)
	old := askTrust
	defer func() { askTrust = old }()
	askTrust = func(context.Context, string, string) bool { t.Error("unerwartete Rückfrage"); return false }
	secret := func(name string) string {
		b, err := os.ReadFile(filepath.Join(os.Getenv("RAXOON_KEYS"), name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	w := newTeamWorld(t, url)
	creds := map[string]int{
		"Passwort":                 w.cred("Passwort", "password", "tux", "geheim", ""),
		"Schlüssel":                w.cred("Schlüssel", "key", "tux", secret("team"), ""),
		"Schlüssel mit Passphrase": w.cred("Schlüssel mit Passphrase", "key", "tux", secret("team-pass"), "zweites-wort-4711"),
	}
	server, jumpIP := os.Getenv("RAXOON_TEAM_SERVER"), os.Getenv("RAXOON_TEAM_SPRUNG")
	wrongPw, wrongKey := w.cred("Falsch", "password", "tux", "stimmt-nicht", ""), w.cred("Fremd", "key", "tux", secret("fremd"), "")
	type target struct {
		name string
		id   int
	}
	var good []target
	for n, c := range creds {
		jump := w.host("sprung "+n, "ssh", jumpIP, 22, c)
		good = append(good, target{n, w.host("direkt "+n, "ssh", server, 22, c)}, target{n + " über Sprung-Host", w.host("hinten "+n, "ssh", server, 22, c, jump)})
	}
	// VNC mit Team-Zugang: direkt und durch einen SSH-Sprung-Host mit eigenem Team-Zugang (Port 5905 gibt es nur dort).
	vncIP := os.Getenv("RAXOON_TEAM_VNC")
	vncPw := w.cred("VNC", "password", "", "geheim12", "")
	vncJump := w.host("vnc-sprung", "ssh", vncIP, 22, w.cred("VNC-Sprung", "password", "sprung", "sprung-geheim", ""))
	vncs := []int{w.host("vnc direkt", "vnc", vncIP, 5901, vncPw), w.host("vnc hinten", "vnc", "127.0.0.1", 5905, vncPw, vncJump)}
	badVNC := w.host("vnc falsch", "vnc", vncIP, 5901, wrongPw)
	openVNC := func(a *App, id int) SSHResult {
		defer a.VNCClose("v")
		return trusting(func(tr string) SSHResult { return a.VNCOpen("v", id, "", tr, false, false) })
	}
	badPw, badKey := w.host("falsch", "ssh", server, 22, wrongPw), w.host("fremd", "ssh", server, 22, wrongKey)
	badJump := w.host("sprung falsch", "ssh", jumpIP, 22, wrongPw)
	viaBad := w.host("hinter falsch", "ssh", server, 22, creds["Passwort"], badJump)

	ways := map[string]func(a *App, id int) SSHResult{
		"Terminal": func(a *App, id int) SSHResult { defer a.SSHClose("s"); return terminal(a, id) },
		"Dateien": func(a *App, id int) SSHResult {
			defer a.FilesClose("f")
			return trusting(func(tr string) SSHResult { return a.FilesOpen("f", id, "", "", tr, false) })
		},
		"Live-Zustand": func(a *App, id int) SSHResult {
			defer a.LiveClose("l")
			return trusting(func(tr string) SSHResult { return a.LiveOpen("l", id, "", "", tr, false).Login })
		},
	}
	a := w.app("netz")
	for _, h := range good {
		for name, f := range ways {
			if r := f(a, h.id); !r.OK {
				t.Errorf("%s, %s: %+v", name, h.name, r)
			}
		}
	}
	for _, id := range vncs {
		if r := openVNC(a, id); !r.OK {
			t.Errorf("VNC, Host %d: %+v", id, r)
		}
	}
	wantTeam(t, openVNC(a, badVNC), badVNC, "das Passwort des Team-Zugangs „Falsch“ abgelehnt")
	wantTeam(t, terminal(a, badPw), badPw, "das Passwort des Team-Zugangs „Falsch“ abgelehnt")
	wantTeam(t, terminal(a, badKey), badKey, "den SSH-Schlüssel des Team-Zugangs „Fremd“ abgelehnt")
	wantTeam(t, terminal(a, viaBad), badJump, "Sprung-Host sprung falsch")
	// Zugang der höchsten Schutzstufe an einem einfachen Server: für das normale Konto nicht nutzbar.
	tier0 := w.id("credentials", map[string]any{"name": "Tier 0", "kind": "password", "username": "tux", "secret": "geheim", "groups": []int{w.group}, "tier": 0})
	wrongTier := w.host("tier0-zugang", "ssh", server, 22, tier0)
	a = w.app("netz")
	wantTeam(t, terminal(a, wrongTier), wrongTier, "gehört zu Tier 0")
	nothingKept(t, a, logged, "geheim", "stimmt-nicht", "zweites-wort-4711", "PRIVATE")

	a = w.app("verb")
	for _, id := range vncs {
		if r := openVNC(a, id); r.OK || r.Code != codeTeam || !strings.Contains(r.Message, "in keiner Gruppe") {
			t.Errorf("nicht berechtigt, VNC, Host %d: %+v", id, r)
		}
	}
	for _, h := range good {
		for name, f := range ways {
			if r := f(a, h.id); r.OK || r.Code != codeTeam || !strings.Contains(r.Message, "in keiner Gruppe") {
				t.Errorf("nicht berechtigt, %s, %s: %+v", name, h.name, r)
			}
		}
	}
	nothingKept(t, a, logged, "geheim", "stimmt-nicht", "zweites-wort-4711", "PRIVATE")
}
