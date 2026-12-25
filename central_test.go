package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/zentrale"
)

// centralApp is an Explorer set to a real Zentrale (HTTPS, SQLite) with the Abnahmebeispiel.
func centralApp(t *testing.T, windowsUser string) (*App, *httptest.Server) {
	t.Helper()
	return centralAppRole(t, windowsUser, false)
}
func centralAppRole(t *testing.T, windowsUser string, admin bool) (*App, *httptest.Server) {
	return centralAppMode(t, windowsUser, admin, false)
}

func centralAppMode(t *testing.T, windowsUser string, admin, passwordMode bool) (*App, *httptest.Server) {
	t.Helper()
	db, err := zentrale.Open(t.TempDir() + "/z.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg := zentrale.DefaultConfig()
	cfg.DataDir = t.TempDir()
	cfg.TrustTest, cfg.AdminToken = true, "betreiber-test-token-1234"
	if passwordMode {
		cfg.Auth = zentrale.AuthPassword
		cfg.TrustTest = false
	}
	srv := httptest.NewTLSServer(zentrale.New(db, cfg))
	t.Cleanup(srv.Close)
	post := func(path, body string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+cfg.AdminToken)
		resp, err := srv.Client().Do(req)
		if err != nil || resp.StatusCode > 299 {
			t.Fatalf("POST %s: %v %v", path, err, resp)
		}
		defer resp.Body.Close()
		var v struct{ ID int }
		_ = jsonDecode(resp, &v)
		return v.ID
	}
	post("folders", `{"path":"Firma"}`)
	for _, h := range [][2]string{{"A", "tier3"}, {"B", "tier2"}, {"C", "tier1"}, {"D", "tier0"}} {
		post("hosts", `{"name":"`+h[0]+`","ip":"192.0.2.1","folder":"Firma","tags":["`+h[1]+`"]}`)
	}
	g := post("groups", `{"name":"Admins"}`)
	vw := post("groups", `{"name":"Verwalter","admin":`+strconv.FormatBool(admin)+`}`)
	post("grants", `{"groupId":`+strconv.Itoa(g)+`,"folder":"Firma","perm":"connect"}`)
	post("grants", `{"groupId":`+strconv.Itoa(vw)+`,"folder":"Firma","perm":"manage"}`)
	u := post("users", `{"account":"Nachname"}`)
	post("groups/"+strconv.Itoa(g)+"/members", `{"userId":`+strconv.Itoa(u)+`}`)
	post("groups/"+strconv.Itoa(vw)+"/members", `{"userId":`+strconv.Itoa(u)+`}`)

	if passwordMode {
		if _, err := db.Exec("UPDATE users SET pwhash=?, must_change=1 WHERE id=?", zentrale.HashPassword("Startpasswort1"), u); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("USERDOMAIN", "FIRMA")
	t.Setenv("USERNAME", windowsUser)
	st := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	if err := st.SaveSettings(store.Settings{HostSource: "central", CentralURL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	return NewApp(st), srv
}

func TestCentralModeEndToEnd(t *testing.T) {
	a, srv := centralApp(t, "Nachname")

	// 1. Not confirmed yet: only the fingerprint is shown, nothing is loaded.
	r, err := a.LoadHosts()
	if err != nil || r.Mode != "central-trust" || r.Fingerprint == "" || len(r.Hosts) != 0 {
		t.Fatalf("vor Bestätigung: %+v %v", r, err)
	}
	fp, err := a.CentralProbe(srv.URL)
	if err != nil || fp != r.Fingerprint {
		t.Fatalf("Probe: %q %v", fp, err)
	}
	if err := a.TrustCentral(srv.URL, strings.Repeat("ab", 32)); err == nil {
		t.Fatal("falscher Fingerabdruck darf nicht bestätigt werden")
	}
	if err := a.TrustCentral(srv.URL, fp); err != nil {
		t.Fatal(err)
	}
	// the page cannot set the pin itself
	s, _ := a.GetSettings()
	s.CentralPin = "00"
	a.SaveSettings(s)
	if s2, _ := a.GetSettings(); s2.CentralPin == "00" || s2.CentralPin == "" {
		t.Fatalf("Pin darf nur TrustCentral setzen: %q", s2.CentralPin)
	}

	// 2. Live: Nachname sees all four (C and D only as manager), can connect A and B.
	r, err = a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeCentral || len(r.Hosts) != 4 || len(r.Access) != 4 {
		t.Fatalf("live: %+v %v", r, err)
	}
	byName := map[string]int{}
	for _, h := range r.Hosts {
		byName[h.Name] = h.ID
	}
	if acc := r.Access[byName["D"]]; acc.Connect || !acc.Manage || acc.Reason == "" {
		t.Errorf("D soll ausgegraut sein: %+v", acc)
	}
	if why := a.connectBlocked(byName["D"]); why == "" {
		t.Error("D darf nicht startbar sein")
	}
	if why := a.connectBlocked(byName["B"]); why != "" {
		t.Errorf("B soll startbar sein: %s", why)
	}
	// 3. The tier account replaces the host's own user.
	hostB, _ := a.cached(byName["B"])
	if lg := a.login(hostB); lg.User != "T2-Nachname" {
		t.Errorf("Verbindungsbenutzer für Tier 2: %+v", lg)
	}
	// A user entered at the host wins over the account of the Zentrale.
	named := hostB
	named.Username = "Supertux"
	if lg := a.login(named); lg.User != "Supertux" {
		t.Errorf("Benutzer des Hosts: %+v", lg)
	}
	hostA, _ := a.cached(byName["A"])
	if lg := a.login(hostA); lg.User != "Nachname" {
		t.Errorf("Verbindungsbenutzer für Tier 3: %+v", lg)
	}
	if tgt, res, ok := a.sshTarget(attempt{}, mustHost(t, a, byName["D"]), "", "", ""); ok || res.Message == "" || tgt.Address != "" {
		t.Errorf("SSH zu D muss abgelehnt werden: %+v", res)
	}
	// Termix-only functions are not offered.
	if _, err := a.extras(); err == nil {
		t.Error("Termix-Funktionen gibt es mit der Zentrale nicht")
	}
	// Writing works through the common layer (manager).
	b, err := a.backend()
	if err != nil {
		t.Fatal(err)
	}
	if acc := b.Access(hostA); !acc.Manage {
		t.Errorf("Access: %+v", acc)
	}

	// 4. Zentrale down: last list from the offline copy, greyed out as before, no writing.
	srv.Close()
	r, err = a.LoadHosts()
	if lg := a.login(hostB); lg.User != "T2-Nachname" || a.connectBlocked(byName["D"]) == "" {
		t.Errorf("offline: Tier-Konto/Sperre: %+v", lg)
	}
	if err != nil || r.Mode != hostsource.ModeCache || len(r.Hosts) != 4 || r.Access[byName["D"]].Connect {
		t.Fatalf("offline: %+v %v", r, err)
	}
	if _, err := a.backend(); !errors.Is(err, errNoCentral) {
		t.Fatalf("offline darf nicht schreiben: %v", err)
	}
}

func TestCentralOtherWindowsUserSeesNothing(t *testing.T) {
	a, srv := centralApp(t, "Fremder")
	fp, _ := a.CentralProbe(srv.URL)
	if err := a.TrustCentral(srv.URL, fp); err != nil {
		t.Fatal(err)
	}
	if r, err := a.LoadHosts(); err == nil && (r.Mode != "central-denied" || len(r.Hosts) != 0) {
		t.Fatalf("unbekanntes Konto darf nichts laden: %+v", r)
	}
}

func mustHost(t *testing.T, a *App, id int) (h termixHost) {
	t.Helper()
	h, err := a.cached(id)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type termixHost = termix.Host

func jsonDecode(resp *http.Response, v any) error { return json.NewDecoder(resp.Body).Decode(v) }

// The administration pass-through only reaches the administration part of the Zentrale's API.
func TestCheckAdminCall(t *testing.T) {
	for _, ok := range [][2]string{{"GET", "me"}, {"GET", "audit?wer=Anna&limit=2"}, {"GET", "users"}, {"PUT", "users/3"}, {"PUT", "users/3/password"},
		{"DELETE", "groups/2/members/5"}, {"POST", "groups/2/members"}, {"POST", "devices/4/approve"},
		{"GET", "admin/targets"}, {"GET", "admin/settings"}, {"GET", "export/key"}, {"DELETE", "grants/9"}, {"DELETE", "users/3/sessions"}} {
		if err := checkAdminCall(ok[0], ok[1]); err != nil {
			t.Errorf("%v abgelehnt", ok)
		}
	}
	for _, bad := range [][2]string{{"GET", "hosts"}, {"PUT", "hosts/1"}, {"POST", "auth/password"}, {"GET", "users/../hosts"},
		{"POST", "audit?q=test"}, {"GET", "audit/export"}, {"GET", "users?x=1"}, {"GET", "export?tier=0"}, {"PATCH", "users/1"}, {"GET", "https://evil/users"}, {"GET", "/users"},
		{"GET", "users/1/password/2/3"}, {"POST", "me/password"}} {
		if err := checkAdminCall(bad[0], bad[1]); err == nil {
			t.Errorf("%v angenommen", bad)
		}
	}
}

func TestCentralChangePassword(t *testing.T) {
	a, srv := centralApp(t, "nachname")
	fp, _ := a.CentralProbe(srv.URL)
	if err := a.TrustCentral(srv.URL, fp); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil { // Geräteanmeldung am Testbetrieb
		t.Fatal(err)
	}
	for _, c := range []struct{ old, new, want string }{
		{"", "langes-passwort-1", "bisherige"},
		{"alt-passwort-1", "kurz", "mindestens 10"},
		{"gleiches-passwort", "gleiches-passwort", "unterscheiden"},
	} {
		if err := a.CentralChangePassword(c.old, c.new); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q/%q: %v, erwartet %q", c.old, c.new, err, c.want)
		}
	}
	// Mit Geräteanmeldung (Testbetrieb) lehnt die Zentrale ab – die Meldung kommt beim Benutzer an.
	if err := a.CentralChangePassword("alt-passwort-1", "neues-passwort-1"); err == nil || !strings.Contains(err.Error(), "Passwortmodus") {
		t.Errorf("Zentrale-Ablehnung nicht durchgereicht: %v", err)
	}
}

func TestCentralBackupRestore(t *testing.T) {
	for _, admin := range []bool{false, true} {
		a, srv := centralAppRole(t, "nachname", admin)
		fp, _ := a.CentralProbe(srv.URL)
		if err := a.TrustCentral(srv.URL, fp); err != nil {
			t.Fatal(err)
		}
		if _, err := a.LoadHosts(); err != nil {
			t.Fatal(err)
		}
		path := t.TempDir() + "/stand.sqlite"
		if err := os.WriteFile(path, []byte("alt"), 0600); err != nil {
			t.Fatal(err)
		}
		c, err := a.centralAdminClient()
		if err != nil {
			t.Fatal(err)
		}
		if err = a.restoreBackup(c, path); err == nil {
			t.Fatal("ungültige Datei akzeptiert")
		}
		err = a.saveBackup(path)
		if !admin {
			b, _ := os.ReadFile(path)
			if err == nil || string(b) != "alt" {
				t.Fatal("Sicherung ohne Berechtigung")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.CentralAdmin("POST", "groups", `{"name":"NachSicherung"}`); err != nil {
			t.Fatal(err)
		}
		if err = a.restoreBackup(c, path); err != nil {
			t.Fatal(err)
		}
		groups, err := a.CentralAdmin("GET", "groups", "")
		if err != nil || strings.Contains(groups, "NachSicherung") || !strings.Contains(groups, "Verwalter") {
			t.Fatalf("%v %s", err, groups)
		}
	}
}

func TestRichtlinieAusMeLesen(t *testing.T) {
	p, ok := parsePolicy([]byte(`{"account":"x","policy":{"appLockRequired":true,"appLockMaxIdleMinutes":10}}`))
	if !ok || !p.AppLockRequired || p.AppLockMaxIdleMinutes != 10 {
		t.Fatalf("%+v %v", p, ok)
	}
	// Ältere Zentrale ohne Richtlinie: nichts ändern.
	if _, ok := parsePolicy([]byte(`{"account":"x"}`)); ok {
		t.Fatal("Richtlinie erfunden")
	}
	if _, ok := parsePolicy([]byte(`kaputt`)); ok {
		t.Fatal("Müll angenommen")
	}
	if p, _ := parsePolicy([]byte(`{"policy":{"appLockRequired":true,"appLockMaxIdleMinutes":-5}}`)); p.AppLockMaxIdleMinutes != 0 {
		t.Fatalf("negative Zeit: %+v", p)
	}
}

func TestStartpasswort(t *testing.T) {
	a, srv := centralAppMode(t, "Nachname", false, true)
	r, err := a.LoadHosts()
	if err != nil {
		t.Fatal(err)
	}
	if err = a.TrustCentral(srv.URL, r.Fingerprint); err != nil {
		t.Fatal(err)
	}
	check := func(mode string, n int) {
		t.Helper()
		r, err := a.LoadHosts()
		if err != nil || r.Mode != mode || len(r.Hosts) != n {
			t.Fatalf("erwarte %s mit %d Hosts, bekam %s mit %d: %v", mode, n, r.Mode, len(r.Hosts), err)
		}
	}
	check("central-login", 0)
	if err = a.CentralLogin("Nachname", "Startpasswort1", false); err != nil {
		t.Fatal(err)
	}
	check("central-password", 0)
	if err = hostsource.WriteCache(a.store.Dir, hostsource.Snapshot{Server: srv.URL, Hosts: []termix.Host{{ID: 99, Name: "Offline"}}}); err != nil {
		t.Fatal(err)
	}
	check("central-password", 0)
	if err = a.CentralChangePassword("Startpasswort1", "MeinPasswort2"); err != nil {
		t.Fatal(err)
	}
	check("central", 4)
}
