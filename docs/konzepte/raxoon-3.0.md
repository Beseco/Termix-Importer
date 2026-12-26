# Konzept Raxoon 3.0 – Explorer fürs Team

Stand 2026-12-21 (Todo #2218). Hier steht, **was entschieden ist**. Die einzelnen Schritte setzen das um, ohne die Grundsätze neu zu verhandeln.

**Termix enger anbinden oder eigenständig? (Idee #272)** Raxoon wird **eigenständig**. Wo die Server gespeichert sind, wird austauschbar: Termix ist dann ein Speicherort unter mehreren und läuft unverändert weiter. Der Grund: Termix kennt weder Windows-Anmeldung noch AD-Gruppen, Freigaben mit „Verbinden“/„Verwalten“ oder Tier-Konten. Das alles in Termix nachzubauen, ginge nur mit Behelfen (Tags, Platzhalter-Hosts) und wäre an Termix' Schnittstelle gebunden, die sich laufend ändert.

## 1. Zwischenschicht für Speicherorte

**Entscheidung:** Es gibt ein neues Paket `internal/hoststore` mit einer Go-Schnittstelle. Alles, was die Oberfläche mit Hosts und Ordnern macht, läuft über diese Schnittstelle. Es gibt vier Umsetzungen:

| Speicherort | Lesen | Schreiben | Rechte je Eintrag |
|---|---|---|---|
| **Termix** (heutiger Weg, `internal/termix`) | ja | ja | immer alles erlaubt (Termix regelt das selbst) |
| **Zentrale** (neu) | ja | ja, wenn „Verwalten“ | vom Server: Verbinden/Verwalten, Tier-Konto |
| **Einzelplatz** (Datei auf dem PC) | ja | ja | immer alles erlaubt |
| **Exportdatei** (unterschrieben, Tier 0) | ja | nein | nur Verbinden |

```go
type Store interface {
    Kind() string                        // termix | central | local | export
    Caps() Caps                          // ReadOnly, Folders, WebEndpoints …
    List(ctx context.Context) (Snapshot, error) // Hosts + Ordner + Access je Host
    CreateHost(ctx, termix.Host) (termix.Host, error)
    UpdateHost(ctx, termix.Host) error
    DeleteHost(ctx, id int) error
    MoveHosts(ctx, ids []int, folder string) error
    CreateFolder / RenameFolder / DeleteFolder(ctx, …) error
}
type Access struct{ Connect, Manage bool; Account, Reason string } // Reason: warum ausgegraut
```

- Das gemeinsame Datenmodell bleibt vorerst `termix.Host` mit Tags und Ordnern „ / “. So muss die Oberfläche nicht umgebaut werden. Neu ist nur `Access` je Host.
- Was es nur in Termix gibt (gespeicherte Zugangsdaten, `ResolveLogin`, Web-Endpunkte, Rollen, `/host/status`), bekommt eine **eigene Zusatzschnittstelle** `TermixExtras`. Sie wird per Typprüfung abgefragt. Bei anderen Speicherorten blendet die Oberfläche diese Funktionen aus.
- **`internal/hostsource` bleibt oberhalb der Schnittstelle.** `Load` fragt nicht mehr den Termix-Client, sondern den gewählten Store. Die Offline-Kopie gilt für jeden Online-Speicherort (Termix und Zentrale), aber nur zum Lesen. Der heutige Modus „Hostdatei“ wird zur Umsetzung **Exportdatei**.
- Einstellung `HostSource`: `termix | central | local | file`. Bestehende Installationen behalten `termix`.

## 2. Zentrale

**Entscheidung:** Ein eigenes Programm `cmd/raxoon-zentrale`, gebaut mit Go und `CGO_ENABLED=0`, als Container-Abbild `distroless/static`. Die Daten liegen in **SQLite über `modernc.org/sqlite`** (reines Go, eine einzige Datei im Volume `/data`, leicht zu sichern). SQLite statt bbolt, weil Freigaben und Gruppen Beziehungen sind, die sich mit SQL einfacher und prüfbar abfragen lassen.

- **HTTP-API** `/api/v1/…` mit JSON, **nur über TLS**. Zertifikat und Schlüssel kommen als Dateien über Umgebungsvariablen. Fehlen sie, erzeugt die Zentrale beim ersten Start ein eigenes Zertifikat und schreibt dessen Fingerabdruck (SHA-256) ins Log. Der Explorer zeigt den Fingerabdruck bei der ersten Verbindung, merkt ihn sich nach Bestätigung und lehnt danach jedes andere Zertifikat ab.
- **Datenmodell:** `hosts` (wie `termix.Host`, ohne Geheimnisse), `folders` (Pfad mit „ / “), `users` (Konto, Basisname, eigener Tier, Quelle: lokal/AD), `groups` (Name, optional AD-Gruppe als SID), `members`, `grants` (Gruppe → Host **oder** Ordner, Recht `connect` oder `manage`), `devices` (Geräteschlüssel, siehe 3), `audit` (wer hat was geändert).
- **Rechte:** Eine Freigabe an einem Ordner gilt für alle Unterordner und Hosts darin. `manage` schließt `connect` **nicht** ein, weil der Tier zusätzlich entscheidet (siehe 4). Verwalter sind Mitglieder einer Gruppe mit `manage` auf dem obersten Ordner. In der Oberfläche heißen sie „Admin der Zentrale“: Das Merkmal `admin` einer Gruppe zählt wie `manage` auf alles (auch Hosts ohne Ordner), gibt aber nie `connect`. Die Zentrale filtert immer auf dem Server: Hosts ohne Freigabe schickt sie gar nicht erst.
- **Passwörter:** Standardmäßig speichert die Zentrale **keine**. Gemeinsame Zugänge (z. B. ein lokales Notfallkonto) kommen frühestens nach dem ersten Testprogramm und nur, wenn sie eingeschaltet werden. Dann sind sie mit **AES-256-GCM** verschlüsselt, mit einem Hauptschlüssel aus einem Docker-Secret (`RAXOON_MASTER_KEY_FILE`), der nicht in der Datenbank liegt. Sie werden nur an Benutzer mit „Verbinden“ ausgeliefert, und jeder Abruf wird protokolliert.

## 3. Erkennung über die Windows-Anmeldung

**Stufe 1 (erstes Testprogramm, ohne AD) – Geräteschlüssel mit Freigabe:**
1. Der Explorer erzeugt je Windows-Benutzer und PC ein **Ed25519-Schlüsselpaar**. Der private Schlüssel liegt mit DPAPI geschützt im Datenordner.
2. Bei der Anmeldung schickt er `DOMÄNE\Benutzer` (aus der Windows-Anmeldung), den PC-Namen und den öffentlichen Schlüssel. Die Zentrale antwortet mit einer Zufallszahl, der Explorer unterschreibt sie und erhält dafür ein Sitzungs-Token (8 Stunden).
3. Ein neuer Schlüssel ist zunächst **„wartet auf Freigabe“**. Ein Verwalter bestätigt ihn einmal in der Verwaltung. Nur im **Testmodus** (`RAXOON_TRUST=test`, deutlich im Explorer angezeigt) werden neue Schlüssel automatisch angenommen.

So kann niemand einfach einen fremden Benutzernamen eintippen. Der Schutz besteht in der einmaligen Freigabe durch einen Verwalter.

**Stufe 2 (AD):**
- **Anmeldung per Kerberos/Negotiate ohne Passworteingabe:** Der Explorer holt sich mit `github.com/alexbrainman/sspi/negotiate` ein Ticket für `HTTP/<zentrale>`. Die Zentrale prüft es mit `github.com/jcmturner/gokrb5` und einer Keytab-Datei (Docker-Secret). Den Benutzernamen liefert damit das AD selbst.
- **Gruppen:** Die Zentrale fragt per LDAP (eigenes Dienstkonto, LDAPS) die Gruppen des Benutzers ab, auch verschachtelte (Regel `1.2.840.113556.1.4.1941`), und speichert das 15 Minuten zwischen. Eine Raxoon-Gruppe wird über die **SID** mit einer AD-Gruppe verknüpft, damit ein Umbenennen im AD nichts kaputt macht.
- **Ohne AD:** eigenes Passwort je Benutzer, gespeichert als argon2id-Hash. Danach gibt es dasselbe Sitzungs-Token.
- Ist AD eingerichtet, sind Geräteschlüssel nur noch im Testmodus erlaubt.

## 4. Tier-Konten

**Regel:** Aus dem **angemeldeten Konto** ergibt sich der eigene Tier. Daraus folgt, welche Tiers man sehen und verbinden darf. Für jeden Host ergibt sich das Verbindungskonto aus dem Basisnamen und dem Tier des Hosts. Den Tier eines Hosts bestimmt weiter sein Tag (`internal/tiers`: `tier0` … `tier3`). Hosts ohne Tier-Tag zählen als Standard-Tier (3).

Einstellbar in der Zentrale (Standardwerte):

| Tier | Kontomuster | eigener Tier sieht und verbindet |
|---|---|---|
| 0 | `T0-{name}` | 0 |
| 1 | `T1-{name}` | 1 |
| 2 | `T2-{name}` | – (wird nur als Verbindungskonto benutzt) |
| 3 | `{name}` | 3, 2 |

Die Domäne des Verbindungskontos ist ebenfalls einstellbar. Kontonamen werden ohne Rücksicht auf Groß-/Kleinschreibung verglichen. Das spezifischste Muster gewinnt, also `T0-{name}` vor `{name}`.

**Vorrang beim Benutzernamen:** Nennt das Anmeldeprofil oder der Host selbst einen Benutzer (bei RDP zuerst der RDP-Benutzer), gilt dieser. Das Konto aus der Tabelle wird nur eingesetzt, wenn dort nichts steht (Stand 3.2, Todo #2512).

**Rechte je Host:**
- **sichtbar** = Freigabe `connect` oder `manage`
- **verbindbar** = Freigabe `connect` **und** der Tier des Hosts gehört zu den Tiers, die das eigene Konto verbinden darf
- **verwaltbar** = Freigabe `manage`, unabhängig vom Tier

Sichtbare, aber nicht verbindbare Hosts erscheinen **ausgegraut**, mit dem Grund („Tier 0 – nur vom Sprung-Host“). Die Zentrale rechnet das und liefert es als `Access`. Der Explorer zeigt es nur an. Das Passwort für das Tier-Konto bleibt wie bei den Anmeldeprofilen auf dem PC (Secret-Store, Schlüssel `login/<Konto>`) und wird bei Bedarf abgefragt.

**Abnahmebeispiel durchgerechnet.** Hosts: A (`tier3`), B (`tier2`), C (`tier1`), D (`tier0`). Die Gruppe „Admins“ hat `connect` auf dem obersten Ordner. Beide Konten sind in „Admins“, nur „Nachname“ ist zusätzlich in „Verwalter“ (`manage` auf dem obersten Ordner).

| Angemeldet | eigener Tier | A tier3 | B tier2 | C tier1 | D tier0 |
|---|---|---|---|---|---|
| `Nachname` (normaler PC) | 3 (Muster `{name}`) | verbinden als **Nachname** | verbinden als **T2-Nachname** | ausgegraut, verwaltbar | ausgegraut, verwaltbar |
| `T0-Nachname` (Sprung-Host) | 0 (Muster `T0-{name}`, Basis „Nachname“) | nicht angezeigt | nicht angezeigt | nicht angezeigt | verbinden als **T0-Nachname** |

Hosts, die man weder verbinden noch verwalten darf, werden gar nicht angezeigt. Ausgegraut erscheint nur, was man pflegen darf. Deshalb gilt:
- „T0-Nachname“ sieht **nur Tier 0**.
- „Nachname“ verbindet Tier 3 und 2. Tier 1 und 0 sieht er nur, weil er Verwalter ist, und dort sind sie ausgegraut.
- Ein Kollege ohne „Verwalter“ sieht nur A und B.

## 5. Unterschriebene Exportdatei für Tier 0

**Entscheidung:** Die Datei baut auf der vorhandenen Hostdatei auf (`hostsource.Snapshot`, Format 1). Hinzu kommt eine Hülle `{"format":"raxoon-export/1","keyId":…,"payload":"<Base64 des Snapshots>","sig":"<Base64>"}` mit einer **Ed25519**-Unterschrift über die Payload. Der Snapshot enthält zusätzlich das Erstellungsdatum und ein Gültigkeitsdatum (Standard 90 Tage). Danach wird ein Hinweis angezeigt, die Datei wird aber nicht gesperrt.

- Der **Signierschlüssel** liegt nur in der Zentrale (Volume, getrennt von der Datenbank). Ein Verwalter erzeugt den Export für einen Tier oder eine Gruppe und lädt ihn als Datei herunter.
- Der **öffentliche Schlüssel** liegt auf dem Sprung-Host in `%ProgramData%\Raxoon\export-keys.txt`. Dort kann nur ein Administrator schreiben, ein Tier-0-Benutzer kann den Schlüssel also nicht austauschen. Liegt dort ein Schlüssel, nimmt der Explorer **nur noch unterschriebene Dateien** an. Er merkt sich das Datum der zuletzt angenommenen Datei und lehnt ältere ab (Schutz gegen das Zurückspielen alter Stände).
- Der Speicherort „Exportdatei“ ist nur zum Lesen da (`Caps.ReadOnly`): Alle Bearbeiten-Funktionen sind ausgeblendet. Unsignierte Hostdateien funktionieren weiter wie bisher, solange kein Schlüssel hinterlegt ist.

## 6. Übernahme aus Termix, Sync, Einzelplatz, Umbenennung

- **Übernahme aus Termix:** Ein Verwalter startet in der Zentrale „Aus Termix übernehmen“ (Adresse und API-Key werden nur für diesen Lauf benutzt). Übernommen werden Hosts, Ordner und Tags, **ohne Passwörter**. Die Zentrale merkt sich die Termix-ID, deshalb legt ein zweiter Lauf nichts doppelt an, sondern gleicht ab. Termix selbst wird nicht verändert und bleibt nutzbar.
- **Sync in der Zentrale:** Die Sync-Profile werden in der Zentrale gespeichert. Der Lauf aus `internal/serversync`/`engine` schreibt über die Store-Schnittstelle in die Zentrale statt nach Termix. Die Geheimnisse der Quellen kommen weiter aus Umgebungsvariablen bzw. Docker-Secrets. Wie bisher wird nichts gelöscht, sondern markiert. Der Status erscheint in der Verwaltung statt im Platzhalter-Host. Der heutige Container `termix-sync` bleibt für reine Termix-Nutzer erhalten.
- **Einzelplatz:** Der Speicherort `local` ist eine Datei `hosts.json` im Datenordner (keine Geheimnisse, deshalb lesbar und leicht zu sichern). Man hat alle Rechte, und Tiers laufen wie heute über Tags und Anmeldeprofile. Ohne Einrichtung startet Raxoon in diesem Modus. Ein Wechsel nach Termix oder in die Zentrale ist per Export und Import möglich.
- **Umbenennung:**
  - Datenordner `%APPDATA%\Raxoon`: Fehlt er und gibt es `%APPDATA%\TermixExplorer`, wird beim ersten Start **kopiert, nicht verschoben**. So funktioniert eine alte Version notfalls weiter.
  - Secret-Store: neuer Präfix `Raxoon/`. Fehlt dort ein Eintrag, wird unter `TermixExplorer/` gelesen und der Eintrag übernommen.
  - Die Programmdatei heißt `Raxoon.exe`.
- **Update-Übergang (nur Vorschlag, Adressen werden nicht geändert):** Die laufenden 2.x-Versionen suchen `TermixExplorer.exe` in den bisherigen Release-Seiten (`git.lrafs.net/beubl/Termix-Explorer`, GitHub `Beseco/Termix-Importer`). Vorschlag:
  - Die Releases 3.x werden weiter dort veröffentlicht und hängen **dieselbe Datei zusätzlich als `TermixExplorer.exe`** an. Die 2.x-Version aktualisiert sich damit.
  - Beim ersten Start legt 3.0 die Verknüpfung „Raxoon“ an und benennt sich in `Raxoon.exe` um.
  - Ein Umbenennen der Repos entscheidet der User später, in Schritt 7. GitHub und Gitea leiten umbenannte Repos weiter, das wird vorher getestet.

## 7. Team-Zugänge (3.3, Todo #2541)

Umsetzung des Punkts „Passwörter“ aus Abschnitt 2. Teil 1 ist die Zentrale, Teil 2 (#2542) die Bedienung in Raxoon.

**Regeln**
- Verschlüsselt werden Passwort bzw. Schlüssel und Passphrase, jeweils mit eigener Nonce. Zugangsnummer und Feldname sind als Zusatzdaten gebunden. Name, Benutzername und Fingerabdruck stehen lesbar in der Datenbank.
- Anlegen, ändern, löschen, Gruppen zuordnen: nur Admins der Zentrale. Keine Liste enthält ein Geheimnis.
- Abruf nur für einen Server: „Verbinden“ samt Tier-Regel **und** berechtigte Gruppe **und** Tier des Zugangs **und** Zuordnung am Server. Auch Admins brauchen dafür Gruppe und passendes Konto. Lässt sich der Abruf nicht protokollieren, gibt es kein Geheimnis.
- Jeder Zugang hat einen eigenen Tier, den nur Admins ändern (Todo #2592). Benutzen und zuordnen kann ihn nur ein Konto, das diesen Tier verbinden darf (Tabelle in Abschnitt 4), egal welchen Tier-Tag der Server trägt. Sonst käme ein normales Konto an ein Tier-0-Passwort, indem es den Zugang einem eigenen Server zuordnet oder den Tag des Servers ändert. Zugänge aus Testständen ohne Tier bekommen beim ersten Start einmalig den niedrigsten Tier ihrer Server, sonst den Standard-Tier.
- Zuordnen: „Verwalten“ auf dem Server **und** berechtigte Gruppe **und** passender Tier. Admins der Zentrale dürfen immer zuordnen, denn sie könnten Gruppe und Tier ohnehin ändern. Lösen darf jeder, der den Server verwaltet.
- Ändert ein Verwalter, der den Zugang nicht benutzen darf (Gruppe oder Tier), das Ziel (Adresse, Ports, Verbindungsarten, Sprung-Hosts, „Zertifikat ignorieren“), wird die Zuordnung gelöst. Das gilt auch für Server, die über einen so geänderten Sprung-Host erreicht werden.
- Der Hauptschlüssel wird an den gespeicherten Zugängen geprüft. Sind keine gespeichert, gilt jeder gültige Schlüssel.

**Schnittstelle** (unter `/api/v1/`, eine Zentrale vor 3.3 antwortet auf `credentials` mit 404)

| Aufruf | Wer | Inhalt |
|---|---|---|
| `GET credentials` | alle Angemeldeten | `{"status":{"state","message"},"credentials":[{"id","name","kind","username","keyType","fingerprint","tier","usable"}]}`. `usable`: eigene Gruppe und Tier des Kontos passen. Admins sehen alle, dazu `groups` und `hosts` (Nummern); andere nur für sie nutzbare Zugänge |
| `POST credentials`, `PUT credentials/{id}` | Admins | `{"name","kind":"password"\|"key","username","secret","passphrase","groups":[…],"tier":3}`. Beim Ändern: `secret` leer = bleibt, `groups` oder `tier` weggelassen = bleibt. Beim Anlegen ohne `tier` gilt der Standard-Tier |
| `DELETE credentials/{id}` | Admins | löst auch alle Zuordnungen; geht auch ohne passenden Hauptschlüssel |
| `PUT hosts/{id}/credential` | Verwalter des Servers | `{"credentialId":3}`, `0` löst. Antwort: der Server |
| `POST hosts/{id}/credential/secret` | berechtigte Gruppe mit „Verbinden“ und passendem Tier | `{"credentialId","name","kind","username","secret","passphrase","host":{…}}` |

- `GET hosts` nennt je Server `credential: {"id","name","kind","usable","reason","username"}` (`username` nur, wenn nutzbar), wenn einer zugeordnet ist. `PUT hosts/{id}` meldet `credentialReleased: true`, wenn die Zuordnung dabei gelöst wurde.
- `state`: `an`, `aus` (kein Hauptschlüssel), `schluesseldatei` (nicht lesbar) oder `falscher-schluessel`. Sonst abgelehnte Aufrufe liefern dann 503 mit `code: "team-credentials-<state>"` und einem anzeigbaren Text.
- Protokoll: `zugang-anlegen`, `zugang-ändern`, `zugang-löschen`, `zugang-zuordnen`, `zugang-lösen`, `zugang-abruf`.

**Pflichten für Teil 2:** Das Geheimnis erst beim Verbinden holen, nur im Speicher halten, nie speichern, protokollieren oder an die Oberfläche geben. Verbinden nur zu dem Server aus `host` der Antwort, nicht zur Adresse aus einer älteren Liste. Bei Verbindungen über einen Sprung-Host dessen Zugang getrennt abrufen.

**Umsetzung in Raxoon (Teil 2):** Vorrang Team-Zugang, dann Anmeldeprofil, dann eigenes Konto. Scheitert der Team-Zugang, wechselt Raxoon nie still, sondern nur auf „Mit eigener Anmeldung“ (gilt je Tab und Server). Anzeigen oder Kopieren des Passworts ist nicht eingebaut (Frage #2547). Anleitung: `docs/wiki/Team-Zugaenge.md`.

## Reihenfolge der folgenden Todos

1. #2219 Zwischenschicht `internal/hoststore`, Termix als erste Umsetzung, `hostsource` darauf umstellen (keine sichtbare Änderung)
2. #2220 Grundgerüst Zentrale: Container, TLS, SQLite, Hosts und Ordner
3. #2221 Zentrale: Geräteschlüssel (Stufe 1), Gruppen, Freigaben, Tier-Regel mit Test des Abnahmebeispiels
4. #2222 Explorer an die Zentrale anbinden (Fingerabdruck, ausgegraut, Verbinden mit Tier-Konto)
5. #2223 **Erstes Testprogramm** mit Zentrale und einem Prüfbefehl für alles
6. #2224 AD: Kerberos, LDAP-Gruppen, ohne AD eigenes Passwort
7. #2225 Unterschriebene Exportdatei für Tier 0
8. #2226 Übernahme aus Termix, Sync in die Zentrale
9. #2227 Einzelplatz-Modus
10. #2228 Umbenennung in Raxoon, Update-Übergang (Repos nur nach Entscheidung des Users)
11. #2229 Anmeldeprofile ohne Passwörter weitergeben, #2230 leere Ordner löschen (unabhängig, passen nach 4)
12. Sicherheitsprüfung (Sicherheitsprüfer)

## Annahmen (ohne Rückfrage getroffen, einstellbar)

- Tier 1 hat ein eigenes Konto `T1-{name}` und sieht nur Tier 1, genau wie Tier 0.
- Hosts ohne Tier-Tag gehören zu Tier 3.
- Wer einen Host weder verbinden noch verwalten darf, sieht ihn nicht, auch nicht ausgegraut.
