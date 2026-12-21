package zentrale

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const adminToken = "betreiber-test-token-1234"

type env struct {
	t   *testing.T
	api http.Handler
}

func newEnv(t *testing.T, cfg Config) *env {
	db, err := Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	cfg.AdminToken = adminToken
	return &env{t, New(db, cfg)}
}

func (e *env) do(token, method, path, body string) (int, string) {
	e.t.Helper()
	req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func (e *env) must(token, method, path, body string, want int) string {
	e.t.Helper()
	code, out := e.do(token, method, path, body)
	if code != want {
		e.t.Fatalf("%s %s: %d (erwartet %d) %s", method, path, code, want, out)
	}
	return out
}

func (e *env) id(token, path, body string) int {
	var v struct{ ID int }
	if err := json.Unmarshal([]byte(e.must(token, "POST", path, body, 201)), &v); err != nil {
		e.t.Fatal(err)
	}
	return v.ID
}

// device ist ein Explorer-PC mit eigenem Geräteschlüssel.
type device struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newDevice() device {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	return device{pub, priv}
}

// login macht die Anmeldung wie der Explorer; liefert Statuscode und Token.
func (e *env) login(d device, account string) (int, string) {
	e.t.Helper()
	b, _ := json.Marshal(map[string]string{"account": account, "computer": "PC-1", "publicKey": base64.StdEncoding.EncodeToString(d.pub)})
	var ch struct{ ChallengeID, Nonce string }
	json.Unmarshal([]byte(e.must("", "POST", "auth/challenge", string(b), 200)), &ch)
	nonce, _ := base64.StdEncoding.DecodeString(ch.Nonce)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(d.priv, LoginMessage(account, nonce)))
	body, _ := json.Marshal(map[string]string{"challengeId": ch.ChallengeID, "signature": sig})
	code, out := e.do("", "POST", "auth/login", string(body))
	var tok struct{ Token string }
	json.Unmarshal([]byte(out), &tok)
	return code, tok.Token
}

