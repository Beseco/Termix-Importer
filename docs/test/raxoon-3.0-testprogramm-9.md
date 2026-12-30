# Raxoon 3.0 – Testprogramm 9 (Entwurf): Verbindungsanzeige

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Enthält alles aus Testprogramm 8 und dazu:

### Prüfschritt 16: Anzeige, womit Raxoon verbunden ist (Todo #2292)
Unten in der Seitenleiste der Hostübersicht steht eine kleine Anzeige mit farbigem Punkt.
1. **Zentrale, angemeldet:** grüner Punkt, „Zentrale · Adresse“ und „angemeldet als <Konto>“ (bei Verwaltern zusätzlich „Rolle Verwalter“).
2. **Klick auf die Anzeige** öffnet ein Menü: Mein Konto, Abmelden, Als anderer Benutzer anmelden, Neu verbinden, Speicherort ändern.
3. **Abmelden** → Anmeldemaske erscheint, Anzeige wird rot „Zentrale · nicht angemeldet“. Mit einem anderen Konto (z. B. T0-Nachname statt Nachname) anmelden → Anzeige zeigt das neue Konto, **ohne Neustart**.
4. **Zentrale ausschalten** (Docker stoppen) → spätestens nach etwa einer Minute wird der Punkt gelb: „Offline-Kopie vom <Datum, Uhrzeit> · Server nicht erreichbar“. Zentrale wieder starten → „Neu verbinden“ (oder kurz warten) → wieder grün.
5. **Speicherort ändern** springt in Einstellungen → Speicherort.
6. Einzelplatz: „Einzelplatz · nur dieser PC“; Exportdatei: „Exportdatei · nur lesen · Stand …“; Hostdatei: „Hostdatei“.

### Prüfschritt 17: Mein Konto, Einstellungen und Zentrale verwalten sind getrennt (Todo #2293)

Drei Bereiche, jede Einstellung nur an einem Ort. Jeder zeigt unter der Überschrift, für wen er gilt.

1. **Mein Konto** (Seitenleiste oder Klick auf die Verbindungsanzeige → „Mein Konto“): „Gilt für dein Konto …“. Zeigt Konto, Rolle, Anmeldeweg, Meine Gruppen (nur lesen), Abmelden, **Passwort ändern** und die **Anmeldeprofile**.
2. **Einstellungen**: „Gilt nur auf diesem PC“. Register Speicherort, Verbinden, Neue Hosts, Sicherheit, Programm. Die **Anmeldeprofile sind hier nicht mehr** (nur noch unter Mein Konto).
3. **Zentrale verwalten** (nur Verwalter): „Gilt für alle Benutzer der Zentrale“. Neues Register **Server** (nur lesen): Anmeldeweg, AD ja/nein mit Suchbasis, Adresse, Fingerabdruck, Exportschlüssel, Hinweis, dass geändert wird in der Konfigurationsdatei bzw. im Container.
4. **Benutzer ohne AD** (Anmeldeweg „Eigenes Passwort“, z. B. ein vom Verwalter angelegter Benutzer): Mein Konto → Passwort ändern. Altes Passwort, neues zweimal (mindestens 10 Zeichen). Falsches altes Passwort → Fehlermeldung. Nach dem Ändern bleibt man angemeldet; **Abmelden und mit dem alten Passwort anmelden geht nicht mehr**, mit dem neuen schon.
5. **Mit AD-Anmeldung** erscheint statt der Maske der Hinweis „Dein Passwort ist dein Windows-/AD-Passwort und wird dort geändert (Strg+Alt+Entf → Kennwort ändern).“
6. **Ohne Zentrale** (Einzelplatz usw.): Mein Konto sagt, dass keine Anmeldung besteht; die Anmeldeprofile gibt es trotzdem.

Noch nicht enthalten: Aufforderung, ein vom Verwalter vergebenes Startpasswort beim ersten Anmelden zu ändern (die Zentrale meldet dafür noch kein Kennzeichen), und die Version der Zentrale im Register Server.

### Prüfschritt 18: Leere Serverliste nennt den Grund (Todo #2301)
Wichtig zu `benutzer-anlegen --admin <Konto>`: Das Konto ist danach nur in der Gruppe „Zentrale-Betreiber“, und die hat in den Beispieldaten **keine Freigabe**. Nach dem ersten Anmelden ist die Liste deshalb leer. Füge dich unter „Zentrale verwalten → Gruppen“ selbst einer Gruppe mit Freigabe hinzu (z. B. „Verwalter“) oder gib „Zentrale-Betreiber“ unter „Freigaben“ einen Ordner frei. Danach die Beispieldaten als „Nachname“ prüfen.
1. Angemeldet, nichts freigegeben → statt einer leeren Fläche: „Für dein Konto … ist noch nichts freigegeben. Deine Gruppen: …“. Verwalter sehen zusätzlich den Knopf **Zu den Freigaben** (springt direkt dorthin), alle anderen: „Bitte einen Verwalter, dir Server freizugeben.“
2. Server sind da, aber Filter (Nur erreichbare, Tier, Zustand, Typ, Suche) blenden alles aus → „X Server sind durch Filter ausgeblendet“ mit Knopf **Filter zurücksetzen** (gilt für jeden Speicherort).
