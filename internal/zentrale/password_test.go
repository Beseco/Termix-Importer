package zentrale

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPasswordHash(t *testing.T) {
	h := HashPassword("geheimes-passwort")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") || strings.Contains(h, "geheimes-passwort") {
		t.Fatalf("Hash-Format: %s", h)
	}
	if !checkPassword(h, "geheimes-passwort") || checkPassword(h, "geheimes-passwortX") || checkPassword(h, "") {
		t.Fatal("Prüfung falsch")
	}
	if HashPassword("geheimes-passwort") == h {
		t.Fatal("Salz fehlt")
	}
	for _, bad := range []string{"", "$argon2id$", "$bcrypt$x$y$z$w", strings.Replace(h, "t=3", "t=99", 1)} {
		if checkPassword(bad, "geheimes-passwort") {
			t.Fatalf("kaputter Hash akzeptiert: %q", bad)
		}
	}
}

func pwEnv(t *testing.T, cfg Config) (*env, *server) {
	db, err := Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg.AdminToken = adminToken
	s := buildServer(db, cfg, t.Logf)
	return &env{t, s.routes()}, s
}

func (e *env) pwLogin(account, pw string) (int, string) {
	e.t.Helper()
	b, _ := json.Marshal(map[string]string{"account": account, "password": pw, "computer": "PC-1"})
	code, out := e.do("", "POST", "auth/password", string(b))
	var tok struct{ Token string }
	json.Unmarshal([]byte(out), &tok)
	if code == 200 && tok.Token == "" {
		e.t.Fatalf("kein Token: %s", out)
	}
	return code, tok.Token
}

