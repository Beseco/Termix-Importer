package main

// „Angemeldet bleiben“ (Todo #2509): Nach einem Neustart genügt das Entsperren, solange die Zentrale
// die Anmeldung nicht beendet hat. NewApp auf demselben Speicher ist der Neustart.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
)

func setLock(t *testing.T, a *App, on bool) {
	t.Helper()
	s, _ := a.store.Settings()
	s.AppLock = on
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
}

func rememberedSecret(a *App) string {
	m := a.store.Secrets.(*secrets.Memory)
	for k, v := range m.Data {
		if strings.HasPrefix(k, "central/session/") {
			return v
		}
	}
	return ""
}

// rememberedCentral is signed in with „Angemeldet bleiben“ and the app lock on.
func rememberedCentral(t *testing.T) (*App, *httptest.Server, func(method, path, body string) string) {
	t.Helper()
	a, srv, admin := passwordCentral(t)
	setLock(t, a, true)
	a.CentralLogout()
	if r := loadMode(t, a, "central-login", 0); r.RememberDays != 7 {
		t.Fatalf("Häkchen fehlt: %+v", r)
	}
	if err := a.CentralLogin("Nachname", "MeinPasswort2", true); err != nil {
		t.Fatal(err)
	}
	loadMode(t, a, hostsource.ModeCentral, 4)
	if rememberedSecret(a) == "" {
		t.Fatal("nichts gemerkt")
	}
	return a, srv, admin
}

func TestAngemeldetBleibenNachNeustart(t *testing.T) {
	a, _, _ := rememberedCentral(t)
	b := NewApp(a.store)
	// Vor dem Entsperren wird nichts geladen und nichts gelesen.
	b.lock = &applock.Lock{Verifier: &fakeVerifier{}, OnChange: func(applock.State) {}}
	b.lock.Engage(applock.ReasonStart)
	if _, err := b.LoadHosts(); err != errLocked {
		t.Fatalf("gesperrt: %v", err)
	}
	if _, ok := (&centralRemember{b, strings.TrimRight(mustURL(t, b), "/")}).Load(); ok {
		t.Fatal("gesperrt gelesen")
	}
	if err := b.lock.Unlock(""); err != nil {
		t.Fatal(err)
	}
	loadMode(t, b, hostsource.ModeCentral, 4)
	// Weder Passwort noch Token liegen in Dateien; das Passwort liegt nirgends.
	sec := rememberedSecret(a)
	if strings.Contains(sec, "MeinPasswort2") {
		t.Fatal("Passwort gespeichert")
	}
	token := strings.Split(strings.SplitN(sec, `"token":"`, 2)[1], `"`)[0]
	filepath.Walk(a.store.Dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), token) || strings.Contains(string(data), "MeinPasswort2") {
				t.Errorf("Geheimnis in %s", p)
			}
		}
		return nil
	})
}

func mustURL(t *testing.T, a *App) string {
	t.Helper()
	s, err := a.store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	return s.CentralURL
}

func TestAngemeldetBleibenOhneSperre(t *testing.T) {
	a, _, _ := passwordCentral(t)
	a.CentralLogout()
	if r := loadMode(t, a, "central-login", 0); r.RememberDays != 0 {
		t.Fatal("Häkchen ohne App-Sperre")
	}
	// Auch eine manipulierte Oberfläche kann es ohne Sperre nicht einschalten.
	if err := a.CentralLogin("Nachname", "MeinPasswort2", true); err != nil {
		t.Fatal(err)
	}
	if rememberedSecret(a) != "" {
		t.Fatal("ohne App-Sperre gemerkt")
	}
	// Von der Zentrale vorgeschriebene Sperre zählt genauso.
	a.CentralLogout()
	if err := a.store.SavePolicy(store.Policy{AppLockRequired: true}); err != nil {
		t.Fatal(err)
	}
	if r := loadMode(t, a, "central-login", 0); r.RememberDays != 7 {
		t.Fatal("Häkchen fehlt trotz vorgeschriebener Sperre")
	}
}

