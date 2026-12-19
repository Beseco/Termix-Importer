# Zentraler Sync als Docker-Container – Design

Stand: 2026-12-09 · Branch `feat/server-sync` · Zielversion 2.12.0

## Warum

Das Team stellt in den nächsten Wochen von VMware auf Proxmox um. Neue VMs sollen automatisch in Termix (und damit im
Explorer) auftauchen. Heute geht das nur über `TermixExplorer.exe sync <Profil>` in der Windows-Aufgabenplanung eines
Clients – also nur, solange dieser PC läuft. Der Sync soll stattdessen zentral als eigener Container neben dem
Termix-Container auf dem Linux-Server laufen.

## Ziele

- Ein Container `termix-sync` gleicht in festem Takt (Standard 15 min) alle eingerichteten Profile mit Termix ab.
- Neue VMs werden angelegt, geänderte (Name, IP, Typ) aktualisiert, neue Hosts an die Rollen des Profils freigegeben.
- In der Quelle gelöschte VMs werden **nur markiert**, nie gelöscht (Entscheidung des Nutzers).
- Profile werden weiter im Explorer eingerichtet und getestet (Vorschau) und von dort für den Server exportiert.
- Keine Geheimnisse in Dateien: Termix-API-Key und Proxmox-/vCenter-Passwörter/Tokens kommen aus Umgebungsvariablen.

## Nicht-Ziele

- Keine Statusseite, kein Port, keine Steuerung des Containers aus dem Explorer (Weg B, später möglich).
- Kein ereignisgesteuerter Sync über Proxmox-Hooks (Weg C, verworfen).
- Kein Löschen von Hosts durch den Container – auch wenn das Profil „löschen“ eingestellt hat.

## Anti-Ziele (wäre trotz „funktioniert“ ein Fehlschlag)

- Der Sync macht Handarbeit der Admins im Takt rückgängig (verschobene Hosts springen zurück, Tier-Tags verschwinden).
- Neue VMs landen in Termix, sind aber für niemanden im Explorer sichtbar.
- Ein Wechsel des Proxmox-Nodes, über den abgefragt wird, oder eine VM-Migration erzeugt Dubletten oder Massenänderungen.

## Ansätze

| Weg | Beschreibung | Bewertung |
|---|---|---|
| **A – Sync-Dienst im Container** | Eigenes Linux-Programm aus demselben Go-Code (engine, sources, termix, store kompilieren bereits für Linux), Profile als Datei, Geheimnisse per Umgebung, Takt im Programm. | **Gewählt.** Wenig neuer Code, gleiche Logik wie in der App, ein Container mehr in der bestehenden Compose-Datei. |
| B – A plus Statusseite | Zusätzlich kleiner HTTP-Endpunkt, Explorer zeigt „letzter Server-Sync“. | Später anbaubar; braucht Port und Freigabe. |
| C – Proxmox-Hookskripte | Sofort-Sync bei VM-Anlage. | Pro Node einzurichten, fehleranfällig, kaum Vorteil bei 15-min-Takt. |

## Entwurf

### 1. Programm `cmd/termix-sync` (Linux, ohne Oberfläche)

- Liest beim Start `/config/profiles.json` (Exportformat, s. u.) und die Umgebung:
  - `TERMIX_URL`, `TERMIX_API_KEY`, `TERMIX_VERIFY_SSL` (Standard `true`)
  - `SYNC_INTERVAL` (Go-Dauer, Standard `15m`), `SYNC_ONCE=1` für einen einzelnen Lauf (Test, Cron)
  - je Profil die Geheimnisse, Namen s. u.
- Nutzt den vorhandenen `store.Store` mit Datenordner `/data` (Volume) für Sync-Zustand und Verlauf und einen neuen
  `secrets.Store`, der aus Umgebungsvariablen liest (schreibgeschützt).
- Jeder Lauf: für jedes Profil die bestehende Abgleich-Logik (`previewSync` + `runSync`), Ergebnis als eine Logzeile
  pro Profil auf stdout („Proxmox: 3 neu, 1 geändert, 2 markiert, 0 Fehler, 4,2 s“), Fehler mit Details. Ein Fehler
  in einem Profil stoppt die anderen nicht. Kein Lauf überlappt den vorigen.
- Beendet sich sauber bei SIGTERM (laufender Abgleich darf zu Ende laufen, max. 30 s).

### 2. Geheimnisse per Umgebung

- Schlüssel pro Profil: `SYNC_<NAME>_PASSWORD` bzw. `SYNC_<NAME>_TOKEN`, `<NAME>` = Profilname in Großbuchstaben,
  alles außer A–Z/0–9 wird `_` (Beispiel: Profil „Proxmox Cluster“ → `SYNC_PROXMOX_CLUSTER_TOKEN`).
- Der Explorer zeigt beim Export genau diese Namen an, damit niemand raten muss.
- Fehlt ein benötigtes Geheimnis, wird nur dieses Profil mit klarer Logzeile übersprungen.

### 3. Export im Explorer

- Sync-Seite, Profil: Knopf **„Für Server exportieren…“** speichert Profile als JSON
  (`{"version":1,"profiles":[…]}`, Felder wie `store.Profile`, **ohne** Passwort/Token).
- Danach Dialog mit: Dateipfad, den nötigen Umgebungsvariablen und einem Compose-Schnipsel zum Kopieren.

### 4. Gelöschte VMs nur markieren

- Neue Profil-Einstellung `OrphanPolicy = "mark"` (neben `keep`/`delete`); im Container gilt **immer** „markieren“,
  unabhängig vom Profil.