func TestPasswordMode(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	e.seed()
	a := adminToken
	// Benutzer-IDs aus seed: Nachname=1, T0-Nachname=2, Kollege=3
	e.must(a, "PUT", "users/1/password", `{"password":"kurz"}`, 400)
	e.must(a, "PUT", "users/1/password", `{"password":"nachname-passwort"}`, 204)
	e.must(a, "PUT", "users/2/password", `{"password":"tiernull-passwort"}`, 204)
	eigenePasswoerter(t, s.db)
	users := e.must(a, "GET", "users", "", 200)
	if strings.Contains(users, "argon2") || strings.Contains(users, "passwort") || !strings.Contains(users, `"hasPassword":true`) {
		t.Fatalf("Benutzerliste verrät Hash oder Passwort: %s", users)
	}
	// Methoden für den Explorer: nur Passwort, Geräteanmeldung aus.
	if m := e.must("", "GET", "auth/methods", "", 200); !strings.Contains(m, `"methods":["passwort"]`) {
		t.Fatalf("methods: %s", m)
	}
	if code, _ := e.do("", "POST", "auth/challenge", `{"account":"FIRMA\\Nachname","computer":"x","publicKey":"AAAA"}`); code != 403 {
		t.Fatalf("Geräteanmeldung im Passwortmodus: %d", code)
	}
	if code, _ := e.pwLogin(`FIRMA\Nachname`, "falsch-falsch"); code != 401 {
		t.Fatalf("falsches Passwort: %d", code)
	}
	if code, _ := e.pwLogin(`Kollege`, "irgendwas-langes"); code != 401 { // ohne Passwort
		t.Fatalf("Konto ohne Passwort: %d", code)
	}
	if code, _ := e.pwLogin(`Unbekannt`, "irgendwas-langes"); code != 401 {
		t.Fatalf("unbekanntes Konto: %d", code)
	}
	code, tok := e.pwLogin(`FIRMA\nachname`, "nachname-passwort")
	if code != 200 {
		t.Fatalf("Anmeldung: %d", code)
	}
	if me := e.must(tok, "GET", "me", "", 200); !strings.Contains(me, `"account":"Nachname"`) || !strings.Contains(me, `"login":"passwort"`) {
		t.Fatalf("me: %s", me)
	}
	// Abnahmebeispiel gilt auch mit Passwort-Anmeldung.
	h := e.hosts(tok)
	if !h["A"].Connect || h["A"].Account != "Nachname" || h["B"].Account != "T2-Nachname" || h["C"].Connect || !h["D"].Manage {
		t.Fatalf("Rechte Nachname: %+v", h)
	}
	_, t0 := e.pwLogin(`T0-Nachname`, "tiernull-passwort")
	if h := e.hosts(t0); len(h) != 1 || h["D"].Account != "T0-Nachname" {
		t.Fatalf("Rechte T0-Nachname: %+v", h)
	}
	// Eigenes Passwort ändern; danach gilt nur das neue.
	e.must(tok, "POST", "me/password", `{"old":"falsch","new":"neues-passwort-1"}`, 403)
	e.must(tok, "POST", "me/password", `{"old":"nachname-passwort","new":"neues-passwort-1"}`, 204)
	if code, _ := e.pwLogin(`Nachname`, "nachname-passwort"); code != 401 {
		t.Fatal("altes Passwort gilt noch")
	}
	if code, _ := e.pwLogin(`Nachname`, "neues-passwort-1"); code != 200 {
		t.Fatal("neues Passwort gilt nicht")
	}
	// Verwalter setzt ein neues Passwort: bestehende Sitzungen enden.
	_, tok = e.pwLogin(`Nachname`, "neues-passwort-1")
	e.must(a, "PUT", "users/1/password", `{"password":"vom-verwalter-1"}`, 204)
	e.must(tok, "GET", "hosts", "", 401)
	// Sperre nach 5 Fehlversuchen, auch für das richtige Passwort.
	for i := 0; i < maxFailures; i++ {
		e.pwLogin(`Nachname`, "falsch-falsch")
	}
	eigenePasswoerter(t, s.db) // die Sperre nach dem Startpasswort prüft startpasswort_test.go
	if code, _ := e.pwLogin(`Nachname`, "vom-verwalter-1"); code != 429 {
		t.Fatalf("Sperre greift nicht: %d", code)
	}
	s.clearFailures("Nachname")
	if code, _ := e.pwLogin(`Nachname`, "vom-verwalter-1"); code != 200 {
		t.Fatal("nach Ablauf der Sperre keine Anmeldung")
	}
	// Kein Passwort im Protokoll.
	audit := e.must(a, "GET", "audit", "", 200)
	for _, pw := range []string{"nachname-passwort", "neues-passwort-1", "vom-verwalter-1", "falsch-falsch", "argon2"} {
		if strings.Contains(audit, pw) {
			t.Fatalf("Passwort im Protokoll: %s", pw)
		}
	}
	if !strings.Contains(audit, "anmeldung-fehlgeschlagen") {
		t.Fatal("Fehlversuch nicht protokolliert")
	}
}

// Geräteanmeldung im Passwortmodus nur, wenn der Testmodus ausdrücklich an ist.
func TestDeviceLoginOnlyInTestMode(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	cfg.TrustTest = true
	e := newEnv(t, cfg)
	e.seed()
	if m := e.must("", "GET", "auth/methods", "", 200); !strings.Contains(m, `"methods":["passwort","geraet"]`) || !strings.Contains(m, `"testmode":true`) {
		t.Fatalf("methods: %s", m)
	}
	e.as("Nachname")
	for _, c := range []Config{{Auth: AuthDevice}, {}} {
		if !c.DeviceLogin() {
			t.Fatal("Gerätemodus muss Geräteanmeldung erlauben")
		}
	}
	if (Config{Auth: AuthLDAP}).DeviceLogin() || (Config{Auth: AuthPassword}).DeviceLogin() {
		t.Fatal("Geräteanmeldung im AD-/Passwortmodus ohne Testmodus")
	}
}

