# Raxoon (bisher Termix Explorer)

**Alle Server, Switches und Web-Oberflächen an einem Ort – mit der Anmeldung aus Termix, ohne Passwort-Zettel.**

Raxoon (bisher „Termix Explorer“) ist ein Windows-Programm für [Termix](https://github.com/Termix-SSH/Termix): Hosts im Baum durchsuchen,
per Doppelklick per SSH oder RDP verbinden (als Tab, wie im Remote Desktop Manager), Dateien per SFTP übertragen und
die Hostliste automatisch aus VMware, Proxmox, RDM, CSV oder einem Netzwerk-Scan befüllen.
Eine einzelne `Raxoon.exe` – keine Installation, keine Adminrechte.

| | |
|---|---|
| ⬇️ **Download** | [Neueste Version auf git.lrafs.net](https://git.lrafs.net/beubl/Termix-Explorer/releases/latest) (intern) · [GitHub-Releases](https://github.com/Beseco/Termix-Importer/releases) |
| 📖 **Wiki / Anleitung** | [git.lrafs.net/beubl/Termix-Explorer/wiki](https://git.lrafs.net/beubl/Termix-Explorer/wiki) |
| 🚀 **Erste Schritte** | [Installation und Einrichtung](https://git.lrafs.net/beubl/Termix-Explorer/wiki/Erste-Schritte) |
| ⚖️ **Umstieg vom RDM** | [Vergleich mit Remote Desktop Manager](https://git.lrafs.net/beubl/Termix-Explorer/wiki/Vergleich-mit-RDM) |
| ❓ **Fragen** | [FAQ](https://git.lrafs.net/beubl/Termix-Explorer/wiki/FAQ) |

> Wiki und Download auf git.lrafs.net sind nur intern erreichbar.

## Was es kann

- **Verbinden ohne Umwege** – SSH im eingebauten Terminal, RDP eingebettet als Tab (funktioniert auch mit
  Credential Guard), Sprunghosts, Schnellsuche mit **Strg+K**, Favoriten.
- **Eine Hostliste für alle** – die Hosts liegen in Termix; was du an Termix-Rollen freigibst, sehen deine
  Kolleginnen und Kollegen sofort in ihrem Explorer.
- **Web-Oberflächen** von Switches, iLO, Firewalls direkt am Host – als Tab oder eigenes Fenster.
- **Dateien (SFTP)** – hoch- und herunterladen, auch per Drag & Drop aus dem Windows-Explorer.
- **Tiers** – Explorer auf Tier 0/1/2 einstellen und nur die Geräte dieses Tiers sehen und prüfen;
  „Nur erreichbare“ zeigt, was von diesem PC (z. B. einem Jump-Host) wirklich erreichbar ist.
- **Sync aus der Quelle** – VMware vCenter/ESXi, Proxmox (VMs und Container), RDM-Export, CSV, nmap.
  Immer mit Vorschau; regelmäßig entweder zentral als Docker-Container neben Termix (neue VMs tauchen von selbst
  auf, gelöschte werden markiert statt gelöscht) oder über die Windows-Aufgabenplanung.
- **Offline-Betrieb** – fällt Termix aus, arbeitet der Explorer mit der zuletzt geladenen Liste weiter.
- **Sicher** – App-Sperre mit Windows Hello, Geheimnisse bleiben in Termix bzw. im Windows-Anmeldeinformationsspeicher.
- **Aktualisiert sich selbst** – neue Versionen kommen von git.lrafs.net (sonst GitHub), mit Prüfsummen-Kontrolle.

Alle Details stehen unten unter „Funktionen im Detail“ und im
[Wiki](https://git.lrafs.net/beubl/Termix-Explorer/wiki/Funktionen).

## Schnellstart

1. `Raxoon.exe` von der [Release-Seite](https://git.lrafs.net/beubl/Termix-Explorer/releases/latest) laden und starten.
2. Unter **Einstellungen** die Termix-Adresse und deinen API-Key eintragen.
3. Optional **Installieren** klicken – kopiert die App in dein Benutzerprofil und legt einen Startmenü-Eintrag an.

## Funktionen im Detail

**Hosts & Sitzungen** (Aufbau wie im Remote Desktop Manager)
- **Schnellsuche Strg+K** (im SSH-Terminal Strg+Umschalt+K): Host oder Web-Oberfläche tippen, Enter verbindet,
  Alt+Enter im eigenen Fenster. Ohne Suchbegriff: Favoriten und zuletzt verwendete Verbindungen.
- **Favoriten**: Stern neben dem Host im Baum (erscheint beim Überfahren), Stern-Knopf in der Übersicht (auch für
  mehrere Hosts), Kontextmenü, Schnellsuche oder Hosts auf „Favoriten“ ziehen. Ordner „Favoriten“ steht immer
  ganz oben im Baum — pro PC gespeichert.
- **Dateien (SFTP)** für SSH-Hosts (Kontextmenü): Ordner durchsuchen, Hoch- und Herunterladen mit Fortschritt
  (Dateien und ganze Ordner, auch per Drag & Drop aus dem Windows-Explorer), Ordner anlegen, umbenennen, löschen.
  Gleiche Anmeldung, Sprunghosts und Host-Schlüssel-Prüfung wie das Terminal; Übertragungen laufen über
  `.part`-Dateien, abgebrochene Übertragungen hinterlassen keine halben Dateien.
- **Filter nach Erreichbarkeit** (Trichter im Baumkopf bzw. „Alle Zustände“ in der Übersicht): nur erreichbare,
  nur nicht erreichbare oder nur unbekannte Hosts.
- **Erreichbarkeit**: Punkt vor jedem Host — grün erreichbar, rot offline, grau unbekannt. Quelle ist die
  Statusprüfung von Termix; Hosts ohne Termix-Prüfung werden (abschaltbar) per TCP-Verbindung zum Port von
  diesem PC geprüft. Aktualisierung alle 30 s, auch als Spalte in der Übersicht.
- **Navigationsbaum**: Ordner und Hosts in einem Baum, natürliche Sortierung, Suche, Pfeiltasten/Enter,
  Kontextmenüs, Drag & Drop von Hosts auf Ordner, Markierung offener Sitzungen
- **Sitzungen als Tabs im Hauptbereich** (Doppelklick/Enter auf einen Host):
  - **Anmeldung wie in Termix konfiguriert**: Credential (dessen Benutzername, außer „Benutzernamen
    überschreiben“ ist gesetzt), vom Ordner/den Standards geerbtes Credential, am Host gespeichertes Passwort oder
    SSH-Schlüssel (mit Passphrase), bei geteilten Hosts die freigegebene Anmeldung; RDP nutzt die RDP-Anmeldung
    des Hosts inkl. Domäne. Termix löst die Geheimnisse serverseitig auf (`/host/db/host/:id/password`).
  - **Sprunghosts** (Jump-Hosts) aus Termix werden genutzt — jeder mit seiner eigenen Termix-Anmeldung.
  - **SSH** im eingebauten Terminal (xterm.js). Ohne Anmeldedaten in Termix: ssh-agent bzw. Schlüssel aus
    `%USERPROFILE%\.ssh`, sonst Passwortabfrage im Tab. Unbekannte Host-Schlüssel werden mit Fingerabdruck bestätigt (`known_hosts` im
    Datenordner, `~/.ssh/known_hosts` wird mitgelesen), geänderte abgewiesen. Strg+Umschalt+C/V bzw. Rechtsklick
    zum Kopieren/Einfügen. Tab und Umschalt+Tab gehen an die Shell (Autovervollständigung), nicht an die Fokus-Navigation der App.
  - **RDP** über das Remote-Desktop-Steuerelement von Windows (ActiveX, wie im Remote Desktop Manager), gehostet
    vom kleinen Hilfsprogramm `TermixRdpHost.exe` (Quelle: `internal/rdphost/host.cs`, in der EXE enthalten). Das
    Passwort aus Termix wird direkt übergeben (`ClearTextPassword`, per stdin — nie auf der Kommandozeile). Das
    funktioniert auch mit **Credential Guard**, unter dem Windows gespeicherte Anmeldedaten für RDP ablehnt, und
    ohne .rdp-Datei (keine Warnung „Unbekannte Remoteverbindung“). Die Sitzung passt sich der Tab-Größe an;
    Hosts per IP werden über ihren DNS-Namen verbunden, wenn Reverse- und Forward-Lookup übereinstimmen.
  - **VNC** als eigener Tab (noVNC), auch ohne Termix und über Sprunghosts, mit Maus, Tastatur und Zwischenablage. Die Anmeldung
    macht Raxoon selbst: ohne Passwort oder mit VNC-Passwort. VNC ist nicht verschlüsselt, der Tab weist darauf hin
    (siehe `docs/wiki/VNC.md`).
  - **Lokale Konsole** über das „+“: PowerShell, PowerShell 7 oder Eingabeaufforderung, auf Wunsch als Administrator (Windows fragt
    nach, Raxoon selbst bleibt ohne erhöhte Rechte, siehe `docs/wiki/Lokale-Konsole.md`).
  - Sitzungen bleiben beim Wechsel zu Sync/Einstellungen offen; Telnet öffnet das Termix-Webterminal.
- Alternativ (Einstellung): Sitzungen in eigenen Fenstern — Windows Terminal/PowerShell/cmd bzw. Remote Desktop
- **Web-Oberflächen** aus dem Termix-Plugin „Web Endpoint“ (z. B. Switch-, iLO-, Firewall-GUI): im Baum unter dem
  Host, im Kontextmenü und im Host-Editor pflegbar (gespeichert in Termix, für alle Admins sichtbar). Seiten, die
  Einbetten erlauben und ein gültiges Zertifikat haben, öffnen als Tab — sonst in einem Edge-App-Fenster
  (ohne Adressleiste, mit dem eigenen Edge-Profil). Tunnel-Endpunkte öffnen den Host in Termix.
- **Termix selbst** öffnet als App-Fenster (Termix verbietet das Einbetten) — Navigation oder Einstellungen → Termix.
- Übersichtstabelle (gefiltert auf den gewählten Ordner) mit Suche, Typ-Filter, Sortierung, Mehrfachauswahl
- Bearbeiten im Seitenpanel (F2) — Passwörter, Schlüssel, Jump-Hosts und alle übrigen Termix-Einstellungen bleiben erhalten
- Verschieben, Löschen, Ordner umbenennen/auflösen, Export als Termix-Import-JSON, „In Termix öffnen“

**Sicherheit / App-Sperre**
- Gesperrt beim Start, sobald Windows den Bildschirm sperrt, nach einstellbarer Inaktivität (Standard 15 min)
  und per Schloss-Knopf. Der Sperrbildschirm verdeckt alles, auch eingebettete RDP-Fenster; Sitzungen laufen weiter.
- Entsperren mit **Windows Hello** (PIN, Fingerabdruck, Gesicht), sonst mit dem **Windows-Anmeldedialog**: Windows
  prüft das Kennwort (`LogonUser`), es muss das eigene Konto sein, das Kennwort wird sofort verworfen. Nach drei
  Fehlversuchen steigende Wartezeit (Schutz vor Kontosperrung durch Raten).
- In einer **Remotedesktop-Sitzung** (Homeoffice) oder wenn Windows Hello kein Gerät findet, fragt die App
  automatisch das Windows-Kennwort ab; „Stattdessen mit Windows-Kennwort entsperren“ geht jederzeit.
- Im gesperrten Zustand verweigert auch das Backend Hostliste und Verbindungen.

**Tiers, Erreichbarkeit, Freigabe**
- **Tier:** Ein Tag aus „tier“ und einer Ziffer (`tier0`, `Tier 1`, `tier-2`), ordnet einen Host einem Tier zu. In der
  Hostübersicht wählt man pro PC ein Tier; angezeigt und geprüft werden dann nur dessen Hosts. „Tier zuweisen…“
  (Werkzeugleiste/Kontextmenü) ersetzt den Tier-Tag der Auswahl, andere Tags bleiben; „0“ wird zu `tier0`.
- **Nur erreichbare:** prüft jeden Host per TCP von diesem PC aus (nicht den Termix-Status, der die Sicht des
  Termix-Servers zeigt) und blendet nicht erreichbare aus — gedacht für Tier-Jump-Hosts.
- **Freigeben…:** gibt die markierten Hosts an Termix-Rollen frei; alle Rollenmitglieder sehen sie dann in ihrem
  Explorer. Freigaben entfernt man in der Termix-Weboberfläche.

**Offline-Betrieb**
- **Termix nicht erreichbar** (z. B. Ausfall des Rechenzentrums): Nach jedem erfolgreichen Laden speichert der
  Explorer die Hostliste in `%APPDATA%\Raxoon\hosts-cache.bin` — ohne Kennwörter, per DPAPI nur für
  den eigenen Windows-Benutzer lesbar. Antwortet der Server nicht innerhalb von 3 s, erscheint diese Liste mit
  „Offline – Stand von …“; „Erneut verbinden“ wechselt zurück, sobald Termix wieder da ist.
- **Lokale Hostdatei (ohne Termix)**, z. B. für Tier-Jump-Hosts ohne Verbindung zum Termix-Server:
  In der Hostübersicht „Als Offline-Hostliste exportieren“ (Auswahl oder alle; ohne Kennwörter und ohne Notizen, da diese Datei unverschlüsselt ist), die Datei auf den Jump-Host
  kopieren (auch UNC-Pfad möglich) und dort unter Einstellungen → Hostquelle „Lokale Hostdatei“ wählen.
  Im Dateimodus spricht der Explorer Termix nie an. Minimalbeispiel für eine Datei von Hand:
  `{"version":1,"hosts":[{"name":"srv01","ip":"10.0.0.1","port":22,"connectionType":"ssh","username":"admin","folder":"Tier0"}]}`
- Ohne Termix werden Kennwörter beim Verbinden abgefragt (SSH im Terminal-Tab, RDP im RDP-Tab; RDP im eigenen
  Fenster öffnet `mstsc`, das selbst fragt). SSH-Schlüssel und ssh-agent funktionieren wie sonst.
- Grenzen offline: kein Bearbeiten/Verschieben/Löschen, kein Sync, keine Web-Oberflächen über den Termix-Tunnel,
  kein Termix-Webterminal; Sprunghosts nur mit SSH-Schlüssel (deren Kennwörter liegen in Termix).

**Verteilung und Updates**
- „Installieren“ (Einstellungen) kopiert den Explorer nach `%LOCALAPPDATA%\Programs\Raxoon` und legt einen
  Startmenü-Eintrag an — ohne Adminrechte.
- Beim Start wird nach einer neueren Version gesucht (abschaltbar): zuerst auf git.lrafs.net
  (`beubl/Termix-Explorer`), dann auf GitHub. Gewinnt die neueste Version; bei gleicher Version die interne Quelle,
  weil die Firewall EXE-Downloads von GitHub sperrt. „Jetzt aktualisieren“ lädt sie (bei Fehler von der anderen
  Quelle), prüft die SHA-256-Summe, ersetzt die EXE und startet neu.
- **Release erstellen:** Version in `app.go` (und `wails.json`) erhöhen, committen, Tag pushen:
  `git tag v2.8.0 && git push origin v2.8.0` — der Workflow `.github/workflows/release-v2.yml` testet, baut und
  veröffentlicht `Raxoon.exe` samt Prüfsumme – und dieselbe Datei zusätzlich als `TermixExplorer.exe` (+ Prüfsumme), weil noch installierte Termix-Explorer-2.x nur unter diesem Namen nach Updates suchen. Danach dieselbe Version auf git.lrafs.net bereitstellen
  (GitHub-Actions erreicht den internen Server nicht): `GITEA_TOKEN` setzen (Recht `write:repository`) und
  `pwsh tools/publish-gitea.ps1 -Tag v2.8.0` (aus dem Repo-Hauptordner) — baut den Tag, pusht ihn nach `lrafs` und lädt beide EXE-Namen + Prüfsummen hoch.

**Sync** (Quelle → Termix)
- Profile für vCenter/ESXi, Proxmox (QEMU + LXC, API-Token oder Passwort), RDM-Export (JSON/CSV), CSV, nmap-Scan
- **Vorschau vor jeder Änderung**: neu / ändern / nicht mehr in Quelle / unverändert — Einträge einzeln abwählbar
- Abgleich über eine **stabile Quell-ID** (VMware-UUID, Proxmox-VMID, RDM-ID …): Umbenennungen und IP-Wechsel
  werden als Änderung erkannt, nicht als neuer Host
- Ordner-Zuordnung Quellordner → Termix-Ordner, Standardordner, Credential pro Zielordner
- Shared-Credential-Modell: jeder Admin hat in Termix ein Credential gleichen Namens
- Freigabe neuer Hosts an Rollen, zusätzliche Tags
- Hosts, die in der Quelle verschwinden: behalten oder (nach Bestätigung) löschen
- Verlauf aller Läufe mit Fehlerdetails

**Automatisierung**
```
Raxoon.exe sync "vCenter Produktion"            # abgleichen
Raxoon.exe sync "vCenter Produktion" -dry-run   # nur anzeigen
Raxoon.exe sync "Proxmox" -delete-orphans       # verschwundene Hosts löschen (Profil-Einstellung „löschen“)
Raxoon.exe profiles                             # Profile auflisten
```
Exit-Codes: 0 = ok, 1 = Fehler, 2 = Teilfehler — geeignet für die Windows-Aufgabenplanung.

**Zentraler Sync (Docker)** — unabhängig von einem PC, als Container neben Termix
1. Profil im Explorer einrichten und mit „Quelle abfragen (Vorschau)“ prüfen. Für Proxmox ein API-Token mit
   Leserechten verwenden.
2. In Termix einen eigenen Benutzer „sync“ mit API-Key anlegen. Neue Hosts gehören diesem Benutzer — damit das Team
   sie sieht, im Profil **„Neue Hosts teilen mit“** die Rolle(n) eintragen (der Export warnt, wenn das fehlt).
3. Sync-Seite → „Alle Profile für den Server exportieren…“. Die Datei (ohne Passwörter/Tokens; Ordner nur beim
   Anlegen, verschwundene Hosts markieren) auf den Server als `termix-sync/profiles.json` neben die
   `docker-compose.yml` von Termix kopieren und für den Container lesbar machen (`chmod 644`).
4. Image bauen: `docker build -t termix-sync https://git.lrafs.net/beubl/Termix-Explorer.git#v2.12.0:v2` (ab v2.13: ohne `:v2`)
   (ist das Repo privat: einmal `git clone`, dann `docker build -t termix-sync Termix-Explorer`).
5. Den angezeigten Compose-Ausschnitt einfügen (Vorlage: `internal/serversync/docker-compose.example.yml`), die
   Geheimnisse in die `.env` daneben schreiben, `docker compose up -d termix-sync`, Ergebnis mit
   `docker logs -f termix-sync`.

**Sicherheit:** Die Profildatei legt fest, an welchen Server der Sync die Passwörter schickt. Deshalb darf nur ein Admin
sie ändern (Besitzer `root`, `0644`; die `.env` mit `0600`). Der Termix-Benutzer „sync“ bekommt nur die Rechte, die er
für den Abgleich braucht. Details im Wiki unter „Zentraler Sync“, Abschnitt „Wer darf die Profildatei ändern?“.
Jeder Lauf schreibt je Profil eine Zeile „<Profil>: verbinde mit <Host> (Quelle …)“ ins Log – diese Host-Zeile gelegentlich prüfen, damit eine Umleitung auffällt.

| Variable | Bedeutung |
|---|---|
| `TERMIX_URL`, `TERMIX_API_KEY` | Termix-Adresse (im Compose-Netz intern) und API-Key des Sync-Benutzers |
| `TERMIX_VERIFY_SSL` | `false` für selbst signierte Zertifikate (Standard `true`) |
| `SYNC_INTERVAL` | Takt, z. B. `15m` (Standard), mindestens `1m` |
| `SYNC_ONCE=1` | nur ein Lauf (Test), Exit-Code 0 / 2 bei Fehlern |
| `SYNC_<PROFIL>_TOKEN` / `_PASSWORD` | Geheimnis je Profil; Profilname groß, Sonderzeichen → `_` („Proxmox Süd“ → `SYNC_PROXMOX_S_D_TOKEN`) |

Verhalten: sofort ein Lauf, dann im Takt; eine Logzeile je Profil („12 Geräte, 1 neu, 0 geändert, 2 markiert“).
Der Container **löscht nie** — Hosts, die in der Quelle fehlen, bekommen den Tag `nicht-in-quelle` und verlieren
ihn wieder, wenn sie zurückkommen. Von Hand verschobene Hosts und von Hand gesetzte Tags bleiben erhalten; ein
Tier-Tag aus der Quelle (z. B. Proxmox-Tag `tier1`) ersetzt den bisherigen. Die Profildatei wird bei jedem Lauf neu
gelesen — nach einem neuen Export ist kein Neustart nötig.

**Proxmox-Quelle:** Abfrage über `/cluster/resources` (ein Aufruf für den ganzen Cluster). Ordner = Proxmox-Pool
(ohne Pool „Proxmox“), Migrationen zwischen Nodes verschieben nichts. Proxmox-Tags werden übernommen. Die Kennung
ist `Clustername + VMID` — egal, über welchen Node abgefragt wird; Sync-Stände älterer Versionen werden übernommen.
Ausgeschaltete VMs und VMs ohne IP (kein Guest-Agent) gelten weiter als vorhanden — sie werden weder angelegt
noch markiert. Das Token braucht Leserecht auf `/` (für `/cluster/status`), sonst bricht die Abfrage mit klarer
Meldung ab. **Umstieg von 2.11:** Ordner-Zuordnungen, die auf Node-Namen lauten, greifen nicht mehr (Quellordner ist
jetzt der Pool) — vor dem ersten Sync mit 2.12 die Vorschau ansehen oder „Ordner nur beim Anlegen setzen“ einschalten.

## Daten & Sicherheit

| Was | Wo |
|---|---|
| Einstellungen, Profile, Sync-Zustand, Verlauf | `%APPDATA%\Raxoon\*.json` |
| API-Key, vCenter-/Proxmox-Passwörter, Tokens | Windows-Anmeldeinformationsspeicher (`Raxoon/…`, alte Einträge `TermixExplorer/…` werden weiter gefunden) |

Beim ersten Start von Raxoon wird der Datenordner `%APPDATA%\TermixExplorer` (Einstellungen, Anmeldeprofile,
Offline-Kopie, gemerkte Ordner-Entscheidungen, Favoriten) nach `%APPDATA%\Raxoon` **kopiert**; der alte Ordner und die
alten Einträge im Anmeldeinformationsspeicher bleiben unverändert (eine alte Version läuft notfalls weiter).
Ein altes Termix-Explorer-Programm, das sich selbst aktualisiert, landet in Raxoon: Beim ersten Start zieht es nach
`%LOCALAPPDATA%\Programs\Raxoon\Raxoon.exe` um und ersetzt die Startmenü-Verknüpfung.

Beim ersten Start werden Einstellungen und Profile aus Termix Importer 1.x (`~/.termix-importer.json`,
`~/.termix-explorer-profiles.json`) übernommen; die alten Dateien bleiben unverändert.
Verbindungen zu Termix, vCenter und Proxmox gehen direkt (am System-Proxy vorbei).

`RAXOON_HOME=<Ordner>` (früher `TERMIX_EXPLORER_HOME`, gilt weiter; ebenso `RAXOON_PAGE`, `RAXOON_EMBEDTEST` usw.) nutzt einen getrennten Datenordner mit eigenem Namensraum im
Anmeldeinformationsspeicher — z. B. für eine zweite Termix-Instanz oder Tests.
`RAXOON_PAGE` öffnet beim Start eine Seite (`hosts`, `sync`, `sync/preview`, `history`, `settings`)
oder mit `hosts/open:<Host-ID>` direkt eine Sitzung. `RAXOON_EMBEDTEST=1` zusammen mit
`RAXOON_PAGE=hosts/embedtest` prüft das Einbetten von Fenstern ohne RDP-Server (bettet die Zeichentabelle ein).

## Entwicklung

Voraussetzungen: Go mindestens in der Fassung aus `go.mod` (Download: go.dev/dl), Node.js ≥ 20, Wails CLI v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`).

```
wails dev                                   # Entwicklung mit Hot-Reload
wails build -trimpath -ldflags "-s -w"      # → build/bin/Raxoon.exe
go test ./...                               # Tests (Engine, Quellen, Store, API-Integration)
go run ./tools/mocktermix                   # Termix-Attrappe mit Demo-Hosts auf 127.0.0.1:8899 (Key: tmx_demo)
```

Aufbau:

| Pfad | Inhalt |
|---|---|
| `internal/termix` | Host-Modell und REST-Client |
| `internal/sources` | VMware (govmomi), Proxmox, RDM, CSV, nmap |
| `internal/engine` | Sync-Plan (Abgleich, Änderungen) und Ausführung |
| `internal/store` | Einstellungen, Profile, Zustand, Verlauf, v1-Migration |
| `internal/secrets` | Windows-Anmeldeinformationsspeicher |
| `internal/sshterm` | SSH-Sitzungen fürs eingebaute Terminal (Anmeldekette, Host-Schlüssel) |
| `internal/rdpembed` | Einbetten fremder Fenster in den Tab (Win32) |
| `internal/rdphost` | RDP-Hilfsprogramm (C#, ActiveX); neu bauen mit `go generate ./internal/rdphost` |
| `internal/applock` | App-Sperre: Zustand, Windows-Sperre/Inaktivität, Windows Hello bzw. Windows-Anmeldung |
| `internal/web` | Einbett-Prüfung von Web-Seiten, Edge-App-Fenster |
| `internal/update` | Update-Prüfung (git.lrafs.net, dann GitHub-Releases), Selbstaktualisierung, Installationsort |
| `internal/filexfer` | Dateiübertragung (SFTP): Auflisten, Up-/Download, Ordner, Löschen |
| `internal/reach` | Erreichbarkeitsprüfung per TCP (parallel, zwischengespeichert) |
| `internal/connect` | Externe Clients: Windows Terminal/OpenSSH, mstsc |
| `internal/termixmock` | In-Memory-Termix für Tests und `tools/mocktermix` |
| `internal/serversync`, `cmd/termix-sync` | Zentraler Sync im Container: Exportformat, Läufe, Programm (`Dockerfile`) |
| `app.go`, `cli.go`, `service.go` | Anbindung an die Oberfläche bzw. Kommandozeile |
| `frontend/` | React + Fluent UI 2 |

Termix-API-Besonderheiten (aus dem Termix-Quellcode):
- `POST /host/bulk-import` erkennt bestehende Hosts an **IP + Port + Benutzer** — deshalb aktualisiert der Sync
  bestehende Hosts per `PUT /host/db/host/:id` und verschiebt per `PATCH /host/bulk-update` (Fallback auf `PUT`
  für ältere Termix-Versionen).
- `PUT` ersetzt den ganzen Host; der Explorer sendet daher das vollständige Objekt ohne Geheimnisse zurück —
  Termix behält gespeicherte Passwörter/Schlüssel, wenn sie fehlen.

## Termix Importer 1.x

Das frühere Python-Tool wurde aus dem Repository entfernt. Termix Importer 1.x liegt im Tag `v1-final`
(`git checkout v1-final`) und wird nicht mehr weiterentwickelt.

## Lizenz

MIT – siehe [LICENSE](LICENSE).
