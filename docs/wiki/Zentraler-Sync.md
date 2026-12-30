# Zentraler Sync

> Ab Raxoon 3 heißt der Explorer **Raxoon** (bisher Termix Explorer). Wo unten „Explorer“ steht, ist Raxoon gemeint.

Der **Zentrale Sync** (`termix-sync`) gleicht die Hosts aus den Quellen von Raxoon – vCenter, Proxmox, CSV, RDM – regelmäßig mit Termix ab. Er läuft als Docker-Container auf dem Server, neben Termix. Damit stimmen die Hosts in Termix auch dann, wenn niemand den Explorer am PC gestartet hat.

Diese Seite richtet sich an Admins. Die Einrichtung in Raxoon selbst steht unter [Funktionen](Funktionen).

## Was der Sync macht

- Legt neue Hosts in Termix an, aktualisiert geänderte und verschiebt Hosts in die richtigen Ordner.
- **Löscht nie.** Hosts, die in der Quelle fehlen, bekommen nur den Tag `nicht-in-quelle`. Kehren sie zurück, verliert sich der Tag wieder.
- Von Hand verschobene Hosts und von Hand gesetzte Tags bleiben erhalten.
- Ein Tier-Tag aus der Quelle (z. B. Proxmox-Tag `tier1`) ersetzt den bisherigen Tier-Tag.
- Der Container liest die Profildatei bei jedem Lauf neu. Nach einem neuen Export ist kein Neustart nötig.

> **Hinweis Raxoon 3:** Die Server aus Termix in die neue Zentrale zu übernehmen geht jetzt direkt in Raxoon unter „Zentrale verwalten → Aus Termix übernehmen“ (mit Vorschau und Freigaben für Gruppen), ohne Befehl am Server. Der Befehl `uebernahme` der Zentrale bleibt als Alternative. Siehe `cmd/raxoon-zentrale/README.md`.

> **Mit der Zentrale** (Datenquelle „Zentrale“ in den Einstellungen) schreibt der Sync am PC in die Zentrale, nicht nach Termix. Du brauchst dort das Recht „Verwalten“ im Zielordner. Für den regelmäßigen Abgleich läuft der Server-Sync in der Zentrale mit: Exportdatei als `raxoon-zentrale/sync/profiles.json` ablegen und in der `.env` `RAXOON_SYNC_CONFIG=/config/profiles.json` setzen. Passwörter und Tokens der Quellen kommen in die `.env` und als Eintrag unter `environment:` in die `compose.yaml` (Raxoon zeigt die Zeilen beim Export). Die folgenden Schritte gelten für Termix.

## Voraussetzungen

- Termix läuft als Docker-Container mit einer `docker-compose.yml`.
- In Termix gibt es einen eigenen Benutzer **„sync“** mit API-Key. Neue Hosts gehören diesem Benutzer. Damit das Team sie sieht, im Profil im Explorer unter **„Neue Hosts teilen mit“** die Rolle(n) eintragen. Der Export warnt, wenn das fehlt.
- Ein Profil im Explorer, das mit **„Quelle abfragen (Vorschau)“** geprüft wurde.
- Für Proxmox ein API-Token mit Leserechten. Das Token braucht Leserecht auf `/`, sonst bricht die Abfrage mit einer klaren Meldung ab.
- Docker und Docker Compose auf dem Server.

## Schritt 1: Profile exportieren

1. In Raxoon die **Sync-Seite** öffnen und **„Alle Profile für den Server exportieren…“** wählen.
2. Die Datei auf den Server kopieren, als `termix-sync/profiles.json` neben die `docker-compose.yml` von Termix.
3. Die Datei für den Container lesbar machen: `chmod 644 termix-sync/profiles.json` (Besitzer `root`, siehe Abschnitt „Wer darf die Profildatei ändern?“).

Die Datei enthält **keine Passwörter und Tokens**. Die kommen in die `.env` (Schritt 4). Sie legt aber fest, an welche Server der Sync die Passwörter schickt. Deshalb gilt für sie dasselbe wie für die `.env` (siehe unten).

## Schritt 2: Image bauen

Ohne Registry, direkt aus dem Git-Repository:

