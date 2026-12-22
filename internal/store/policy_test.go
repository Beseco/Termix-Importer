package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRichtlinieUeberschreibtLokaleEinstellung(t *testing.T) {
	cases := []struct {
		name   string
		in     Settings
		p      Policy
		lock   bool
		minute int
	}{
		{"ohne Richtlinie bleibt alles", Settings{AppLock: false, AutoLockMinutes: 60}, Policy{}, false, 60},
		{"Sperre wird eingeschaltet", Settings{AppLock: false, AutoLockMinutes: 5}, Policy{AppLockRequired: true}, true, 5},
		{"kürzere Zeit erlaubt", Settings{AppLock: true, AutoLockMinutes: 5}, Policy{AppLockRequired: true, AppLockMaxIdleMinutes: 15}, true, 5},
		{"längere Zeit nicht", Settings{AppLock: true, AutoLockMinutes: 60}, Policy{AppLockRequired: true, AppLockMaxIdleMinutes: 15}, true, 15},
		{"nie sperren nicht", Settings{AppLock: true, AutoLockMinutes: 0}, Policy{AppLockRequired: true, AppLockMaxIdleMinutes: 15}, true, 15},
		{"ohne Grenze bleibt Wert", Settings{AppLock: true, AutoLockMinutes: 0}, Policy{AppLockRequired: true}, true, 0},
		{"Grenze ohne Pflicht gilt nicht", Settings{AppLock: false, AutoLockMinutes: 60}, Policy{AppLockMaxIdleMinutes: 5}, false, 60},
	}
	for _, c := range cases {
		got := ApplyPolicy(c.in, c.p)
		if got.AppLock != c.lock || got.AutoLockMinutes != c.minute {
			t.Errorf("%s: %v/%d, erwartet %v/%d", c.name, got.AppLock, got.AutoLockMinutes, c.lock, c.minute)
		}
	}
}

// Die gemerkte Richtlinie gilt ohne Zentrale, nach Neustart und trotz geänderter settings.json.
func TestGemerkteRichtlinieGiltOffline(t *testing.T) {
	st, _ := newStore(t)
	if err := st.SaveSettings(Settings{AppLock: false, AutoLockMinutes: 0}); err != nil {
		t.Fatal(err)
	}
	if s, _ := st.Settings(); s.AppLock {
		t.Fatal("Sperre ohne Richtlinie an")
	}
	if err := st.SavePolicy(Policy{AppLockRequired: true, AppLockMaxIdleMinutes: 10}); err != nil {
		t.Fatal(err)
	}
	s, _ := st.Settings()
	if !s.AppLock || s.AutoLockMinutes != 10 {
		t.Fatalf("Richtlinie gilt nicht: %+v", s)
	}
	// Speichern mit abgeschalteter Sperre (z. B. manipulierte Oberfläche) ändert nichts.
	st.SaveSettings(Settings{AppLock: false, AutoLockMinutes: 120})
	if s, _ = st.Settings(); !s.AppLock || s.AutoLockMinutes != 10 {
		t.Fatalf("Speichern hebelt aus: %+v", s)
	}
	// settings.json von Hand ändern.
	os.WriteFile(filepath.Join(st.Dir, "settings.json"), []byte(`{"appLock":false,"autoLockMinutes":0}`), 0o600)
	if s, _ = st.Settings(); !s.AppLock || s.AutoLockMinutes != 10 {
		t.Fatalf("Handänderung hebelt aus: %+v", s)
	}
	// Beschädigte Richtliniendatei: streng bleiben.
	os.WriteFile(filepath.Join(st.Dir, "policy.json"), []byte(`{kaputt`), 0o600)
	if s, _ = st.Settings(); !s.AppLock {
		t.Fatal("beschädigte Richtlinie hebt Sperre auf")
	}
	// Zentrale schaltet ab: gilt nicht mehr.
	st.SavePolicy(Policy{})
	st.SaveSettings(Settings{AppLock: false})
	if s, _ = st.Settings(); s.AppLock {
		t.Fatal("Richtlinie aus, Sperre bleibt an")
	}
}
