# Raxoon 3.0 – Testprogramm 2: Anmeldung mit Passwort oder über das AD

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Neu gegenüber Testprogramm 1: Die Zentrale erkennt Kollegen nicht mehr nur am Geräteschlüssel. Ohne Active Directory meldet man sich mit einem **eigenen Passwort** an. Im Firmennetz meldet man sich mit dem **Windows-Konto und Passwort aus dem AD** an, und die **Gruppen kommen aus dem AD**. Der unsichere Weg aus Testprogramm 1 (Geräteschlüssel ohne Freigabe) ist dann aus und lässt sich nur noch bewusst als Testmodus einschalten.

Dateien (in Klaus unter „Downloads für deine Tests“):

| Datei | Wofür |
|---|---|
| `TermixExplorer-3.0-<Nummer>.exe` | Das Windows-Programm (Testbuild; Versionsanzeige noch die alte 2.x-Nummer, die Umbenennung in Raxoon folgt) |
| `raxoon-zentrale-paket-3.0-<Nummer>.tar.gz` | Die Zentrale als Docker-Paket mit Compose-Vorlage und Beispieldaten |
| `SHA256SUMS.txt` | Prüfsummen zum Vergleichen |

> Testbetrieb: Zertifikat selbst erzeugt, Beispiel-Passwörter. Nicht mit echten Daten im Produktivnetz betreiben.

## 1. Zentrale starten (Rechner mit Docker)

```sh
sha256sum -c SHA256SUMS.txt --ignore-missing
tar xzf raxoon-zentrale-paket-3.0-*.tar.gz
cd raxoon-zentrale
export RAXOON_ADMIN_TOKEN=bitte-mindestens-16-zeichen
docker compose up --build -d                  # Standard: Anmeldung mit eigenem Passwort
docker compose logs | grep -E 'SHA-256|Anmeldeweg|WARNUNG'
./testdaten-zentrale.sh                        # Beispieldaten samt Test-Passwörtern
```

Im Protokoll steht `Anmeldeweg: passwort` und **keine** WARNUNG. Für die Zentrale auf einem anderen Rechner in `compose.yaml` den Port auf `"18443:8443"` ändern.

## 2. Beispieldaten

Wie in Testprogramm 1: Ordner `Firma / Server` mit `Tier3-Arbeitsplatz`, `Tier2-Anwendungsserver`, `Tier1-Datenbankserver`, `Tier0-Domaenencontroller`; Gruppen „Alle Kollegen“ (Verbinden), „Verwalter“ (Verwalten), „Zentrale-Betreiber“.

| Konto | Test-Passwort | Erwartet |
|---|---|---|
| `Nachname` | `Test-Nachname-1` | alle vier; Tier 3 als `Nachname`, Tier 2 als `T2-Nachname`, Tier 1/0 ausgegraut, alles verwaltbar |
| `T0-Nachname` | `Test-T0-Nachname-1` | nur Tier 0, verbindet als `T0-Nachname` |
| `Kollege` | `Test-Kollege-1` | nur Tier 3 und 2, nichts verwaltbar |
| `Verwalter` | `Test-Verwalter-1` | wie `Nachname` |

## 3. Test A – Anmeldung mit eigenem Passwort (am Windows-PC)

1. `TermixExplorer-3.0-….exe` starten, *Einstellungen → Hostquelle → „Zentrale (Raxoon)“*, Adresse `https://<Rechner>:18443`, Fingerabdruck prüfen und bestätigen, **Speichern**.
2. In der Hostübersicht erscheint **„Anmeldung an der Zentrale“** mit Konto (vorbelegt mit dem Windows-Namen) und Passwort.
3. Mit falschem Passwort anmelden → Meldung „Konto oder Passwort falsch“.
4. Als `Nachname` / `Test-Nachname-1` anmelden → die Liste erscheint wie in der Tabelle oben.
5. Explorer schließen und neu starten → die Anmeldung wird wieder abgefragt (das Passwort wird nicht gespeichert).
6. Als `T0-Nachname` anmelden (dafür den Explorer neu starten) → nur der Tier-0-Server.

Ohne Windows nachprüfen: `RAXOON_PASSWORT=Test-Nachname-1 ./raxoon-anmelden -passwort -konto Nachname` gibt ein Token aus; damit `curl -ksS -H "Authorization: Bearer <Token>" https://127.0.0.1:18443/api/v1/hosts`.

