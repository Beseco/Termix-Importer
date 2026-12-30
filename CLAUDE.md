# Termix Explorer



## Arbeitsweise mit Klaus
- Der Projektplan steht in `PLAN.md`. Aufgaben dort abhaken bzw. den Status-Tag ändern.
- Größere Änderungen auf einem Branch `klaus/<kurzbeschreibung>`; Merge nach `main` nur nach Freigabe.
- Wenn ein Test durch den User nötig ist: konkrete Checkliste ausgeben und auf Antwort warten.

## Projektwissen
- **Go-Version:** Die `go`-Zeile in `go.mod` nennt immer die neueste Fassung der Reihe (z. B. `go 1.26.12`); genau diese nimmt die Release-Aktion (`setup-go` v5 beachtet keine `toolchain`-Zeile). `tools/vorabpruefung.sh` bricht ab, wenn sie veraltet ist oder `govulncheck`/`npm audit` erreichbare Lücken melden. Meldet ein Docker-Lauf „go.mod requires go >= …“, das Image neu laden: `docker pull golang:1.26` (auch `golang:1.26-alpine`).
- **Technik:** Go 1.26 + Wails 2.17 + React/Vite (Fluent UI 2). Windows-Programm (`TermixExplorer.exe`); Quellcode liegt im Hauptordner (`app.go`, `internal/`, `frontend/`, `cmd/termix-sync`). Versionsnummer in `app.go` und `wails.json`.
- **Sprache:** Deutsch (Oberfläche, Doku, Commit-Nachrichten, Logbuch).
- **Alte Version:** Termix Importer 1.x (Python) wurde entfernt, liegt im Tag `v1-final`.
- **Releases** nur durch den Menschen: Tag `v2.*` pushen → GitHub-Action baut die EXE. Die Update-Adressen (`git.lrafs.net/beubl/Termix-Explorer`, GitHub `Beseco/Termix-Importer`) und die Versionsnummer nicht eigenmächtig ändern – laufende Explorer suchen dort. Tags nie selbst pushen. Freigabe nur per Klaus-Knopf „Version veröffentlichen“ (Code-Reiter; Versionsquelle `app.go`, Abgleich `wails.json`; Aktion „Raxoon – Release (v2.* und v3.*)“); Hochladen zu GitHub nur per `git_push_request` – nie selbst pushen oder Tags setzen.
- **git.lrafs.net** ist intern und von der Klaus-VM aus nicht erreichbar.
- **Speichern- und Auswahlfenster** nur über `askSave`/`askOpen`/`askOpenFiles`/`askFolder` (`dialogs.go`): Die App-Sperre verdeckt Windows-Fenster nicht.
- **Frontend bauen:** `cd frontend && npm ci && npm run build`.
- **Go-Tests nur per Docker** (das Hauptpaket braucht Windows/WebKit und baut unter Linux nicht, nur `./internal/...`):
  `docker run --rm --volumes-from klaus -w /projects/termix-explorer golang:1.26 sh -c "mkdir -p frontend/dist && touch frontend/dist/index.html && go test ./internal/..."`
  `frontend/dist` danach nicht committen (steht in `.gitignore`).