func TestAngemeldetBleibenBeendet(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, a *App, admin func(method, path, body string) string){
		"neues Passwort": func(t *testing.T, _ *App, admin func(string, string, string) string) {
			admin("PUT", userPath(t, admin)+"/password", `{"password":"Startpasswort3"}`)
		},
		"Anmeldungen beendet": func(t *testing.T, _ *App, admin func(string, string, string) string) {
			admin("DELETE", userPath(t, admin)+"/sessions", "")
		},
		"Vorgabe verbietet": func(_ *testing.T, _ *App, admin func(string, string, string) string) {
			admin("PUT", "admin/policy", `{"rememberDays":0}`)
		},
		"abgemeldet": func(_ *testing.T, a *App, _ func(string, string, string) string) { a.CentralLogout() },
		"Sperre abgeschaltet": func(t *testing.T, a *App, _ func(string, string, string) string) {
			setLock(t, a, false)
			if rememberedSecret(a) != "" {
				t.Error("nicht sofort gelöscht")
			}
		},
		"Sperre in der Datei abgeschaltet": func(t *testing.T, a *App, _ func(string, string, string) string) {
			s, _ := a.store.Settings()
			s.AppLock = false
			a.store.SaveSettings(s)
		},
		"ohne Häkchen neu angemeldet": func(t *testing.T, a *App, _ func(string, string, string) string) {
			if err := a.CentralLogin("Nachname", "MeinPasswort2", false); err != nil {
				t.Fatal(err)
			}
		},
		"abgelaufen": func(_ *testing.T, a *App, _ func(string, string, string) string) {
			r := &centralRemember{a, a.central.store.URL}
			m, _ := r.Load()
			m.Expires = time.Now().Add(-time.Second)
			r.Save(m)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, _, admin := rememberedCentral(t)
			end(t, a, admin)
			loadMode(t, NewApp(a.store), "central-login", 0)
			if rememberedSecret(a) != "" {
				t.Fatal("Token nicht gelöscht")
			}
		})
	}
}

// Beendet die Zentrale die Anmeldung, während Raxoon läuft, verschwinden Token und gemerkte Liste.
func TestAngemeldetBleibenImBetriebBeendet(t *testing.T) {
	a, srv, admin := rememberedCentral(t)
	admin("DELETE", userPath(t, admin)+"/sessions", "")
	loadMode(t, a, "central-login", 0)
	if rememberedSecret(a) != "" {
		t.Fatal("Token nicht gelöscht")
	}
	noListOffline(t, a, srv)
}

// Eine andere Zentrale in den Einstellungen: Die alte Anmeldung wird hier und dort beendet.
func TestAngemeldetBleibenAndereZentrale(t *testing.T) {
	a, _, admin := rememberedCentral(t)
	s, _ := a.store.Settings()
	s.CentralURL = "https://andere.test:8443"
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if rememberedSecret(a) != "" {
		t.Fatal("Token nicht gelöscht")
	}
	for i := 0; !strings.Contains(admin("GET", "audit", ""), `"abmeldung"`); i++ {
		if i > 50 {
			t.Fatal("Zentrale weiß nichts von der Abmeldung")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Ausfall und Störung der Zentrale löschen das Token nicht; danach geht es ohne Passwort weiter.
func TestAngemeldetBleibenAusfall(t *testing.T) {
	a, srv, _ := rememberedCentral(t)
	real := srv.Config.Handler
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/resume") {
			w.WriteHeader(503)
			return
		}
		real.ServeHTTP(w, r)
	})
	b := NewApp(a.store)
	loadMode(t, b, hostsource.ModeCache, 4)
	srv.Config.Handler = real
	loadMode(t, b, hostsource.ModeCentral, 4)
}

// Neustart der Zentrale: Die Sitzung ist weg, die gemerkte Anmeldung holt ohne Rückfrage eine neue.
func TestAngemeldetBleibenZentraleNeuGestartet(t *testing.T) {
	a, srv, _ := rememberedCentral(t)
	real := srv.Config.Handler
	denied := false
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !denied && strings.HasSuffix(r.URL.Path, "/hosts") {
			denied = true
			w.WriteHeader(401)
			return
		}
		real.ServeHTTP(w, r)
	})
	loadMode(t, a, hostsource.ModeCentral, 4)
	if !denied || rememberedSecret(a) == "" {
		t.Fatal("Test prüft nichts oder Token weg")
	}
}
