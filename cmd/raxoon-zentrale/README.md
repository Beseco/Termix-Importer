# Raxoon-Zentrale im lokalen Test

In diesem Ordner mit `docker compose up --build -d` starten. Die Zentrale erkennt Kollegen an ihrem Windows-Namen (zunächst über einen Geräteschlüssel, den ein Verwalter einmal freigibt) und gibt nur die Server heraus, die für ihre Gruppen freigegeben sind. Ohne Anmeldung sieht man nichts. Admins der Zentrale (Gruppe mit Merkmal „admin“) sehen und pflegen alle Server und Ordner, auch ohne Ordner; verbinden können sie nur mit einer Freigabe „Verbinden“. Im Betrieb meldet man sich über das Active Directory an (`RAXOON_AUTH=ldap`) oder, ohne AD, mit einem eigenen Passwort (`RAXOON_AUTH=passwort`). Für die erste Einrichtung braucht es das Betreiber-Token (`RAXOON_ADMIN_TOKEN`, mindestens 16 Zeichen, in der Compose-Vorlage vorbereitet).

Beim ersten Start entsteht ein Zertifikat im Datenvolume. Den SHA-256-Fingerabdruck mit `docker compose logs` prüfen. Für ein eigenes Zertifikat die auskommentierten Einstellungen in der Compose-Vorlage aktivieren. Beide Dateien müssen für Benutzer 65532 lesbar sein.

### Technische Details

**Anmeldung (Stufe 1).** `POST /api/v1/auth/challenge` mit `{account, computer, publicKey}` (Ed25519, Base64) liefert eine Zufallszahl. Der Explorer unterschreibt `raxoon-login/1\0<account>\0<nonce>` und schickt `{challengeId, signature}` an `POST /api/v1/auth/login`. Antwort: Token (8 Stunden), danach `Authorization: Bearer <token>`. Ein neuer Schlüssel ist „wartet auf Freigabe“ (403), bis ein Verwalter `POST /api/v1/devices/{id}/approve` aufruft. Unbekannte Konten bekommen dieselbe 403-Antwort und hinterlassen nichts. Mit `RAXOON_TRUST=test` werden neue Schlüssel automatisch angenommen (nur Test, Warnung im Log).

