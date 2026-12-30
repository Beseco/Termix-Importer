# Raxoon 3.0 – Testprogramm 3: Unterschriebene Exportdatei für Tier 0

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Neu gegenüber Testprogramm 2: Ein PC in Tier 0 hat keinen Zugang zur Zentrale. Er bekommt von der Zentrale eine **Exportdatei** mit seinen Servern. Die Zentrale **unterschreibt** die Datei. Raxoon zeigt sie dort **nur an** (keine Bearbeiten-Knöpfe) und **lehnt sie ab**, wenn jemand sie verändert hat, wenn sie von einem fremden Schlüssel stammt oder wenn sie älter ist als die zuletzt angenommene. Die Datei enthält **keine Kennwörter und keine Notizen**.

Dateien (in Klaus unter „Downloads für deine Tests“): wie bei Testprogramm 2 – `TermixExplorer-3.0-<Nummer>.exe`, `raxoon-zentrale-paket-3.0-<Nummer>.tar.gz`, `SHA256SUMS.txt`.

> Testbetrieb: Zertifikat selbst erzeugt, Beispiel-Passwörter. Nicht mit echten Daten im Produktivnetz betreiben.

## 1. Zentrale starten

Wie in Testprogramm 2, Abschnitt 1 (`docker compose up --build -d`, dann `./testdaten-zentrale.sh`). Beim ersten Start legt die Zentrale ihren **Unterschriften-Schlüssel** an (Datei `data/export-key.pem`, nur dort, nie in der Datenbank). Im Protokoll stehen sein Fingerabdruck und der öffentliche Teil:

```sh
docker compose logs | grep Exportdateien
```

## 2. Exportdatei erzeugen (Verwalter)

```sh
api=https://127.0.0.1:18443/api/v1; T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"
curl -ksS -H "$T" "$api/export/key"                       # öffentlicher Schlüssel + Fingerabdruck
curl -ksS -H "$T" "$api/export?tier=0" -o tier0.json      # alle Server von Tier 0
curl -ksS -H "$T" "$api/export?group=Verwalter" -o v.json # oder: alle Server einer Gruppe
```

Optional gilt die Datei kürzer oder länger als die üblichen 90 Tage: `&days=30`. Nur Verwalter dürfen das (sonst Fehler 403).

## 3. Test A – Exportdatei am Tier-0-PC öffnen (Windows)

1. `TermixExplorer-3.0-….exe` starten, *Einstellungen → Hostquelle → „Unterschriebene Exportdatei der Zentrale“*.
2. `tier0.json` über **Durchsuchen** wählen.
3. Im Feld „Öffentlicher Schlüssel der Zentrale“ den Schlüssel (`raxoon-ed25519:…`) einfügen. Darunter erscheint der **Fingerabdruck**; er muss mit dem Fingerabdruck der Zentrale (Protokoll bzw. `export/key`) übereinstimmen. **Speichern.**
4. Die Hostübersicht zeigt genau die Tier-0-Server, oben den Hinweis „Unterschriebene Exportdatei – nur lesen“ mit Erstellungsdatum und Gültigkeit. **Erwartet:** keine Knöpfe zum Anlegen, Bearbeiten, Verschieben oder Löschen. Verbinden (mit Kennwortabfrage bzw. Anmeldeprofil) geht.

## 4. Test B – Manipulation wird erkannt

1. `tier0.json` im Editor öffnen und in `payload` irgendein Zeichen ändern (oder den Inhalt mit einem anderen Programm speichern, das etwas verändert) und speichern.
2. Hostübersicht neu laden. **Erwartet:** rote Meldung „Exportdatei … wird abgelehnt: Die Unterschrift der Datei stimmt nicht – die Datei wurde verändert oder ist beschädigt“. Es werden keine Server angezeigt.
3. Dieselbe Prüfung mit einer Datei einer **anderen Zentrale** (anderer Schlüssel): „… mit einem anderen Schlüssel unterschrieben als dem hinterlegten“.
4. Eine gewöhnliche (nicht unterschriebene) Hostdatei als Exportdatei wählen: „Die Datei ist keine unterschriebene Exportdatei“.

## 5. Test C – Alte Datei

1. Eine neue Exportdatei erzeugen (`tier0-neu.json`) und im Explorer öffnen – wird angenommen.
2. Danach die **ältere** Datei wieder auswählen. **Erwartet:** abgelehnt mit beiden Daten („diese Datei: … , zuletzt angenommen: …“). So kann niemand einen alten Stand zurückspielen.
3. Eine Datei, deren Gültigkeit abgelaufen ist (`&days=1` und einen Tag warten, oder die Uhr am PC vorstellen): wird noch angezeigt, aber mit gelber Warnung „abgelaufen“.

## 6. Test D – Schlüssel nur vom Administrator (optional, Windows)

Ein Administrator legt die Datei `C:\ProgramData\Raxoon\export-keys.txt` an (eine Zeile pro Schlüssel, `#` für Kommentare). Dort kann ein Tier-0-Benutzer nicht schreiben. **Erwartet:** In den Einstellungen steht, der Schlüssel sei vom Administrator festgelegt, das Feld ist weg; unsignierte Hostdateien werden auf diesem PC nicht mehr angenommen.

## 7. Aufräumen

```sh
docker compose down -v
```

### Technische Details

- Format: `{"format":"raxoon-export/1","keyId":…,"payload":"<Base64 des Snapshots>","sig":"<Base64 Ed25519 über die Payload-Bytes>"}`; Code in `internal/hostsource/export.go` (Prüfung, Schlüssel, „zuletzt angenommen“ in `export-state.json` im Datenordner).
- Zentrale: `GET /api/v1/export?tier=N|group=Name[&days=N]` und `GET /api/v1/export/key` (nur Verwalter, ins Protokoll eingetragen); Schlüsseldatei `RAXOON_EXPORT_KEY_FILE` (Standard `/data/export-key.pem`, PKCS#8).
- Explorer: Hostquelle `export` (`hostsource.ModeExport`), nur lesen wie die Hostdatei; `App.ExportKeyInfo` für die Fingerabdruck-Anzeige.
- Automatische Tests: `internal/hostsource/export_test.go` (gültig, verändert, fremder Schlüssel, nicht unterschrieben, alte Datei mit Datum, abgelaufen, keine Notizen, Admin-Schlüsseldatei), `internal/zentrale/export_test.go` (Tier-/Gruppen-Export, nur Verwalter, ohne Notizen).
