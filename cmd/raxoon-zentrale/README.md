# Raxoon-Zentrale im lokalen Test

In diesem Ordner mit `docker compose up --build -d` starten. Bis zur Einführung der Anmeldung hat jeder mit Zugriff volle Schreibrechte. Nur auf einem isolierten Testsystem mit Beispieldaten verwenden. Die Vorlage veröffentlicht den Dienst auf dem lokalen Rechner. Andere Container im selben Compose-Netz können ihn ebenfalls erreichen.

Beim ersten Start entsteht ein Zertifikat im Datenvolume. Den SHA-256-Fingerabdruck mit `docker compose logs` prüfen. Für ein eigenes Zertifikat die auskommentierten Einstellungen in der Compose-Vorlage aktivieren. Beide Dateien müssen für Benutzer 65532 lesbar sein.

### Technische Details

Beispiel für den lokalen Test mit selbst erzeugtem Zertifikat. Die Option -k überspringt die Zertifikatsprüfung.

```sh
api=https://127.0.0.1:18443/api/v1
curl -ksS "$api/folders" --json '{"path":"Labor"}'
curl -ksS "$api/hosts" --json '{"name":"Test","ip":"192.0.2.1","folder":"Labor"}'
curl -ksS "$api/hosts"
```

Für beide Listen gilt GET zum Lesen und POST zum Anlegen. Mit angehängter Kennnummer wie /hosts/1 liest GET einen Eintrag, PUT ersetzt ihn vollständig und DELETE entfernt ihn. Ordnerpfade sind eigenständige Einträge mit „ / “ als Trenner. Umbenennen betrifft genau diesen Pfad und seine direkt zugeordneten Server. Unbekannte Ordner und belegte Löschziele ergeben HTTP 409.

Passwort- und Schlüsselfelder ergeben HTTP 400. Auch in Freitexten wie Notizen und Tags dürfen keine Geheimnisse stehen. Diese Texte werden unverändert gespeichert.

Mit `docker compose down` beenden. Das Volume mit Datenbank und selbst erzeugtem Zertifikat samt privatem Schlüssel bleibt erhalten.
