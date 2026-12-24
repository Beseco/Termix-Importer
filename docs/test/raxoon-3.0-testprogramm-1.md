# Raxoon 3.0 – erstes Testprogramm mit Zentrale

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Mit diesem Testprogramm lässt sich das Abnahmebeispiel **„Nachname“ / „T0-Nachname“** durchspielen. Es besteht aus drei Dateien (alle in Klaus unter „Downloads für deine Tests“):

| Datei | Wofür |
|---|---|
| `TermixExplorer-3.0-<Nummer>.exe` | Das Windows-Programm (Testbuild; die Versionsanzeige steht noch auf 2.12.0, die Umbenennung in Raxoon folgt später) |
| `raxoon-zentrale-paket-3.0-<Nummer>.tar.gz` | Die Zentrale als Docker-Paket mit Compose-Vorlage und Beispieldaten |
| `SHA256SUMS.txt` | Prüfsummen zum Vergleichen |

> Das ist ein **Testbetrieb**: Neue PCs werden ohne Freigabe angenommen (`RAXOON_TRUST=test`), das Zertifikat ist selbst erzeugt, Active Directory gibt es noch nicht. Nicht im Produktivnetz mit echten Daten betreiben.

## 1. Zentrale starten (auf einem Rechner mit Docker)

```sh
sha256sum -c SHA256SUMS.txt --ignore-missing      # Dateien prüfen
tar xzf raxoon-zentrale-paket-3.0-*.tar.gz
cd raxoon-zentrale
export RAXOON_ADMIN_TOKEN=bitte-mindestens-16-zeichen     # Betreiber-Token, selbst wählen
docker compose up --build -d
docker compose logs | grep SHA-256                  # Fingerabdruck des Zertifikats – notieren!
./testdaten-zentrale.sh                              # Beispieldaten anlegen
```

Für die Zentrale auf einem anderen Rechner als dem Windows-PC in `compose.yaml` den Port auf `"18443:8443"` ändern (dann ist sie im Netz erreichbar) und in der Firewall freigeben. Bei einem eigenen Server die Zeile mit `127.0.0.1` lassen und die Adresse der Maschine verwenden.

## 2. Was die Beispieldaten enthalten

- Ordner `Firma / Server` mit vier Servern: `Tier3-Arbeitsplatz`, `Tier2-Anwendungsserver`, `Tier1-Datenbankserver`, `Tier0-Domaenencontroller`.
- Benutzer `Nachname`, `T0-Nachname`, `Kollege`, `Verwalter`.
- Gruppe „Alle Kollegen“ (alle vier): **Verbinden** auf `Firma`. Gruppe „Verwalter“ (`Nachname`, `Verwalter`): **Verwalten** auf `Firma`. Gruppe „Zentrale-Betreiber“ (`Verwalter`): darf Benutzer, Gruppen, Freigaben und Geräte pflegen.

## 3. Erwartetes Ergebnis (Abnahmebeispiel)

| Angemeldet als | Sieht | Verbindet als | Verwalten |
|---|---|---|---|
| `Nachname` | alle vier Server | Tier 3: `Nachname`, Tier 2: `T2-Nachname`; Tier 1 und 0 **ausgegraut** (Hinweis auf `T1-`/`T0-Nachname`) | ja, bei allen vier |
| `T0-Nachname` | nur Tier 0 | `T0-Nachname` | nein (gesperrt) |
| `Kollege` | nur Tier 3 und 2 | `Kollege` / `T2-Kollege` | nein (gesperrt) |
| `Verwalter` | alle vier | wie `Nachname` | ja |

## 4. Explorer verbinden (am Windows-PC)

1. `TermixExplorer-3.0-….exe` starten. Der Explorer meldet sich mit dem **Windows-Konto, unter dem er läuft** (`DOMÄNE\Benutzer`) an. Das Konto muss in der Zentrale als Benutzer vorkommen. Für den Test: entweder die Beispiel-Benutzer mit dem eigenen Windows-Namen anlegen (Schritt 5) oder den Explorer als anderer Benutzer starten (Umschalt + Rechtsklick → „Als anderer Benutzer ausführen“; für „T0-Nachname“ ein lokales Konto mit diesem Namen).
2. *Einstellungen → Hostquelle → „Zentrale (Raxoon)“*, Adresse eintragen (`https://<Rechner>:18443`).
3. „Fingerabdruck der Zentrale prüfen“. Der angezeigte Wert muss mit dem Fingerabdruck aus `docker compose logs` übereinstimmen, dann „Stimmt, vertrauen“ und **Speichern**.
4. Zur Hostübersicht wechseln: Es erscheinen nur die freigegebenen Server. Ausgegraute Einträge zeigen den Grund. Verbinden benutzt das Tier-Konto automatisch.

## 5. Eigenen Windows-Namen eintragen

```sh
T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"
curl -ksS -H "$T" https://127.0.0.1:18443/api/v1/users --json '{"account":"MEINNAME"}'     # ohne Domäne
curl -ksS -H "$T" https://127.0.0.1:18443/api/v1/groups/<Gruppennummer>/members --json '{"userId":<Benutzernummer>}'
```

Gruppen- und Benutzernummern: `curl -ksS -H "$T" https://127.0.0.1:18443/api/v1/groups` bzw. `…/users`.

## 6. Ohne Windows nachprüfen (so wurde es getestet)

Im Paket liegt `raxoon-anmelden` (Linux). Es meldet sich wie der Explorer an und gibt ein Token aus:

```sh
./raxoon-anmelden -konto 'FIRMA\Nachname' -schluessel nachname.key      # Token
curl -ksS -H "Authorization: Bearer <Token>" https://127.0.0.1:18443/api/v1/hosts
```

Jeder Eintrag enthält `access` mit `connect`, `manage`, `account` und `reason`.

## 7. Aufräumen

```sh
docker compose down -v
```

### Technische Details

- Alle Vorab-Prüfungen vor einem Testprogramm mit einem Befehl: `tools/vorabpruefung.sh` (Version in `app.go` = `wails.json`, Update-Adressen unverändert, Oberfläche bauen, Tests `internal/` und Hauptpaket per Overlay, Windows-Bau mit `go vet`, Bau der Zentrale). Bricht mit klarer Meldung ab. Danach `tools/testprogramm-paket.sh` für die Download-Dateien (liegen in `build/testprogramm/download`, nicht im Git).
- Die Zentrale im Paket ist ein fertig gebautes Linux-Programm (`linux/amd64`) in einem `distroless`-Abbild; die Compose-Vorlage braucht keinen Quellcode.
- Der Test-Modus wird in `compose.yaml` über `RAXOON_TRUST` gesteuert (Standard `test`; ohne Test-Modus muss ein Verwalter jedes Gerät mit `POST /api/v1/devices/<Nr>/approve` freigeben).
