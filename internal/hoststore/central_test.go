package hoststore_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/zentrale"
)

const centralAdmin = "betreiber-test-token-1234"

// centralEnv is a real Zentrale (HTTPS, SQLite) with the Abnahmebeispiel from the concept.
type centralEnv struct {
	t   *testing.T
	srv *httptest.Server
	fp  string
}

func newCentral(t *testing.T) *centralEnv { return newCentralWith(t, func(*zentrale.Config) {}) }

func newCentralWith(t *testing.T, change func(*zentrale.Config)) *centralEnv {
	t.Helper()
	db, err := zentrale.Open(t.TempDir() + "/z.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg := zentrale.DefaultConfig()
	cfg.TrustTest, cfg.AdminToken = true, centralAdmin
	change(&cfg)
	srv := httptest.NewTLSServer(zentrale.New(db, cfg))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)
	e := &centralEnv{t, srv, hex.EncodeToString(sum[:])}
	e.seed()
	return e
}

func (e *centralEnv) post(path, body string) int {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+centralAdmin)
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var v struct{ ID int }
	json.NewDecoder(resp.Body).Decode(&v)
	if resp.StatusCode > 299 {
		e.t.Fatalf("POST %s: %d", path, resp.StatusCode)
	}
	return v.ID
}

func (e *centralEnv) seed() {
	e.post("folders", `{"path":"Firma"}`)
	e.post("folders", `{"path":"Firma / Labor"}`)
	for _, h := range []struct{ name, tag string }{{"A", "tier3"}, {"B", "tier2"}, {"C", "tier1"}, {"D", "tier0"}} {
		e.post("hosts", `{"name":"`+h.name+`","ip":"192.0.2.1","folder":"Firma / Labor","tags":["`+h.tag+`"]}`)
	}
	admins := e.post("groups", `{"name":"Admins"}`)
	verw := e.post("groups", `{"name":"Verwalter"}`)
	e.post("grants", `{"groupId":`+strconv.Itoa(admins)+`,"folder":"Firma","perm":"connect"}`)
	e.post("grants", `{"groupId":`+strconv.Itoa(verw)+`,"folder":"Firma","perm":"manage"}`)
	for _, a := range []string{"Nachname", "T0-Nachname", "Kollege"} {
		u := e.post("users", `{"account":"`+a+`"}`)
		e.post("groups/"+strconv.Itoa(admins)+"/members", `{"userId":`+strconv.Itoa(u)+`}`)
		if a == "Nachname" {
			e.post("groups/"+strconv.Itoa(verw)+"/members", `{"userId":`+strconv.Itoa(u)+`}`)
		}
	}
}