## 4. Test B – Testmodus nur bewusst

```sh
RAXOON_TRUST=test docker compose up -d
docker compose logs | grep WARNUNG
```

Es erscheinen zwei Warnungen (Testmodus, Geräteanmeldung zusätzlich eingeschaltet). Der Explorer meldet sich dann wieder ohne Passwort über den Geräteschlüssel an. Danach wieder `docker compose up -d` ohne `RAXOON_TRUST` – der Explorer fragt wieder nach dem Passwort.

## 5. Test C – Anmeldung über das AD (im Firmennetz)

Dafür braucht die Zentrale die Daten des echten AD. In `compose.yaml` bzw. als Umgebungsvariablen:

| Einstellung | Beispiel | Woher |
|---|---|---|
| `RAXOON_AUTH` | `ldap` | fest |
| `RAXOON_LDAP_URL` | `ldaps://dc1.firma.local:636` | Name eines Domänencontrollers |
| `RAXOON_LDAP_BASE_DN` | `DC=firma,DC=local` | Domäne |
| `RAXOON_LDAP_BIND_DN` + `RAXOON_LDAP_BIND_PASSWORD_FILE` | `CN=svc-raxoon,OU=Dienste,DC=firma,DC=local` | ein Dienstkonto ohne besondere Rechte (nur lesen) |
| `RAXOON_LDAP_CA_FILE` | `/config/firma-ca.pem` | Stammzertifikat der Firmen-CA (für LDAPS) |

Dateien (Passwort des Dienstkontos, CA) unter `volumes:` einhängen, z. B. `- ./config:/config:ro`.

Gruppen der Zentrale mit AD-Gruppen verknüpfen (vollständiger DN, den Eintrag mit Namen und OU an das eigene AD anpassen):

```sh
T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"; api=https://127.0.0.1:18443/api/v1
curl -ksS -H "$T" $api/groups                                    # Nummern ansehen
curl -ksS -X PUT -H "$T" $api/groups/1 --json '{"name":"Alle Kollegen","adGroup":"CN=Raxoon-Benutzer,OU=Gruppen,DC=firma,DC=local"}'
curl -ksS -X PUT -H "$T" $api/groups/2 --json '{"name":"Verwalter","adGroup":"CN=Raxoon-Verwalter,OU=Gruppen,DC=firma,DC=local"}'
```

Dann im Explorer mit dem eigenen Windows-Konto und AD-Passwort anmelden. Erwartet: Man sieht genau die Server der Gruppen, in denen man im AD ist (auch über verschachtelte Gruppen). Wird man im AD aus der Gruppe entfernt, gilt das spätestens nach 15 Minuten.

## 6. Aufräumen

```sh
docker compose down -v
```

### Technische Details

- Server-Seite: `internal/zentrale/password.go` (argon2id, Sperre nach 5 Fehlversuchen für 15 Minuten, `POST /auth/password`, `GET /auth/methods`, `PUT /users/{id}/password`, `POST /me/password`), `internal/zentrale/ldap.go` (LDAPS/StartTLS mit Zertifikatsprüfung, Dienstkonto oder UPN-Bind, verschachtelte Gruppen per `1.2.840.113556.1.4.1941` oder rekursiv), Verknüpfung `groups.ad_group`. Ältere Datenbanken werden beim Start um die neuen Spalten ergänzt.
- Explorer: `HostsResult.mode = "central-login"`, Anmeldemaske `CentralLoginBar`, `App.CentralLogin`; das Token liegt nur im Speicher.
- Automatische Tests: Passwortmodus, Testmodus-Schalter, AD-Gruppen mit nachgebildetem AD (`internal/zentrale/password_test.go`), Explorer-Client gegen echte Zentrale (`internal/hoststore/central_test.go`), echter LDAP-Server: `tools/test-ldap.sh` (OpenLDAP im Docker mit eigener Test-CA, LDAPS und StartTLS, verschachtelte Gruppe, falsches Zertifikat wird abgelehnt).
- Nicht automatisch prüfbar: UPN-Bind ohne Dienstkonto und die AD-eigene Regel für verschachtelte Gruppen (gibt es nur im echten AD) – Test C.
- Kerberos (Anmeldung ganz ohne Passworteingabe per Windows-Ticket) ist noch nicht eingebaut.
