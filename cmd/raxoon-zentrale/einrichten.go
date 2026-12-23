package main

import (
	"context"
	"fmt"
	"strings"

	"termix-explorer/internal/zentrale"
)

const benutzerHilfe = `Benutzer für die erste Einrichtung anlegen (ohne Anmeldung, direkt in der Datenbank).
  raxoon-zentrale benutzer-anlegen [--admin] [--ohne-passwort] <Konto>
--admin          macht das Konto zum Verwalter (Gruppe „Zentrale-Betreiber“, wird bei Bedarf angelegt)
--ohne-passwort  kein Startpasswort setzen (sonst im Passwortmodus: neues Startpasswort, wird einmal angezeigt)
Das Konto ohne Domäne angeben (z. B. mustermann). Gibt es das Konto schon, bleibt es erhalten;
im Passwortmodus bekommt es ein neues Startpasswort (so lässt sich auch ein vergessenes Passwort zurücksetzen).`

func benutzerAnlegen(args []string, getenv func(string) string, out, errw interface{ Write([]byte) (int, error) }) int {
	admin, noPassword, account := false, false, ""
	for _, a := range args {
		switch {
		case a == "--admin":
			admin = true
		case a == "--ohne-passwort":
			noPassword = true
		case strings.HasPrefix(a, "-") || account != "":
			fmt.Fprintln(errw, benutzerHilfe)
			return 2
		default:
			account = a
		}
	}
	if account == "" {
		fmt.Fprintln(errw, benutzerHilfe)
		return 2
	}
	// Ein Startpasswort braucht nur der Passwortmodus (Standard). Im AD-Modus prüft das AD das Passwort.
	mode := strings.ToLower(strings.TrimSpace(getenv("RAXOON_AUTH")))
	password := !noPassword && (mode == "" || mode == zentrale.AuthPassword)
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
	res, err := zentrale.SetupUser(context.Background(), db, account, admin, password)
	if err != nil {
		fmt.Fprintf(errw, "Fehler: %v\n", err)
		return 1
	}
	if res.Created {
		fmt.Fprintf(out, "Benutzer %q angelegt.\n", res.Account)
	} else {
		fmt.Fprintf(out, "Benutzer %q gab es schon.\n", res.Account)
	}
	if res.Admin {
		if res.GroupNew {
			fmt.Fprintf(out, "Gruppe %q (Verwalter) angelegt.\n", zentrale.AdminGroup)
		}
		if res.Promoted {
			fmt.Fprintf(out, "ACHTUNG: Die Gruppe %q war keine Verwaltergruppe und ist es jetzt.", zentrale.AdminGroup)
			if len(res.OtherMembers) > 0 {
				fmt.Fprintf(out, " Weitere Mitglieder, die dadurch Verwalter wurden: %s.", strings.Join(res.OtherMembers, ", "))
			}
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "%q ist Mitglied von %q und darf die Zentrale in Raxoon verwalten.\n", res.Account, zentrale.AdminGroup)
	}
	if res.StartPasswd != "" {
		fmt.Fprintf(out, "Startpasswort: %s\n(Wird nur jetzt angezeigt. Nach der ersten Anmeldung in Raxoon unter „Zentrale verwalten“ → Benutzer ändern.)\n", res.StartPasswd)
		if !res.Created {
			fmt.Fprintln(out, "Laufende Anmeldungen dieses Kontos bleiben bis zum Neustart der Zentrale gültig – bei Verdacht auf Missbrauch `docker compose restart` ausführen.")
		}
	} else if mode == zentrale.AuthLDAP {
		fmt.Fprintln(out, "AD-Modus: Anmeldung in Raxoon mit dem AD-Passwort dieses Kontos.")
	}
	return 0
}