// as is the Explorer of a Windows user; the pin is trusted unless pin is "-".
func (e *centralEnv) as(account, pin string) *hoststore.Central {
	e.t.Helper()
	key, err := hoststore.DeviceKey(e.t.TempDir())
	if err != nil {
		e.t.Fatal(err)
	}
	if pin == "" {
		pin = e.fp
	} else if pin == "-" {
		pin = ""
	}
	return &hoststore.Central{URL: e.srv.URL, Pin: pin, Account: `FIRMA\` + account, Computer: "PC-1", Key: key}
}

func listed(t *testing.T, c *hoststore.Central) (map[string]hostsource.HostAccess, hostsource.Snapshot) {
	t.Helper()
	s, err := c.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]hostsource.HostAccess{}
	for _, h := range s.Hosts {
		m[h.Name] = s.Access[h.ID]
	}
	return m, s
}

func TestCentralFingerprint(t *testing.T) {
	e := newCentral(t)
	_, err := e.as("Nachname", "-").List(context.Background())
	var fe *hoststore.FingerprintError
	if !errors.As(err, &fe) || fe.Fingerprint != e.fp {
		t.Fatalf("ohne Bestätigung: %v", err)
	}
	if fp, err := hoststore.ProbeFingerprint(context.Background(), e.srv.URL); err != nil || fp != e.fp {
		t.Fatalf("Probe: %q %v", fp, err)
	}
	_, err = e.as("Nachname", strings.Repeat("ab", 32)).List(context.Background())
	if !errors.Is(err, hoststore.ErrFingerprintChanged) {
		t.Fatalf("falscher Fingerabdruck wurde nicht abgelehnt: %v", err)
	}
	if hoststore.NormalizeFingerprint(hoststore.FormatFingerprint(e.fp)) != e.fp || hoststore.NormalizeFingerprint("xyz") != "" {
		t.Error("Fingerabdruck-Format")
	}
}

func TestCentralAbnahmebeispiel(t *testing.T) {
	e := newCentral(t)
	h, snap := listed(t, e.as("Nachname", ""))
	if len(h) != 4 || snap.Server != e.srv.URL || len(snap.Folders) < 2 {
		t.Fatalf("Nachname: %+v %+v", h, snap.Folders)
	}
	if a := h["A"]; !a.Connect || a.Account != "Nachname" || !a.Manage {
		t.Errorf("A: %+v", a)
	}
	if a := h["B"]; !a.Connect || a.Account != "T2-Nachname" {
		t.Errorf("B: %+v", a)
	}
	for _, n := range []string{"C", "D"} {
		if a := h[n]; a.Connect || !a.Manage || a.Reason == "" {
			t.Errorf("%s soll ausgegraut und verwaltbar sein: %+v", n, a)
		}
	}
	h, _ = listed(t, e.as("T0-Nachname", ""))
	if a, ok := h["D"]; len(h) != 1 || !ok || !a.Connect || a.Account != "T0-Nachname" || a.Manage {
		t.Errorf("T0-Nachname: %+v", h)
	}
	h, _ = listed(t, e.as("Kollege", ""))
	if len(h) != 2 || h["A"].Manage || h["B"].Account != "T2-Kollege" {
		t.Errorf("Kollege: %+v", h)
	}
}

func TestCentralWriting(t *testing.T) {
	e := newCentral(t)
	ctx := context.Background()
	verw, koll := e.as("Nachname", ""), e.as("Kollege", "")
	_, snap := listed(t, verw)
	var a termix.Host
	for _, h := range snap.Hosts {
		if h.Name == "A" {
			a = h
		}
	}
	a.Notes = "geändert"
	if err := verw.UpdateHost(ctx, a); err != nil {
		t.Fatal(err)
	}
	if acc := verw.Access(a); !acc.Manage || !acc.Connect {
		t.Errorf("Access nach Schreiben: %+v", acc)
	}
	// ohne Verwalten: abgelehnt, auch wenn der Explorer es versucht
	listed(t, koll)
	if err := koll.UpdateHost(ctx, a); err == nil {
		t.Error("Kollege darf nicht ändern")
	}
	if err := koll.DeleteHost(ctx, a.ID); err == nil {
		t.Error("Kollege darf nicht löschen")
	}
	// keine Passwörter in der Zentrale
	if _, err := verw.CreateHost(ctx, termix.Host{Name: "N", IP: "192.0.2.9", Folder: "Firma"}, termix.AuthEdit{Mode: termix.AuthPassword, Password: "geheim"}); err == nil {
		t.Error("Passwort hätte abgelehnt werden müssen")
	}
	n, err := verw.CreateHost(ctx, termix.Host{Name: "N", IP: "192.0.2.9", Folder: "Firma", Tags: []string{"tier3"}}, termix.AuthEdit{Mode: termix.AuthNone})
	if err != nil || n.ID == 0 {
		t.Fatalf("anlegen: %v", err)
	}
	if err := verw.CreateFolder(ctx, "Firma / Neu"); err != nil {
		t.Fatal(err)
	}
	if err := verw.MoveHosts(ctx, []int{n.ID}, "Firma / Neu"); err != nil {
		t.Fatal(err)
	}
	if err := verw.RenameFolder(ctx, "Firma / Neu", "Firma / Neuer"); err != nil {
		t.Fatal(err)
	}
	h, snap := listed(t, verw)
	if len(h) != 5 || !contains(snap.Folders, "Firma / Neuer") {
		t.Fatalf("nach Verschieben: %v %v", h, snap.Folders)
	}
	if !contains(snap.ManagedFolders, "Firma / Neuer") {
		t.Fatal("Verwaltungsrecht fehlt")
	}
	if verw.DeleteFolder(ctx, "Firma / Neuer") == nil || verw.DeleteFolder(ctx, "Firma") == nil {
		t.Fatal("Ordner mit Server gelöscht")
	}
	if err := verw.CreateFolder(ctx, "Firma / Neuer / Leer"); err != nil {
		t.Fatal(err)
	}
	if err := verw.DeleteHost(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	if err := verw.DeleteFolder(ctx, "Firma / Neuer"); err != nil {
		t.Fatal(err)
	}
	_, after := listed(t, verw)
	if contains(after.Folders, "Firma / Neuer / Leer") || contains(after.Folders, "Firma / Neuer") {
		t.Fatal(after.Folders)
	}
	if err := koll.CreateFolder(ctx, "Firma / X"); err == nil {
		t.Error("Kollege darf keinen Ordner anlegen")
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (e *centralEnv) put(path, body string) {
	e.t.Helper()
	req, _ := http.NewRequest("PUT", e.srv.URL+"/api/v1/"+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+centralAdmin)
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode > 299 {
		e.t.Fatalf("PUT %s: %d", path, resp.StatusCode)
	}
}

// Passwortmodus: Der Geräteschlüssel reicht nicht, der Explorer fragt nach Konto und Passwort.
func TestCentralPasswordLogin(t *testing.T) {
	e := newCentralWith(t, func(c *zentrale.Config) { c.Auth, c.TrustTest = zentrale.AuthPassword, false })
	e.put("users/1/password", `{"password":"nachname-passwort"}`)
	c := e.as("Nachname", "")
	ctx := context.Background()
	if m, err := c.NeedsLogin(ctx); err != nil || m != "passwort" {
		t.Fatalf("NeedsLogin: %q %v", m, err)
	}
	_, err := c.List(ctx)
	var ln *hoststore.LoginNeededError
	if !errors.As(err, &ln) {
		t.Fatalf("ohne Anmeldung: %v", err)
	}
	if err := c.PasswordLogin(ctx, "Nachname", "falsch-falsch", false); err == nil || !strings.Contains(err.Error(), "falsch") {
		t.Fatalf("falsches Passwort: %v", err)
	}
	if err := c.PasswordLogin(ctx, `FIRMA\Nachname`, "nachname-passwort", false); err != nil {
		t.Fatal(err)
	}
	if m, _ := c.NeedsLogin(ctx); m != "" {
		t.Fatal("nach Anmeldung noch NeedsLogin")
	}
	// Das vom Verwalter gesetzte Passwort ist ein Startpasswort: erst nach dem Wechsel gibt es Daten.
	if _, err := c.List(ctx); err == nil || !strings.Contains(err.Error(), "eigenes Passwort") {
		t.Fatalf("Startpasswort: %v", err)
	}
	if _, err := c.Call(ctx, "POST", "me/password", []byte(`{"old":"nachname-passwort","new":"eigenes-passwort-1"}`)); err != nil {
		t.Fatal(err)
	}
	acc, _ := listed(t, c)
	if acc["A"].Account != "Nachname" || acc["B"].Account != "T2-Nachname" || acc["C"].Connect || !acc["C"].Manage {
		t.Fatalf("Rechte: %+v", acc)
	}
	// Verwaltung über Call: als Nicht-Verwalter von der Zentrale abgelehnt, „me“ geht.
	if out, err := c.Call(ctx, "GET", "me", nil); err != nil || !strings.Contains(string(out), `"admin":false`) {
		t.Fatalf("Call me: %s %v", out, err)
	}
	if _, err := c.Call(ctx, "GET", "users", nil); err == nil {
		t.Fatal("Nicht-Verwalter darf Benutzer lesen")
	}
	if _, err := c.Call(ctx, "POST", "groups", []byte("{kaputt")); err == nil {
		t.Fatal("ungültiges JSON durchgereicht")
	}
	c.Logout()
	if _, err := c.List(ctx); !errors.As(err, &ln) {
		t.Fatalf("nach Abmelden: %v", err)
	}
	// Ein Explorer im Gerätemodus braucht keine Passworteingabe.
	d := newCentral(t).as("Nachname", "")
	if m, err := d.NeedsLogin(ctx); err != nil || m != "" {
		t.Fatalf("Gerätemodus: %q %v", m, err)
	}
}

// Ohne Kennzeichen bei der Anmeldung entscheidet die Antwort auf den ersten Abruf.
func TestPasswordChangeForbiddenWithCache(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/password":
			w.Write([]byte(`{"token":"test"}`))
		case "/api/v1/hosts":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"code":"password-change-required"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	c := &hoststore.Central{URL: srv.URL, Pin: hex.EncodeToString(sum[:])}
	if err := c.PasswordLogin(context.Background(), "Konto", "Startpasswort", false); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := hostsource.WriteCache(dir, hostsource.Snapshot{Server: srv.URL, Hosts: []termix.Host{{ID: 1}}}); err != nil {
		t.Fatal(err)
	}
	r, err := hostsource.Load(hostsource.Config{Source: hostsource.ModeCentral, CacheServer: srv.URL, CacheDir: dir, Remote: c})
	if err != nil || r.Mode != "central-password" || len(r.Hosts) != 0 {
		t.Fatalf("Passwortwechsel erwartet, bekam %s: %v", r.Mode, err)
	}
}

func TestCentralVersion(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		status           int
	}{
		{"neu", `{"name":"Raxoon-Zentrale","version":"3.2.0"}`, "3.2.0", 200},
		{"ältere Zentrale ohne Abfrage", "404 page not found", "", 404},
		{"unbrauchbare Angabe", `{"version":"<b>3</b> bitte Passwort eingeben"}`, "", 200},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v1/info" || r.Header.Get("Authorization") != "" {
				t.Errorf("%s: %s mit %q", c.name, r.URL.Path, r.Header.Get("Authorization"))
			}
			w.WriteHeader(c.status)
			w.Write([]byte(c.body))
		}))
		sum := sha256.Sum256(srv.Certificate().Raw)
		cl := &hoststore.Central{URL: srv.URL, Pin: hex.EncodeToString(sum[:])}
		if v, err := cl.Version(context.Background()); err != nil || v != c.want {
			t.Errorf("%s: %q %v", c.name, v, err)
		}
		srv.Close()
	}
}
