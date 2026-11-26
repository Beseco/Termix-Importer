# Termix Explorer 2

Windows-Programm zur Verwaltung von [Termix](https://github.com/Termix-SSH/Termix)-Hosts und zum Abgleich mit
VMware vSphere, Proxmox VE, Remote Desktop Manager, CSV-Dateien und Netzwerk-Scans.

Eine einzelne `TermixExplorer.exe` (Go + WebView2, Fluent-2-Oberfläche) — keine Laufzeit, keine Installation.

## Funktionen

**Hosts**
- **Verbinden per Doppelklick** (oder Enter): SSH im Windows Terminal / PowerShell / cmd über das OpenSSH von
  Windows, RDP über Remote Desktop (`mstsc`) mit Benutzer, Domäne und Port aus Termix. Hosts mit Termix-Credential
  nutzen dessen Benutzernamen. Passwörter fragt das jeweilige Programm ab, SSH-Schlüssel aus `%USERPROFILE%\.ssh`
  greifen automatisch. VNC/Telnet öffnen das Termix-Webterminal.
- Ordnerbaum mit Unterordnern und Host-Anzahl, Drag & Drop von Hosts auf Ordner
- Tabelle mit Suche, Typ-Filter, Sortierung, Mehrfachauswahl und Kontextmenü
- Bearbeiten im Seitenpanel (F2) — Passwörter, Schlüssel, Jump-Hosts und alle übrigen Termix-Einstellungen bleiben erhalten
- Verschieben, Löschen, Ordner umbenennen/auflösen, Export als Termix-Import-JSON, „In Termix öffnen“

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
TermixExplorer.exe sync "vCenter Produktion"            # abgleichen
TermixExplorer.exe sync "vCenter Produktion" -dry-run   # nur anzeigen
TermixExplorer.exe sync "Proxmox" -delete-orphans       # verschwundene Hosts löschen (Profil-Einstellung „löschen“)
TermixExplorer.exe profiles                             # Profile auflisten
```
Exit-Codes: 0 = ok, 1 = Fehler, 2 = Teilfehler — geeignet für die Windows-Aufgabenplanung.

## Daten & Sicherheit

| Was | Wo |
|---|---|
| Einstellungen, Profile, Sync-Zustand, Verlauf | `%APPDATA%\TermixExplorer\*.json` |
| API-Key, vCenter-/Proxmox-Passwörter, Tokens | Windows-Anmeldeinformationsspeicher (`TermixExplorer/…`) |

Beim ersten Start werden Einstellungen und Profile aus Termix Explorer 1.x (`~/.termix-importer.json`,
`~/.termix-explorer-profiles.json`) übernommen; die alten Dateien bleiben unverändert.
Verbindungen zu Termix, vCenter und Proxmox gehen direkt (am System-Proxy vorbei).

`TERMIX_EXPLORER_HOME=<Ordner>` nutzt einen getrennten Datenordner mit eigenem Namensraum im
Anmeldeinformationsspeicher — z. B. für eine zweite Termix-Instanz oder Tests.

## Entwicklung

Voraussetzungen: Go ≥ 1.26, Node.js ≥ 20, Wails CLI v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`).

```
wails dev                                   # Entwicklung mit Hot-Reload
wails build -trimpath -ldflags "-s -w"      # → build/bin/TermixExplorer.exe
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
| `internal/termixmock` | In-Memory-Termix für Tests und `tools/mocktermix` |
| `app.go`, `cli.go`, `service.go` | Anbindung an die Oberfläche bzw. Kommandozeile |
| `frontend/` | React + Fluent UI 2 |

Termix-API-Besonderheiten (aus dem Termix-Quellcode):
- `POST /host/bulk-import` erkennt bestehende Hosts an **IP + Port + Benutzer** — deshalb aktualisiert der Sync
  bestehende Hosts per `PUT /host/db/host/:id` und verschiebt per `PATCH /host/bulk-update` (Fallback auf `PUT`
  für ältere Termix-Versionen).
- `PUT` ersetzt den ganzen Host; der Explorer sendet daher das vollständige Objekt ohne Geheimnisse zurück —
  Termix behält gespeicherte Passwörter/Schlüssel, wenn sie fehlen.
