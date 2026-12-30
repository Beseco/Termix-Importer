package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"termix-explorer/internal/zentrale"
	"termix-explorer/internal/zentraleupdate"
)

func TestProbelaufNurVonInnen(t *testing.T) {
	db, err := zentrale.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api := zentrale.New(db, zentrale.Config{Version: "3.4.0"})
	ask := func(h http.Handler, path, from string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	const inside, outside = "127.0.0.1:5000", "172.18.0.1:5000"

	in, out := io.Pipe()
	passed := make(chan bool, 1)
	h := trial(api, in, func() { passed <- true }, func() { passed <- false })
	if c := ask(h, "/api/v1/info", outside); c != 503 {
		t.Errorf("Probelauf von außen: %d", c)
	}
	if c := ask(h, zentraleupdate.HealthPath, inside); c != 200 {
		t.Errorf("Selbstprüfung: %d", c)
	}
	io.WriteString(out, zentraleupdate.TrialPassed+"\n")
	if !<-passed {
		t.Fatal("Freigabe nicht erkannt")
	}
	for i := 0; ask(h, "/api/v1/info", outside) != 200; i++ {
		if i > 100 {
			t.Fatal("nach der Freigabe weiter gesperrt")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Die Selbstprüfung bleibt von außen unsichtbar.
	if c := ask(h, zentraleupdate.HealthPath, outside); c != 404 {
		t.Errorf("Selbstprüfung von außen: %d", c)
	}

	in, out = io.Pipe()
	trial(api, in, func() { passed <- true }, func() { passed <- false })
	out.Close()
	if <-passed {
		t.Error("Ende des Starters gilt als Freigabe")
	}

	db.Exec("DROP TABLE hosts")
	if c := ask(api, zentraleupdate.HealthPath, inside); c != 503 {
		t.Errorf("kaputte Datenbank gilt als gesund: %d", c)
	}
}

func TestSicherungVorUpdateUndNeuereDatenbank(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "raxoon.db")
	env := func(k string) string {
		if k == "RAXOON_DB" {
			return file
		}
		return ""
	}
	target := filepath.Join(dir, "sicherungen", "vor-update.sqlite")
	if c := vorUpdateSichern([]string{target}, env, io.Discard); c != 0 {
		t.Fatal("Sicherung fehlgeschlagen")
	}
	if c := vorUpdateSichern([]string{target}, env, io.Discard); c == 0 {
		t.Error("vorhandene Sicherung überschrieben")
	}
	db, err := zentrale.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec("PRAGMA user_version = 9999")
	db.Close()
	if db, err := zentrale.Open(target); err == nil {
		db.Close()
		t.Error("Datenbank einer neueren Zentrale wird geöffnet")
	}
}

func TestUpdateProtokoll(t *testing.T) {
	file := filepath.Join(t.TempDir(), "raxoon.db")
	env := func(string) string { return file }
	if c := updateProtokoll([]string{"x"}, env, io.Discard); c == 0 {
		t.Error("ohne Datenbank gemeldet")
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("leere Datenbank angelegt")
	}
	db, err := zentrale.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if c := updateProtokoll([]string{"über die Konsole abgelehnt: kein Paket"}, env, io.Discard); c != 0 {
		t.Fatal("nicht geschrieben")
	}
	var n int
	if db.QueryRow(`SELECT count(*) FROM audit WHERE action='update' AND detail LIKE '%Konsole abgelehnt%'`).Scan(&n); n != 1 {
		t.Fatal("fehlt im Protokoll")
	}
}
