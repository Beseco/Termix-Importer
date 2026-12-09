# Termix Explorer

**Alle Server, Switches und Web-Oberflächen an einem Ort – mit der Anmeldung aus Termix, ohne Passwort-Zettel.**

Termix Explorer ist ein Windows-Programm für [Termix](https://github.com/Termix-SSH/Termix): Hosts im Baum durchsuchen,
per Doppelklick per SSH oder RDP verbinden (als Tab, wie im Remote Desktop Manager), Dateien per SFTP übertragen und
die Hostliste automatisch aus VMware, Proxmox, RDM, CSV oder einem Netzwerk-Scan befüllen.
Eine einzelne `TermixExplorer.exe` – keine Installation, keine Adminrechte.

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

Die vollständige Funktionsliste mit allen Details steht in [`v2/README.md`](v2/README.md) und im
[Wiki](https://git.lrafs.net/beubl/Termix-Explorer/wiki/Funktionen).

## Schnellstart

1. `TermixExplorer.exe` von der [Release-Seite](https://git.lrafs.net/beubl/Termix-Explorer/releases/latest) laden und starten.
2. Unter **Einstellungen** die Termix-Adresse und deinen API-Key eintragen.
3. Optional **Installieren** klicken – kopiert die App in dein Benutzerprofil und legt einen Startmenü-Eintrag an.

## Für Entwickler

Quellcode, Aufbau und Build-Anleitung: [`v2/README.md`](v2/README.md#entwicklung).
Release erstellen: Version erhöhen, Tag pushen (GitHub-Workflow), dann `pwsh v2/tools/publish-gitea.ps1 -Tag vX.Y.Z`
für den internen Server.

## Termix Importer 1.x

Das frühere Python-Tool liegt weiterhin im Repository (`src/`), wird aber nicht mehr weiterentwickelt.
Seine Dokumentation: [`docs/v1/README.de.md`](docs/v1/README.de.md) · [English](docs/v1/README.md).

## Lizenz

MIT – siehe [LICENSE](LICENSE).