**Anmeldewege (`RAXOON_AUTH`).**
- `passwort` ist der Standard, wenn `RAXOON_AUTH` fehlt. `geraet` (Stufe 1, Geräteschlüssel wie oben) gilt nur, wenn es ausdrücklich gesetzt wird: der Kontoname wird vom Gerät nur behauptet, Schutz ist allein die Freigabe durch einen Verwalter.
- `passwort`: eigenes Passwort je Benutzer. Ein Verwalter setzt es mit `PUT /api/v1/users/{id}/password {"password":…}` (mindestens 10 Zeichen; bestehende Sitzungen des Kontos enden). Gespeichert wird nur ein argon2id-Hash (64 MiB, 3 Durchläufe); `GET /users` zeigt nur `hasPassword`. Selbst ändern: `POST /api/v1/me/password {"old","new"}`. Ein von jemand anderem vergebenes Passwort (Verwalter, Betreiber-Token, `benutzer-anlegen`) ist ein **Startpasswort**: Bis der Benutzer ein eigenes gesetzt hat, sind nur `GET me` und `POST me/password` erlaubt, alles andere antwortet mit 403 und `"code":"password-change-required"`; Anmeldung und `me` melden `mustChangePassword`.
- `ldap`: Anmeldung per LDAP-Bind am AD, nur verschlüsselt (`ldaps://…` oder `ldap://…` mit StartTLS, Zertifikat wird geprüft; eigene CA über `RAXOON_LDAP_CA_FILE`). Einstellungen: `RAXOON_LDAP_URL`, `RAXOON_LDAP_BASE_DN`, Dienstkonto `RAXOON_LDAP_BIND_DN` + `RAXOON_LDAP_BIND_PASSWORD_FILE` (empfohlen; sonst `RAXOON_LDAP_UPN_DOMAIN`, dann Bind als `name@domäne` und Sitzungen nur 1 Stunde), optional `RAXOON_LDAP_USER_FILTER` (Standard `(&(objectClass=user)(sAMAccountName=%s))`, gesperrte AD-Konten werden nicht gefunden), `RAXOON_LDAP_NAME_ATTR` (Standard `sAMAccountName`), `RAXOON_LDAP_NESTED` (`ad` = Regel 1.2.840.113556.1.4.1941, `rekursiv` für andere LDAP-Server), `RAXOON_LDAP_SERVER_NAME`. Verschachtelte Gruppen werden aufgelöst und alle 15 Minuten über das Dienstkonto neu geholt; ist das Konto im AD gesperrt oder gelöscht, endet die Sitzung. AD-Benutzer werden beim ersten Anmelden mit Quelle `ad` angelegt.
- Gruppen der Zentrale werden mit einer AD-Gruppe verknüpft: `{"name":"Admins","adGroup":"CN=Raxoon-Admins,OU=Gruppen,DC=firma,DC=local"}` (nur der vollständige DN, Groß-/Kleinschreibung egal; der Kurzname wird bewusst nicht mehr angenommen, weil er im AD nicht eindeutig ist – wer irgendwo eine gleichnamige Gruppe anlegen darf, bekäme sonst die Rechte. Alte Verknüpfungen mit Kurznamen wirken nicht mehr und müssen auf den DN umgestellt werden). Mitglied ist dann, wer im AD (auch verschachtelt) in dieser Gruppe ist – zusätzlich zu den in der Zentrale eingetragenen Mitgliedern.
- Anmeldung mit Passwort (beide Modi): `POST /api/v1/auth/password {"account","password","computer"}` → Token wie oben. Nach 5 Fehlversuchen ist das Konto 15 Minuten gesperrt (429), ebenso eine Absender-Adresse nach 30 Fehlversuchen über beliebige Konten. Höchstens 4 Passwort-Berechnungen laufen gleichzeitig (Speicher); weitere warten bis 3 Sekunden, dann 503 mit `Retry-After`. Löschen oder Umbenennen eines Benutzers beendet seine Sitzungen. Das Betreiber-Token besser als Datei (`RAXOON_ADMIN_TOKEN_FILE`, Docker-Secret) als als Umgebungsvariable übergeben. `GET /api/v1/auth/methods` sagt dem Explorer, welcher Weg gilt.
- **Angemeldet bleiben:** Mit `"remember":true` liefert `auth/password` zusätzlich `rememberToken` und `rememberExpires`. `POST /api/v1/auth/resume {"token","computer"}` holt damit eine neue Sitzung (8 Stunden), `POST /api/v1/auth/forget {"token"}` meldet ab. Gespeichert wird nur der SHA-256 des Tokens (Tabelle `remember`), gebunden an den Passwort-Hash bzw. im AD an `pwdLastSet`: Nach jedem Passwortwechsel gilt es nicht mehr. Höchstdauer `rememberDays` in `PUT /api/v1/admin/policy` (0–90, Standard 7, 0 = verboten; gilt rückwirkend), `auth/methods` nennt sie (`0` auch im AD-Modus ohne Dienstkonto). `DELETE /api/v1/users/{id}/sessions` (Admins) beendet alle laufenden und gemerkten Anmeldungen eines Benutzers. Nach einer Wiederherstellung gelten keine gemerkten Anmeldungen mehr.
- Im Passwort- und AD-Modus ist die Geräteanmeldung **abgeschaltet** (403). Nur mit `RAXOON_TRUST=test` (Testmodus) ist sie zusätzlich erlaubt; die Zentrale warnt dann beim Start im Protokoll. Passwörter stehen nie im Protokoll, in der Datenbank oder in Antworten.
- Kerberos (Anmeldung ohne Passworteingabe) ist noch nicht eingebaut.
- Test gegen einen echten LDAP-Server: `tools/test-ldap.sh` (OpenLDAP mit eigener Test-CA im Docker, LDAPS und StartTLS, verschachtelte Gruppen).

**Rechte.** Freigaben: Gruppe → Server oder Ordner (gilt für Unterordner, `""` = alles), Recht `connect` oder `manage`. Server ohne eines der beiden Rechte sieht man nicht (404). `GET /hosts` liefert je Server `access` mit `connect`, `manage`, `account` (Verbindungskonto, z. B. `T2-Nachname`), `tier` und `reason` (warum ausgegraut). Ändern, Anlegen, Löschen und Verschieben verlangen `manage` (sonst 403), Ordner ebenso. Benutzer, Gruppen, Mitglieder, Freigaben, Geräte und Protokoll (`/users`, `/groups`, `/groups/{id}/members`, `/grants`, `/devices`, `/audit`) darf nur pflegen, wer in einer Gruppe mit `"admin": true` ist oder das Betreiber-Token benutzt. Das Betreiber-Token verwaltet alles, hat aber kein Verbindungskonto.

