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
