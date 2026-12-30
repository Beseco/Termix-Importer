# Sicherung und Wiederherstellung

Die Zentrale lässt sich sichern, ohne sie anzuhalten. Sichern und Wiederherstellen dürfen nur Verwalter.

## Sichern

In Raxoon unter **„Zentrale verwalten → Sicherung“** den Knopf **„Sicherung speichern…“** wählen und einen Ort wählen, der nur für Admins zugänglich ist. Raxoon speichert eine Datei `raxoon-zentrale-JJJJ-MM-TT-HHMM.sqlite`. Im Protokoll steht danach ein Eintrag „sicherung“.

**Wichtig:** Die Sicherungsdatei enthält alles aus der Datenbank, auch Passwort-Hashes (keine Klartextpasswörter) und die Team-Zugänge (verschlüsselt). Sie gehört daher wie ein Passwort-Tresor behandelt: nicht unverschlüsselt auf einer Freigabe ablegen und nicht per E-Mail verschicken.

Empfehlung: Vor jeder Änderung an der Zentrale (Update, Umbau, Großimport) eine Sicherung anlegen und zusätzlich regelmäßig, z. B. wöchentlich.

## Was nicht in der Sicherung steckt

Diese Dinge liegen als Dateien im Datenvolume oder in der Konfiguration des Compose-Projekts. Beim Umzug auf einen neuen Server müssen sie extra mitkommen:

- **Zertifikat und privater Schlüssel der Zentrale** (`/data/server.pem`). Fehlen sie, erzeugt die Zentrale ein neues. Dann stimmt der Fingerabdruck in Raxoon nicht mehr, und alle Kollegen müssen ihn neu bestätigen.
- **Exportschlüssel** (`/data/export-key.pem`), mit dem die Exportdateien für Tier 0 unterschrieben werden. Fehlt er, entsteht ein neuer. Sprung-Hosts mit dem alten Schlüssel lehnen neue Exportdateien dann ab.
- **Hauptschlüssel der Team-Zugänge** (Datei aus `RAXOON_MASTER_KEY_FILE`, z. B. `sync/hauptschluessel.txt`). Er fehlt in der Sicherung mit Absicht: Wer nur die Sicherung hat, kann die Zugänge nicht lesen. **Getrennt von den Sicherungen aufbewahren**, z. B. im Passwort-Tresor. Ohne ihn sind die Team-Zugänge verloren.
- **Betreiber-Token, Anmeldeweg, LDAP-Einstellungen und Tier-Regeln** (Umgebungsvariablen bzw. Konfigurationsdatei).

## Wiederherstellen

1. In Raxoon **„Zentrale verwalten → Sicherung“** → **„Aus Sicherung wiederherstellen…“**.
2. Die Sicherungsdatei wählen.
3. Die Warnung lesen: **Alle aktuellen Daten werden ersetzt.** Mit Rückfrage bestätigen.

Ablauf in der Zentrale:

- Die Datei wird geprüft: ist eine SQLite-Datenbank, Integrität in Ordnung, alle Tabellen vorhanden, Version nicht neuer als diese Zentrale, keine Verweise ins Leere.
- Ist die Datei kaputt, fremd oder zu neu, wird sie abgelehnt. Es wird nichts verändert.
- Vorher legt die Zentrale automatisch eine **Vorsicherung** des aktuellen Stands unter `/data/sicherungen/` an.
- Dann wird die Datenbank ausgetauscht, ohne Neustart. Anmeldungen bleiben bestehen, wenn das Konto auch in der Sicherung vorkommt.

Die Vorsicherung wird nicht automatisch gelöscht. Sie ist der Weg zurück, falls die eingespielte Sicherung nicht passt.

Passt der Hauptschlüssel nicht zu den Team-Zugängen der Sicherung, wird sie trotzdem eingespielt und Raxoon zeigt einen Hinweis. Die Zugänge bleiben unverändert gespeichert und sind wieder nutzbar, sobald am Server der ursprüngliche Hauptschlüssel eingesetzt ist.

**Nach dem Wiederherstellen prüfen:** Als Verwalter anmelden, Gruppen und Freigaben ansehen, eine Verbindung zu einem Testserver probieren.

## Automatische Sicherung vor einem Update

Vor einem Update per Update-Paket (ab 3.3) legt die Zentrale selbst eine Sicherung unter `/data/sicherungen/vor-update-<Version>-…` an. Startet die neue Version nicht richtig, spielt sie diese Sicherung von selbst zurück. Bei einem Update über die Konsole gibt es diese Sicherung nicht: vorher von Hand sichern.

## Eine Wiederherstellung rückgängig machen

Die Vorsicherung aus `/data/sicherungen/` mit demselben Vorgang wieder einspielen. Vorher herunterkopieren, z. B.:

```bash
docker compose cp raxoon-zentrale:/data/sicherungen/<Datei> .
```

## Technische Details

**Sichern per API** (Verwalter-Token oder Verwalter-Anmeldung):

```bash
curl -ksS -H "Authorization: Bearer $RAXOON_ADMIN_TOKEN" -OJ https://<zentrale>:8443/api/v1/admin/backup
```

**Wiederherstellen per API:** Das Feld `bestaetigung` muss vor der Datei stehen und genau `WIEDERHERSTELLEN` enthalten:

```bash
curl -ksS -H "Authorization: Bearer $RAXOON_ADMIN_TOKEN" https://<zentrale>:8443/api/v1/admin/restore \
  -F bestaetigung=WIEDERHERSTELLEN -F datei=@raxoon-zentrale-JJJJ-MM-TT-HHMM.sqlite
```

Größe der Datei beim Hochladen: höchstens 1 GB. Eine abgelehnte Datei kommt mit Status 422 und dem Hinweis „Es wurde nichts verändert.“ zurück.

**Sichern per Volume-Kopie** (für Serverumzug oder vollständige Kopie mit Zertifikat und Schlüssel). Die Zentrale vorher anhalten:

```bash
docker compose stop raxoon-zentrale
docker run --rm -v <Projektname>_daten:/data -v "$PWD":/sicherung alpine tar czf /sicherung/zentrale-daten.tgz -C /data .
docker compose start raxoon-zentrale
```

Zurückspielen in ein leeres Volume: Zentrale anhalten und das Archiv mit `tar xzf` in das Volume entpacken. Einzelne Datenbankdateien bei laufender Zentrale zu kopieren kann eine inkonsistente Sicherung ergeben.