**Team-Zugänge.** Gemeinsame Passwörter und SSH-Schlüssel, AES-256-GCM-verschlüsselt mit dem Hauptschlüssel aus `RAXOON_MASTER_KEY_FILE` (32 Byte, 64 Hex-Zeichen oder Base64; für Benutzer 65532 lesbar). Ohne ihn ist die Funktion aus, mit einem falschen meldet sie das und überschreibt nichts. Schnittstelle: `docs/konzepte/raxoon-3.0.md`, Abschnitt 7.

**Tier-Regel.** Standard: `T0-{name}` sieht Tier 0, `T1-{name}` sieht Tier 1, `{name}` sieht Tier 3 und 2, Tier 2 wird nur als Verbindungskonto benutzt. Anpassbar mit einer JSON-Datei (`RAXOON_CONFIG_FILE`): `{"domain":"FIRMA","connectDomain":"FIRMA","defaultTier":3,"tiers":[{"tier":0,"pattern":"T0-{name}","sees":[0]}, …]}`. Hosts ohne Tier-Tag zählen als `defaultTier`.

**Erste Einrichtung ohne curl.** Den ersten Verwalter im laufenden Container anlegen:
`docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <Konto>` (Konto ohne Domäne). Das legt bei Bedarf die Gruppe „Zentrale-Betreiber“ (`admin: true`) an, nimmt das Konto auf und zeigt im Passwortmodus ein Startpasswort (jeder Aufruf setzt ein neues – so lässt sich ein vergessenes Passwort zurücksetzen; `--ohne-passwort` lässt es weg). Bei der Anmeldung mit Startpasswort fragt Raxoon sofort nach einem eigenen Passwort (mindestens 10 Zeichen). Erst nach dem Speichern erscheint die Serverliste. Der Verwalter pflegt unter **„Zentrale verwalten“** Benutzer, Gruppen, AD-Gruppen (DN), Freigaben, Geräte, Exportdatei und Protokoll; Freigaben auch per Rechtsklick auf Ordner oder Server → „Freigaben…“. Raxoon nutzt dafür die normale Anmeldung des Verwalters, nicht das Betreiber-Token. Zusätzliche Wege nur für Verwalter: `GET /api/v1/admin/targets` (alle Ordner und Server, nur Name/Adresse/Ordner/Tier) und `GET /api/v1/admin/settings` (Anmeldeweg, Tier-Kontoschema).

**Übernahme aus Termix in Raxoon (ohne Befehl am Server).** Verwalter öffnen **„Zentrale verwalten → Aus Termix übernehmen“**: Termix-Zugang wählen (die gespeicherte Verbindung aus den Einstellungen oder Adresse und API-Key einmalig, der Key wird nicht gespeichert) → **Vorschau** (neu, schon vorhanden, gemeldet; Liste je Ordner; alte Ordner mit „\“ werden gemeldet, nicht umbenannt) → **Freigaben** je Ordner (Gruppe mit „Verbinden“ oder „Verwalten“, gilt für Unterordner, leer lassen ist erlaubt) → **Übernehmen** mit Rückfrage. Ein zweiter Lauf legt nichts doppelt an. Passwörter und Schlüssel werden nie übertragen. Der Befehl `uebernahme` am Server bleibt als Alternative. Technisch: Raxoon liest Termix selbst (`internal/termix`, `ReadForCentralImport`, ohne Geheimnisse) und ruft `POST /api/v1/admin/import/plan` bzw. `…/apply` (Verwalter) auf; die Zentrale braucht keinen Zugang zu Termix.

**Einrichtung per curl** (Beispiel):

```sh
T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"
curl -ksS -H "$T" $api/folders --json '{"path":"Firma"}'
curl -ksS -H "$T" $api/groups --json '{"name":"Admins"}'
curl -ksS -H "$T" $api/users --json '{"account":"Nachname"}'
curl -ksS -H "$T" $api/groups/1/members --json '{"userId":1}'
curl -ksS -H "$T" $api/grants --json '{"groupId":1,"folder":"Firma","perm":"connect"}'
```

Beispiel für den lokalen Test mit selbst erzeugtem Zertifikat. Die Option -k überspringt die Zertifikatsprüfung.

```sh
api=https://127.0.0.1:18443/api/v1
T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"
curl -ksS -H "$T" "$api/folders" --json '{"path":"Labor"}'
curl -ksS -H "$T" "$api/hosts" --json '{"name":"Test","ip":"192.0.2.1","folder":"Labor"}'
curl -ksS -H "$T" "$api/hosts"
```

