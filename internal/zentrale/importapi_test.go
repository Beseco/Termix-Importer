package zentrale

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

const importBody = `{"hosts":[
 {"id":1,"name":"web","ip":"10.0.0.1","port":22,"username":"root","folder":"Server / Linux","tags":["tier2"],"notes":"Web",
  "password":"geheim-pw","key":"geheim-key","keyPassword":"geheim-kp","sudoPassword":"geheim-sudo","rdpPassword":"geheim-rdp","socks5Password":"geheim-socks","passphrase":"geheim-pp"},
 {"id":2,"name":"alt","ip":"10.0.0.3","port":22,"username":"root","folder":"Alt\\Server"}],
 "folders":["Server","Server / Linux","Alt\\Server"]%s}`

func importEnv(t *testing.T) (*env, *server, string, string) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	ctx := context.Background()
	chef, err := SetupUser(ctx, s.db, "chef", true, true)
	if err != nil {
		t.Fatal(err)
	}
	kol, err := SetupUser(ctx, s.db, "kollege", false, true)
	if err != nil {
		t.Fatal(err)
	}
	eigenePasswoerter(t, s.db)
	_, ct := e.pwLogin("chef", chef.StartPasswd)
	_, kt := e.pwLogin("kollege", kol.StartPasswd)
	return e, s, ct, kt
}

func TestImportAPI(t *testing.T) {
	e, s, chef, kollege := importEnv(t)
	body := func(grants string) string { return strings.Replace(importBody, "%s", grants, 1) }

	// Nicht-Verwalter und ohne Anmeldung: kein Zugriff.
	for _, tok := range []string{kollege, ""} {
		for _, p := range []string{"admin/import/plan", "admin/import/apply"} {
			code, _ := e.do(tok, "POST", p, body(""))
			if code != 403 && code != 401 {
				t.Fatalf("%s ohne Verwalterrecht: %d", p, code)
			}
		}
	}
	if code, _ := e.do(kollege, "POST", "admin/import/plan", body("")); code != 403 {
		t.Fatalf("Nicht-Verwalter muss 403 bekommen, war %d", code)
	}

	// Vorschau schreibt nichts.
	var plan ImportPlan
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/plan", body(""), 200)), &plan)
	if plan.Count(ImportNew) != 2 || len(plan.OldFolders) == 0 || len(plan.NewFolders) == 0 {
		t.Fatalf("Vorschau: %+v", plan)
	}
	if count(t, s.db, "hosts") != 0 || count(t, s.db, "folders") != 0 || count(t, s.db, "import_map") != 0 {
		t.Fatal("Vorschau hat geschrieben")
	}

	// Gruppe für Freigaben.
	gid := e.id(chef, "groups", `{"name":"Linux-Team"}`)
	grants := `,"grants":[{"folder":"Server / Linux","group_id":` + strconv.Itoa(gid) + `,"right":"connect"},{"folder":"Server","group_id":` + strconv.Itoa(gid) + `,"right":"manage"}]`
	var out struct {
		Result ImportResult
		Plan   ImportPlan
	}
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/apply", body(grants), 200)), &out)
	if out.Result.Created != 2 || out.Result.GrantsCreated != 2 || count(t, s.db, "hosts") != 2 || count(t, s.db, "grants") != 2 {
		t.Fatalf("Übernahme: %+v hosts=%d grants=%d", out.Result, count(t, s.db, "hosts"), count(t, s.db, "grants"))
	}
	// Alter Ordner mit „\“ bleibt unverändert und wird gemeldet.
	var n int
	s.db.QueryRow(`SELECT count(*) FROM folders WHERE path=?`, `Alt\Server`).Scan(&n)
	if n != 1 || len(out.Plan.OldFolders) != 1 {
		t.Fatalf("alter Ordner: %d %+v", n, out.Plan.OldFolders)
	}

	// Geheimnisse landen nie in der Datenbank.
	rows, _ := s.db.Query(`SELECT data FROM hosts`)
	for rows.Next() {
		var d string
		rows.Scan(&d)
		if strings.Contains(d, "geheim") {
			t.Fatalf("Geheimnis in der Datenbank: %s", d)
		}
	}
	rows.Close()

	// Zweiter Lauf: nichts doppelt, auch keine Freigabe.
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/apply", body(grants), 200)), &out)
	if out.Result.Created != 0 || out.Result.Known != 2 || out.Result.GrantsCreated != 0 ||
		count(t, s.db, "hosts") != 2 || count(t, s.db, "grants") != 2 {
		t.Fatalf("zweiter Lauf: %+v", out.Result)
	}

	// Protokolleintrag mit Verwalter und Zahlen.
	var actor, detail string
	s.db.QueryRow(`SELECT actor, detail FROM audit WHERE action='termix-übernahme' ORDER BY id LIMIT 1`).Scan(&actor, &detail)
	if actor != "chef" || !strings.Contains(detail, "2 neu") || !strings.Contains(detail, "2 Freigaben") {
		t.Fatalf("Protokoll: %q %q", actor, detail)
	}
}

func TestImportAPIUnbekannteGruppe(t *testing.T) {
	e, s, chef, _ := importEnv(t)
	grants := `,"grants":[{"folder":"Server","group_id":999,"right":"connect"}]`
	code, out := e.do(chef, "POST", "admin/import/apply", strings.Replace(importBody, "%s", grants, 1))
	if code != 400 || !strings.Contains(out, "Gruppe Nr. 999") || !strings.Contains(out, "nichts übernommen") {
		t.Fatalf("%d %s", code, out)
	}
	if count(t, s.db, "hosts") != 0 || count(t, s.db, "folders") != 0 || count(t, s.db, "import_map") != 0 || count(t, s.db, "grants") != 0 {
		t.Fatal("trotz Fehler geschrieben")
	}
	// Falsches Recht und unbekannter Ordner ebenso.
	gid := e.id(chef, "groups", `{"name":"G"}`)
	for _, g := range []string{
		`{"folder":"Server","group_id":` + strconv.Itoa(gid) + `,"right":"root"}`,
		`{"folder":"Gibt es nicht","group_id":` + strconv.Itoa(gid) + `,"right":"connect"}`,
	} {
		code, out := e.do(chef, "POST", "admin/import/apply", strings.Replace(importBody, "%s", `,"grants":[`+g+`]`, 1))
		if code != 400 || !strings.Contains(out, "nichts übernommen") || count(t, s.db, "hosts") != 0 {
			t.Fatalf("%s: %d %s", g, code, out)
		}
	}
}

func TestImportAPIFehler(t *testing.T) {
	e, _, chef, _ := importEnv(t)
	for _, b := range []string{`kein json`, `{}`, `{"hosts":[]}`} {
		if code, out := e.do(chef, "POST", "admin/import/plan", b); code != 400 || !strings.Contains(out, "error") {
			t.Fatalf("%q: %d %s", b, code, out)
		}
	}
	big := `{"hosts":[{"id":1,"ip":"1.1.1.1","notes":"` + strings.Repeat("x", importMaxBody) + `"}]}`
	if code, out := e.do(chef, "POST", "admin/import/plan", big); code != 413 || !strings.Contains(out, "zu groß") {
		t.Fatalf("zu groß: %d %.200s", code, out)
	}
}
