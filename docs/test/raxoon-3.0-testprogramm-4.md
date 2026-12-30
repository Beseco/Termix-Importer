# Raxoon 3.0 – Testprogramm 4: Server aus Termix übernehmen, Sync in die Zentrale

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Neu gegenüber Testprogramm 3:

1. **Übernahme aus Termix.** Die Zentrale holt die vorhandenen Server und Ordner einmalig aus Termix, damit niemand alles neu eintippen muss. Zuerst gibt es eine **Vorschau**, geschrieben wird erst mit `--schreiben`. **Passwörter und Schlüssel werden nie übernommen.** Ein zweiter Lauf legt nichts doppelt an. Ordner in der alten Schreibweise mit „\“ werden nicht still umbenannt, sondern gemeldet.
2. **Der Server-Sync schreibt in die Zentrale** (VMware, Proxmox, Dateien …) und läuft im Container der Zentrale mit. Die Statusanzeige „letzter Server-Sync“ im Explorer zeigt ihn auch dann an.

Dateien (in Klaus unter „Downloads für deine Tests“): wie bei Testprogramm 3 – `TermixExplorer-3.0-<Nummer>.exe`, `raxoon-zentrale-paket-3.0-<Nummer>.tar.gz`, `SHA256SUMS.txt`.

> Testbetrieb: Zertifikat selbst erzeugt, Beispiel-Passwörter. Nicht mit echten Daten im Produktivnetz betreiben.

## 1. Zentrale starten

Wie in Testprogramm 2, Abschnitt 1 (`docker compose up --build -d`).

## 2. Test A – Vorschau und Übernahme aus Termix

Zugang zu Termix: Adresse und API-Schlüssel (in Termix unter den API-Schlüsseln anlegen).

```sh
export TERMIX_URL=https://termix.firma.local TERMIX_API_KEY=tmx_…
# TERMIX_VERIFY_SSL=false nur bei selbst signiertem Zertifikat
docker compose run --rm -e TERMIX_URL -e TERMIX_API_KEY raxoon-zentrale uebernahme
```

**Erwartet:** Eine Liste „neu / vorhanden / verknüpft / übersprungen“ je Server, die neuen Ordner und Hinweise. Es steht „Es wurde nichts geschrieben“.

Dann wirklich übernehmen und gleich wiederholen:

```sh
docker compose run --rm -e TERMIX_URL -e TERMIX_API_KEY raxoon-zentrale uebernahme --schreiben
docker compose run --rm -e TERMIX_URL -e TERMIX_API_KEY raxoon-zentrale uebernahme --schreiben
```

**Erwartet:** Beim ersten Mal „Übernommen: N Server neu …“. Beim zweiten Mal „0 neu, N schon da“ – nichts doppelt. Tags (Tier, `anmeldung:…`), Ordner mit „ / “ und Notizen sind da, Passwörter und Schlüssel nicht (`curl … /hosts` zeigt keine Zugangsdaten). Ordner mit „\“ stehen als **Hinweis** in der Ausgabe und bleiben unverändert; sie werden nur nach Rückfrage umbenannt.

## 3. Test B – Sync in der Zentrale

Die Zentrale kann den Sync selbst mitlaufen lassen. Im Paket liegt ein Beispiel (`sync/beispiel-profile.json` mit drei Beispielgeräten):

```sh
RAXOON_SYNC_CONFIG=/config/beispiel-profile.json SYNC_ONCE=1 docker compose up -d --force-recreate
docker compose logs | grep -i sync
curl -ksS -H "Authorization: Bearer $RAXOON_ADMIN_TOKEN" https://127.0.0.1:18443/api/v1/hosts
```

**Erwartet:** Im Protokoll „3 Geräte, 3 neu“, in der Zentrale die Ordner „Sync / Linux“ und „Sync / Windows“ mit den drei Servern. Ein zweiter Lauf (`docker compose restart`) meldet „0 neu“. Der Sync löscht nie: Verschwindet ein Gerät aus der Quelle, bekommt der Server das Merkmal „nicht-in-quelle“. Neue Server sieht ein Kollege erst, wenn eine Gruppe sie freigegeben hat.

Eigene Profile: im Explorer unter *Sync* exportieren, die Datei in den Ordner `sync` legen und `RAXOON_SYNC_CONFIG` darauf zeigen lassen; Kennwörter der Quellen als Umgebungsvariablen (`SYNC_<NAME>_PASSWORD`). Der Sync arbeitet mit dem Betreiber-Token, die Zentrale speichert keine Passwörter.

## 4. Test C – Statusanzeige am Windows-PC

1. `TermixExplorer-3.0-….exe` starten und die Zentrale als Speicherort wählen (wie in Testprogramm 2).
2. Seite *Sync*. **Erwartet:** „letzter Server-Sync“ mit Uhrzeit und den Zahlen je Profil (neu, geändert, unverändert, markiert); der Statuseintrag taucht nicht als Server in der Hostübersicht auf.

## 5. Sync als eigener Container (wie bisher, Ziel Zentrale)

Wer den Sync getrennt von der Zentrale betreiben will, nimmt `termix-sync` mit `ZENTRALE_URL`, `ZENTRALE_TOKEN` (oder `ZENTRALE_TOKEN_FILE`) und `ZENTRALE_FINGERPRINT` (SHA-256 des Zertifikats, steht im Protokoll der Zentrale) statt `TERMIX_URL`/`TERMIX_API_KEY`. Ohne diese Einstellungen schreibt er wie bisher nach Termix.

## 6. Aufräumen

```sh
docker compose down -v
```

### Technische Details

- Übernahme: `internal/zentrale/termiximport.go` (`PlanTermixImport` → Vorschau, `ImportPlan.Apply` in einer Transaktion). Abgleich über die Tabelle `import_map` (Quelle `termix`, Termix-ID → Server der Zentrale); ein Server mit gleicher Adresse, Port und Benutzer wird verknüpft statt verdoppelt. Sprung-Hosts werden auf die neuen Nummern umgerechnet. Aufruf: `raxoon-zentrale uebernahme [--schreiben]` mit `TERMIX_URL`, `TERMIX_API_KEY`, `TERMIX_VERIFY_SSL`, Datenbank `RAXOON_DB` (Standard `/data/raxoon.db`).
- Sync-Ziel: `serversync.CentralTarget` (Schnittstelle der Zentrale mit Betreiber-Token, Zertifikat per Fingerabdruck geprüft); `serversync.Config.Central` wählt es, sonst Termix. Laufschleife jetzt in `serversync.Serve` (von `cmd/termix-sync` und der Zentrale benutzt). Die Zentrale hält den Statuseintrag (Platzhalter-Server, Merkmal `termix-sync:status`) für alle Angemeldeten lesbar und nimmt ihn aus Exportdateien heraus.
- Automatische Tests: `internal/zentrale/termiximport_test.go` (gegen `internal/termixmock`: Vorschau schreibt nichts, keine Geheimnisse, Ordner samt Oberordnern, alter Ordner gemeldet, zweiter und dritter Lauf ohne Doppelte, Verknüpfen, Status sichtbar), `internal/serversync/central_test.go` (Sync in die Zentrale, zweiter Lauf, markieren statt löschen, Status, falscher Fingerabdruck/Token).
