# Raxoon 3.1 – Testprogramm 1: Übernahme, Sicherung, App-Sperre, lokale Konsole, Protokoll

Enthält alles aus Raxoon 3.0 Testprogramm 9 und dazu die Prüfschritte 1 bis 7 (Todos #2308–#2317); 8 und 9 kamen später dazu. Die Zentrale-Anleitung steht in der Datei ANLEITUNG.md im Zentrale-Paket, Start mit `docker compose up --build -d` (siehe cmd/raxoon-zentrale/README.md).

### Prüfschritt 1: Server aus Termix in die Zentrale übernehmen (Todo #2309)
Voraussetzung: Anmeldung als Verwalter, ein Termix-Server mit einigen Servern in Ordnern und ein API-Key (Termix → Profil → API-Keys). In „Zentrale verwalten → Gruppen“ gibt es mindestens eine Gruppe.
1. **Zentrale verwalten → Aus Termix übernehmen** (Register ist nur für Verwalter sichtbar). Ist in den Einstellungen schon Termix hinterlegt, steht „Gespeicherte Termix-Verbindung nutzen“ zur Wahl, sonst Adresse und API-Key eingeben (der Key wird nicht gespeichert).
2. **Vorschau laden**: Zahlen „neu / schon vorhanden / gemeldet“, aufklappbare Liste je Ordner. Ordner mit „\“ in alter Schreibweise stehen als Hinweis (werden nicht umbenannt). In der Zentrale ist noch nichts angelegt.
3. **Freigaben**: Beim obersten Ordner eine Gruppe und „Verbinden“ oder „Verwalten“ wählen → „Hinzufügen“. Über „Unterordner“ lassen sich Unterordner einzeln freigeben. Auch ganz ohne Freigabe darf man weitermachen.
4. **Übernehmen …** → Rückfrage → Ergebnis „X Server angelegt, … Freigaben angelegt“. Die Serverliste enthält danach die Server; ein Kollege in der Gruppe sieht genau die freigegebenen Ordner.
5. **Zweiter Lauf** (Vorschau → Übernehmen): „0 angelegt“, alle „schon vorhanden“, keine doppelten Server und Freigaben.
6. **Fehler**: falscher API-Key → „Termix hat den API-Key abgelehnt“; falsche Adresse/Termix aus → „nicht erreichbar“; als Nicht-Verwalter fehlt das Register. Jeweils mit „Nochmal versuchen“.
7. In Termix selbst ändert sich nichts; in der Zentrale stehen keine Passwörter oder Schlüssel (Anmeldung weiter über Anmeldeprofile).

### Prüfschritt 2: Zentrale sichern und wiederherstellen (Todo #2311)

Nur an einer getrennten Testzentrale mit Testdaten durchführen. Beim Wiederherstellen werden alle aktuellen Daten ersetzt.

1. Als Verwalter „Zentrale verwalten → Sicherung“ öffnen. Hinweis zu Passwort-Hashes prüfen und mit „Sicherung speichern…“ eine Datei an einem geschützten Ort speichern.
2. Eine Testgruppe und einen Testserver anlegen. „Aus Sicherung wiederherstellen…“ wählen, Datei öffnen und die Rückfrage verneinen. Gruppe und Server bleiben erhalten.
3. Dieselbe Datei erneut wählen. Die Warnung zum Ersetzen aller Daten und zur automatischen Sicherung bestätigen. Nach der Erfolgsmeldung sind Testgruppe und Testserver ohne manuelles Neuladen verschwunden.
4. Eine ungültige Testdatei mit der Endung .sqlite auswählen und bestätigen. Die Zentrale meldet einen Fehler, die Daten bleiben erhalten.
5. Als Benutzer ohne Verwaltungsrechte anmelden. Die Sicherung ist nicht zugänglich.

### Prüfschritt 3: App-Sperre von der Zentrale vorschreiben (Todo #2313)

Voraussetzung: Verwalter-Anmeldung, ein zweiter PC bzw. Benutzer ohne Verwaltungsrechte, am Test-PC ist die App-Sperre in den Einstellungen zunächst **aus**.

1. Als Verwalter „Zentrale verwalten → Vorgaben“ öffnen, „App-Sperre ist Pflicht“ einschalten, 10 Minuten eintragen, speichern. Im Register „Protokoll“ steht der Eintrag „richtlinie-speichern“.
2. Am Test-PC die Serverliste öffnen (oder Raxoon neu starten), dann Einstellungen → Sicherheit: Der Schalter ist an und ausgegraut, Hinweis „Von der Zentrale vorgeschrieben“; im Auswahlfeld gibt es nur Zeiten bis 10 Minuten („Nie“ und 15/30/60 fehlen). Eine kürzere Zeit (5 Minuten) lässt sich wählen und speichern.
3. Windows sperren (Win+L) und wieder entsperren: Raxoon ist gesperrt und lässt sich mit Windows Hello bzw. Windows-Passwort öffnen. Nach 10 Minuten ohne Eingabe sperrt Raxoon von selbst.
4. Netzwerk trennen bzw. Zentrale stoppen, Raxoon beenden und neu starten: Raxoon sperrt trotzdem beim Start, die Einstellung bleibt ausgegraut.
5. Datei `settings.json` im Raxoon-Ordner von Hand auf `"appLock": false` ändern und Raxoon starten: Die Sperre ist weiter an.
6. Als Verwalter die Pflicht wieder ausschalten, am Test-PC die Serverliste neu laden: Schalter und Zeiten sind wieder frei wählbar.
7. Als Benutzer ohne Verwaltungsrechte: Das Register „Vorgaben“ fehlt.

### Prüfschritt 4: Lokale Konsole – Kern (Todo #2314)

Der Kern wird über das „+“-Menü neben den Tabs geprüft (Menü und Tab: Prüfschritt 5).

Nur auf echtem Windows prüfbar:
1. `await window.go.main.App.LocalShells()` liefert PowerShell und Eingabeaufforderung; PowerShell 7 nur, wenn installiert (Pfad `C:\Program Files\PowerShell\7\pwsh.exe` oder über PATH).
2. Konsole öffnen („+“ → Lokale Konsole): Es blitzt **kein** schwarzes Konsolenfenster auf, im Task-Manager hängt `powershell.exe` (mit `conhost.exe`/`OpenConsole`) unter Raxoon.
3. Startordner ist das Benutzerprofil (`pwd` bzw. `cd` zeigt `C:\Users\<Name>`).
4. Farben, Cursor-Tasten, Tab-Vervollständigung, `Strg+C` bei `ping -t localhost`, Umlaute (`echo äöüß`) funktionieren; Fenstergröße ändern → `$Host.UI.RawUI.WindowSize` bzw. `mode con` folgt.
5. Gleiches mit `pwsh` (falls installiert) und `cmd`.
6. `exit` eingeben → der Tab meldet „Sitzung beendet“; `exit 5` → „Sitzung beendet (Exit-Code 5)“. Im Task-Manager ist kein Rest-Prozess (`powershell.exe`, `conhost.exe`) übrig.
7. Tab mit laufender Konsole schließen (z. B. während `ping -t localhost`) und Raxoon beenden: Shell- und Konsolenprozesse sind danach weg.
8. Die Konsole läuft mit den normalen Rechten des angemeldeten Benutzers (`whoami /groups` zeigt keine erhöhte Sitzung).

### Prüfschritt 5: Lokale Konsole als Tab (Todo #2315)

Nur unter Windows. Alle Schritte in einem Hosts-Fenster mit mindestens einem geöffneten SSH-Tab durchführen, wenn möglich.

1. Rechts neben den Tabs erscheint ein „+“. Darin stehen „Lokale Konsole: PowerShell“, „… Eingabeaufforderung“ und – nur wenn installiert – „… PowerShell 7“. Ohne installiertes PowerShell 7 fehlt dieser Eintrag.
2. Je Konsole einen Tab öffnen: Titel z. B. „PowerShell 7 (lokal)“, Laptop-Symbol (nicht das SSH-Symbol). Mehrere Tabs gleichzeitig (auch dieselbe Konsole zweimal) laufen unabhängig voneinander.
3. Tippen (`Get-Date`, `dir`, `echo äöüß`), Tab-Vervollständigung, `Strg+C` bei `ping -t localhost`; Markieren + `Strg+C` kopiert, `Strg+Umschalt+V` und Rechtsklick fügen ein.
4. Fenstergröße ändern bzw. Navigation ein-/ausklappen: Die Konsole passt sich an (`mode con` bzw. `$Host.UI.RawUI.WindowSize` zeigt die neue Größe).
5. `exit` eingeben: Der Tab zeigt „Konsole beendet“ mit „Neu starten“; der Knopf startet die Konsole neu.
6. Tab schließen (x oder Mittelklick): Der Konsolenprozess verschwindet im Task-Manager.
7. Schnellsuche (`Strg+K`): „Lokale Konsole“ bzw. „PowerShell“ eintippen findet die Einträge; ohne Eingabe stehen sie unter „Lokale Konsole“ am Ende. Enter öffnet den Tab.
8. App-Sperre einschalten und sperren: Die Konsolen-Tabs sind verdeckt wie SSH-Tabs, nach dem Entsperren läuft die Sitzung weiter; in der Sperre lässt sich keine neue Konsole öffnen.
9. Raxoon beenden: Alle Konsolenprozesse sind weg.

### Prüfschritt 6: Änderungen finden und für Excel speichern (Todo #2312)

1. Als Verwalter unter „Zentrale verwalten → Protokoll“ einen Eintrag mit Details auswählen. Für „Von“ und „Bis“ dessen Tag in UTC eintragen. Person und Art aus „Wer“ und „Was“ übernehmen und ein Wort aus den Details suchen. Der Eintrag bleibt sichtbar.
2. Filter leeren und erneut suchen. Bei mehr als 50 Treffern „Weitere laden“ wählen. Die bisherigen Zeilen bleiben stehen, ältere kommen ohne Wiederholung hinzu.
3. „Als Datei speichern…“ wählen. Nach Abbrechen erneut öffnen und speichern. In Excel die vier Spalten, Umlaute und die Treffer auch jenseits der angezeigten Seite prüfen. Namen wie „=1+1“ müssen als Text erscheinen.
4. Ohne Filter erneut suchen. Der Export erscheint mit der verantwortlichen Person als „protokoll-export“.

### Prüfschritt 7: Übernahme-Schnittstelle, Sicherung und Versionsübergang (Todos #2308, #2310, #2316, #2317)
Diese Punkte sind größtenteils über Prüfschritt 1 und 2 abgedeckt. Zusätzlich:
1. **Vorschau ohne Übernehmen:** Bei Prüfschritt 1 Schritt 2 („Vorschau laden“) darf nichts in der Zentrale angelegt sein – die Serverliste bleibt leer, bis „Übernehmen“ gedrückt wird.
2. **Sicherung mit Fehleingabe:** Eine Sicherungsdatei, die nach dem Speichern nicht als SQLite-Datei gelesen werden kann, wird beim Wiederherstellen abgelehnt (Prüfschritt 2, Schritt 4).
3. **Version im Programm:** Unter „Einstellungen → Programm“ steht die Versionsnummer 3.1.0.
4. **Update von Termix Explorer 2.x:** Auf einem PC mit altem Termix Explorer 2.x sucht das Programm nach Updates. Diese Prüfung braucht eine veröffentlichte Version auf GitHub und ist im Testprogramm nicht möglich – sie wird beim Veröffentlichen (Tag v3.1.0) geprüft.
5. **Anleitungen:** Im Zentrale-Paket liegt diese Anleitung als ANLEITUNG.md. Die Anleitungen der Vorgänger-Testprogramme 3.0 sind angehängt.

### Prüfschritt 8: Mehrzeiliges Einfügen im Terminal (Todo #2431)
1. Im SSH-Tab (Linux-Host) diesen Block aus Browser oder Chat kopieren und per **Rechtsklick** einfügen, danach den Tab leeren und es mit **Strg+Umschalt+V** wiederholen:
   ```
   {
   lsb_release -d; uname -r; php -v | head -1
   systemctl is-active cron
   } > /tmp/nc-2404.txt 2>&1
   clear
   cat /tmp/nc-2404.txt
   ```
   Erwartet: Der Block läuft einmal sauber durch, `/tmp/nc-2404.txt` wird geschrieben und ausgegeben, Sonderzeichen wie ✗ und ⚠ bleiben erhalten.
2. In der lokalen PowerShell mehrzeiligen Text (z. B. drei `echo`-Zeilen) einfügen: Er kommt ohne doppelte Leerzeilen an.
3. Automatischer Test: `node --test frontend/tests/paste.test.ts`.

### Hinweis
Die Windows-Hello-Hilfsdatei (Todo #2274) kann in diesem Testprogramm noch die alte Fassung sein. Auffälligkeiten bei der Windows-Hello-Abfrage bitte notieren.

### Downloads
- [Windows-Testprogramm Raxoon 3.1 (Test 1)](https://klaus.va15.de/api/projects/termix-explorer/downloads/40/file): Programm für Windows, ohne Installation.
- [Zentrale-Paket Raxoon 3.1 (Test 1, Docker)](https://klaus.va15.de/api/projects/termix-explorer/downloads/41/file): Zentrale mit Beispieldaten und Anleitung.
- [Prüfsummen Raxoon 3.1 (Test 1)](https://klaus.va15.de/api/projects/termix-explorer/downloads/42/file): SHA256-Summen beider Dateien (Version 3.1.0, Commit 7c48865).

### Prüfschritt 9: Entsperren mit PIN (ab Testversion 3.1.1-beta.2, Todo #2485)

1. App-Sperre einschalten, Raxoon neu starten und die PIN eingeben: Raxoon öffnet sich und bleibt offen.
2. „Sperren“ klicken und wieder mit PIN entsperren; ebenso nach Windows-Taste + L.
3. „Sperren“ klicken, die PIN-Abfrage abbrechen: Raxoon bleibt gesperrt. Dann „Stattdessen mit Windows-Kennwort entsperren“: Raxoon öffnet sich.
4. Eine Remote-Desktop-Sitzung öffnen (dasselbe Hilfsprogramm).

Schließt sich Raxoon trotzdem: `%APPDATA%\Raxoon\raxoon.log` und, falls vorhanden, `%LOCALAPPDATA%\Raxoon\rdphost.log` schicken. Passwörter und PINs stehen nicht darin.
