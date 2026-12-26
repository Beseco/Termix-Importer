# Veröffentlichung Raxoon 3 – Checkliste

> Für den User. Stand 2026-12-23 (Todo #2317). Gilt für jede Veröffentlichung ab Raxoon 3.
> Aktuelle Version: **3.1.1** (3.1.0 wurde nie veröffentlicht, der Bau scheiterte an zwei Tests unter Windows, behoben). Der Tag muss zur Nummer in `app.go` passen.

## Vorher

- [ ] **Testliste abgenommen.** Die Prüfschritte aus `docs/test/raxoon-3.0-testprogramm-9.md` und `docs/test/raxoon-3.1-testprogramm-1.md` sind am Windows-PC mit echtem Termix und einer echten Zentrale bestanden. Offene Punkte stehen in den Versionshinweisen.
- [ ] **Sicherheitsprüfung abgeschlossen.** Der Sicherheitsprüfer hat den Stand freigegeben, Funde mittlerer Schwere oder höher sind erledigt.
- [ ] **Vorab-Prüfung grün.** Die Klaus-VM führt `tools/vorabpruefung.sh` aus. Das Logbuch zeigt „ALLES GRÜN“ mit der Versionsnummer.
- [ ] **Prüfung unter echtem Windows grün.** Auf GitHub unter „Actions“ → „Raxoon – Prüfung unter Windows (ohne Veröffentlichung)“ → „Run workflow“. Sie übersetzt auch das Hilfsprogramm für Windows Hello und Remote Desktop neu und veröffentlicht nichts. (Der Knopf erscheint, sobald die Aktion auf `main` liegt.)
- [ ] **Release-Schlüssel eingerichtet (einmalig, ab 3.3).** Ohne ihn bricht der Bau ab. Anleitung unten unter „Release-Schlüssel“.
- [ ] **Versionsnummer festgelegt und eingetragen.** `app.go` und `wails.json` haben dieselbe Nummer (aktuell 3.1.1).
- [ ] **Versionshinweise gelesen.** `docs/release-notes/v3-entwurf.md` stimmt; die offenen Punkte am Ende sind erledigt oder bewusst verschoben.
- [ ] **Zentrale gesichert.** Auf dem Server der Zentrale eine Sicherung ziehen (Zentrale verwalten → Sicherung → „Sicherung speichern…“) **und** das Datenvolume kopieren (siehe Technische Details). Beides außerhalb des Servers ablegen.
- [ ] **Termix gesichert** (falls der Termix-Server produktiv genutzt wird und vor der Übernahme noch nicht gesichert ist).
- [ ] **Wiki-Seiten übernommen.** Die Seiten aus `docs/wiki` (Zentrale einrichten, Termix übernehmen, Sicherung und Wiederherstellung, App-Sperre-Richtlinie, Zentraler Sync, Anmeldeprofile) stehen auf git.lrafs.net, die Seitenleiste ist ergänzt.
- [ ] **Branch zusammengeführt.** `klaus/entwicklung` ist im Code-Explorer nach `main` freigegeben. Klaus merged nicht selbst.

## Veröffentlichen

- [ ] **Testversion zuerst (empfohlen).** Tag mit Bindestrich, z. B. `v3.1.0-beta.1`, setzen und pushen. Er wird als Vorabversion veröffentlicht, und das Team bekommt ihn nicht über den Updater.
- [ ] **Echte Version.** Tag `v<Versionsnummer>` auf `main` setzen und pushen, z. B. `v3.1.0`. Der Tag muss genau zur Nummer in `app.go` passen, sonst bricht die Aktion ab.
- [ ] **Aktion abwarten.** Auf GitHub unter „Actions“ läuft „Raxoon – Release“. Sie ist grün, wenn sie durch ist.
- [ ] **Release-Seite prüfen.** Dort müssen sieben Dateien stehen: `Raxoon.exe`, `Raxoon.exe.sha256`, `TermixExplorer.exe`, `TermixExplorer.exe.sha256` (die Namen müssen so heißen) sowie das Server-Paket der Zentrale `raxoon-zentrale-<Version>.tar.gz` mit `.sha256` und das Update-Paket der Zentrale `raxoon-zentrale-update-<Version>.rxu`.
- [ ] **Prüfsumme vergleichen.** Die heruntergeladene `Raxoon.exe` ergibt dieselbe SHA-256-Prüfsumme wie in der `.sha256`-Datei (siehe Technische Details).
- [ ] **Interne Veröffentlichung auf git.lrafs.net.** Die GitHub-Aktion erreicht git.lrafs.net nicht. Deshalb auf dem Entwicklungs-PC `tools/publish-gitea.ps1` mit dem Tag ausführen. Danach dort die vier Windows-Dateien prüfen (Server-Paket und Update-Paket der Zentrale liegen nur auf GitHub).
- [ ] **Versionshinweise verschicken.** `docs/release-notes/v3-entwurf.md` (ohne Entwurfsteile) an die Kollegen.

## Danach

- [ ] **Update auf einem alten 2.x-PC prüfen.** Auf einem PC mit Termix Explorer 2.x „Nach Updates suchen“ wählen. Das Update auf Raxoon 3 muss angeboten werden, nach dem Neustart startet Raxoon.
- [ ] **Datenübernahme prüfen.** In Raxoon sind die Hosts und Einstellungen da. Der alte Ordner `%APPDATA%\TermixExplorer` ist noch vorhanden.
- [ ] **Anmeldung an der Zentrale prüfen.** Mit einem Konto aus einer Gruppe sieht man genau die freigegebenen Server.
- [ ] **Ein Termix-Host verbinden.** SSH oder RDP mit einem Anmeldeprofil funktioniert.
- [ ] **Lokale Konsole öffnen.** „+“ neben den Tabs → PowerShell.
- [ ] **Im Logbuch festhalten**, welche Version veröffentlicht wurde und welche Prüfungen bestanden.

## Release-Schlüssel

Mit dem Release-Schlüssel unterschreibt GitHub die Update-Pakete der Zentrale. Eine Zentrale nimmt nur Pakete mit dieser Unterschrift an. Wer den geheimen Teil hat, kann Programme für jede Zentrale unterschreiben: Er gehört nur in das GitHub-Secret und in den Passwort-Tresor, nie in Klaus, eine E-Mail oder das Projekt.

**Einmalig einrichten:**

1. Das Programm „Release-Schlüssel erzeugen“ aus den Downloads in einen leeren Ordner legen und doppelt anklicken. Es legt zwei Textdateien an.
2. Den Inhalt der Datei mit **GEHEIM** im Namen im Passwort-Tresor ablegen.
3. Auf GitHub im Projekt: **Settings → Secrets and variables → Actions → New repository secret**. Name: `RAXOON_RELEASE_KEY`, als Wert denselben Inhalt einfügen, **Add secret**.
4. Den Inhalt der Datei mit **OEFFENTLICH** im Namen in Klaus als Antwort einfügen. Klaus trägt ihn ins Programm ein.
5. Die Datei mit GEHEIM löschen, auch aus dem Papierkorb.

**Schlüssel verloren oder in falsche Hände geraten:** Neues Paar erzeugen und beide Teile ersetzen. Jede Zentrale braucht danach einmal ein Update über die Konsole, denn Pakete mit dem neuen Schlüssel erkennt sie erst dann an. Ist der alte Schlüssel in falschen Händen, dieses Update sofort machen.

## Zurückrollen

Wenn nach der Veröffentlichung etwas schiefgeht, gibt es drei Stellen. Die Reihenfolge ist wichtig.

1. **Sofort das Release verstecken.** Auf GitHub und git.lrafs.net die Veröffentlichung als Vorabversion markieren oder löschen. Der Updater ignoriert Vorabversionen und bietet die Version dann nicht mehr an. Bereits installierte Programme laufen weiter.
2. **Einen PC zurücksetzen.** Die `TermixExplorer.exe` von Raxoon 3 durch die vorherige Version ersetzen. Die alte Datei sollte man vor dem ersten Update sichern. Der alte Datenordner `%APPDATA%\TermixExplorer` ist unverändert, Termix Explorer 2.x findet ihn dort. Gespeicherte Passwörter, die Raxoon 3 neu angelegt hat, kann ein 2.x-Programm nicht finden; es fragt sie dann neu ab.
3. **Die Zentrale zurücksetzen.** Eine Zentrale nimmt nur Sicherungen aus derselben oder einer älteren Version an. Mit einer Sicherung, die vor der Veröffentlichung angelegt wurde, stellt man sie wieder her („Aus Sicherung wiederherstellen…“). Die Zentrale legt dabei selbst eine Vorsicherung unter `/data/sicherungen/` an, die man für den Notfall aufbewahrt.

**Nicht zurückzunehmen ist:** Änderungen, die Raxoon in Termix gemacht hat (Hosts, Ordner, Tags). Die bleiben in Termix stehen und müssen dort von Hand zurückgebaut werden.

Ein Tag und ein Release sollten nur der Mensch löschen. Klaus setzt und löscht keine Tags.

### Technische Details

**Vorab-Prüfung** (auf der Klaus-VM, Docker nötig):
`tools/vorabpruefung.sh` prüft Version (`app.go` und `wails.json`), Update-Adressen, ob `go.mod` die aktuelle Go-Fassung nennt (die Release-Aktion baut genau damit), bekannte Sicherheitslücken (`govulncheck`, `npm audit`; braucht Internet), die Release-Aktion (`.github/workflows/release-v2.yml` mit `v3.*`, `TermixExplorer.exe` und dem Server-Paket der Zentrale), baut dieses Paket probeweise, Bau, Tests und den Windows-Vorabbau mit Symbol und Versionsinfo.

**Release-Schlüssel:** Werkzeug `tools/updatepaket` (`erzeugen`, `packen`, `pruefen`), öffentlicher Teil in `internal/zentraleupdate/release.pub`. `tools/zentrale-update-paket.sh` unterschreibt in der Release-Aktion und bricht ab, wenn das Secret `RAXOON_RELEASE_KEY` fehlt oder nicht zum öffentlichen Teil passt. Die Vorab-Prüfung spielt denselben Schritt mit einem Wegwerfschlüssel durch; er gilt nur in Testbauten.

**Tag und Release:** Die Aktion läuft bei Tags `v2.*` und `v3.*` (`on.push.tags`). Ein Tag mit Bindestrich wird als Vorabversion veröffentlicht. Die Aktion prüft, dass der Tag ohne Bindestrich-Anhang zu `const Version` in `app.go` passt.

**Prüfsumme vergleichen** (PowerShell auf dem PC):
```
Get-FileHash .\Raxoon.exe -Algorithm SHA256
Get-Content .\Raxoon.exe.sha256
```
Der Hash in beiden Ausgaben muss gleich sein (Kleinbuchstaben in der `.sha256`).

**Zentrale sichern als Datei (im laufenden Betrieb):**
```
curl -ksS -H "Authorization: Bearer $RAXOON_ADMIN_TOKEN" -OJ https://<zentrale>:8443/api/v1/admin/backup
```
Der Befehl liefert `raxoon-zentrale-JJJJ-MM-TT-HHMM.sqlite`. Die Datei enthält Passwort-Hashes und ist entsprechend zu schützen.

**Zentrale sichern als Volume-Kopie** (auch für einen Serverumzug, Zentrale kurz anhalten):
```
docker compose stop raxoon-zentrale
docker run --rm -v <Projektname>_daten:/data -v "$PWD":/sicherung alpine tar czf /sicherung/zentrale-daten.tgz -C /data .
docker compose start raxoon-zentrale
```
Das Volume enthält auch Zertifikat und Exportschlüssel, die die Sicherungsdatei nicht enthält.

**Wiederherstellen per API** (nur mit Bestätigung):
```
curl -ksS -H "Authorization: Bearer $RAXOON_ADMIN_TOKEN" https://<zentrale>:8443/api/v1/admin/restore -F bestaetigung=WIEDERHERSTELLEN -F datei=@raxoon-zentrale-JJJJ-MM-TT-HHMM.sqlite
```
Das Feld `bestaetigung` muss vor der Datei stehen. Die Zentrale antwortet mit 422 und „Es wurde nichts verändert.“, wenn die Datei nicht passt.

**Protokoll-Einträge** (Register „Protokoll“ der Zentrale): `sicherung`, `wiederherstellung`, `richtlinie-speichern` (Vorgaben), `termix-übernahme` (Übernahme aus Termix).