func (e *env) as(account string) string {
	e.t.Helper()
	code, tok := e.login(newDevice(), `FIRMA\`+account)
	if code != 200 {
		e.t.Fatalf("Anmeldung %s: %d", account, code)
	}
	return tok
}

type listed struct {
	Name   string
	Folder string
	Access Access
}

func (e *env) hosts(token string) map[string]Access {
	e.t.Helper()
	var hs []listed
	if err := json.Unmarshal([]byte(e.must(token, "GET", "hosts", "", 200)), &hs); err != nil {
		e.t.Fatal(err)
	}
	m := map[string]Access{}
	for _, h := range hs {
		m[h.Name] = h.Access
	}
	return m
}

// seed legt das Abnahmebeispiel aus dem Konzept an.
func (e *env) seed() {
	a := adminToken
	e.id(a, "folders", `{"path":"Firma"}`)
	e.id(a, "folders", `{"path":"Firma / Labor"}`)
	for _, h := range []struct{ name, tag string }{{"A", "tier3"}, {"B", "tier2"}, {"C", "tier1"}, {"D", "tier0"}} {
		e.id(a, "hosts", `{"name":"`+h.name+`","ip":"192.0.2.1","folder":"Firma / Labor","tags":["`+h.tag+`"]}`)
	}
	admins := e.id(a, "groups", `{"name":"Admins"}`)
	verw := e.id(a, "groups", `{"name":"Verwalter"}`)
	e.id(a, "grants", `{"groupId":`+itoa(admins)+`,"folder":"Firma","perm":"connect"}`)
	e.id(a, "grants", `{"groupId":`+itoa(verw)+`,"folder":"Firma","perm":"manage"}`)
	nach := e.id(a, "users", `{"account":"Nachname"}`)
	t0 := e.id(a, "users", `{"account":"T0-Nachname"}`)
	koll := e.id(a, "users", `{"account":"Kollege"}`)
	for _, u := range []int{nach, t0, koll} {
		e.must(a, "POST", "groups/"+itoa(admins)+"/members", `{"userId":`+itoa(u)+`}`, 204)
	}
	e.must(a, "POST", "groups/"+itoa(verw)+"/members", `{"userId":`+itoa(nach)+`}`, 204)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// Abnahmebeispiel aus dem Konzept (Meilenstein 3.0).
func TestAbnahmebeispiel(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()

	// „Nachname“: verbindet Tier 3 und 2, sieht Tier 1 und 0 nur als Verwalter, ausgegraut.
	h := e.hosts(e.as("Nachname"))
	if len(h) != 4 {
		t.Fatalf("Nachname sieht %d Hosts: %+v", len(h), h)
	}
	if a := h["A"]; !a.Connect || a.Account != "Nachname" || !a.Manage {
		t.Errorf("A: %+v", a)
	}
	if a := h["B"]; !a.Connect || a.Account != "T2-Nachname" || !a.Manage {
		t.Errorf("B: %+v", a)
	}
	for _, n := range []string{"C", "D"} {
		if a := h[n]; a.Connect || !a.Manage || a.Account != "" || a.Reason == "" {
			t.Errorf("%s soll ausgegraut und verwaltbar sein: %+v", n, a)
		}
	}
	if r := h["D"].Reason; !strings.Contains(r, "T0-Nachname") {
		t.Errorf("Grund nennt das Konto nicht: %q", r)
	}

	// „T0-Nachname“ sieht nur Tier 0 und verbindet als T0-Nachname.
	h = e.hosts(e.as("T0-Nachname"))
	if a, ok := h["D"]; len(h) != 1 || !ok || !a.Connect || a.Account != "T0-Nachname" || a.Manage {
		t.Errorf("T0-Nachname: %+v", h)
	}

	// Kollege ohne „Verwalter“: nur A und B, nichts verwaltbar.
	h = e.hosts(e.as("Kollege"))
	if len(h) != 2 || h["A"].Manage || h["B"].Manage || h["B"].Account != "T2-Kollege" {
		t.Errorf("Kollege: %+v", h)
	}
}

func TestUnbekannteSehenNichts(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()
	if code, _ := e.login(newDevice(), `FIRMA\Fremder`); code != 403 {
		t.Fatalf("Unbekannter: %d", code)
	}
	e.must("", "GET", "hosts", "", 401)
	e.must("falsch", "GET", "hosts", "", 401)
	// Fremde Domäne wird wie ein unbekanntes Konto behandelt.
	c := DefaultConfig()
	c.TrustTest, c.Domain = true, "FIRMA"
	e2 := newEnv(t, c)
	e2.seed()
	if code, _ := e2.login(newDevice(), `ANDERE\Nachname`); code != 403 {
		t.Fatalf("falsche Domäne: %d", code)
	}
	if code, _ := e2.login(newDevice(), `firma\nachname`); code != 200 {
		t.Fatalf("Groß-/Kleinschreibung: %d", code)
	}
}

func TestRechteServerseitig(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()
	verw, koll, t0 := e.as("Nachname"), e.as("Kollege"), e.as("T0-Nachname")
	hostID := func(tok, name string) int {
		var hs []struct {
			ID   int
			Name string
		}
		json.Unmarshal([]byte(e.must(tok, "GET", "hosts", "", 200)), &hs)
		for _, h := range hs {
			if h.Name == name {
				return h.ID
			}
		}
		return 0
	}
	a := hostID(verw, "A")
	d := hostID(verw, "D")
	body := `{"name":"A2","ip":"192.0.2.9","folder":"Firma / Labor","tags":["tier3"]}`
	// Ändern, Anlegen, Löschen ohne „Verwalten“ -> 403
	e.must(koll, "PUT", "hosts/"+itoa(a), body, 403)
	e.must(koll, "POST", "hosts", body, 403)
	e.must(koll, "DELETE", "hosts/"+itoa(a), "", 403)
	e.must(koll, "POST", "folders", `{"path":"Firma / Neu"}`, 403)
	e.must(koll, "GET", "users", "", 403)
	e.must(verw, "GET", "users", "", 403) // Verwalter von Servern ist kein Verwalter der Zentrale
	// Nicht sichtbare Hosts sind für den Benutzer nicht vorhanden.
	e.must(koll, "GET", "hosts/"+itoa(d), "", 404)
	e.must(t0, "PUT", "hosts/"+itoa(a), body, 404)
	// T0-Nachname sieht D, darf aber nicht verwalten.
	e.must(t0, "PUT", "hosts/"+itoa(d), `{"name":"D","ip":"192.0.2.1","folder":"Firma / Labor","tags":["tier0"]}`, 403)
	// Verwalter darf ändern, anlegen und in den Ordner verschieben, aber nicht außerhalb.
	e.must(verw, "PUT", "hosts/"+itoa(a), body, 200)
	e.must(verw, "POST", "hosts", `{"name":"X","ip":"192.0.2.7","folder":"Firma","tags":["tier3"]}`, 201)
	e.must(verw, "POST", "hosts", `{"name":"Y","ip":"192.0.2.7","tags":["tier3"]}`, 403)
	e.must(verw, "PUT", "hosts/"+itoa(a), strings.Replace(body, `"Firma / Labor"`, `""`, 1), 403)
	e.must(verw, "POST", "folders", `{"path":"Firma / Neu"}`, 201)
	e.must(verw, "POST", "folders", `{"path":"Außerhalb"}`, 403)
	// Passwortfelder bleiben verboten.
	e.must(verw, "POST", "hosts", `{"ip":"x","folder":"Firma","password":"geheim"}`, 400)
	e.must(verw, "DELETE", "hosts/"+itoa(a), "", 204)
}

func TestGeraeteFreigabeUndPflege(t *testing.T) {
	e := newEnv(t, DefaultConfig()) // kein Testmodus
	e.seed()
	dev := newDevice()
	code, tok := e.login(dev, `FIRMA\Nachname`)
	if code != 403 || tok != "" {
		t.Fatalf("neues Gerät ohne Freigabe: %d", code)
	}
	var devs []struct {
		ID       int
		Approved bool
	}
	json.Unmarshal([]byte(e.must(adminToken, "GET", "devices", "", 200)), &devs)
	if len(devs) != 1 || devs[0].Approved {
		t.Fatalf("Geräte: %+v", devs)
	}
	// Unbekanntes Konto legt kein Gerät an.
	e.login(newDevice(), `FIRMA\Fremder`)
	json.Unmarshal([]byte(e.must(adminToken, "GET", "devices", "", 200)), &devs)
	if len(devs) != 1 {
		t.Fatalf("Unbekannter hat ein Gerät angelegt: %+v", devs)
	}
	e.must(adminToken, "POST", "devices/"+itoa(devs[0].ID)+"/approve", "", 204)
	code, tok = e.login(dev, `FIRMA\Nachname`)
	if code != 200 || len(e.hosts(tok)) != 4 {
		t.Fatalf("nach Freigabe: %d", code)
	}
	// Derselbe Schlüssel mit anderem Konto wird abgelehnt.
	if code, _ := e.login(dev, `FIRMA\Kollege`); code != 403 {
		t.Fatalf("Schlüssel von anderem Konto: %d", code)
	}
	// Gerät löschen sperrt die laufende Sitzung sofort.
	e.must(adminToken, "DELETE", "devices/"+itoa(devs[0].ID), "", 204)
	e.must(tok, "GET", "hosts", "", 401)
	e.must(adminToken, "GET", "audit", "", 200)
}

func TestAnmeldungFaelschung(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()
	dev := newDevice()
	acc := `FIRMA\Nachname`
	mk := func() (string, []byte) {
		b, _ := json.Marshal(map[string]string{"account": acc, "computer": "PC", "publicKey": base64.StdEncoding.EncodeToString(dev.pub)})
		var ch struct{ ChallengeID, Nonce string }
		json.Unmarshal([]byte(e.must("", "POST", "auth/challenge", string(b), 200)), &ch)
		n, _ := base64.StdEncoding.DecodeString(ch.Nonce)
		return ch.ChallengeID, n
	}
	sign := func(id string, sig []byte) (int, string) {
		b, _ := json.Marshal(map[string]string{"challengeId": id, "signature": base64.StdEncoding.EncodeToString(sig)})
		return e.do("", "POST", "auth/login", string(b))
	}
	// Falsche Unterschrift (anderes Konto signiert)
	id, n := mk()
	if c, _ := sign(id, ed25519.Sign(dev.priv, LoginMessage(`FIRMA\Kollege`, n))); c != 401 {
		t.Fatalf("falsches Konto in Unterschrift: %d", c)
	}
	// Fremder Schlüssel
	id, n = mk()
	if c, _ := sign(id, ed25519.Sign(newDevice().priv, LoginMessage(acc, n))); c != 401 {
		t.Fatalf("fremder Schlüssel: %d", c)
	}
	// Wiederholung: die gleiche Herausforderung zählt nur einmal
	id, n = mk()
	sig := ed25519.Sign(dev.priv, LoginMessage(acc, n))
	if c, _ := sign(id, sig); c != 200 {
		t.Fatalf("gültig: %d", c)
	}
	if c, _ := sign(id, sig); c != 401 {
		t.Fatalf("Wiederholung: %d", c)
	}
}

func TestOrdnerfreigabeGiltFuerUnterordnerUndFreigabeAmHost(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	a := adminToken
	e.id(a, "folders", `{"path":"Oben"}`)
	e.id(a, "folders", `{"path":"Oben / Unten"}`)
	e.id(a, "folders", `{"path":"Anders"}`)
	e.id(a, "hosts", `{"name":"tief","ip":"192.0.2.1","folder":"Oben / Unten"}`) // ohne Tag: Tier 3
	e.id(a, "hosts", `{"name":"andere","ip":"192.0.2.2","folder":"Anders"}`)
	frei := e.id(a, "hosts", `{"name":"einzeln","ip":"192.0.2.3","folder":"Anders"}`)
	g := e.id(a, "groups", `{"name":"G"}`)
	u := e.id(a, "users", `{"account":"Max"}`)
	e.must(a, "POST", "groups/"+itoa(g)+"/members", `{"userId":`+itoa(u)+`}`, 204)
	e.must(a, "POST", "grants", `{"groupId":`+itoa(g)+`,"folder":"Oben","perm":"connect"}`, 201)
	e.must(a, "POST", "grants", `{"groupId":`+itoa(g)+`,"folder":"Gibtsnicht","perm":"connect"}`, 400)
	e.must(a, "POST", "grants", `{"groupId":`+itoa(g)+`,"hostId":`+itoa(frei)+`,"perm":"connect"}`, 201)
	e.must(a, "POST", "grants", `{"groupId":`+itoa(g)+`,"hostId":`+itoa(frei)+`,"perm":"connect"}`, 409)
	tok := e.as("Max")
	h := e.hosts(tok)
	if len(h) != 2 || !h["tief"].Connect || !h["einzeln"].Connect || h["tief"].Account != "Max" {
		t.Fatalf("Max: %+v", h)
	}
	// Ordnerliste enthält nur, was zu sichtbaren Hosts führt.
	var fs []Folder
	json.Unmarshal([]byte(e.must(tok, "GET", "folders", "", 200)), &fs)
	got := map[string]bool{}
	for _, f := range fs {
		got[f.Path] = true
	}
	if !got["Oben"] || !got["Oben / Unten"] || !got["Anders"] || len(got) != 3 {
		t.Fatalf("Ordner: %+v", fs)
	}
	fid := 0
	for _, f := range fs {
		if f.Path == "Oben" {
			fid = f.ID
		}
	}
	// Umbenennen eines Ordners nimmt die Ordnerfreigabe mit (der Pfad selbst, wie bisher ohne Unterordner).
	e.must(a, "PUT", "folders/"+itoa(fid), `{"path":"Neu"}`, 200)
	var gr []grantOut
	json.Unmarshal([]byte(e.must(a, "GET", "grants", "", 200)), &gr)
	if gr[0].Folder == nil || *gr[0].Folder != "Neu" {
		t.Fatalf("Freigabe zog nicht mit um: %+v", gr)
	}
	// Pflege-API verlangt Verwalterrechte der Zentrale.
	e.must(tok, "POST", "grants", `{"groupId":1,"folder":"","perm":"manage"}`, 403)
}

func TestKonfigurierbaresMuster(t *testing.T) {
	c := DefaultConfig()
	c.TrustTest = true
	c.Tiers[3].Pattern = "{name}-adm" // anderes Muster, anderes Konto
	if err := (Config{Tiers: []TierRule{{Tier: 0, Pattern: "ohne"}}}).Validate(); err == nil {
		t.Fatal("Muster ohne {name} muss abgelehnt werden")
	}
	rule, base, ok := c.matchAccount("T0-Nachname")
	if !ok || rule.Tier != 0 || base != "Nachname" {
		t.Fatalf("%v %q %v", rule, base, ok)
	}
	rule, base, ok = c.matchAccount("max-ADM")
	if !ok || rule.Tier != 3 || base != "max" {
		t.Fatalf("%v %q %v", rule, base, ok)
	}
	if acc, _ := c.accountFor(3, "Max"); acc != "Max-adm" {
		t.Fatal(acc)
	}
}