- Markieren = Tag **`nicht-in-quelle`** setzen (über `PUT` mit vollständigem Host, wie heute beim Aktualisieren).
  Der Host bleibt im Sync-Zustand.
- Taucht die VM wieder auf, entfernt der nächste Lauf den Tag wieder.
- Im Explorer ist der Tag über die vorhandene Suche auffindbar; aufräumen machen Admins von Hand.

### 5. Regelmäßiger Sync darf Handarbeit nicht überschreiben

Heute überschreibt ein Abgleich den **Ordner** jedes bekannten Hosts mit dem Ordner aus der Quelle. Bei einem Sync alle
15 Minuten würde ein von Hand verschobener Host immer wieder zurückspringen.

- Neue Profil-Einstellung **„Ordner nur beim Anlegen setzen“** (`FolderOnCreate bool`). Im Export für den Server
  standardmäßig an; in der App bleibt das heutige Verhalten Standard.
- Tags werden schon heute zusammengeführt (Tags von Hand bleiben erhalten) – so bleibt es. Ausnahme Tier-Tags aus
  der Quelle, s. 6.

### 6. Proxmox-Quelle verbessern

- **Abfrage über `/cluster/resources?type=vm`**: ein Aufruf liefert alle VMs/Container des Clusters mit Node, Pool,
  Tags, Status. IP-Ermittlung pro VM bleibt wie heute (Guest-Agent bzw. LXC-Interfaces).
- **Ordner = Proxmox-Pool**, ohne Pool der Standardordner des Profils (sonst „Proxmox“). Der Node wandert in die
  Meta-Daten, damit Migrationen zwischen Nodes nichts verschieben.
- **Proxmox-Tags übernehmen** (Proxmox trennt mit `;`). Ein Tier-Tag aus Proxmox ersetzt den Tier-Tag in Termix
  (`tiers.Set`), damit ein Wechsel tier1 → tier2 nicht beide hinterlässt. Andere Proxmox-Tags werden ergänzt.
- **Stabile Kennung**: Quell-Schlüssel `proxmox:<Clustername>:<vmid>` (Clustername aus `/cluster/status`, ohne
  Cluster der Node-Name) statt `proxmox:<abgefragter Host>:<vmid>`. Bestehende Sync-Zustände mit altem Schlüssel
  werden beim ersten Lauf übernommen (gleiche VMID ⇒ gleicher Host), damit nichts als „neu“ + „markiert“ erscheint.
- `NodeFilter` funktioniert weiter (filtert auf den Node).

### 7. Container

- `v2/Dockerfile`: mehrstufig, Go-Build mit `CGO_ENABLED=0`, Laufzeit `gcr.io/distroless/static:nonroot`
  (CA-Zertifikate enthalten), Volumes `/config` (nur lesend) und `/data`.
- Bauen auf dem Server direkt aus dem Repo, ohne Registry:
  `docker build -t termix-sync https://git.lrafs.net/beubl/Termix-Explorer.git#v2.12.0:v2`
- `v2/deploy/docker-compose.sync.yml` als Beispiel zum Einfügen in die bestehende Compose-Datei (gleiches Netz wie
  Termix, `TERMIX_URL` dann intern).
- Dokumentation: neuer Abschnitt in `v2/README.md` und Wiki-Seite „Zentraler Sync“.

### 8. Wichtig für den Betrieb (geht in Doku und Export-Dialog)

- Eigener Termix-Benutzer (z. B. `sync`) mit eigenem API-Key. Neue Hosts gehören diesem Benutzer – sichtbar werden
  sie für das Team nur über **„Freigabe an Rollen“** im Profil. Der Export-Dialog warnt, wenn keine Rolle eingetragen ist.
- Credentials: Shared-Credential-Modell wie bisher (jeder Admin hat ein Credential gleichen Namens).

## Festgelegt vom Nutzer

- Weg A (Container, Takt im Programm, Profile aus dem Explorer exportiert).
- In der Quelle gelöschte Hosts werden nur markiert, nie gelöscht.

## Meine Festlegungen (bitte prüfen)

- Takt 15 min, einstellbar.
- Tag für verschwundene Hosts: `nicht-in-quelle`.
- Ordner nur beim Anlegen setzen (im Server-Export Standard).
- Proxmox-Ordner aus dem Pool statt aus dem Node; Tier-Tags aus Proxmox ersetzen, andere Tags ergänzen.
- Image wird auf dem Server aus dem Git-Repo gebaut, keine Registry.

## Dem Umsetzer überlassen

- Paketaufteilung von `cmd/termix-sync` (gemeinsame Teile aus `service.go` ggf. in ein internes Paket ziehen).
- Logformat im Detail, solange eine Zeile pro Profil und Lauf.
- Exakte Proxmox-Feldauswertung, solange die Tests die Regeln oben abdecken.

## Offene Risiken

- Ob die Proxmox-Tags im Cluster gepflegt werden, ist unbekannt – ohne Tags greift nur der Pool.
- Repository-Sichtbarkeit auf git.lrafs.net: ist es privat, braucht `docker build` aus der Git-URL Zugangsdaten;
  dann stattdessen `git clone` auf dem Server und lokal bauen.
- Bestehende Proxmox-Profile in der App wechseln mit 2.12 vom Node- auf den Pool-Ordner; ohne „Ordner nur beim
  Anlegen“ verschiebt der nächste App-Sync deren Hosts einmalig.
