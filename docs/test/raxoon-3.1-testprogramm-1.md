# Raxoon 3.1 – Testprogramm 1 (Entwurf)

Enthält alles aus Raxoon 3.0 Testprogramm 9 und dazu:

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
