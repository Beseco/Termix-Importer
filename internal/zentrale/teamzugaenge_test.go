package zentrale

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

const teamPasswort = "Ganz-Geheim-äß\"<&>-4711"

func masterKey(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func testKey(t *testing.T, passphrase string) string {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	var blk *pem.Block
	var err error
	if passphrase == "" {
		blk, err = ssh.MarshalPrivateKey(priv, "")
	} else {
		blk, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(blk))
}

// sqlOpen öffnet die Datei ohne Schema-Anpassung.
func sqlOpen(t *testing.T, file string) *sql.DB {
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

// team ist eine Zentrale mit einem Switch im Ordner „Netz“ und je einem Benutzer pro Rolle:
//
//	netz      verbinden + berechtigte Gruppe
//	verb      verbinden, nicht berechtigt
//	pfleger   nur verwalten, nicht berechtigt
//	netzpfl   nur verwalten, berechtigte Gruppe
//	t1-netz   berechtigte Gruppe und Freigabe, aber falscher Tier
//	chef      Admin ohne Freigabe und ohne berechtigte Gruppe
//	fremd     nichts
type team struct {
	*env
	s                *server
	dir              string
	sw, sprung, cred int
	netzGruppe       int
	tok              map[string]string
}

func newTeam(t *testing.T) *team {
	cfg := DefaultConfig()
	cfg.TrustTest = true
	cfg.MasterKey = masterKey(7)
	cfg.DataDir = t.TempDir()
	e, s := pwEnv(t, cfg)
	x := &team{env: e, s: s, dir: cfg.DataDir, tok: map[string]string{}}
	a := adminToken
	e.id(a, "folders", `{"path":"Netz"}`)
	x.sprung = e.id(a, "hosts", `{"name":"Sprung","ip":"192.0.2.1","port":22,"folder":"Netz"}`)
	x.sw = e.id(a, "hosts", x.host(nil))
	group := func(name string, admin bool, perm string, users ...string) int {
		g := e.id(a, "groups", js(map[string]any{"name": name, "admin": admin}))
		if perm != "" {
			e.id(a, "grants", js(map[string]any{"groupId": g, "folder": "Netz", "perm": perm}))
		}
		for _, u := range users {
			var id int
			if s.db.QueryRow(`SELECT id FROM users WHERE account=?`, u).Scan(&id) != nil {
				id = e.id(a, "users", js(map[string]string{"account": u}))
			}
			e.must(a, "POST", "groups/"+itoa(g)+"/members", `{"userId":`+itoa(id)+`}`, 204)
		}
		return g
	}
	group("Verbinder", false, "connect", "netz", "verb", "T1-netz")
	group("Pfleger", false, "manage", "pfleger", "netzpfl")
	group("Chefs", true, "", "chef")
	x.netzGruppe = group("Netzteam", false, "", "netz", "netzpfl", "T1-netz")
	for _, u := range []string{"netz", "verb", "T1-netz", "pfleger", "netzpfl", "chef"} {
		x.tok[u] = e.as(u)
	}
	e.id(a, "users", `{"account":"fremd"}`)
	x.tok["fremd"] = e.as("fremd")
	x.cred = e.id(x.tok["chef"], "credentials", js(map[string]any{"name": "Switche", "kind": "password", "username": "admin", "secret": teamPasswort, "groups": []int{x.netzGruppe}}))
	return x
}

// host ist der Switch, wie ihn Raxoon beim Speichern schickt, mit einzelnen geänderten Feldern.
func (x *team) host(change map[string]any) string {
	h := map[string]any{"name": "Switch-01", "ip": "192.0.2.10", "port": 22, "folder": "Netz", "connectionType": "ssh", "enableSsh": true, "sshPort": 22, "jumpHostIds": []int{x.sprung}}
	for k, v := range change {
		h[k] = v
	}
	return js(h)
}

func (x *team) assign(user string, cred, want int) string {
	x.t.Helper()
	return x.must(x.tok[user], "PUT", "hosts/"+itoa(x.sw)+"/credential", `{"credentialId":`+itoa(cred)+`}`, want)
}

func (x *team) setTier(tier int) {
	x.t.Helper()
	x.must(x.tok["chef"], "PUT", "credentials/"+itoa(x.cred), js(map[string]any{"name": "Switche", "kind": "password", "username": "admin", "tier": tier}), 200)
}

func (x *team) reveal(user string, want int) string {
	x.t.Helper()
	return x.must(x.tok[user], "POST", "hosts/"+itoa(x.sw)+"/credential/secret", "", want)
}

func (x *team) assigned() bool {
	x.t.Helper()
	var n int
	if err := x.s.db.QueryRow(`SELECT count(*) FROM host_credentials WHERE host_id=?`, x.sw).Scan(&n); err != nil {
		x.t.Fatal(err)
	}
	return n == 1
}

func (x *team) audits(action string) (out []string) {
	x.t.Helper()
	rows, err := x.s.db.Query(`SELECT actor||': '||detail FROM audit WHERE action=? ORDER BY id`, action)
	if err != nil {
		x.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var l string
		rows.Scan(&l)
		out = append(out, l)
	}
	return out
}

func (x *team) sealed(id int) (b []byte) {
	x.t.Helper()
	if err := x.s.db.QueryRow(`SELECT secret FROM credentials WHERE id=?`, id).Scan(&b); err != nil {
		x.t.Fatal(err)
	}
	return b
}

func TestTeamZugangAbrufNurBerechtigte(t *testing.T) {
	x := newTeam(t)
	x.reveal("netz", 404) // noch nicht zugeordnet
	x.assign("chef", x.cred, 200)

	var got struct {
		Kind, Username, Secret string
		CredentialID           int
		Host                   Host
	}
	json.Unmarshal([]byte(x.reveal("netz", 200)), &got)
	if got.Secret != teamPasswort || got.Username != "admin" || got.Kind != "password" || got.CredentialID != x.cred || got.Host.ID != x.sw || got.Host.IP != "192.0.2.10" {
		t.Fatalf("Abruf: %+v", got)
	}
	for user, code := range map[string]int{"verb": 403, "pfleger": 403, "netzpfl": 403, "chef": 403, "T1-netz": 404, "fremd": 404} {
		if out := x.reveal(user, code); strings.Contains(out, "Geheim") {
			t.Fatalf("%s: %s", user, out)
		}
	}
	// Ohne Anmeldung und mit dem Betreiber-Token gibt es nichts.
	x.must("", "POST", "hosts/"+itoa(x.sw)+"/credential/secret", "", 401)
	x.must(adminToken, "POST", "hosts/"+itoa(x.sw)+"/credential/secret", "", 403)
	// Ein Server ohne Zuordnung gibt nichts her.
	x.must(x.tok["netz"], "POST", "hosts/"+itoa(x.sprung)+"/credential/secret", "", 404)

	// Genau ein Abruf, mit Wer, Server und Zugang.
	a := x.audits("zugang-abruf")
	if len(a) != 1 || a[0] != fmt.Sprintf("netz: %d Switch-01 · Zugang %d „Switche“", x.sw, x.cred) {
		t.Fatalf("Protokoll: %q", a)
	}

	// Entzug wirkt sofort: Tier geändert, Gruppe entzogen.
	x.must(adminToken, "PUT", "hosts/"+itoa(x.sw), x.host(map[string]any{"tags": []string{"tier1"}}), 200)
	x.reveal("netz", 404)
	x.reveal("T1-netz", 403) // der Zugang selbst gehört weiter zu Tier 3
	x.setTier(1)
	x.reveal("T1-netz", 200)
	x.setTier(3)
	x.must(adminToken, "PUT", "hosts/"+itoa(x.sw), x.host(nil), 200)
	x.must(x.tok["chef"], "PUT", "credentials/"+itoa(x.cred), `{"name":"Switche","kind":"password","username":"admin","groups":[]}`, 200)
	x.reveal("netz", 403)
}

func TestTeamZugangOhneProtokollKeineHerausgabe(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	if _, err := x.s.db.Exec(`CREATE TRIGGER kaputt BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT,'voll'); END`); err != nil {
		t.Fatal(err)
	}
	if out := x.reveal("netz", 500); strings.Contains(out, "Geheim") {
		t.Fatal(out)
	}
}

func TestTeamZugangOhneProtokollKeinLoeschen(t *testing.T) {
	x := newTeam(t)
	if _, err := x.s.db.Exec(`CREATE TRIGGER kaputt BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT,'voll'); END`); err != nil {
		t.Fatal(err)
	}
	x.must(x.tok["chef"], "DELETE", "credentials/"+itoa(x.cred), "", 500)
	var n int
	if x.s.db.QueryRow(`SELECT count(*) FROM credentials WHERE id=?`, x.cred).Scan(&n); n != 1 {
		t.Fatal("ohne Protokolleintrag gelöscht")
	}
	if _, err := x.s.db.Exec(`DROP TRIGGER kaputt`); err != nil {
		t.Fatal(err)
	}
	x.must(x.tok["chef"], "DELETE", "credentials/"+itoa(x.cred), "", 204)
	if a := x.audits("zugang-löschen"); len(a) != 1 {
		t.Fatalf("Protokoll: %q", a)
	}
}

func TestTeamZugangPflegeNurAdmins(t *testing.T) {
	x := newTeam(t)
	body := js(map[string]any{"name": "Neu", "kind": "password", "secret": "abc"})
	for _, u := range []string{"netz", "verb", "pfleger", "netzpfl", "fremd"} {
		x.must(x.tok[u], "POST", "credentials", body, 403)
		x.must(x.tok[u], "PUT", "credentials/"+itoa(x.cred), body, 403)
		x.must(x.tok[u], "DELETE", "credentials/"+itoa(x.cred), "", 403)
	}
	for _, m := range [][2]string{{"GET", "credentials"}, {"POST", "credentials"}, {"PUT", "credentials/1"}, {"DELETE", "credentials/1"}, {"PUT", "hosts/1/credential"}} {
		x.must("", m[0], m[1], body, 401)
	}
	// Listen: Admins sehen alles außer dem Geheimnis, Berechtigte nur ihre Zugänge, andere nichts.
	x.assign("chef", x.cred, 200)
	for user, want := range map[string]int{"chef": 1, "netz": 1, "netzpfl": 1, "verb": 0, "pfleger": 0, "fremd": 0} {
		out := x.must(x.tok[user], "GET", "credentials", "", 200)
		var l struct{ Credentials []map[string]any }
		json.Unmarshal([]byte(out), &l)
		if len(l.Credentials) != want {
			t.Errorf("%s: %s", user, out)
		}
		for _, c := range l.Credentials {
			for _, k := range []string{"secret", "passphrase"} {
				if _, there := c[k]; there {
					t.Errorf("%s bekommt %q", user, k)
				}
			}
			if _, there := c["groups"]; there != (user == "chef") {
				t.Errorf("%s: Gruppen sichtbar: %v", user, there)
			}
		}
	}
	// Eingaben, die abgelehnt werden; die Meldung wiederholt das Geheimnis nie.
	for _, in := range []map[string]any{
		{"name": "", "kind": "password", "secret": "Geheim1"},
		{"name": "A", "kind": "anders", "secret": "Geheim1"},
		{"name": "A", "kind": "password"},
		{"name": "A", "kind": "password", "secret": "Geheim1\nzweite"},
		{"name": "A", "kind": "password", "secret": "Geheim1", "passphrase": "Geheim2"},
		{"name": "A", "kind": "key", "secret": "Geheim1"},
		{"name": "A", "kind": "key", "secret": testKey(t, "richtig"), "passphrase": "Geheim2"},
		{"name": "A", "kind": "password", "secret": "Geheim1", "groups": []int{999}},
		{"name": "A", "kind": "password", "secret": "Geheim1", "tier": 9},
		{"name": "A", "kind": "password", "secret": "Geheim1", "tier": -1},
	} {
		if out := x.must(x.tok["chef"], "POST", "credentials", js(in), 400); strings.Contains(out, "Geheim") {
			t.Errorf("Meldung verrät die Eingabe: %s", out)
		}
	}
	x.must(x.tok["chef"], "POST", "credentials", js(map[string]any{"name": "SWITCHE", "kind": "password", "secret": "x"}), 409)
	x.must(x.tok["chef"], "PUT", "credentials/999", js(map[string]any{"name": "Z", "kind": "password"}), 404)
	x.must(x.tok["chef"], "DELETE", "credentials/999", "", 404)
	if n := count(t, x.s.db, "credentials"); n != 1 {
		t.Fatalf("%d Zugänge nach Ablehnungen", n)
	}
	// Löschen löst die Zuordnung.
	x.must(x.tok["chef"], "DELETE", "credentials/"+itoa(x.cred), "", 204)
	if x.assigned() || count(t, x.s.db, "credential_groups") != 0 {
		t.Fatal("Reste nach dem Löschen")
	}
	x.reveal("netz", 404)
}

func TestTeamZugangAendern(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	chef, path := x.tok["chef"], "credentials/"+itoa(x.cred)
	before := x.sealed(x.cred)
	// Ohne neues Geheimnis bleibt das alte, auch die Gruppen.
	x.must(chef, "PUT", path, `{"name":"Switche neu","kind":"password","username":"root"}`, 200)
	if !bytes.Equal(before, x.sealed(x.cred)) || !strings.Contains(x.reveal("netz", 200), `"username":"root"`) {
		t.Fatal("Geheimnis oder Gruppen verändert")
	}
	// Dasselbe Passwort neu gespeichert ergibt eine neue Nonce und anderen Geheimtext.
	x.must(chef, "PUT", path, js(map[string]any{"name": "Switche", "kind": "password", "secret": teamPasswort}), 200)
	if after := x.sealed(x.cred); bytes.Equal(before[:12], after[:12]) || bytes.Equal(before[12:], after[12:]) {
		t.Fatal("Nonce wiederverwendet")
	}
	// Wechsel zum Schlüssel nur mit neuem Wert.
	x.must(chef, "PUT", path, `{"name":"Switche","kind":"key"}`, 400)
	key := testKey(t, "Satz-Geheim")
	out := x.must(chef, "PUT", path, js(map[string]any{"name": "Switche", "kind": "key", "username": "admin", "secret": key, "passphrase": "Satz-Geheim"}), 200)
	if !strings.Contains(out, `"keyType":"Ed25519"`) || !strings.Contains(out, "SHA256:") || strings.Contains(out, "PRIVATE") {
		t.Fatal(out)
	}
	var got struct{ Kind, Secret, Passphrase string }
	json.Unmarshal([]byte(x.reveal("netz", 200)), &got)
	if got.Kind != "key" || got.Secret != key || got.Passphrase != "Satz-Geheim" {
		t.Fatal("Schlüssel kommt nicht unverändert zurück")
	}
	// Zurück zum Passwort: keine Reste des Schlüssels.
	x.must(chef, "PUT", path, `{"name":"Switche","kind":"password","secret":"neu"}`, 200)
	if out := x.reveal("netz", 200); !strings.Contains(out, `"secret":"neu"`) || strings.Contains(out, "passphrase") {
		t.Fatal(out)
	}
}

func TestTeamZugangNichtVertauschbar(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	other := x.id(x.tok["chef"], "credentials", js(map[string]any{"name": "Kern", "kind": "password", "secret": "anderes"}))
	// Wer die Datenbank ändern kann, setzt den Wert eines fremden Zugangs ein.
	x.s.db.Exec(`UPDATE credentials SET secret=(SELECT secret FROM credentials WHERE id=?) WHERE id=?`, other, x.cred)
	if out := x.reveal("netz", 500); strings.Contains(out, "anderes") {
		t.Fatal(out)
	}
	if len(x.audits("zugang-abruf")) != 0 {
		t.Fatal("misslungener Abruf als Abruf protokolliert")
	}
	key := masterKey(1)
	sealed, _ := sealField(key, 5, fieldKey, "x")
	if v, err := openField(key, 5, fieldKey, sealed); err != nil || v != "x" {
		t.Fatal(err)
	}
	for name, try := range map[string]func() (string, error){
		"anderer Zugang":    func() (string, error) { return openField(key, 6, fieldKey, sealed) },
		"anderes Feld":      func() (string, error) { return openField(key, 5, fieldPassphrase, sealed) },
		"anderer Schlüssel": func() (string, error) { return openField(masterKey(2), 5, fieldKey, sealed) },
		"zu kurz":           func() (string, error) { return openField(key, 5, fieldKey, sealed[:5]) },
	} {
		if _, err := try(); err == nil {
			t.Errorf("%s: lesbar", name)
		}
	}
}

func TestTeamZugangZuordnen(t *testing.T) {
	x := newTeam(t)
	x.assign("pfleger", x.cred, 403) // verwaltet den Server, ist aber nicht berechtigt
	x.assign("pfleger", 999, 403)    // erfährt nicht, welche Nummern es gibt
	x.assign("netz", x.cred, 403)    // berechtigt, darf den Server aber nicht verwalten
	x.assign("fremd", x.cred, 404)
	if x.assigned() {
		t.Fatal("trotz Ablehnung zugeordnet")
	}
	x.must(x.tok["chef"], "PUT", "hosts/"+itoa(x.sw)+"/credential", `{}`, 400)
	x.assign("chef", 999, 404)
	if out := x.assign("netzpfl", x.cred, 200); !strings.Contains(out, `"name":"Switche"`) {
		t.Fatal(out)
	}
	// In der Serverliste: Name und ob nutzbar, nie das Geheimnis.
	for user, usable := range map[string]bool{"netz": true, "verb": false, "pfleger": false, "chef": false} {
		var l []struct {
			ID         int
			Credential *hostCredential
		}
		json.Unmarshal([]byte(x.must(x.tok[user], "GET", "hosts", "", 200)), &l)
		for _, h := range l {
			if h.ID == x.sprung && h.Credential != nil {
				t.Errorf("%s: Zugang am falschen Server", user)
			}
			if h.ID == x.sw && (h.Credential == nil || h.Credential.Usable != usable || (h.Credential.Reason == "") != usable || (h.Credential.Username == "admin") != usable) {
				t.Errorf("%s: %+v", user, h.Credential)
			}
		}
	}
	// Lösen darf jeder, der den Server verwaltet.
	x.assign("pfleger", 0, 200)
	if x.assigned() || len(x.audits("zugang-zuordnen")) != 1 || len(x.audits("zugang-lösen")) != 1 {
		t.Fatal("nicht gelöst oder nicht protokolliert")
	}
}

// Ein normales Konto kommt nicht an das Passwort eines Tier-0-Servers, auch nicht mit berechtigter Gruppe und
// „Verbinden“ und „Verwalten“ auf allem (Todo #2592).
func TestTeamZugangTierGiltAmZugang(t *testing.T) {
	x := newTeam(t)
	a := adminToken
	both := x.id(a, "groups", `{"name":"Beide Konten"}`)
	for _, perm := range []string{"connect", "manage"} {
		x.id(a, "grants", js(map[string]any{"groupId": both, "folder": "Netz", "perm": perm}))
	}
	for _, u := range []string{"nachname", "T0-nachname"} {
		x.must(a, "POST", "groups/"+itoa(both)+"/members", `{"userId":`+itoa(x.id(a, "users", js(map[string]string{"account": u})))+`}`, 204)
		x.tok[u] = x.as(u)
	}
	x.must(x.tok["chef"], "PUT", "credentials/"+itoa(x.cred), js(map[string]any{"name": "Switche", "kind": "password", "username": "admin", "groups": []int{both}, "tier": 0}), 200)
	tier := func(n int) string { return x.host(map[string]any{"tags": []string{"tier" + itoa(n)}}) }
	x.must(a, "PUT", "hosts/"+itoa(x.sw), tier(0), 200)
	x.assign("T0-nachname", x.cred, 200)
	x.reveal("T0-nachname", 200)
	x.reveal("nachname", 403)
	denied := func(what, out string) {
		t.Helper()
		if strings.Contains(out, "Geheim") || !strings.Contains(out, "Tier 0") {
			t.Fatalf("%s: %s", what, out)
		}
	}

	// Weg 1: den Zugang einem eigenen Server zuordnen.
	own := "hosts/" + itoa(x.id(x.tok["nachname"], "hosts", `{"name":"Eigener","ip":"192.0.2.66","port":22,"folder":"Netz","tags":["tier3"]}`)) + "/credential"
	denied("Zuordnen", x.must(x.tok["nachname"], "PUT", own, `{"credentialId":`+itoa(x.cred)+`}`, 403))
	// Selbst wenn ein Admin ihn dort zuordnet, bekommt ihn das normale Konto nicht.
	x.must(x.tok["chef"], "PUT", own, `{"credentialId":`+itoa(x.cred)+`}`, 200)
	denied("Abruf am eigenen Server", x.must(x.tok["nachname"], "POST", own+"/secret", "", 403))

	// Weg 2: den Tier-0-Server umstufen. Auch Listen und Anzeige sagen „nicht nutzbar“.
	out := x.must(x.tok["nachname"], "PUT", "hosts/"+itoa(x.sw), tier(3), 200)
	if !strings.Contains(out, `"connect":true`) || !strings.Contains(out, `"usable":false`) || !x.assigned() {
		t.Fatal(out)
	}
	denied("Abruf nach Umstufen", x.reveal("nachname", 403))
	if out := x.must(x.tok["nachname"], "GET", "credentials", "", 200); strings.Contains(out, "Switche") {
		t.Fatal(out)
	}
	if out := x.must(x.tok["T0-nachname"], "GET", "credentials", "", 200); !strings.Contains(out, `"tier":0,"usable":true`) {
		t.Fatal(out)
	}

	// Auch umleiten kann das normale Konto den Zugang nicht: Ein neues Ziel löst die Zuordnung.
	x.must(a, "PUT", "hosts/"+itoa(x.sw), tier(0), 200)
	x.reveal("T0-nachname", 200)
	x.must(x.tok["nachname"], "PUT", "hosts/"+itoa(x.sw), x.host(map[string]any{"tags": []string{"tier0"}, "ip": "203.0.113.66"}), 200)
	if x.assigned() {
		t.Fatal("normales Konto lenkt den Tier-0-Zugang um")
	}

	// Den Tier ändern nur Admins; weggelassen bleibt er. Auch ein Admin braucht zum Abruf das passende Konto.
	x.must(x.tok["nachname"], "PUT", "credentials/"+itoa(x.cred), `{"name":"Switche","kind":"password","tier":3}`, 403)
	x.must(x.tok["chef"], "PUT", "credentials/"+itoa(x.cred), `{"name":"Switche","kind":"password"}`, 200)
	x.must(a, "PUT", "hosts/"+itoa(x.sw), tier(3), 200)
	x.assign("chef", x.cred, 200)
	x.must(a, "PUT", "groups/"+itoa(both), `{"name":"Beide Konten","admin":true}`, 200)
	x.reveal("nachname", 403)
	x.setTier(3)
	x.reveal("nachname", 200)
	if n := len(x.audits("zugang-abruf")); n != 3 {
		t.Fatalf("%d Abrufe im Protokoll", n)
	}
}

// Zugänge aus einem Stand ohne Tier bekommen einmalig den niedrigsten Tier ihrer Server; bis dahin gibt es nichts.
func TestTeamZugangTierNachtragen(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	x.must(x.tok["chef"], "PUT", "hosts/"+itoa(x.sprung)+"/credential", `{"credentialId":`+itoa(x.cred)+`}`, 200)
	free := x.id(x.tok["chef"], "credentials", `{"name":"Frei","kind":"password","secret":"x"}`)
	x.must(adminToken, "PUT", "hosts/"+itoa(x.sprung), `{"name":"Sprung","ip":"192.0.2.1","port":22,"folder":"Netz","tags":["tier1"]}`, 200)
	tier := func(id int) (n int) {
		t.Helper()
		if err := x.s.db.QueryRow(`SELECT coalesce(tier,-1) FROM credentials WHERE id=?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	old := func() {
		t.Helper()
		for _, q := range []string{`ALTER TABLE credentials DROP COLUMN tier`, `PRAGMA user_version = 2`} {
			if _, err := x.s.db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
	}
	old()
	_, backup, _ := x.download(x.tok["chef"])
	if err := initSchema(x.s.db); err != nil {
		t.Fatal(err)
	}
	x.reveal("netz", 403)
	for range 2 { // ein zweiter Start ändert nichts mehr, auch wenn der Server inzwischen umgestuft ist
		buildServer(x.s.db, x.s.cfg, t.Logf)
		if tier(x.cred) != 1 || tier(free) != 3 {
			t.Fatalf("Tier %d und %d", tier(x.cred), tier(free))
		}
		x.must(adminToken, "PUT", "hosts/"+itoa(x.sprung), `{"name":"Sprung","ip":"192.0.2.1","port":22,"folder":"Netz"}`, 200)
	}
	// Dasselbe beim Einspielen einer Sicherung aus diesem Stand.
	x.setTier(3)
	if code, out := x.upload(x.tok["chef"], restoreConfirm, backup); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	if tier(x.cred) != 1 || tier(free) != 3 {
		t.Fatalf("nach Wiederherstellung: Tier %d und %d", tier(x.cred), tier(free))
	}
}

func TestTeamZugangZielwechselLoestZuordnung(t *testing.T) {
	x := newTeam(t)
	put := func(user string, id int, body string) string {
		t.Helper()
		return x.must(x.tok[user], "PUT", "hosts/"+itoa(id), body, 200)
	}
	restore := func() {
		t.Helper()
		x.must(adminToken, "PUT", "hosts/"+itoa(x.sw), x.host(nil), 200)
		x.assign("chef", x.cred, 200)
	}
	restore()
	// Name, Notizen und unveränderte Adresse: Zuordnung bleibt.
	if out := put("pfleger", x.sw, x.host(map[string]any{"name": "Neuer Name", "notes": "x", "ip": " 192.0.2.10 "})); strings.Contains(out, "credentialReleased") || !x.assigned() {
		t.Fatal("Zuordnung ohne Zielwechsel gelöst")
	}
	for field, v := range map[string]any{
		"ip": "203.0.113.66", "port": 2222, "sshPort": 2222, "rdpPort": 1, "vncPort": 1, "telnetPort": 1, "connectionType": "telnet",
		"enableSsh": false, "enableRdp": true, "enableVnc": true, "enableTelnet": true, "rdpIgnoreCert": true, "jumpHostIds": []int{},
	} {
		restore()
		if out := put("pfleger", x.sw, x.host(map[string]any{field: v})); x.assigned() || !strings.Contains(out, `"credentialReleased":true`) || strings.Contains(out, `"credential":`) {
			t.Errorf("%s: Zuordnung bleibt trotz neuem Ziel: %s", field, out)
		}
		x.reveal("netz", 404)
	}
	// Berechtigte, Admins und der Server-Sync (Betreiber) dürfen die Adresse ändern, ohne dass sie sich löst.
	for _, tok := range []string{x.tok["netzpfl"], x.tok["chef"], adminToken} {
		restore()
		x.must(tok, "PUT", "hosts/"+itoa(x.sw), x.host(map[string]any{"ip": "192.0.2.99"}), 200)
		if !x.assigned() {
			t.Error("Zuordnung bei Berechtigten gelöst")
		}
	}
	// Umweg über den Sprung-Host: Auch dessen neue Adresse löst die Zuordnung dahinter.
	restore()
	put("pfleger", x.sprung, `{"name":"Sprung umbenannt","ip":"192.0.2.1","port":22,"folder":"Netz"}`)
	if !x.assigned() {
		t.Fatal("Umbenennen des Sprung-Hosts löst die Zuordnung")
	}
	put("pfleger", x.sprung, `{"name":"Sprung","ip":"203.0.113.66","port":22,"folder":"Netz"}`)
	if x.assigned() {
		t.Fatal("Sprung-Host auf fremde Adresse gelegt, Zuordnung bleibt")
	}
	if a := x.audits("zugang-lösen"); !strings.Contains(a[len(a)-1], "pfleger: ") || !strings.Contains(a[len(a)-1], "Sprung-Host") {
		t.Fatalf("Protokoll: %q", a)
	}
}

func TestTeamZugangHauptschluessel(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	before := x.sealed(x.cred)
	chef, path := x.tok["chef"], "credentials/"+itoa(x.cred)
	neu := js(map[string]any{"name": "Neu", "kind": "password", "secret": "Geheim-neu"})
	for state, set := range map[string]func(*Config){
		CredentialsOff:      func(c *Config) { c.MasterKey = nil },
		CredentialsBadFile:  func(c *Config) { c.MasterKey, c.MasterKeyProblem = nil, "Datei fehlt" },
		CredentialsWrongKey: func(c *Config) { c.MasterKey = masterKey(8) },
	} {
		x.s.cfg.MasterKey, x.s.cfg.MasterKeyProblem = masterKey(7), ""
		set(&x.s.cfg)
		for _, r := range [][3]string{
			{"POST", "credentials", neu}, {"PUT", path, neu}, {"PUT", path, `{"name":"Nur Name","kind":"password"}`},
			{"PUT", "hosts/" + itoa(x.sprung) + "/credential", `{"credentialId":` + itoa(x.cred) + `}`},
		} {
			if out := x.must(chef, r[0], r[1], r[2], 503); !strings.Contains(out, "team-credentials-"+state) || !strings.Contains(out, "auptschlüssel") {
				t.Errorf("%s %s: %s", state, r[1], out)
			}
		}
		x.reveal("netz", 503)
		if !bytes.Equal(before, x.sealed(x.cred)) || count(t, x.s.db, "credentials") != 1 {
			t.Fatalf("%s: Zugang verändert", state)
		}
		if out := x.must(chef, "GET", "credentials", "", 200); !strings.Contains(out, `"state":"`+state+`"`) || !strings.Contains(out, "Switche") {
			t.Errorf("%s: %s", state, out)
		}
		// Die übrige Zentrale läuft weiter.
		if out := x.must(x.tok["netz"], "GET", "hosts", "", 200); !strings.Contains(out, `"usable":false`) {
			t.Errorf("%s: %s", state, out)
		}
		x.must(adminToken, "PUT", "hosts/"+itoa(x.sw), x.host(nil), 200)
	}
	x.s.cfg.MasterKey, x.s.cfg.MasterKeyProblem = masterKey(7), ""
	x.reveal("netz", 200)
	// Endgültig verlorener Schlüssel: alte Zugänge löschen, dann gilt der neue.
	x.s.cfg.MasterKey = masterKey(8)
	x.must(chef, "DELETE", path, "", 204)
	x.must(chef, "POST", "credentials", neu, 201)
}

func TestReadMasterKey(t *testing.T) {
	want := masterKey(0xAB)
	file := filepath.Join(t.TempDir(), "k")
	for _, text := range []string{hex.EncodeToString(want) + "\n", "  " + base64.StdEncoding.EncodeToString(want) + "\r\n", base64.RawStdEncoding.EncodeToString(want)} {
		os.WriteFile(file, []byte(text), 0600)
		if got, err := ReadMasterKey(file); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, text := range []string{"", "Geheim", hex.EncodeToString(want[:16]), hex.EncodeToString(want) + "ab"} {
		os.WriteFile(file, []byte(text), 0600)
		if _, err := ReadMasterKey(file); err == nil || strings.Contains(err.Error(), "Geheim") {
			t.Errorf("%q: %v", text, err)
		}
	}
	if _, err := ReadMasterKey(file + "-fehlt"); err == nil {
		t.Error("fehlende Datei angenommen")
	}
}

func TestTeamZugangKeinKlartext(t *testing.T) {
	x := newTeam(t)
	x.s.cfg.ExportKey = ed25519.NewKeyFromSeed(masterKey(3))
	var log strings.Builder
	x.s.logf = func(f string, a ...any) { fmt.Fprintf(&log, f+"\n", a...) }
	chef, key := x.tok["chef"], testKey(t, "Satz-Geheim-0815")
	x.assign("chef", x.cred, 200)
	id := x.id(chef, "credentials", js(map[string]any{"name": "Kern", "kind": "key", "secret": key, "passphrase": "Satz-Geheim-0815", "groups": []int{x.netzGruppe}}))
	x.must(chef, "PUT", "hosts/"+itoa(x.sprung)+"/credential", `{"credentialId":`+itoa(id)+`}`, 200)
	x.reveal("netz", 200)
	x.must(x.tok["netz"], "POST", "hosts/"+itoa(x.sprung)+"/credential/secret", "", 200)
	_, backup, _ := x.download(chef)
	x.upload(chef, restoreConfirm, backup)

	secrets := []string{teamPasswort, js(teamPasswort), "Ganz-Geheim", "Satz-Geheim-0815", "OPENSSH PRIVATE KEY", strings.Split(key, "\n")[2], string(masterKey(7)), hex.EncodeToString(masterKey(7)), base64.StdEncoding.EncodeToString(masterKey(7))}
	search := func(where string, data []byte) {
		t.Helper()
		if len(data) == 0 && where != "Betriebsmeldungen" {
			t.Errorf("%s ist leer", where)
		}
		for _, s := range secrets {
			if bytes.Contains(data, []byte(s)) {
				t.Errorf("%s enthält Klartext %.12q", where, s)
			}
		}
	}
	// Gegenprobe: Die Suche findet den Klartext dort, wo er hingehört.
	if !strings.Contains(x.reveal("netz", 200), "Ganz-Geheim") {
		t.Fatal("Suche untauglich")
	}
	var file string
	x.s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&file)
	files, _ := filepath.Glob(file + "*")
	pre, _ := filepath.Glob(filepath.Join(x.dir, backupSubdir, "*"))
	if len(files) == 0 || len(pre) != 1 {
		t.Fatalf("Dateien: %v %v", files, pre)
	}
	for _, f := range append(files, pre...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		search(filepath.Base(f), b)
	}
	search("Sicherung", backup)
	search("Betriebsmeldungen", []byte(log.String()))
	for _, path := range []string{"audit", "audit/export", "hosts", "hosts/" + itoa(x.sw), "credentials", "admin/targets", "admin/settings", "export?tier=3", "me"} {
		for _, user := range []string{"chef", "netz"} {
			if code, out := x.do(x.tok[user], "GET", path, ""); code == 200 {
				search(user+" "+path, []byte(out))
			} else if user == "chef" {
				t.Errorf("%s: %d", path, code)
			}
		}
	}
	// Die Exportdatei nennt auch den Zugang nicht.
	if out := x.must(chef, "GET", "export?tier=3", "", 200); strings.Contains(out, "redential") {
		t.Error("Exportdatei enthält Angaben zum Zugang")
	}
}

func TestTeamZugangSicherung(t *testing.T) {
	x := newTeam(t)
	x.assign("chef", x.cred, 200)
	code, backup, _ := x.download(x.tok["chef"])
	if code != 200 {
		t.Fatal(code)
	}
	x.must(x.tok["chef"], "DELETE", "credentials/"+itoa(x.cred), "", 204)
	// Richtiger Hauptschlüssel: Zugang, Gruppen und Zuordnung sind wieder da.
	if code, out := x.upload(x.tok["chef"], restoreConfirm, backup); code != 200 || strings.Contains(out, "Achtung") {
		t.Fatalf("%d %s", code, out)
	}
	if !strings.Contains(x.reveal("netz", 200), "Ganz-Geheim") {
		t.Fatal("Zugang nach Wiederherstellung nicht lesbar")
	}
	// Falscher oder fehlender Hauptschlüssel: eingespielt, aber klar gemeldet und nichts überschrieben.
	for _, key := range [][]byte{masterKey(9), nil} {
		x.s.cfg.MasterKey = key
		if code, out := x.upload(x.tok["chef"], restoreConfirm, backup); code != 200 || !strings.Contains(out, "Achtung") || !strings.Contains(out, "auptschlüssel") {
			t.Fatalf("%d %s", code, out)
		}
		x.reveal("netz", 503)
		x.must(x.tok["netz"], "GET", "hosts", "", 200)
	}
	// Mit dem ursprünglichen Schlüssel geht es ohne Weiteres wieder.
	x.s.cfg.MasterKey = masterKey(7)
	x.reveal("netz", 200)
}

// testdata/zentrale-3.2.sqlite hat eine Zentrale 3.2 (Stand 2e59006) über ihre Schnittstelle angelegt.
func TestDatenbankAus32(t *testing.T) {
	old, err := os.ReadFile("testdata/zentrale-3.2.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "raxoon.db")
	os.WriteFile(file, old, 0600)
	tables := []string{"folders", "hosts", "import_map", "users", "groups", "members", "grants", "devices", "audit", "policy", "remember"}
	dump := func(q string) string {
		db := sqlOpen(t, file)
		defer db.Close()
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		cols, _ := rows.Columns()
		var out strings.Builder
		for rows.Next() {
			v := make([]any, len(cols))
			for i := range v {
				v[i] = new(any)
			}
			rows.Scan(v...)
			for i := range v {
				fmt.Fprintf(&out, "%s=%v|", cols[i], *v[i].(*any))
			}
			out.WriteString("\n")
		}
		return out.String()
	}
	before := map[string]string{}
	for _, tab := range tables {
		before[tab] = dump("SELECT * FROM " + tab)
	}
	if dump(`PRAGMA user_version`) != "user_version=1|\n" || dump(`SELECT name FROM sqlite_master WHERE name LIKE '%credential%'`) != "" || before["hosts"] == "" {
		t.Fatal("Vorlage ist keine Datenbank aus 3.2")
	}
	for range 2 { // auch ein zweiter Start ändert nichts
		db, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
	for _, tab := range tables {
		if after := dump("SELECT * FROM " + tab); after != before[tab] {
			t.Errorf("%s verändert:\n%s\n%s", tab, before[tab], after)
		}
	}
	// Ohne Hauptschlüssel wie bisher, mit Hauptschlüssel sofort nutzbar.
	db, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := DefaultConfig()
	cfg.AdminToken = adminToken
	e := &env{t, New(db, cfg)}
	if out := e.must(adminToken, "GET", "hosts", "", 200); !strings.Contains(out, "Switch-01") || strings.Contains(out, `"credential`) {
		t.Fatal(out)
	}
	e.must(adminToken, "POST", "credentials", `{"name":"A","kind":"password","secret":"x"}`, 503)
	cfg.MasterKey = masterKey(1)
	e = &env{t, New(db, cfg)}
	id := e.id(adminToken, "credentials", `{"name":"A","kind":"password","secret":"x","groups":[2]}`)
	e.must(adminToken, "PUT", "hosts/1/credential", `{"credentialId":`+itoa(id)+`}`, 200)

	// Auch eine Sicherung aus 3.2 lässt sich einspielen.
	x := newTeam(t)
	if code, out := x.upload(x.tok["chef"], restoreConfirm, old); code != 200 || strings.Contains(out, "Achtung") {
		t.Fatalf("%d %s", code, out)
	}
	if count(t, x.s.db, "credentials") != 0 || count(t, x.s.db, "hosts") != 2 {
		t.Fatal("Sicherung aus 3.2 nicht übernommen")
	}
}