```bash
docker build -t termix-sync https://git.lrafs.net/beubl/Termix-Explorer.git#<Tag>
```

Ab Raxoon 3 steht hinter dem `#` der Tag der Veröffentlichung, z. B. `v3.1.0` (die genaue Nummer steht in den Versionshinweisen). Der alte Weg mit `:v2` am Ende (z. B. `#v2.12.0:v2`) gilt nur noch für Tags bis 2.12.0.

**Ist das Repository privat**, geht der Bau über eine lokale Kopie:

```bash
git clone https://git.lrafs.net/beubl/Termix-Explorer.git
docker build -t termix-sync Termix-Explorer
```

## Schritt 3: Compose-Eintrag

Diesen Block unter `services:` in die bestehende `docker-compose.yml` einfügen:

```yaml
  termix-sync:
    image: termix-sync
    restart: unless-stopped
    stop_grace_period: 40s # laufender Abgleich darf zu Ende laufen
    environment:
      TERMIX_URL: http://termix:8080        # interner Name/Port des Termix-Containers
      TERMIX_API_KEY: ${TERMIX_SYNC_API_KEY} # API-Key des Termix-Benutzers "sync"
      TERMIX_VERIFY_SSL: "true"
      SYNC_INTERVAL: 15m
      # Geheimnisse der Profile (Token, Passwörter) – siehe Abschnitt „Geheimnisse je Profil“.
      # Die .env liest Compose nur, um ${…} zu ersetzen; sie landet NICHT automatisch im
      # Container. Deshalb muss jede Geheimnis-Variable hier einzeln durchgereicht werden:
      # je Profil mit Token oder Passwort eine Zeile, Namensregel siehe Wiki „Zentraler Sync“.
      SYNC_PROXMOX_S_D_TOKEN: ${SYNC_PROXMOX_S_D_TOKEN} # Beispiel für das Profil „Proxmox Süd“
    volumes:
      - ./termix-sync/profiles.json:/config/profiles.json:ro
      - termix-sync-data:/data
```

Unter `volumes:` ergänzen:

```yaml
  termix-sync-data:
```

Die Zeile `SYNC_PROXMOX_S_D_TOKEN` ist nur ein Beispiel. Für jedes Profil mit Geheimnis eine eigene Zeile nach der Namensregel unten eintragen.

## Schritt 4: `.env` mit den Geheimnissen

Die Datei `.env` liegt neben der `docker-compose.yml`:

```env
TERMIX_SYNC_API_KEY=hier-der-api-key-des-sync-benutzers
SYNC_PROXMOX_S_D_TOKEN=hier-das-proxmox-token
```

Die `.env` nur für den Admin lesbar machen (`chmod 600 .env`) und nicht ins Repository übernehmen.

### Geheimnisse je Profil

Jedes Profil mit Token oder Passwort braucht eine Umgebungsvariable mit diesem Namen:

- Präfix `SYNC_`, dann der Profilname in **Großbuchstaben**.
- Jedes Zeichen, das kein Buchstabe A–Z und keine Ziffer ist, wird zu `_`.
- Endung `_TOKEN` oder `_PASSWORD`, je nach Quelle.

Beispiel: Das Profil „Proxmox Süd“ bekommt `SYNC_PROXMOX_S_D_TOKEN`. Das Leerzeichen und das `Ü` werden jeweils zu `_`.

Fehlt die Variable, wird das Profil übersprungen und im Log gemeldet.

## Umgebungsvariablen

| Variable | Bedeutung |
|---|---|
| `TERMIX_URL`, `TERMIX_API_KEY` | Termix-Adresse (im Compose-Netz intern) und API-Key des Sync-Benutzers |
| `TERMIX_VERIFY_SSL` | `false` für selbst signierte Zertifikate (Standard `true`) |
| `SYNC_INTERVAL` | Takt, z. B. `15m` (Standard), mindestens `1m` |
| `SYNC_STATUS=0` | schaltet den Statuseintrag ab (Standard: an), siehe unten |
| `SYNC_ONCE=1` | nur ein Lauf (Test), Exit-Code 0 bei Erfolg, 2 bei Fehlern |
| `SYNC_<PROFIL>_TOKEN` / `_PASSWORD` | Geheimnis je Profil, Namensregel siehe oben |

