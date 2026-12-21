# Raxoon-Zentrale im lokalen Test

In diesem Ordner mit `docker compose up --build -d` starten. Die Zentrale erkennt Kollegen an ihrem Windows-Namen (zunächst über einen Geräteschlüssel, den ein Verwalter einmal freigibt) und gibt nur die Server heraus, die für ihre Gruppen freigegeben sind. Ohne Anmeldung sieht man nichts. Noch ohne Active Directory. Für die erste Einrichtung braucht es das Betreiber-Token (`RAXOON_ADMIN_TOKEN`, mindestens 16 Zeichen, in der Compose-Vorlage vorbereitet).

Beim ersten Start entsteht ein Zertifikat im Datenvolume. Den SHA-256-Fingerabdruck mit `docker compose logs` prüfen. Für ein eigenes Zertifikat die auskommentierten Einstellungen in der Compose-Vorlage aktivieren. Beide Dateien müssen für Benutzer 65532 lesbar sein.

### Technische Details

**Anmeldung (Stufe 1).** `POST /api/v1/auth/challenge` mit `{account, computer, publicKey}` (Ed25519, Base64) liefert eine Zufallszahl. Der Explorer unterschreibt `raxoon-login/1\0<account>\0<nonce>` und schickt `{challengeId, signature}` an `POST /api/v1/auth/login`. Antwort: Token (8 Stunden), danach `Authorization: Bearer <token>`. Ein neuer Schlüssel ist „wartet auf Freigabe“ (403), bis ein Verwalter `POST /api/v1/devices/{id}/approve` aufruft. Unbekannte Konten bekommen dieselbe 403-Antwort und hinterlassen nichts. Mit `RAXOON_TRUST=test` werden neue Schlüssel automatisch angenommen (nur Test, Warnung im Log).

**Rechte.** Freigaben: Gruppe → Server oder Ordner (gilt für Unterordner, `""` = alles), Recht `connect` oder `manage`. Server ohne eines der beiden Rechte sieht man nicht (404). `GET /hosts` liefert je Server `access` mit `connect`, `manage`, `account` (Verbindungskonto, z. B. `T2-Nachname`), `tier` und `reason` (warum ausgegraut). Ändern, Anlegen, Löschen und Verschieben verlangen `manage` (sonst 403), Ordner ebenso. Benutzer, Gruppen, Mitglieder, Freigaben, Geräte und Protokoll (`/users`, `/groups`, `/groups/{id}/members`, `/grants`, `/devices`, `/audit`) darf nur pflegen, wer in einer Gruppe mit `"admin": true` ist oder das Betreiber-Token benutzt. Das Betreiber-Token verwaltet alles, hat aber kein Verbindungskonto.

**Tier-Regel.** Standard: `T0-{name}` sieht Tier 0, `T1-{name}` sieht Tier 1, `{name}` sieht Tier 3 und 2, Tier 2 wird nur als Verbindungskonto benutzt. Anpassbar mit einer JSON-Datei (`RAXOON_CONFIG_FILE`): `{"domain":"FIRMA","connectDomain":"FIRMA","defaultTier":3,"tiers":[{"tier":0,"pattern":"T0-{name}","sees":[0]}, …]}`. Hosts ohne Tier-Tag zählen als `defaultTier`.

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

Mit `docker compose down` beenden. Das Volume mit Datenbank und selbst erzeugtem Zertifikat samt privatem Schlüssel bleibt erhalten.