Für beide Listen gilt GET zum Lesen und POST zum Anlegen. Mit angehängter Kennnummer wie /hosts/1 liest GET einen Eintrag, PUT ersetzt ihn vollständig und DELETE entfernt ihn. Ordnerpfade sind eigenständige Einträge mit „ / “ als Trenner. Umbenennen betrifft genau diesen Pfad und seine direkt zugeordneten Server. Unbekannte Ordner und belegte Löschziele ergeben HTTP 409.

Passwort- und Schlüsselfelder ergeben HTTP 400. Auch in Freitexten wie Notizen und Tags dürfen keine Geheimnisse stehen. Diese Texte werden unverändert gespeichert.

## Statusseite und Version

Ohne Anmeldung erreichbar sind nur `GET /` (Statusseite, HTML) und `GET /api/v1/info` (`{"name":"Raxoon-Zentrale","version":"…"}`) – nur Name und Version. Die Version setzt der Bau (`-ldflags "-X main.version=…"`; Dockerfile aus `app.go`, Server-Paket aus dem Tag). Beim selbst erzeugten Zertifikat (Ed25519, `/data/server.pem`) legt die Zentrale zusätzlich `/data/browser.pem` (ECDSA) für Clients ohne Ed25519 an; Raxoon und der Sync bekommen weiter das Hauptzertifikat.

## Starter und Update-Pakete

`/server` im Image ist der Starter (`cmd/raxoon-starter`), das Programm der Zentrale liegt daneben als `/raxoon-zentrale`. Der Starter führt die höchste bewährte Fassung aus `/data/update/fassungen` aus, wenn sie neuer ist als die im Image, sonst die im Image. Befehle (`/server benutzer-anlegen …`) laufen mit derselben Fassung. Er prüft Unterschrift und Prüfsumme bei jedem Start und führt genau die geprüften Bytes aus (versiegelte Kopie im Arbeitsspeicher).

- **Paket** (`.rxu`, `internal/zentraleupdate/paket.go`): Kennung, Beschreibung (Version, System, Größe, SHA-256), Ed25519-Unterschrift, Programm. Der öffentliche Schlüssel steht in `internal/zentraleupdate/release.pub`; ohne ihn nimmt die Zentrale kein Paket an.
- **Hochladen** (nur Admins, sonst 403): `POST /api/v1/admin/update/check` mit den ersten `HeadSize` Bytes sagt, welche Version im Paket steckt; `POST /api/v1/admin/update` mit dem ganzen Paket als Inhalt (kein Formular) nimmt es an (202). Abgelehnt: 422, beschäftigt: 423, zu groß: 413. `GET /api/v1/admin/update` liefert Version, `busy` und den letzten Ausgang. Jeder Versuch steht im Protokoll (`update-hochgeladen`, `update-abgelehnt`). In Raxoon: `central_update.go`, `internal/hoststore/update.go`.
- **Annehmen:** `/server update-einspielen <Datei>` bzw. `Store.Accept`. Nur höhere Version, nur passendes System. Der Starter bemerkt das Paket von selbst.
- **Wechsel** (`cmd/raxoon-starter/wechsel.go`): `wechsel.json` anlegen → alte Fassung anhalten → sichern → neue Fassung im Probelauf (antwortet nur im Container, von außen 503) → dreimal gesund → festschreiben → Freigabe. Bis zum Löschen von `wechsel.json` gilt die alte Fassung; liegt die Datei beim Start noch da, werden alte Fassung und Datenbank wiederhergestellt. Kein zweiter Versuch von selbst.
- **Absprachen mit künftigen Fassungen** (`vertrag.go`) dürfen sich nie ändern: Der Starter im Image kann viel älter sein als das Programm.
- **Prüfen:** `tools/test-update-zentrale.sh` (echte Container, auch der Schritt von 3.2). Testbauten setzen einen Wegwerfschlüssel über `RAXOON_TEST_UPDATE_KEY`; sie warnen beim Start.

## Sichern und Wiederherstellen

Beides geht nur für Verwalter (Betreiber-Token oder Mitglied einer Gruppe mit Merkmal „admin“), alle anderen bekommen 403.

**Sichern (im laufenden Betrieb):**

```sh
curl -ksS -H "$T" -OJ "$api/admin/backup"
```