- **Test-Zentrale nie mit `--volumes-from klaus` starten:** Sie schreibt fest nach `/data` (Datenbank, Zertifikat, Exportschlüssel) und damit in Klaus’ Datenordner. Stattdessen nur den Projektordner einbinden: `docker run --rm -v /srv/klaus/projects/termix-explorer:/src:ro -w /src golang:1.26 …` (vorher im Container `mkdir -p /data`).
- **Testskripte mit eigenem Docker-Netz nacheinander starten** (`test-schluessel.sh`, `test-teamzugaenge.sh` …): Auf der Klaus-VM ist meist nur noch ein Netzbereich 172.x frei. Ein zweites Netz bekommt 192.168.32.x, und dort erreichen sich die Container nicht („no route to host“, Stand 2026-12-26).
- **Tests des Hauptpakets** (`*_test.go` im Hauptordner) laufen unter Linux mit `CGO_ENABLED=0` und `go test -overlay`: im Overlay `updates.go` durch eine Kopie mit leerem `syscall.SysProcAttr{}` ersetzen (nur diese Zeile ist Windows-eigen). Sie laufen sonst erst bei der Veröffentlichung auf GitHub.
- **Ordner in Termix** haben „ / “ als Trenner. Termix prüft beim Umbenennen nicht, ob das Ziel existiert, und legt Ordner zusammen (doppelte Einträge mit eigenen Zugangsdaten). Alte Namen mit `\` nie still umbenennen: `termix.PlanOldFolders`/`RenameOldFolders` nach Rückfrage; Entscheidungen stehen in `asked_folders.json`.

### Anmeldeprofile (Stand 2026-12-19)
- Die Profilwahl am Host steht in Termix als **Tag `anmeldung:<Name>`** (Paket `internal/logins`). Bewusst ein Tag: Termix verwirft Tags beim Speichern nie (Explorer, Weboberfläche, Sync), und sie sind kein Geheimnis. Nicht in Notizen oder `Raw`-Felder verlegen.
- Profile selbst: `%APPDATA%\TermixExplorer\logins.json` (pro Windows-Benutzer). Passwörter nur im Secret-Store (`login/<name>`, ohne Profil `hostlogin/<proto>/<id>`), nie in Termix. Profile mit „Speichern verboten“ lesen und schreiben den Secret-Store nicht; beim Speichern der Liste werden alte Einträge gelöscht.
- Wird am Host ein Profil gewählt, schickt `UpdatePayloadWithAuth` `authType: none` und `password: ""`, damit kein Host-Passwort in Termix bleibt. Sonst gilt weiter: Geheimnisse nur mitschicken, wenn neu eingegeben (`secretKeys`).
- Persönliche SSH-Schlüssel (Anmeldeart `key`): je Profil eine DPAPI-Datei `keys/<KeyID>.key` (`internal/logins/keys.go`, `internal/dpapi`), nie im Secret-Store (2560-Byte-Grenze). Die `KeyID` in `logins.json` ist kein Geheimnis und bleibt beim Umbenennen; `SaveLoginProfiles` löscht Schlüssel ohne passendes Profil. Keine Funktion gibt den Schlüssel an die Oberfläche. `Target.KeyOnly`: weder SSH-Agent noch `~/.ssh` werden versucht. Prüfen: `tools/test-schluessel.sh` (echte SSH-Server), `frontend/tests/schluessel.cjs`.
- Wiki-Vorlage: `docs/wiki/Anmeldeprofile.md` (auch Bitwarden-SSH-Agent).

### Fensterbibliothek und Protokoll
- `third_party/go-webview2` ist eine angepasste Kopie (per `replace`): Das Original beendet Raxoon bei jedem Fokusfehler. Bei Wails-Updates `RAXOON.md` dort lesen.
- Protokoll: `%APPDATA%\Raxoon\raxoon.log` (Entsperren, WebView2-Fehler, Abstürze). Nie Geheimnisse hineinschreiben. Fehlt am Ende „normal beendet“, wurde Raxoon durch einen Fehler beendet.
- `internal/rdphost/host.cs` übersetzt nur Windows (Release-Aktion und `pruefung-windows.yml`); die eingecheckte EXE ist älter.

### Verbindungsaufbau
- Jeder Schritt hat eine Zeitgrenze (`internal/sshterm/guard.go`, `DefaultLimits`). Neue blockierende Aufrufe nur über `await` bzw. `guard.enter`. Der SSH-Agent (Bitwarden) antwortet gesperrt gar nicht.
- SSH-Agent (`internal/sshterm/agent.go`): Pipe nur überlappend öffnen (`openPipe`) und `agent.NewClient` nie eine Verbindung mit `Close` geben. Sonst liest die Bibliothek im Hintergrund weiter, und Windows hält die Signieranfrage zurück, bis abgebrochen wird. Wine bildet das nicht nach, `TestAgentWriteNeverWaitsForRead` schon. Prüfen: `tools/test-bitwarden.sh`.
- `runtime.MessageDialog` mit `QuestionDialog` liefert unter Windows immer „Yes“/„No“, eigene Knopftexte werden ignoriert.
- Oberflächentests: `frontend/tests/*.cjs` nach `npm run build` mit dem Playwright-Image (`mcr.microsoft.com/playwright`), Verbinden: `verbinden.cjs`.

### VNC
- `internal/vnc` meldet sich selbst am Server an (ohne Passwort oder VNC-Passwort) und reicht noVNC im Tab eine Verbindung ohne Anmeldung weiter: Das Passwort gelangt nie in die Oberfläche. Kein lokaler Port, alles über Wails-Events (`vnc:data`, `vnc:closed`) und `VNCWrite`.
- Alles von noVNC wird Nachricht für Nachricht gelesen (`messageLen`), damit die App-Sperre nur Eingaben verwirft. Bringt ein noVNC-Update neue Nachrichtentypen, dort ergänzen, sonst endet die Sitzung mit „Unerwartete Daten der Anzeige“.
- noVNC wertet die Versionszeile nur aus, wenn sie als eigene Nachricht kommt (`Session.Run`).
- Prüfen: `frontend/tests/vnc.cjs` (nachgebauter Server), `tools/test-vnc.sh` (TigerVNC, x11vnc und Sprung-Host im Container). Lizenzhinweis: `DRITTANBIETER.md`.

### Administrator-Konsole
- Raxoon startet die eigene EXE per `runas` im Hilfsmodus `admin-konsole` (in `main.go` vor allem anderen); Protokoll und Prüfungen in `internal/localshell/admin.go`, Windows-Teil in `admin_windows.go`. Der Hilfsmodus bekommt nur die Kennung einer Konsole, nie Pfad oder Befehl.
- Die Pipe dürfen nur Administratoren öffnen; beide Seiten prüfen Prozess, Programmpfad und Windows-Sitzung. Das Einmal-Geheimnis geht über die Pipe, in der Befehlszeile steht nur sein SHA-256.
- Bekanntes Restrisiko (wie bei `sudo` von Windows im selben Fenster): Programme desselben Benutzers können dem Raxoon-Fenster Tasten schicken. Steht in `docs/wiki/Lokale-Konsole.md`.
- Prüfen: `tools/test-adminkonsole.sh` (echte Pipe und Prozesse in Wine), `frontend/tests/adminkonsole.cjs`.

### Serveransicht und Live-Zustand
- `internal/livestate`: festes, nur lesendes Skript (`script.sh`, geht über die Eingabe an `/bin/sh`), Auswertung in `Parse`. Nie Serverdaten einsetzen; neue Befehle müssen in `TestScriptOnlyReads` erlaubt werden. Werte nie speichern, protokollieren oder an die Zentrale senden.
- Eine Verbindung je Ansicht (`LiveOpen`/`LiveRefresh`/`LiveClose` in `hostview.go`). Prüfen: `frontend/tests/serveransicht.cjs`, `tools/test-live.sh` (echte SSH-Server).
- Die Ansicht lässt kurz nach dem Öffnen Klicks durch (`fresh` in `HostView.tsx`), sonst träfe der zweite Klick eines Doppelklicks die Ansicht.

### Windows-Bau vorab prüfen
Das Windows-Programm lässt sich auf der Test-VM ohne Windows und ohne cgo übersetzen (Wails nutzt WebView2). Vor jeder Veröffentlichung wiederholen; zuerst Frontend bauen (`cd frontend && npm ci --include=dev && npm run build`), damit `frontend/dist` echt eingebettet wird:
`docker run --rm --volumes-from klaus -w /projects/termix-explorer -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 golang:1.26 sh -c "go build -buildvcs=false -trimpath -ldflags '-s -w -H windowsgui' -tags desktop,production -o /tmp/te.exe . && ls -l /tmp/te.exe && go vet -buildvcs=false -tags desktop,production ./... && go test -c -o /dev/null ./internal/..."`
Stand 2026-12-19: EXE ca. 25,8 MB, `go vet` ohne Meldung. Das ersetzt nicht den echten Lauf auf Windows (Start, WebView2).

### Testprogramm bauen
`tools/testprogramm-paket.sh <Version> <Version des Probe-Updates>` nach dem Commit: baut aus einer Kopie des Commits samt Vorab-Prüfung, die Versionsnummer im Repo bleibt unverändert. Zentrale und Probe-Update tragen einen Wegwerfschlüssel, gehören also zusammen und gelten nur für den Test.

### Team-Zugänge (Zentrale)
- `internal/zentrale/teamkeys.go` (Verschlüsselung) und `teamzugaenge.go` (Regeln); Schnittstelle: Konzept, Abschnitt 7. Das Geheimnis verlässt die Zentrale nur über `revealCredential`, nie in Listen, Meldungen oder Protokollen.
- Neue Wege, die Server ändern, müssen in derselben Transaktion vorher `guardCredentials` aufrufen; neue Verbindungsfelder gehören in `sameTarget`. Sonst lässt sich ein Team-Passwort an eine fremde Adresse umleiten.
- Ob jemand einen Zugang benutzen darf, entscheidet nur `credentialRights.denied` (Gruppe **und** Tier des Zugangs, `credentials.tier`). Nie nur die Gruppe oder den Tier-Tag des Servers prüfen: Den Tag darf jeder ändern, der den Server verwaltet.
- Die Datenbank hat nur eine Verbindung: In einer Transaktion nie `s.db` oder `s.audit` benutzen (hängt), sondern `auditTo` und Funktionen mit `querier`.
- `testdata/zentrale-3.2.sqlite` stammt aus einer echten Zentrale 3.2; nicht neu erzeugen.
- Tests von `internal/zentrale` mit `--tmpfs /tmp:exec,mode=1777` starten: 15 statt 100 Sekunden (in vier Teilen gleichzeitig).
- In Raxoon: `teamlogin.go`. Neue Verbindungswege holen den Zugang über `teamLogin` und verbinden nur zu `team.Host` aus der Antwort, nie zum Server aus der geladenen Liste. Fehler laufen über `teamFailure`/`teamRefused` (Code `team-login`), nie still auf eine andere Anmeldung ausweichen.
- Prüfen: `tools/test-teamzugaenge.sh` (echte Zentrale und SSH-Server), `frontend/tests/teamzugaenge.cjs`.
- Oberfläche: Mehrere Kästchen nie in ein Fluent-`Field` setzen (alle bekommen dieselbe Kennung, ein Klick auf den Namen trifft das erste). Stattdessen `Choices` in `AdminPage.tsx`.

### Update der Zentrale
- `/server` im Image ist der Starter (`cmd/raxoon-starter`), `/raxoon-zentrale` das Programm. Paketformat, Schlüssel und Ablage: `internal/zentraleupdate`; Ablauf: `cmd/raxoon-zentrale/README.md`, Abschnitt „Starter und Update-Pakete“.
- `internal/zentraleupdate/vertrag.go` nie ändern: Alte Starter starten neue Programme. Neue Tabellen in `HealthPath` (`handleHealth`) aufnehmen; Hintergrundarbeiten der Zentrale erst nach der Freigabe starten (`started` in `main.go`).
- Der geheime Release-Schlüssel liegt nur im GitHub-Secret `RAXOON_RELEASE_KEY` und beim User. Nie in Klaus, Repo oder Protokoll. Der öffentliche steht in `release.pub`; fehlt er, bricht die Veröffentlichung ab. Tests nur mit Wegwerfschlüssel (`RAXOON_TEST_UPDATE_KEY`).
- Hochladen aus Raxoon: `central_update.go`, `internal/hoststore/update.go` (`WaitUpdate` erkennt den Neustart daran, dass die alte Sitzung nicht mehr gilt), Oberfläche `CentralUpdateTab.tsx`, Test `frontend/tests/zentraleupdate.cjs`.
- Prüfen: `tools/test-update-zentrale.sh` (echte Container, knapp zwei Minuten; `NUR=defekt` für einzelne Abläufe).

### Sync-Ziel
- Der Sync am PC (Oberfläche und `sync`-Befehl) schreibt bei `HostSource == central` über `hoststore.SyncTarget` in die Zentrale, sonst nach Termix (`service.go`, `syncTarget`). Host-IDs gelten nur am jeweiligen Speicherort: Der Sync-Stand liegt je Ziel unter `store.StateKey`, und ein Plan wird nur am Ziel seiner Vorschau ausgeführt.
- Der `sync`-Befehl nutzt die gemerkte Anmeldung an der Zentrale bewusst nicht (sie ist erst nach dem Entsperren erlaubt).
