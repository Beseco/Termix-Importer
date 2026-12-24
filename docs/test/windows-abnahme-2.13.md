# Windows-Abnahme für Version 2.13 – alles in einem Durchgang

Diese Anleitung fasst vier Prüfungen zusammen, die nur an einem echten Windows-PC gehen. **Teil A (#1818) und Teil B (#1866) sind bereits bestanden**; offen sind nur C und D:

| Teil | Thema | Ursprüngliches Todo |
|---|---|---|
| A | Anmeldeprofile („Tier 3“, „Tier 0“) | #1818 |
| B | Karte „Letzter Server-Sync“ (bestanden) | #1866 |
| C | Erreichbarkeit von Web-Geräten (Drucker, Switch, NAS) | #1878 |
| D | Neuer Host und neuer Ordner direkt im Explorer | #2102 |

Planen Sie für die offenen Teile C und D etwa 30–45 Minuten ein. Es genügt, wenn Sie bei jedem Schritt das Kästchen abhaken oder notieren, was anders aussah. Gefundene Abweichungen bitte **nicht** selbst beheben, nur melden (siehe ganz unten).

---

## 0. Vorbereitung (einmal für alle Teile)

### 0.1 Testprogramm besorgen

> **Hinweis:** Die Dateien der Version 2.13 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Für alle Tests genügt eine der beiden Varianten. Wenn Sie Zugriff auf die fertigen Dateien haben, sparen Sie mit A die Installation der Bauwerkzeuge. Mit B können Sie das Programm selbst bauen.

**A: fertige Test-EXE**

Die Dateien zum Stand `53f4536` (mit allen Korrekturen, auch Programmsperre für den Sync, neue Ordner-Schreibweise „ / “ und Rückfrage zu alten Ordnern) stehen in Klaus zum Herunterladen: auf der Projektübersicht in der Kachel „Downloads für deine Tests“, dort „Windows-Testprogramm 2.13“, „Sync-Paket 2.13 (Docker)“ und „Prüfsummen 2.13“.
Ablage auf der Klaus-VM: `/srv/klaus/projects/termix-explorer-testbuilds/2.13-53f4536/` (in Klaus unter `/projects/termix-explorer-testbuilds/2.13-53f4536/`).
Die älteren Ordner `2.13-21a9b94`, `2.13-b71ccc2`, `2.13-6997063` und `2.13-b8e04b0` sind überholt, bitte nicht mehr verwenden: Ihnen fehlen Korrekturen.
Das Sync-Paket (`termix-sync-test.tar.gz`) ist aus demselben Stand neu gebaut; ein altes Image bitte ersetzen.

1. Laden Sie `TermixExplorer.exe` und `SHA256SUMS.txt` herunter und legen Sie sie in einen eigenen Ordner auf dem Windows-PC.
2. Öffnen Sie dort PowerShell und geben Sie ein:

   ```powershell
   Get-FileHash .\TermixExplorer.exe -Algorithm SHA256
   Get-Content .\SHA256SUMS.txt
   ```

3. Vergleichen Sie den Wert unter „Hash“ mit der Zeile für `TermixExplorer.exe`. Groß- und Kleinschreibung spielen keine Rolle. Bei einer Abweichung die Datei nicht starten.
4. Starten Sie die geprüfte Datei per Doppelklick. Die Testversion ist unsigniert. Falls SmartScreen warnt, wählen Sie „Weitere Informationen“ und „Trotzdem ausführen“, sofern Sie der Quelle vertrauen.

- [ ] Der Explorer öffnet sich.

**B: Explorer selbst bauen**

Voraussetzungen auf dem Windows-PC (einmalig): [Go](https://go.dev/dl/) 1.26 oder neuer, [Node.js](https://nodejs.org/) (aktuelle LTS-Version), Git und Wails. Wails installieren Sie in einer PowerShell mit:

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
```

Dann, ebenfalls in der PowerShell:

```powershell
git clone -b klaus/entwicklung https://git.lrafs.net/beubl/Termix-Explorer.git
cd Termix-Explorer
wails build -clean -trimpath -ldflags "-s -w"
```

- [ ] Die Datei `build\bin\TermixExplorer.exe` ist entstanden.
- [ ] Sie starten sie per Doppelklick; das Programm öffnet sich.

Hinweise:
- Ist der Ordner schon vorhanden, reicht `git fetch` und `git checkout klaus/entwicklung`, danach `git pull` und der Bau-Befehl.
- Gibt es den Zweig `klaus/entwicklung` im Repo noch nicht (er muss zuvor von Klaus bzw. dem Projektleiter hochgeladen werden), melden Sie das bitte, statt eine Alternative zu raten.
- Der Befehl `wails doctor` zeigt, falls etwas fehlt (z. B. WebView2 – ist unter Windows 10/11 normalerweise vorhanden).

**Für beide Varianten gilt:** Ihre bestehende Installation wird dadurch nicht verändert. Die Testversion zeigt trotzdem die offizielle Versionsnummer; das ist gewollt. Bitte **keine** Update-Abfrage („Neue Version verfügbar“) bestätigen.

#### Sync-Container (nur nötig, falls Teil B wiederholt werden soll – bestanden)

**A: fertiges Paket laden**

Laden Sie `termix-sync-test.tar.gz` und `SHA256SUMS.txt` aus denselben Downloads herunter und übertragen Sie sie auf den Docker-Rechner, der Termix erreicht. Prüfen Sie dort im Zielordner die Prüfsumme und laden Sie das Paket bei Übereinstimmung:

```bash
grep '  termix-sync-test.tar.gz$' SHA256SUMS.txt | sha256sum -c - && docker load < termix-sync-test.tar.gz
```

- [ ] Docker meldet das geladene Image `termix-sync-test:latest`.

**B: Sync-Container selbst bauen**

Auf dem Server, auf dem Termix läuft (oder einem Rechner mit Docker, der Termix erreicht):

```bash
git clone -b klaus/entwicklung https://git.lrafs.net/beubl/Termix-Explorer.git
docker build -t termix-sync-test Termix-Explorer
```

- [ ] Der Bau endet mit „Successfully tagged termix-sync-test“ (dauert beim ersten Mal ein bis zwei Minuten).

Das ist der gleiche Bau wie für die Veröffentlichung, nur mit dem Zweig statt dem Versions-Tag. Er wurde auf der Test-VM bereits einmal erfolgreich ausprobiert; ohne Zugangsdaten bricht der Container wie erwartet mit „TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein“ ab.

### 0.2 Termix-Zugang

Sie brauchen einen **Test-Termix** (oder Ihr echtes Termix – dann Vorsicht, siehe unten):

- [ ] Adresse des Termix und Zugangsdaten bereit; im Explorer ist die Verbindung eingerichtet und die Hostliste lädt.
- [ ] Für Teil B: In Termix ein Benutzer „sync“ mit API-Key (Anleitung: README, Abschnitt „Zentraler Sync (Docker)“, Schritt 2).
- [ ] Zwei bis drei Test-Hosts, die Sie ändern dürfen (für Teil A mindestens einen SSH-Host und, falls vorhanden, einen RDP-Host).

> Wichtig: In Teil A ändern Sie einen Host und in Teil B den Statuseintrag. Nehmen Sie dafür Hosts, an denen nichts hängt, oder merken Sie sich den ursprünglichen Zustand.

### 0.3 Sync-Container starten (für Teil B, jetzt schon vorbereiten)

- [ ] Im Explorer unter Sync ein Profil (z. B. CSV oder Proxmox) einrichten, „Quelle abfragen (Vorschau)“ funktioniert.
- [ ] Sync-Seite → „Alle Profile für den Server exportieren…“, Datei als `termix-sync/profiles.json` auf den Server legen (`chmod 644`).
- [ ] Container-Eintrag in die `docker-compose.yml` einfügen (Vorlage: `internal/serversync/docker-compose.example.yml`), dabei `image: termix-sync-test` eintragen. Zugangsdaten in die `.env`.
- [ ] Noch **nicht** dauerhaft starten – Teil B sagt, wann. Zum Probelauf: `docker compose run --rm -e SYNC_ONCE=1 termix-sync`

---

## Teil A – Anmeldeprofile (#1818) – bestanden

> Bereits bestanden: Rückmeldung „Passt“ (Todo #1818). Einzelschritte wie der Bitwarden-Agent wurden nicht einzeln gemeldet. Bei Zeitmangel kann Teil A entfallen.

Ziel: Verbinden, „Passwort merken“ und (optional) Bitwarden-SSH-Agent funktionieren mit dem echten Termix.

**A1. Profile anlegen**
- Tun: Einstellungen → Anmeldeprofile. Profil „Tier 3“ (Anmeldeart Passwort, Speichern erlaubt) und „Tier 0“ (Passwort, Speichern verboten) anlegen.
- Sehen: Beide Profile stehen in der Liste.
- [ ] erledigt

**A2. Profil einem Host zuweisen**
- Tun: Einen Test-Host bearbeiten → Anmeldung → Anmeldeprofil „Tier 3“ → speichern. Danach in der **Termix-Weboberfläche** diesen Host ansehen.
- Sehen: Am Host steht der Tag `anmeldung:Tier 3`; am Host ist kein Passwort mehr gespeichert.
- [ ] Tag vorhanden
- [ ] kein Passwort am Host

**A3. „Passwort merken“**
- Tun: SSH-Terminal zu diesem Host öffnen. Passwort eingeben und „Passwort merken“ ankreuzen. Terminal schließen und erneut öffnen.
- Sehen: Beim ersten Mal erscheint die Passwort-Abfrage mit dem Kästchen; beim zweiten Mal öffnet sich das Terminal ohne Abfrage.
- [ ] Abfrage beim ersten Mal
- [ ] keine Abfrage beim zweiten Mal

**A4. Profil „Tier 0“ (Speichern verboten)**
- Tun: Denselben Host auf „Tier 0“ stellen, Terminal öffnen. Danach in Windows die **Anmeldeinformationsverwaltung** öffnen (Startmenü → „Anmeldeinformationsverwaltung“ → Windows-Anmeldeinformationen).
- Sehen: Bei jedem Verbinden kommt die Abfrage, es gibt kein Kästchen „Passwort merken“, und es existiert kein Eintrag `TermixExplorer/login/tier 0`.
- [ ] Abfrage jedes Mal
- [ ] kein „Passwort merken“
- [ ] kein Eintrag in der Anmeldeinformationsverwaltung

**A5. RDP**
- Tun: Einen RDP-Host mit einem Profil versehen und verbinden – einmal im Tab, einmal im eigenen Fenster.
- Sehen: Beide Male kommt die Verbindung zustande bzw. die Abfrage erscheint wie bei SSH.
- [ ] im Tab
- [ ] im eigenen Fenster
- (Kein RDP-Host vorhanden? Hier „nicht getestet“ notieren.)

**A6. Unbekannter Profilname**
- Tun: In Termix-Weboberfläche am Host den Tag auf einen Profilnamen ändern, den es bei Ihnen nicht gibt (z. B. `anmeldung:Gibtsnicht`). Im Explorer das Terminal öffnen.
- Sehen: Eine Abfrage mit dem Hinweis, das Profil in den Einstellungen anzulegen.
- [ ] Hinweis erscheint

**A7. Schmales Fenster**
- Tun: Host bearbeiten, Fenster des Explorers schmal ziehen.
- Sehen: Port und Benutzer sind vollständig sichtbar (nichts abgeschnitten).
- [ ] Port vollständig
- [ ] Benutzer vollständig

**A8. Bitwarden-SSH-Agent (optional, nur wenn Sie Bitwarden nutzen)**
- Tun: Windows-Dienst „OpenSSH Authentication Agent“ beenden, Bitwarden-SSH-Agent aktivieren. Profil mit Anmeldeart „SSH-Schlüssel“ anlegen und SSH-Terminal verbinden.
- Sehen: Die Verbindung klappt über den Schlüssel aus Bitwarden.
- [ ] klappt / [ ] nicht getestet

Aufräumen: Am Ende die Tags und Profile nach Wunsch wieder entfernen.

---

## Teil B – „Letzter Server-Sync“ (#1866) – bestanden

> Bereits bestanden (Todo #1866). Nur nötig, falls Sie den Sync noch einmal prüfen wollen.

Ziel: Auf der Sync-Seite steht oben eine Karte, die zeigt, wann der Server-Sync zuletzt lief und ob Fehler auftraten.

**B1. Ohne Sync-Container**
- Tun: Container noch nicht gestartet (oder mit `SYNC_STATUS: "0"`). Explorer → Sync-Seite.
- Sehen: „Kein Server-Sync eingerichtet“.
- [ ] erledigt

**B2. Container einmal laufen lassen**
- Tun: `docker compose run --rm -e SYNC_ONCE=1 termix-sync` (ohne `SYNC_STATUS: "0"`). Danach Termix-Weboberfläche und Explorer ansehen (Liste aktualisieren).
- Sehen: In Termix gibt es jetzt den Host „Termix-Sync Status“. Im Explorer erscheint er **nicht** in der Hostliste, in den Ordnern, in der Suche, bei „Nur erreichbare“ und im Export.
- [ ] Host in Termix vorhanden
- [ ] im Explorer nirgends sichtbar (Liste, Ordner, Suche, „Nur erreichbare“, Export)

**B3. Normalfall**
- Tun: Sync-Seite öffnen.
- Sehen: Grüne Karte: „Letzter Server-Sync: vor x Minuten, n Profile, ohne Fehler“.
- [ ] grün, Angaben stimmen

**B4. Fehler**
- Tun: Ein Profil absichtlich kaputt machen (falsches Passwort in der `.env`), Container noch einmal laufen lassen, Sync-Seite neu laden.
- Sehen: Karte rot mit „1 mit Fehler“. „Fehler anzeigen“ klappt die Meldung je Profil auf; **kein Passwort** steht im Text.
- [ ] rot mit „1 mit Fehler“
- [ ] Meldung aufklappbar
- [ ] kein Passwort im Text

Danach das Passwort wieder richtig setzen und einmal laufen lassen (Karte wieder grün).

**B5. Sync läuft nicht mehr**
- Tun: In der Termix-Weboberfläche beim Host „Termix-Sync Status“ die Zeit in der ersten Notizzeile auf gestern setzen (oder den Container über 24 Stunden anhalten). Sync-Seite neu laden.
- Sehen: Gelbe Warnung „Server-Sync läuft anscheinend nicht mehr“.
- [ ] gelbe Warnung

**B6. Kaputte Notiz**
- Tun: Die Notiz des Statushosts durch beliebigen Unsinn ersetzen. Sync-Seite neu laden.
- Sehen: Ein neutraler Hinweis, kein Absturz.
- [ ] neutraler Hinweis, Programm läuft weiter

(Danach einen Container-Lauf, damit der Statuseintrag wieder stimmt.)

**B7. Offline-Kopie**
- Tun: Termix abschalten bzw. vom Netz trennen, Explorer neu starten, Sync-Seite öffnen.
- Sehen: Die Karte zeigt „Stand: …, Offline-Kopie“.
- [ ] erledigt

Termix danach wieder einschalten.

---

## Teil C – Web-Geräte (#1878)

Ziel: Geräte mit reiner Web-Oberfläche (Drucker, Switch, NAS) erscheinen mit richtigem Erreichbarkeits-Status.

Vorbereitung: Zwei bis drei solche Geräte als Hosts in Termix/Explorer haben (Verbindungsart Web; HTTP üblicherweise Port 80, HTTPS 443).

**C1. Vorher im Browser**
- Tun: Jedes Gerät im normalen Browser öffnen und notieren, ob es erreichbar ist.
- [ ] Geräte und Ergebnis notiert (Gerät: ___ erreichbar ja/nein)

**C2. „Nur erreichbare“**
- Tun: Im Explorer „Nur erreichbare“ einschalten.
- Sehen: Die erreichbaren Geräte sind sichtbar und grün.
- [ ] erreichbare Geräte sichtbar und grün

**C3. Mauszeiger auf den Status**
- Tun: Mit der Maus über den Status eines Geräts fahren.
- Sehen: Der angezeigte Web-Port passt zur ersten hinterlegten Adresse (HTTP 80 / HTTPS 443, falls nichts anderes eingestellt).
- [ ] Port passt

**C4. Nicht erreichbares Gerät**
- Tun: Falls ein Gerät ohnehin nicht erreichbar ist (oder ausschalten): Mit eingeschalteter lokaler Prüfung **ohne** Filter ansehen, dann mit „Nur erreichbare“. Nach Änderungen mindestens **eine Minute warten**, bevor Sie urteilen.
- Sehen: Ohne Filter roter Status; mit Filter fehlt das Gerät.
- [ ] rot ohne Filter
- [ ] fehlt mit Filter

Hinweis: Geprüft wird nur, ob die Verbindung zustande kommt – nicht, ob die Seite fehlerfrei lädt.

---

## Teil D – Neuer Host und neuer Ordner (#2102)

Ziel: Hosts und Ordner lassen sich direkt im Explorer anlegen und erscheinen danach auch in Termix.

Vorbereitung: Explorer mit Termix verbunden (nicht offline). Für D3 ein Anmeldeprofil, z. B. „Tier 3“ (siehe Teil A).
Die Test-Einträge heißen alle „test-…“; am Ende löschen Sie sie wieder (D7).

**D1. Knöpfe sichtbar**
- Sehen: In der Übersicht über der Tabelle stehen die Knöpfe „Neuer Host“ und „Neuer Ordner“.
- [ ] beide Knöpfe sichtbar

**D2. Neuen Ordner anlegen**
- Tun: „Neuer Ordner“ klicken, Namen `test-ordner` eingeben, „Anlegen“.
- Sehen: Meldung „Ordner angelegt“; der Ordner steht links im Baum (mit 0 Hosts) und ist ausgewählt.
- Tun: Oben links auf „Aktualisieren“ (Kreispfeil) klicken.
- Sehen: Der leere Ordner ist immer noch da.
- [ ] Ordner angelegt und nach dem Aktualisieren noch sichtbar
- Falls stattdessen die gelbe Meldung „Ordner nur vorläufig angelegt“ erscheint: notieren. Dann kann Ihr Termix keine leeren Ordner speichern; der Ordner bleibt, sobald ein Host darin liegt (D3).

**D3. Neuen Host im Ordner anlegen (mit Anmeldeprofil)**
- Tun: Rechtsklick auf `test-ordner` → „Neuer Host hier…“.
- Sehen: Der Dialog heißt „Neuer Host“, im Feld „Ordner“ steht schon `test-ordner`.
- Tun: Name `test-host-1`, Adresse `192.0.2.10`, Port 22 lassen. Unter „Anmeldung“ → „Anmeldeprofil“ → `Tier 3`. „Anlegen“.
- Sehen: Meldung „Host angelegt“; `test-host-1` steht im Ordner und ist markiert.
- [ ] Host angelegt, im richtigen Ordner

**D4. In Termix nachsehen**
- Tun: Termix im Browser öffnen (Knopf oben links „Termix im Browser öffnen“) und den Host `test-host-1` ansehen.
- Sehen: Host und Ordner `test-ordner` sind vorhanden. Am Host steht das Tag `anmeldung:Tier 3`; ein Passwort ist **nicht** gespeichert.
- [ ] in Termix vorhanden, Tag gesetzt, kein Passwort

**D5. Unterordner und Host ohne Ordner**
- Tun: Rechtsklick auf `test-ordner` → „Unterordner anlegen…“. Im Feld steht schon `test-ordner / ` (mit Leerzeichen um den Schrägstrich); dahinter `unter` ergänzen, „Anlegen“.
- Sehen: `unter` erscheint unterhalb von `test-ordner`.
- Tun: Danach in der **Termix-Weboberfläche** die Ordnerliste ansehen.
- Sehen: `unter` erscheint dort verschachtelt unter `test-ordner`, nicht als eigener Ordner mit Schrägstrich im Namen.
- Tun: „Neuer Host“ klicken. Ist links ein Ordner markiert, steht er im Feld „Ordner“ – das Feld leeren. Name `test-host-2`, Adresse `192.0.2.11`, Verbindungstyp „Remote Desktop“ (Port springt auf 3389), Anmeldung „Keine“. „Anlegen“.
- Sehen: `test-host-2` steht ohne Ordner in der Liste.
- [ ] Unterordner angelegt
- [ ] in der Termix-Weboberfläche verschachtelt unter `test-ordner`
- [ ] Host ohne Ordner angelegt

**D5a. Host im Unterordner umbenennen**
- Tun: Im Unterordner `unter` einen Host anlegen (oder `test-host-1` dorthin verschieben), dann bearbeiten und nur den Namen ändern (z. B. `test-host-1b`), „Speichern“.
- Sehen: Der Host bleibt im Unterordner und springt nicht in einen anderen Ordner.
- [ ] Host nach dem Umbenennen noch im Unterordner

**D5b. Rückfrage zu alten Ordnern** (nur wenn Termix noch Ordner mit „\“ im Namen hat, z. B. `Server\Linux`; sonst „nicht getestet – keine alten Ordner“ notieren)
- Tun: Explorer neu starten bzw. „Aktualisieren“.
- Sehen: Ein Fenster „Ordner auf die neue Schreibweise umstellen?“ nennt die alten Ordner. Bei einem Ordner, der danach in einem vorhandenen Ordner liegt, steht ein Hinweis zu den Zugangsdaten. Ordner, deren neuer Name in Termix schon existiert, stehen getrennt unter „Diese Ordner bleiben unverändert“.
- Tun: Zuerst „So lassen“ wählen und neu laden: Das Fenster kommt für diese Ordner nicht wieder, in Termix hat sich nichts geändert.
- Tun (nur mit einem Test-Ordner!): Ordner in Termix neu mit alter Schreibweise anlegen, Fenster erneut abwarten, „Umbenennen“ wählen.
- Sehen: Der Ordner heißt in Termix jetzt `Server / Linux` und erscheint dort verschachtelt; die Hosts liegen weiter darin.
- [ ] Fenster erscheint mit Liste
- [ ] „So lassen“ ändert nichts und fragt nicht wieder
- [ ] „Umbenennen“ ergibt verschachtelten Ordner in Termix

**D6. Pflichtfelder**
- Tun: „Neuer Host“, nur einen Namen eingeben, Adresse leer lassen, „Anlegen“.
- Sehen: Rote Meldung „Name, Adresse und Port sind Pflichtfelder“; es entsteht kein Host.
- [ ] Meldung erscheint, kein Host angelegt

**D7. Aufräumen**
- Tun: `test-host-1` und `test-host-2` markieren und löschen. Leere Test-Ordner bitte in der Termix-Weboberfläche löschen (im Explorer gibt es dafür noch keinen Knopf).
- [ ] aufgeräumt

---

## Was melden

Bitte als Antwort in Klaus (oder in den jeweiligen Todos):

1. **Todo-Nummer** je Teil: #1818 (A), #1866 (B), #1878 (C), #2102 (D) – jeweils „ok“ oder „Abweichung“.
2. Bei Abweichung: **Schritt** (z. B. „B4“), **was Sie gesehen haben** statt des Erwarteten, **Gerät/Host** (Name, Art, z. B. „Drucker HP, Web, HTTPS“) und der **angezeigte Hinweistext**.
3. **Bildschirmfoto** (Windows-Taste + Umschalt + S) bei jeder Abweichung und je eines von B3 (grüne Karte) und B4 (rote Karte). Achten Sie darauf, dass keine Passwörter im Bild sind.
4. Was Sie **nicht getestet** haben (z. B. A5, A8) mit kurzem Grund.
5. Ihr Windows (10/11) und ob Sie das Testprogramm aus dem Zweig `klaus/entwicklung` gebaut haben (Datum des Baus).
