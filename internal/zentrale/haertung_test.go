package zentrale

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// M1: Nie mehr als maxArgonJobs Berechnungen gleichzeitig; Überzählige warten und geben dann „ausgelastet“.
func TestArgonBegrenzt(t *testing.T) {
	var cur, peak int32
	var wg sync.WaitGroup
	hold := make(chan struct{})
	var busy int32
	for i := 0; i < maxArgonJobs+6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			if !acquireArgon(ctx) {
				atomic.AddInt32(&busy, 1)
				return
			}
			n := atomic.AddInt32(&cur, 1)
			for {
				p := atomic.LoadInt32(&peak)
				if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
					break
				}
			}
			<-hold
			atomic.AddInt32(&cur, -1)
			releaseArgon()
		}()
	}
	time.Sleep(600 * time.Millisecond)
	if p := atomic.LoadInt32(&peak); p != maxArgonJobs {
		t.Fatalf("gleichzeitig %d statt %d", p, maxArgonJobs)
	}
	if b := atomic.LoadInt32(&busy); b != 6 {
		t.Fatalf("abgewiesen: %d", b)
	}
	close(hold)
	wg.Wait()
	if len(argonSem) != 0 {
		t.Fatal("Plätze nicht freigegeben")
	}
}

// M1: Fehlversuche je Absender-Adresse sperren die Adresse, auch wenn jedes Konto anders heißt.
func TestSperreJeAdresse(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, _ := pwEnv(t, cfg)
	e.seed()
	for i := 0; i < maxIPFailures; i++ {
		if code, _ := e.pwLogin("erfunden"+itoa(i), "falsches-passwort"); code != 401 {
			t.Fatalf("Versuch %d: %d", i, code)
		}
	}
	if code, _ := e.pwLogin("nochmal-neu", "falsches-passwort"); code != 429 {
		t.Fatalf("Adresse nicht gesperrt: %d", code)
	}
}

// M2: Nur der vollständige DN verknüpft; ein gleichnamiger Kurzname gibt keine Rechte.
func TestADGruppeNurPerDN(t *testing.T) {
	groups := []string{normDN("CN=Raxoon-Verwalter,OU=Gruppen,DC=firma,DC=test")}
	if !adMatch("cn=raxoon-verwalter, ou=Gruppen , dc=firma,dc=test", groups) {
		t.Fatal("DN passt nicht")
	}
	if adMatch("Raxoon-Verwalter", groups) {
		t.Fatal("Kurzname darf nicht passen")
	}
	if adMatch("CN=Raxoon-Verwalter,OU=Fremd,DC=firma,DC=test", groups) {
		t.Fatal("gleichnamige Gruppe an anderer Stelle passt")
	}
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, _ := pwEnv(t, cfg)
	e.must(adminToken, "POST", "groups", `{"name":"X","adGroup":"Raxoon-Verwalter"}`, 400)
	e.must(adminToken, "POST", "groups", `{"name":"Y","adGroup":"CN=Raxoon-Verwalter,OU=Gruppen,DC=firma,DC=test"}`, 201)
}

// N2: Löschen/Umbenennen beendet Sitzungen; eine alte Sitzung gilt nie für einen neuen Eintrag gleichen Namens.
func TestSitzungAnBenutzerGebunden(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	e.seed()
	a := adminToken
	e.must(a, "PUT", "users/1/password", `{"password":"passwort-eins-1"}`, 204)
	eigenePasswoerter(t, s.db)
	code, tok := e.pwLogin("Nachname", "passwort-eins-1")
	if code != 200 {
		t.Fatalf("Anmeldung: %d", code)
	}
	e.must(tok, "GET", "hosts", "", 200)
	// Sitzung bleibt in der Tabelle, Benutzer wird hinter dem Rücken ersetzt (z. B. direkt in der Datenbank).
	s.db.Exec(`DELETE FROM users WHERE id=1`)
	s.db.Exec(`INSERT INTO users(account,source) VALUES ('Nachname','local')`)
	if code, _ := e.do(tok, "GET", "hosts", ""); code != 401 {
		t.Fatalf("alte Sitzung gilt für neuen Benutzer: %d", code)
	}
	// Über die Schnittstelle: Löschen beendet die Sitzung sofort.
	e.must(a, "PUT", "users/3/password", `{"password":"passwort-drei-3"}`, 204)
	eigenePasswoerter(t, s.db)
	_, t3 := e.pwLogin("Kollege", "passwort-drei-3")
	e.must(t3, "GET", "hosts", "", 200)
	e.must(a, "PUT", "users/3", `{"account":"Kollege2"}`, 200)
	if code, _ := e.do(t3, "GET", "hosts", ""); code != 401 {
		t.Fatalf("Sitzung nach Umbenennen: %d", code)
	}
}