// fakeAD ersetzt das AD im Test.
type fakeAD struct {
	users  map[string]string   // Konto → Passwort
	groups map[string][]string // Konto → Gruppen (klein)
	calls  int
	pwdSet map[string]string // Konto → pwdLastSet
	down   bool              // AD nicht erreichbar
}

func (f *fakeAD) authenticate(_ context.Context, name, pw string) (*adUser, error) {
	for acc, p := range f.users {
		if strings.EqualFold(acc, name) && p == pw && pw != "" {
			return &adUser{account: acc, dn: "cn=" + acc, groups: f.groups[acc], pwdSet: f.pwdSet[acc]}, nil
		}
	}
	return nil, errLDAPBadLogin
}

func (f *fakeAD) refresh(_ context.Context, name string) (*adUser, error) {
	f.calls++
	if f.down {
		return nil, errors.New("keine Verbindung")
	}
	if g, ok := f.groups[name]; ok {
		return &adUser{account: name, groups: g, pwdSet: f.pwdSet[name]}, nil
	}
	return nil, errLDAPBadLogin
}
func (f *fakeAD) canRefresh() bool { return true }

func TestLDAPGroupsControlGrants(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthLDAP
	e, s := pwEnv(t, cfg)
	ad := &fakeAD{
		users: map[string]string{"Nachname": "ad-passwort-1", "T0-Nachname": "ad-passwort-2", "Kollege": "ad-passwort-3"},
		groups: map[string][]string{
			"Nachname":    {"cn=raxoon-admins,ou=gruppen,dc=firma,dc=test", "cn=raxoon-verwalter,ou=gruppen,dc=firma,dc=test"},
			"T0-Nachname": {"cn=raxoon-admins,ou=gruppen,dc=firma,dc=test"},
			"Kollege":     {"cn=andere,dc=firma,dc=test", "andere"},
		},
	}
	s.ldap = ad
	a := adminToken
	e.id(a, "folders", `{"path":"Firma"}`)
	for _, h := range []struct{ name, tag string }{{"A", "tier3"}, {"B", "tier2"}, {"C", "tier1"}, {"D", "tier0"}} {
		e.id(a, "hosts", `{"name":"`+h.name+`","ip":"192.0.2.1","folder":"Firma","tags":["`+h.tag+`"]}`)
	}
	// Verknüpfung einmal per DN (Groß-/Kleinschreibung egal), einmal per Name.
	admins := e.id(a, "groups", `{"name":"Admins","adGroup":"CN=Raxoon-Admins,OU=Gruppen,DC=firma,DC=test"}`)
	verw := e.id(a, "groups", `{"name":"Verwalter","adGroup":"CN=Raxoon-Verwalter,OU=Gruppen,DC=firma,DC=test"}`)
	e.id(a, "grants", `{"groupId":`+itoa(admins)+`,"folder":"Firma","perm":"connect"}`)
	e.id(a, "grants", `{"groupId":`+itoa(verw)+`,"folder":"Firma","perm":"manage"}`)
	if !strings.Contains(e.must(a, "GET", "groups", "", 200), `"adGroup":"CN=Raxoon-Verwalter,OU=Gruppen,DC=firma,DC=test"`) {
		t.Fatal("Verknüpfung nicht gespeichert")
	}

	if code, _ := e.pwLogin(`FIRMA\Nachname`, "falsch"); code != 401 {
		t.Fatal("falsches AD-Passwort angenommen")
	}
	code, tok := e.pwLogin(`FIRMA\nachname`, "ad-passwort-1")
	if code != 200 {
		t.Fatalf("AD-Anmeldung: %d", code)
	}
	h := e.hosts(tok)
	if len(h) != 4 || h["A"].Account != "Nachname" || h["B"].Account != "T2-Nachname" || h["C"].Connect || !h["C"].Manage {
		t.Fatalf("Nachname: %+v", h)
	}
	_, t0 := e.pwLogin(`T0-Nachname`, "ad-passwort-2")
	if h := e.hosts(t0); len(h) != 1 || h["D"].Account != "T0-Nachname" {
		t.Fatalf("T0-Nachname: %+v", h)
	}
	_, koll := e.pwLogin(`Kollege`, "ad-passwort-3")
	if h := e.hosts(koll); len(h) != 0 {
		t.Fatalf("Kollege ohne passende AD-Gruppe sieht: %+v", h)
	}
	// Benutzer wurden mit Quelle „ad“ angelegt, ohne Passwort-Hash.
	if u := e.must(a, "GET", "users", "", 200); !strings.Contains(u, `"source":"ad"`) || strings.Contains(u, `"hasPassword":true`) {
		t.Fatalf("users: %s", u)
	}
	// Nach 15 Minuten werden die Gruppen neu geholt: entzogene AD-Gruppe wirkt.
	ad.groups["Nachname"] = []string{"cn=raxoon-admins,ou=gruppen,dc=firma,dc=test"}
	s.mu.Lock()
	for k, v := range s.sessions {
		v.adChecked = time.Now().Add(-adGroupRefresh - time.Minute)
		s.sessions[k] = v
	}
	s.mu.Unlock()
	if h := e.hosts(tok); h["C"].Manage || len(h) != 2 || ad.calls == 0 {
		t.Fatalf("nach Entzug von Verwalter: %+v (Abfragen %d)", h, ad.calls)
	}
	// Konto im AD gelöscht/gesperrt: Sitzung endet.
	delete(ad.groups, "T0-Nachname")
	s.mu.Lock()
	for k, v := range s.sessions {
		v.adChecked = time.Time{}
		s.sessions[k] = v
	}
	s.mu.Unlock()
	if code, _ := e.do(t0, "GET", "hosts", ""); code != http.StatusUnauthorized {
		t.Fatalf("gesperrtes AD-Konto: %d", code)
	}
	// Geräteanmeldung ist im LDAP-Modus aus; Passwort ändern geht nur im AD.
	if code, _ := e.do("", "POST", "auth/challenge", `{}`); code != 403 {
		t.Fatal("Geräteanmeldung im LDAP-Modus")
	}
	e.must(tok, "POST", "me/password", `{"old":"ad-passwort-1","new":"neues-passwort-1"}`, 403)
}

