# Windows-Abnahme für Version 2.13 – alles in einem Durchgang

Diese Anleitung fasst drei Prüfungen zusammen, die nur an einem echten Windows-PC gehen:

| Teil | Thema | Ursprüngliches Todo |
|---|---|---|
| A | Anmeldeprofile („Tier 3“, „Tier 0“) | #1818 |
| B | Karte „Letzter Server-Sync“ | #1866 |
| C | Erreichbarkeit von Web-Geräten (Drucker, Switch, NAS) | #1878 |

Planen Sie etwa 60–90 Minuten ein. Es genügt, wenn Sie bei jedem Schritt das Kästchen abhaken oder notieren, was anders aussah. Gefundene Abweichungen bitte **nicht** selbst beheben, nur melden (siehe ganz unten).

---

## 0. Vorbereitung (einmal für alle drei Teile)

### 0.1 Testprogramm besorgen

Für alle drei Tests genügt eine der beiden Varianten. Wenn Sie Zugriff auf die fertigen Dateien haben, sparen Sie mit A die Installation der Bauwerkzeuge. Mit B können Sie das Programm selbst bauen.

**A: fertige Test-EXE**

Die Dateien zum Stand `21a9b94` liegen auf der Klaus-VM unter
`/srv/klaus/projects/termix-explorer-testbuilds/2.13-21a9b94/`
(in Klaus unter `/projects/termix-explorer-testbuilds/2.13-21a9b94/`).

1. Übertragen Sie `TermixExplorer.exe` und `SHA256SUMS.txt` in einen eigenen Ordner auf dem Windows-PC.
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

#### Sync-Container (nur für Teil B der Abnahme)

**A: fertiges Paket laden**

Übertragen Sie aus demselben Ordner auf der Klaus-VM `termix-sync-test.tar.gz` und `SHA256SUMS.txt` auf den Docker-Rechner, der Termix erreicht. Prüfen Sie dort im Zielordner die Prüfsumme und laden Sie das Paket bei Übereinstimmung:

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

## Teil A – Anmeldeprofile (#1818)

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

## Teil B – „Letzter Server-Sync“ (#1866)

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

## Was melden

Bitte als Antwort in Klaus (oder in den jeweiligen Todos):

1. **Todo-Nummer** je Teil: #1818 (A), #1866 (B), #1878 (C) – jeweils „ok“ oder „Abweichung“.
2. Bei Abweichung: **Schritt** (z. B. „B4“), **was Sie gesehen haben** statt des Erwarteten, **Gerät/Host** (Name, Art, z. B. „Drucker HP, Web, HTTPS“) und der **angezeigte Hinweistext**.
3. **Bildschirmfoto** (Windows-Taste + Umschalt + S) bei jeder Abweichung und je eines von B3 (grüne Karte) und B4 (rote Karte). Achten Sie darauf, dass keine Passwörter im Bild sind.
4. Was Sie **nicht getestet** haben (z. B. A5, A8) mit kurzem Grund.
5. Ihr Windows (10/11) und ob Sie das Testprogramm aus dem Zweig `klaus/entwicklung` gebaut haben (Datum des Baus).
