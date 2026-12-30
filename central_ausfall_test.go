package main

// Ausfall der Zentrale: die letzte Liste erscheint schnell, der Grund stimmt, und
// nach abgelehntem Zugriff oder Benutzerwechsel erscheint keine alte Liste (Todo #2491).

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// liveCentral is a trusted, loaded Zentrale in device mode whose answers can be faked.
// fail: 0 = normal, -1 = never answer, else this status for everything below hosts
// (auth/methods too for 5xx).
func liveCentral(t *testing.T) (*App, *httptest.Server, *atomic.Int32) {
	t.Helper()
	a, srv := centralApp(t, "Nachname")
	fail := &atomic.Int32{}
	real := srv.Config.Handler
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch f := int(fail.Load()); {
		case f == -1:
			select {
			case <-r.Context().Done():
			case <-time.After(20 * time.Second):
			}
		case f >= 500 || f != 0 && strings.HasSuffix(r.URL.Path, "/hosts"):
			w.WriteHeader(f)
		default:
			real.ServeHTTP(w, r)
		}
	})
	fp, _ := a.CentralProbe(srv.URL)
	if err := a.TrustCentral(srv.URL, fp); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCentral, 4)
	return a, srv, fail
}

func loadMode(t *testing.T, a *App, mode string, hosts int) HostsResult {
	t.Helper()
	start := time.Now()
	r, err := a.LoadHosts()
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Laden dauerte %v", d)
	}
	if err != nil || r.Mode != mode || len(r.Hosts) != hosts {
		t.Fatalf("erwarte %s mit %d Hosts, bekam %q mit %d: %v (%s)", mode, hosts, r.Mode, len(r.Hosts), err, r.Notice)
	}
	return r
}

// serveAgain starts a server on the address of a closed one.
func serveAgain(t *testing.T, addr string, h http.Handler, cert *tls.Certificate) {
	t.Helper()
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(h)
	s.Listener.Close()
	s.Listener = l
	if cert != nil {
		s.TLS = &tls.Config{Certificates: []tls.Certificate{*cert}}
	}
	s.StartTLS()
	t.Cleanup(s.Close)
}

func TestAusfallStumm(t *testing.T) {
	a, _, fail := liveCentral(t)
	// TLS steht, aber es kommt keine Antwort – mit laufender Sitzung und nach einem Neustart.
	fail.Store(-1)
	for _, app := range []*App{a, NewApp(a.store)} {
		r := loadMode(t, app, hostsource.ModeCache, 4)
		if r.Cause != hostsource.CauseUnreachable || r.SavedAt == "" || !strings.Contains(r.Notice, "keine Antwort") {
			t.Fatalf("Grund: %+v", r)
		}
	}
	fail.Store(0)
	loadMode(t, a, hostsource.ModeCentral, 4)
}

func TestAusfallNimmtVerbindungAnUndSchweigt(t *testing.T) {
	a, srv, _ := liveCentral(t)
	addr := srv.Listener.Addr().String()
	srv.Close()
	l, err := net.Listen("tcp", addr) // accepts (backlog), never even starts TLS
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, app := range []*App{a, NewApp(a.store)} {
		if r := loadMode(t, app, hostsource.ModeCache, 4); r.Cause != hostsource.CauseUnreachable {
			t.Fatalf("Grund: %+v", r)
		}
	}
}

func TestAusfallAdresseNichtErreichbar(t *testing.T) {
	a, _, _ := liveCentral(t)
	const dead = "https://192.0.2.1:8443" // TEST-NET-1, never routed
	s, _ := a.store.Settings()
	s.CentralURL = dead
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := hostsource.WriteCache(a.store.Dir, hostsource.Snapshot{Server: dead, Hosts: []termix.Host{{ID: 1, Name: "alt"}}}); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCache, 1)
	// Noch nicht bestätigtes Zertifikat (ohne Fingerabdruck): ebenfalls nur ein Versuch.
	s.CentralPin = ""
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCache, 1)
}

func TestAusfallServerfehler(t *testing.T) {
	a, _, fail := liveCentral(t)
	fail.Store(503)
	r := loadMode(t, a, hostsource.ModeCache, 4)
	if r.Cause != hostsource.CauseServer || !strings.Contains(r.Notice, "503") {
		t.Fatalf("Grund: %+v", r)
	}
}