func TestLDAPConfig(t *testing.T) {
	ok := LDAPConfig{URL: "ldaps://dc.firma.test:636", BaseDN: "DC=firma,DC=test", UPNDomain: "firma.test"}
	if err := ok.normalize(); err != nil || ok.Nested != "ad" || ok.NameAttr != "sAMAccountName" {
		t.Fatalf("%v %+v", err, ok)
	}
	for _, bad := range []LDAPConfig{
		{URL: "http://dc", BaseDN: "x", UPNDomain: "y"},
		{URL: "ldaps://dc", UPNDomain: "y"},
		{URL: "ldaps://dc", BaseDN: "x"},
		{URL: "ldaps://dc", BaseDN: "x", BindDN: "cn=svc"},
		{URL: "ldaps://dc", BaseDN: "x", UPNDomain: "y", UserFilter: "(uid=x)"},
		{URL: "ldaps://dc", BaseDN: "x", UPNDomain: "y", Nested: "anders"},
	} {
		if bad.normalize() == nil {
			t.Fatalf("ungültig angenommen: %+v", bad)
		}
	}
	a := newLDAPAuth(ok)
	if f := a.userFilter(`x*)(uid=*`); !strings.Contains(f, `x\2a\29\28uid=\2a`) || !strings.Contains(f, "1.2.840.113556.1.4.803") {
		t.Fatalf("Filter nicht maskiert: %s", f)
	}
	if _, err := a.authenticate(context.Background(), "x", ""); err != errLDAPBadLogin {
		t.Fatal("leeres Passwort muss abgelehnt werden (anonymer Bind)")
	}
}
