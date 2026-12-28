package main

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"termix-explorer/internal/zentrale"
	"termix-explorer/internal/zentraleupdate"
)

// trial ist der Probelauf nach einem Update: Bis der Starter die neue Fassung freigibt, werden nur Anfragen aus dem
// Container beantwortet. So kann niemand etwas ändern, das bei einer Rückkehr zur alten Fassung verloren ginge.
func trial(h http.Handler, in io.Reader, passed, aborted func()) http.Handler {
	var open atomic.Bool
	go func() {
		line, _ := bufio.NewReader(io.LimitReader(in, 64)).ReadString('\n')
		if line != zentraleupdate.TrialPassed+"\n" {
			aborted()
			return
		}
		passed()
		open.Store(true)
	}()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !open.Load() && !zentrale.IsLocal(r) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, `{"error":"Die Zentrale wird gerade aktualisiert. Bitte in einer Minute erneut versuchen."}`)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func auditUpdate(db *sql.DB, detail string) {
	if err := zentrale.AuditUpdate(context.Background(), db, detail); err != nil {
		log.Printf("WARNUNG: Protokolleintrag zum Update fehlgeschlagen: %v", err)
	}
}

const updateHilfe = `Update-Paket über die Konsole einspielen (sonst über Raxoon):
  /server update-einspielen <Datei im Container>
Die Zentrale prüft Unterschrift, Version und System, sichert die Datenbank und wechselt von selbst.
Startet die neue Fassung nicht richtig, kehrt sie zur bisherigen zurück.`

func updateEinspielen(args []string, dataDir string, out, errw io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintln(errw, updateHilfe)
		return 2
	}
	key, err := zentraleupdate.Key()
	if err != nil {
		fmt.Fprintln(errw, err)
		return 1
	}
	f, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintf(errw, "Datei nicht lesbar: %v\n", err)
		return 1
	}
	defer f.Close()
	h, err := zentraleupdate.NewStore(dataDir).Accept(f, key, version)
	if err != nil {
		fmt.Fprintf(errw, "Abgelehnt: %v. Es wurde nichts verändert.\n", err)
		detail := "über die Konsole abgelehnt: " + err.Error()
		if h.Version != "" {
			detail = "Version " + h.Version + " " + detail
		}
		updateProtokoll([]string{detail}, func(k string) string {
			if k == "RAXOON_DB" {
				return filepath.Join(dataDir, "raxoon.db")
			}
			return ""
		}, errw)
		return 1
	}
	fmt.Fprintf(out, "Version %s angenommen. Die Zentrale wechselt jetzt von %s; der Fortschritt steht im Protokoll (docker compose logs).\n", h.Version, version)
	return 0
}

// updateProtokoll schreibt eine Meldung zum Update ins Protokoll. Ohne Datenbank wird keine angelegt.
func updateProtokoll(args []string, getenv func(string) string, errw io.Writer) int {
	if len(args) != 1 {
		return 2
	}
	dbPath := getenv("RAXOON_DB")
	if dbPath == "" {
		dbPath = "/data/raxoon.db"
	}
	_, err := os.Stat(dbPath)
	if err == nil {
		var db *sql.DB
		if db, err = zentrale.Open(dbPath); err == nil {
			defer db.Close()
			err = zentrale.AuditUpdate(context.Background(), db, args[0])
		}
	}
	if err != nil {
		fmt.Fprintf(errw, "WARNUNG: Protokolleintrag zum Update fehlgeschlagen: %v\n", err)
		return 1
	}
	return 0
}

// vorUpdateSichern ruft der Starter bei angehaltener Zentrale auf.
func vorUpdateSichern(args []string, getenv func(string) string, errw io.Writer) int {
	if len(args) != 1 {
		return 2
	}
	dbPath := getenv("RAXOON_DB")
	if dbPath == "" {
		dbPath = "/data/raxoon.db"
	}
	db, err := zentrale.Open(dbPath)
	if err == nil {
		defer db.Close()
		err = zentrale.BackupTo(context.Background(), db, args[0])
	}
	if err != nil {
		fmt.Fprintf(errw, "Sicherung vor dem Update fehlgeschlagen: %v\n", err)
		return 1
	}
	return 0
}