func TestZugriffAbgelehntOhneKopie(t *testing.T) {
	for _, status := range []int32{403, 401} {
		a, srv, fail := liveCentral(t)
		fail.Store(status)
		r := loadMode(t, a, "central-denied", 0)
		if r.Notice == "" {
			t.Fatal("Meldung der Zentrale fehlt")
		}
		if len(a.exportSnapshot(nil).Hosts) != 0 {
			t.Fatal("abgelehnte Liste noch im Speicher")
		}
		if _, err := a.backend(); err == nil {
			t.Fatal("Schreiben nach Ablehnung")
		}
		// Auch beim nächsten Ausfall taucht die alte Liste nicht wieder auf.
		srv.Close()
		if r, err := NewApp(a.store).LoadHosts(); err == nil {
			t.Fatalf("%d: Kopie noch da: %+v", status, r)
		}
	}
}

func otherCert(t *testing.T) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestZertifikatGewechselt(t *testing.T) {
	a, srv, _ := liveCentral(t)
	addr := srv.Listener.Addr().String()
	srv.Close()
	var requests atomic.Int32
	serveAgain(t, addr, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }), otherCert(t))
	for _, app := range []*App{a, NewApp(a.store)} {
		r := loadMode(t, app, hostsource.ModeCache, 4)
		if r.Cause != hostsource.CauseCertificate || !strings.Contains(r.Notice, "Zertifikat") || strings.Contains(r.Notice, "nicht erreichbar") {
			t.Fatalf("Grund: %+v", r)
		}
	}
	if requests.Load() != 0 {
		t.Fatal("an das fremde Zertifikat wurde etwas geschickt")
	}
}

func TestAusfallPasswortmodus(t *testing.T) {
	a, srv := centralAppMode(t, "Nachname", false, true)
	handler := srv.Config.Handler
	r, err := a.LoadHosts()
	if err != nil {
		t.Fatal(err)
	}
	if err = a.TrustCentral(srv.URL, r.Fingerprint); err != nil {
		t.Fatal(err)
	}
	// Eine Kopie eines anderen Kontos verschwindet, sobald sich jemand anderes anmeldet.
	if err = hostsource.WriteCache(a.store.Dir, hostsource.Snapshot{Server: srv.URL, Account: "vorgaenger", Hosts: []termix.Host{{ID: 9, Name: "fremd"}}}); err != nil {
		t.Fatal(err)
	}
	if err = a.CentralLogin("Nachname", "Startpasswort1", false); err != nil {
		t.Fatal(err)
	}
	if c, err := hostsource.ReadCache(a.store.Dir); err == nil {
		t.Fatalf("Kopie des Vorgängers noch da: %+v", c)
	}
	if err = a.CentralChangePassword("Startpasswort1", "MeinPasswort2"); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCentral, 4)
	if c, _ := hostsource.ReadCache(a.store.Dir); c.Account != "Nachname" {
		t.Fatalf("Konto der Kopie: %q", c.Account)
	}
	// Dasselbe Konto erneut: die Kopie bleibt.
	a.CentralLogout()
	if err = a.CentralLogin("nachname", "MeinPasswort2", false); err != nil {
		t.Fatal(err)
	}
	if _, err := hostsource.ReadCache(a.store.Dir); err != nil {
		t.Fatal("eigene Kopie gelöscht")
	}

	// Programmstart ohne laufende Zentrale: Liste mit Stand, Tier-Konto und Sperren wie gehabt.
	addr := srv.Listener.Addr().String()
	srv.Close()
	b := NewApp(a.store)
	r = loadMode(t, b, hostsource.ModeCache, 4)
	if r.SavedAt == "" {
		t.Fatal("Stand fehlt")
	}
	for _, h := range r.Hosts {
		switch h.Name {
		case "B":
			if lg := b.login(h); lg.User != "T2-Nachname" {
				t.Errorf("Tier-Konto offline: %+v", lg)
			}
		case "D":
			if b.connectBlocked(h.ID) == "" {
				t.Error("D offline nicht gesperrt")
			}
		}
	}
	if _, err := b.backend(); err == nil {
		t.Fatal("offline darf nicht schreiben")
	}
	// Zentrale wieder da: Anmeldung.
	serveAgain(t, addr, handler, nil)
	loadMode(t, b, "central-login", 0)
}

func TestSitzungAbgelaufenZeigtAnmeldung(t *testing.T) {
	a, srv := centralAppMode(t, "Nachname", false, true)
	handler := srv.Config.Handler
	r, _ := a.LoadHosts()
	if err := a.TrustCentral(srv.URL, r.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := a.CentralLogin("Nachname", "Startpasswort1", false); err != nil {
		t.Fatal(err)
	}
	if err := a.CentralChangePassword("Startpasswort1", "MeinPasswort2"); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCentral, 4)
	// Die Zentrale kennt die Sitzung nicht mehr (z. B. neu gestartet): 401 -> Anmeldung.
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/hosts") {
			w.WriteHeader(401)
			return
		}
		handler.ServeHTTP(w, r)
	})
	loadMode(t, a, "central-login", 0)
}