## Schritt 5: Testen und starten

**Erst testen** – ein einzelner Lauf, der danach beendet ist:

```bash
docker compose run --rm -e SYNC_ONCE=1 termix-sync
echo $?
```

Exit-Code `0`: alle Profile sind gelaufen. Exit-Code `2`: mindestens ein Profil ist fehlgeschlagen; die Meldung steht in der Ausgabe.

**Dann dauerhaft starten:**

```bash
docker compose up -d termix-sync
docker logs -f termix-sync
```

Der Container startet sofort einen Lauf und danach alle `SYNC_INTERVAL`. Pro Profil steht eine Zeile im Log, im Aufbau so:

```
<Datum Uhrzeit> Sync startet (<Anzahl> Profile)
<Datum Uhrzeit> <Profilname>: <Anzahl> Geräte, <neu> neu, <geändert> geändert, <markiert> markiert
```

Vor dieser Zeile steht je Profil eine Zeile `<Profilname>: verbinde mit <Host> (Quelle vmware|proxmox)` (bei CSV/RDM: `lese Datei <Pfad>`). **Diese Host-Zeile regelmäßig prüfen:** Steht dort ein unbekannter Server, wurde die Profildatei verändert und Passwörter würden dorthin gehen. Zugangsdaten stehen nie im Log.

## Statuseintrag in Termix

Nach jedem Lauf schreibt der Sync eine kurze Statuszeile in einen eigenen Host in Termix: Name „Termix-Sync Status“, Tag `termix-sync:status`, Adresse `127.0.0.1`, Port `1`, Benutzer `termix-sync-status`, keine Zugangsdaten. Der Host wird beim ersten Lauf angelegt und danach nur noch aktualisiert (gesucht wird über den Tag und die festen Kennzeichen, es gibt immer nur einen). In der Notiz steht in der ersten Zeile ein JSON mit Zeitpunkt, Anzahl Profile, Fehlern je Profil und den Zahlen (neu/geändert/unverändert/markiert), darunter derselbe Stand als Text. Fehlertexte sind bereinigt (keine Passwörter, keine Zugangsdaten in Adressen, gekürzt). Der Explorer kann diesen Eintrag später anzeigen; so braucht der Container keinen offenen Port.

- Der normale Abgleich fasst diesen Host nie an (kein Zuordnen, kein Markieren als „nicht in Quelle“).
- Als Statuseintrag gilt ein Host nur, wenn alle Kennzeichen zusammen passen: Tag `termix-sync:status`, Adresse `127.0.0.1`, Port `1` und Benutzer `termix-sync-status`. Nur der Tag reicht nicht.
- Ein echtes Gerät mit dem Tag `termix-sync:status` bleibt sichtbar und wird vom Sync nicht überschrieben.
- Adresse, Port, Benutzer oder Tag des Statuseintrags nicht von Hand ändern. Der Sync erkennt den Eintrag dann nicht mehr und legt einen neuen an; der alte bleibt stehen.
- Den Eintrag bitte nicht löschen oder bearbeiten; er wird beim nächsten Lauf überschrieben (bei Löschen: neu angelegt).
- Klappt das Schreiben nicht, steht eine Warnung im Log; Ergebnis und Exit-Code des Sync ändern sich dadurch nicht.
- Abschalten mit `SYNC_STATUS=0`. Dann legt der Sync den Host nicht an und schreibt nichts hinein (ein vorhandener Eintrag bleibt unverändert stehen).
- Der Sync-Benutzer in Termix braucht dafür keine zusätzlichen Rechte; er legt den Host wie jeden anderen an.

## Sicherheit: Wer darf die Profildatei ändern?

Die Profildatei (`termix-sync/profiles.json`) ist für die Sicherheit genauso wichtig wie die `.env`. Ihr Inhalt bestimmt, an welchen Server der Sync welches Passwort oder Token schickt (Feld `host` je Profil) und welche Termix-Zugangsdaten an welche Hosts gehängt werden. Wer die Datei ändern kann, kann Passwörter an einen fremden Rechner umleiten. Deshalb gilt:

- **Nur Admins dürfen die Datei ändern.** Besitzer `root`, Rechte `0644`: lesbar für den Container, schreibbar nur für root. Die Datei nicht per Netzwerkfreigabe oder über ein gemeinsames Konto ablegen, auf das weitere Personen schreiben können.
- **Die `.env` nur für Admins lesbar machen:** Besitzer `root`, Rechte `0600`. Sie enthält API-Key und Geheimnisse.
- **Nach jeder Änderung prüfen,** ob Host und Ordner stimmen, bevor der Container den nächsten Lauf macht. Besonders aufmerksam sein, wenn ein Profil plötzlich einen anderen `host` hat oder die Zertifikatsprüfung abgeschaltet ist (`verifySsl: false`).
- **Der Termix-Benutzer „sync“** bekommt nur die Rechte, die er für den Abgleich braucht. Er soll nur die Zugangsdaten sehen, die der Sync an neue Hosts hängen soll. Keine Admin-Rechte in Termix, und sein API-Key gehört nur in die `.env`.
- **Der Container läuft als eigener, unprivilegierter Benutzer** (`nonroot`). Er kann die Profildatei nicht ändern, weil das Volume nur lesbar eingebunden ist (`:ro`). Dieses `:ro` in der Vorlage nicht entfernen.

Wer die Datei ändern darf, hat Zugriff auf alle Geheimnisse des Sync. Deshalb nur Admins eintragen, die auch die Termix-Zugangsdaten verwalten.

## Typische Fehler

**„Profile nicht lesbar“**
Die Datei `profiles.json` fehlt oder ist für den Container nicht lesbar. Prüfen, ob der Pfad im Volume stimmt (`./termix-sync/profiles.json`), und `chmod 644` setzen. Beim Test mit `SYNC_ONCE=1` endet der Container dabei mit Exit-Code 2, im Dauerbetrieb läuft er weiter und versucht es beim nächsten Lauf erneut.

**„SYNC_INTERVAL ungültig“**
Der Wert hat ein falsches Format oder ist kleiner als eine Minute. Gültig sind z. B. `15m` oder `1h`, mindestens `1m`. Der Container beendet sich mit Exit-Code 1.

**„Umgebungsvariable SYNC_… fehlt – Profil übersprungen“**
Das Geheimnis fehlt in der `.env` oder ist nicht im Compose-Eintrag durchgereicht. Namensregel prüfen (siehe oben).

**„<A> und <B> nutzen beide SYNC_… – Profil umbenennen“**
Zwei Profile ergeben nach der Namensregel dieselbe Variable, z. B. „Proxmox Süd“ und „Proxmox-Süd“ (beide `SYNC_PROXMOX_S_D_TOKEN`). Damit würde ein Geheimnis an das falsche System gehen, deshalb überspringt der Sync **beide** Profile und meldet es im Log. Abhilfe: einen der beiden Profilnamen im Explorer ändern, danach die Profildatei neu exportieren und den Sync testen (`SYNC_ONCE=1`). Die Variable im Compose-Eintrag und in der `.env` muss dann zum neuen Namen passen.

**Exit-Code 2 beim Test mit `SYNC_ONCE=1`**
Mindestens ein Profil ist fehlgeschlagen. Die Meldung zu diesem Profil im Log lesen, z. B. Quelle nicht erreichbar, Token ohne Leserecht oder Termix-Zugang abgelehnt.

**„Netzwerk-Scans laufen im Container nicht“**
Profile mit Netzwerk-Scan (nmap) laufen nur auf dem PC mit dem Explorer. Für den Server ein Profil mit einer der anderen Quellen verwenden.

**Exit-Code 1 bei Start mit „TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein“**
Eine der beiden Variablen fehlt im Compose-Eintrag oder die `.env` ist nicht gefunden worden.

Im Dauerbetrieb läuft der Container weiter, auch wenn ein Lauf Fehler meldet. Fehler stehen dann nur im Log, deshalb regelmäßig `docker logs termix-sync` ansehen.

## Verwandte Seiten

- [Erste Schritte](Erste-Schritte)
- [Funktionen](Funktionen)
- [FAQ](FAQ)
- [Vergleich mit RDM](Vergleich-mit-RDM)