Das liefert eine Datei `raxoon-zentrale-JJJJ-MM-TT-HHMM.sqlite` (eine konsistente Kopie, die Zentrale muss dafür nicht angehalten werden). Im Protokoll steht ein Eintrag „sicherung“.

**Was die Sicherung enthält:** alles aus der Datenbank – Server, Ordner, Benutzer, Gruppen, Freigaben, Geräte (nur öffentliche Geräteschlüssel), Passwort-Hashes (argon2id, keine Klartextpasswörter), Team-Zugänge (verschlüsselt) und das Protokoll. Die Datei gehört deshalb wie ein Passwort-Tresor behandelt (nicht unverschlüsselt auf Freigaben oder in E-Mails; sie wird von der Zentrale nicht verschlüsselt).

**Was sie nicht enthält** (liegt als Datei im Datenvolumen `/data` oder in der Umgebung und muss bei einem Serverumzug extra mitgenommen werden):
- `/data/server.pem` – Zertifikat samt privatem Schlüssel der Zentrale. Fehlt es, erzeugt die Zentrale ein neues; dann stimmt der Fingerabdruck in den Raxoon-Programmen nicht mehr und muss neu bestätigt werden.
- `/data/export-key.pem` – Schlüssel, mit dem Exportdateien unterschrieben werden. Fehlt er, entsteht ein neuer; Sprung-Hosts mit dem alten öffentlichen Schlüssel lehnen neue Exportdateien dann ab.
- Hauptschlüssel der Team-Zugänge (`RAXOON_MASTER_KEY_FILE`). Getrennt von den Sicherungen aufbewahren; ohne ihn sind die gespeicherten Zugänge verloren.
- Betreiber-Token, Anmeldeweg, LDAP-Einstellungen und Tier-Regeln (Umgebungsvariablen bzw. Konfigurationsdatei im Compose-Projekt).

**Wiederherstellen:**

```sh
curl -ksS -H "$T" "$api/admin/restore" \
  -F bestaetigung=WIEDERHERSTELLEN -F datei=@raxoon-zentrale-2026-12-22-1030.sqlite
```

Das Feld `bestaetigung` muss vor der Datei stehen und genau `WIEDERHERSTELLEN` enthalten, sonst passiert nichts. Ablauf: Die Zentrale prüft die Datei (ist SQLite, Integritätsprüfung, alle Tabellen der Zentrale vorhanden, Schemaversion nicht neuer als diese Zentrale, keine Verweise ins Leere). Kaputte, fremde oder zu neue Dateien werden mit 422 und der Meldung „… Es wurde nichts verändert.“ abgelehnt. Dann legt sie eine **Vorsicherung** des aktuellen Stands unter `/data/sicherungen/vor-wiederherstellung-JJJJ-MM-TT-HHMMSS.sqlite` an (misslingt das, wird nichts verändert) und tauscht die Datenbank atomar aus – ohne Neustart des Containers. Anmeldungen bleiben bestehen, solange es das Konto auch in der Sicherung gibt. Im Protokoll steht „wiederherstellung“ (der Eintrag liegt in der neuen Datenbank, nach dem Austausch). Sicherungen älterer Zentralen (ohne Schemaversion) werden angenommen und ergänzt. Größtes Hochladen: 1 GB. Vorsicherungen werden nicht automatisch gelöscht; bei Bedarf von Hand aufräumen.

Eine Wiederherstellung rückgängig machen: die Vorsicherung aus `/data/sicherungen/` mit demselben Befehl wieder hochladen (vorher herunterkopieren: `docker compose cp raxoon-zentrale:/data/sicherungen/<Datei> .`).

**Sichern per Volume-Kopie** (auch für den Serverumzug): Zentrale anhalten, dann das ganze Volume kopieren – das enthält Datenbank, Zertifikat und Schlüssel zusammen:

```sh
docker compose stop raxoon-zentrale
docker run --rm -v <Projektname>_daten:/data -v "$PWD":/sicherung alpine tar czf /sicherung/zentrale-daten.tgz -C /data .
docker compose start raxoon-zentrale
```

Zurückspielen in ein leeres Volume: `tar xzf` in umgekehrter Richtung bei angehaltener Zentrale. Nicht bei laufender Zentrale einzelne Datenbankdateien kopieren, das kann eine inkonsistente Sicherung ergeben.

Mit `docker compose down` beenden. Das Volume mit Datenbank und selbst erzeugtem Zertifikat samt privatem Schlüssel bleibt erhalten.