// passwordCentral is a trusted Zentrale in password mode with the list loaded; admin calls
// its API as the operator.
func passwordCentral(t *testing.T) (a *App, srv *httptest.Server, admin func(method, path, body string) string) {
	t.Helper()
	a, srv = centralAppMode(t, "Nachname", false, true)
	r, err := a.LoadHosts()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.TrustCentral(srv.URL, r.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := a.CentralLogin("Nachname", "Startpasswort1", false); err != nil {
		t.Fatal(err)
	}
	if err := a.CentralChangePassword("Startpasswort1", "MeinPasswort2"); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCentral, 4)
	if _, err := hostsource.ReadCache(a.store.Dir); err != nil {
		t.Fatal("keine Kopie angelegt")
	}
	return a, srv, func(method, path, body string) string {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+"/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer betreiber-test-token-1234")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode > 299 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, b)
		}
		return string(b)
	}
}

func userPath(t *testing.T, admin func(method, path, body string) string) string {
	t.Helper()
	var us []struct {
		ID      int
		Account string
	}
	if err := json.Unmarshal([]byte(admin("GET", "users", "")), &us); err != nil {
		t.Fatal(err)
	}
	for _, u := range us {
		if u.Account == "Nachname" {
			return "users/" + strconv.Itoa(u.ID)
		}
	}
	t.Fatal("Konto fehlt")
	return ""
}

// noListOffline: neither this App's memory nor a restart without the Zentrale shows a list.
func noListOffline(t *testing.T, a *App, srv *httptest.Server) {
	t.Helper()
	if len(a.exportSnapshot(nil).Hosts) != 0 {
		t.Error("Liste noch im Speicher")
	}
	if _, err := a.backend(); err == nil {
		t.Error("Schreiben noch möglich")
	}
	srv.Close()
	if r, err := NewApp(a.store).LoadHosts(); err == nil {
		t.Fatalf("Kopie noch da: %+v", r)
	}
}

func TestKontoGeloeschtOhneKopie(t *testing.T) {
	a, srv, admin := passwordCentral(t)
	admin("DELETE", userPath(t, admin), "")
	loadMode(t, a, "central-login", 0)
	noListOffline(t, a, srv)
}

// Es genügt, dass irgendein Aufruf die beendete Anmeldung bemerkt.
func TestKontoGeloeschtBeiAnderemAufrufBemerkt(t *testing.T) {
	a, srv, admin := passwordCentral(t)
	admin("DELETE", userPath(t, admin), "")
	if _, err := a.CentralAdmin("GET", "me", ""); err == nil {
		t.Fatal("beendete Anmeldung gilt noch")
	}
	srv.Close()
	if r, err := NewApp(a.store).LoadHosts(); err == nil {
		t.Fatalf("Kopie noch da: %+v", r)
	}
}

func TestNeuesStartpasswortOhneKopie(t *testing.T) {
	a, srv, admin := passwordCentral(t)
	a.CentralLogout() // die alte Sitzung wird nie abgewiesen: Nur die Sperre selbst löscht die Kopie
	admin("PUT", userPath(t, admin)+"/password", `{"password":"Startpasswort3"}`)
	if err := a.CentralLogin("Nachname", "Startpasswort3", false); err != nil {
		t.Fatal(err)
	}
	if _, err := hostsource.ReadCache(a.store.Dir); err != nil {
		t.Fatal("Kopie schon vor der Sperrseite weg, Test prüft nichts")
	}
	loadMode(t, a, hostsource.ModePassword, 0)
	noListOffline(t, a, srv)
}

// Abmelden und ein Start ohne Sitzung führen zur Anmeldung, löschen die Kopie aber nicht.
func TestAnmeldeseiteAlleinBehaeltKopie(t *testing.T) {
	a, srv, _ := passwordCentral(t)
	a.CentralLogout()
	loadMode(t, a, "central-login", 0)
	if len(a.exportSnapshot(nil).Hosts) != 0 {
		t.Error("Liste noch im Speicher")
	}
	loadMode(t, NewApp(a.store), "central-login", 0)
	srv.Close()
	loadMode(t, NewApp(a.store), hostsource.ModeCache, 4)
}
