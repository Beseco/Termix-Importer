package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"termix-explorer/internal/serversync"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/zentrale"
	"termix-explorer/internal/zentraleupdate"
)

// command führt die Unterbefehle aus: "uebernahme" (einmalig Server aus Termix holen).
func command(args []string) int {
	switch args[0] {
	case "uebernahme":
		return uebernahme(args[1:], os.Getenv, os.Stdout, os.Stderr)
	case "benutzer-anlegen":
		return benutzerAnlegen(args[1:], os.Getenv, os.Stdout, os.Stderr)
	case zentraleupdate.AcceptCommand:
		return updateEinspielen(args[1:], "/data", os.Stdout, os.Stderr)
	case zentraleupdate.AuditCommand:
		return updateProtokoll(args[1:], os.Getenv, os.Stderr)
	case zentraleupdate.BackupCommand:
		return vorUpdateSichern(args[1:], os.Getenv, os.Stderr)
	}
	fmt.Fprintf(os.Stderr, "Unbekannter Befehl %q. Möglich: uebernahme [--schreiben], benutzer-anlegen [--admin] <Konto>, update-einspielen <Datei>\n", args[0])
	return 2
}

const uebernahmeHilfe = `Einmalige Übernahme der Server und Ordner aus Termix in die Zentrale.
Ohne --schreiben nur die Vorschau; es wird nichts geändert.
Zugang zu Termix: TERMIX_URL, TERMIX_API_KEY (und TERMIX_VERIFY_SSL=false nur bei selbst signiertem Zertifikat).
Passwörter und Schlüssel werden nicht übernommen. Ein zweiter Lauf legt nichts doppelt an.`

func uebernahme(args []string, getenv func(string) string, out, errw interface{ Write([]byte) (int, error) }) int {
	write := false
	for _, a := range args {
		switch a {
		case "--schreiben":
			write = true
		default:
			fmt.Fprintln(errw, uebernahmeHilfe)
			return 2
		}
	}
	url, key := strings.TrimSpace(getenv("TERMIX_URL")), strings.TrimSpace(getenv("TERMIX_API_KEY"))
	if url == "" || key == "" {
		fmt.Fprintln(errw, "TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein.\n"+uebernahmeHilfe)
		return 1
	}
	api := termix.New(url, key, !strings.EqualFold(strings.TrimSpace(getenv("TERMIX_VERIFY_SSL")), "false"))
	hosts, err := api.ListHosts()
	if err != nil {
		fmt.Fprintf(errw, "Termix nicht lesbar: %v\n", err)
		return 1
	}
	folders, err := api.ListFolders()
	if err != nil {
		fmt.Fprintf(errw, "Termix-Ordner nicht lesbar: %v\n", err)
		return 1
	}
	dbPath := getenv("RAXOON_DB")
	if dbPath == "" {
		dbPath = "/data/raxoon.db"
	}
	db, err := zentrale.Open(dbPath)
	if err != nil {
		fmt.Fprintf(errw, "Datenbank der Zentrale nicht lesbar: %v\n", err)
		return 1
	}
	defer db.Close()
	ctx := context.Background()
	plan, err := zentrale.PlanTermixImport(ctx, db, hosts, folders)
	if err != nil {
		fmt.Fprintf(errw, "Vorschau fehlgeschlagen: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "Vorschau: %d Server neu, %d schon übernommen, %d verknüpft, %d übersprungen; %d neue Ordner\n",
		plan.Count(zentrale.ImportNew), plan.Count(zentrale.ImportKnown), plan.Count(zentrale.ImportLinked), plan.Count(zentrale.ImportSkipped), len(plan.NewFolders))
	for _, h := range plan.Hosts {
		line := fmt.Sprintf("  %-13s %s", h.Action, h.Name)
		if h.Folder != "" {
			line += "  [" + h.Folder + "]"
		}
		if h.Reason != "" {
			line += "  – " + h.Reason
		}
		fmt.Fprintln(out, line)
	}
	for _, f := range plan.NewFolders {
		fmt.Fprintf(out, "  Ordner neu    %s\n", f)
	}
	for _, w := range plan.Warnings {
		fmt.Fprintf(out, "Hinweis: %s\n", w)
	}
	if !write {
		fmt.Fprintln(out, "Es wurde nichts geschrieben. Zum Übernehmen den Befehl mit --schreiben wiederholen.")
		return 0
	}
	res, err := plan.Apply(ctx, db, "Übernahme aus Termix")
	if err != nil {
		fmt.Fprintf(errw, "Übernahme fehlgeschlagen (nichts geschrieben): %v\n", err)
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(out, "Hinweis: %s\n", w)
	}
	fmt.Fprintf(out, "Übernommen: %d Server neu, %d schon da, %d verknüpft, %d übersprungen, %d Ordner angelegt. Keine Passwörter oder Schlüssel übernommen.\n",
		res.Created, res.Known, res.Linked, res.Skipped, res.FoldersCreated)
	return 0
}

// startSync lässt den Server-Sync im Container der Zentrale mitlaufen (RAXOON_SYNC_CONFIG = Profildatei).
// Er schreibt über die Schnittstelle der Zentrale mit dem Betreiber-Token, auch das Netz bleibt also verschlüsselt.
func startSync(file string, cfg zentrale.Config, cert tls.Certificate) {
	if cfg.AdminToken == "" {
		log.Print("WARNUNG: RAXOON_SYNC_CONFIG ist gesetzt, aber es gibt kein Betreiber-Token – der Server-Sync läuft nicht")
		return
	}
	interval := 15 * time.Minute
	if v := os.Getenv("SYNC_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute {
			log.Printf("WARNUNG: SYNC_INTERVAL ungültig (z. B. 15m, mindestens 1m) – der Server-Sync läuft nicht")
			return
		}
		interval = d
	}
	sum := sha256.Sum256(cert.Certificate[0])
	target := &serversync.CentralTarget{URL: "https://127.0.0.1:8443", Token: cfg.AdminToken, Fingerprint: hex.EncodeToString(sum[:])}
	sc := serversync.Config{Central: target, DataDir: envOr("SYNC_DATA", "/data/sync"), Getenv: os.Getenv}
	go func() {
		time.Sleep(2 * time.Second) // erst den Server hochkommen lassen
		serversync.Serve(context.Background(), sc, serversync.ServeOptions{Name: "Server-Sync", Path: file, Interval: interval, Once: os.Getenv("SYNC_ONCE") == "1", Status: os.Getenv("SYNC_STATUS") != "0"}, log.Writer())
	}()
	log.Printf("Server-Sync läuft mit: Profile aus %s, alle %s, Ziel ist die Zentrale selbst", file, interval)
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
