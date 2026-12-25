# Raxoon 3.2 – Testanleitung (Stand 3.2.5)

Ein vollständiger Durchlauf. Du brauchst den Server mit der Zentrale und einen Windows-PC. Haken dran, wenn es so aussieht wie beschrieben. Sonst kurz notieren, was stattdessen passiert ist.

## 0. Aktualisieren (zuerst die Zentrale)

1. In Raxoon unter „Zentrale verwalten → Sicherung“ eine Sicherung speichern.
2. Zentrale-Paket auf den Server legen, dort entpacken, wo der Ordner `raxoon-zentrale` liegt (`tar xzf raxoon-zentrale-paket-….tar.gz`). `.env` und Daten bleiben erhalten.
3. `cd raxoon-zentrale`, prüfen, dass in `.env` die Zeile `RAXOON_LISTEN=18443` steht, dann `docker compose up --build -d`.
4. Neue `Raxoon.exe` auf dem PC starten und neu anmelden.

Nur bei einer ganz neuen Zentrale: in `.env` zusätzlich `RAXOON_ADMIN_TOKEN=<mindestens 16 Zeichen>`, danach `docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <Konto>`.

- [ ] Server und Benutzer sind noch da, oben links steht das Raxoon-Symbol.
- [ ] `https://<Server>:18443/` im Browser zeigt „Raxoon-Zentrale läuft“ mit Version 3.2.5 (die Zertifikatswarnung ist erwartet).

## 1. Als Admin der Zentrale

- [ ] Fenster kleiner ziehen: „Verbinden“, „Neuer Host“ und „Neuer Ordner“ bleiben oben sichtbar, nichts verschwindet.
- [ ] „Neuer Host“ ohne Ordner anlegen: klappt ohne „Berechtigung fehlt“ (auch in einer leeren Zentrale).
- [ ] „Zentrale verwalten → Gruppen“: „Alle Kollegen“ enthält alle Benutzer und lässt sich nicht ändern oder löschen.
- [ ] Testkonto mit Startpasswort anlegen. Einer Gruppe einen Ordner mit „Verbinden“ **und „Verwalten“** freigeben, einen zweiten Ordner nur mit „Verbinden“, das Testkonto in die Gruppe setzen.
- [ ] Meldungen erscheinen unten rechts, verdecken keine Knöpfe und lassen sich wegklicken.
- [ ] Am Server unter „Art der Anmeldung“ ein Anmeldeprofil wählen, speichern, Raxoon neu starten und den Server wieder öffnen: Das Profil steht noch da.
- [ ] Diesen Server verbinden: Mit gespeichertem Passwort im Profil kommt keine Abfrage (beim ersten Mal nur die Frage, ob das Passwort an diese Adresse darf).
- [ ] Server mit dem Profil „Supertux“ verbinden: Es kommt sofort die Passwortabfrage, oder (bei der Anmeldeart „SSH-Schlüssel“) die Verbindung mit dem Schlüssel aus Bitwarden. Ist Bitwarden gesperrt, steht das da; nach spätestens 30 Sekunden kommt eine Meldung mit „Nochmal versuchen“ und „Mit Passwort anmelden“.
- [ ] Falsches Passwort eingeben: „Benutzer oder Passwort falsch“. Einen ausgeschalteten Server verbinden: Meldung nach etwa 20 Sekunden.
- [ ] Bei einem Server ohne Profil oben bei „Benutzer“ einen Namen eintragen: Die Passwortabfrage schlägt diesen Namen vor, nicht dein Konto. Zurück auf „Keine“ entfernt ein Profil wirklich.
- [ ] „Sync → Regeln“: Es gibt die Spalte „Anmeldeprofil“ und nirgends Termix-Zugangsdaten. Für einen Ordner ein Profil wählen, speichern, unter „Vorschau & Sync“ abfragen und übernehmen: Die neuen Server stehen in der Zentrale im richtigen Ordner und haben dieses Profil.

## 2. Als Testkonto

- [ ] Anmelden mit dem Startpasswort: Es kommt „Eigenes Passwort festlegen“, keine Serverliste. Zu kurz, ungleich und das Startpasswort selbst werden abgelehnt.
- [ ] Eigenes Passwort speichern: Die Serverliste erscheint sofort.
- [ ] „Neuer Host“: Zur Auswahl steht nur der Ordner mit „Verwalten“. Wieder abbrechen.
- [ ] Als Admin ein neues Startpasswort setzen, beim Testkonto die Liste neu laden: Die Liste verschwindet, nach der Anmeldung wird wieder ein eigenes Passwort verlangt.

## 3. Angemeldet bleiben und App-Sperre

App-Sperre in den Einstellungen einschalten, abmelden, neu anmelden **mit Häkchen „Angemeldet bleiben“**.

- [ ] Raxoon beenden und neu starten: Nach Windows-PIN bist du angemeldet, ohne Passwort.
- [ ] SSH-Sitzung öffnen, sperren, tippen und Enter drücken, entsperren: Nichts davon ist in der Sitzung angekommen.
- [ ] Sperren, während „Neuer Host“ offen ist: Kein Fenster liegt über dem Sperrbildschirm.
- [ ] Als Admin beim Testkonto „Anmeldungen beenden“: Nach dem Neuladen wird wieder das Passwort verlangt.

## 4. Ausfall der Zentrale

Am Testkonto neu anmelden, diesmal **ohne** Häkchen. Dann auf dem Server `docker compose stop`.

- [ ] Liste neu laden, Raxoon neu starten: Nach wenigen Sekunden steht die letzte Serverliste da, unten links „Offline-Kopie vom …“ und „Zentrale nicht erreichbar“. Verbinden geht, Ändern nicht.
- [ ] `docker compose start`, kurz warten: Raxoon verlangt eine neue Anmeldung, danach ist alles wie vorher.
- [ ] Testkonto löschen, beim Testkonto neu laden, Zentrale stoppen, Raxoon neu starten: **keine** alte Serverliste. Danach `docker compose start`.

## 5. Programmstart

- [ ] Die Serverliste erscheint mindestens so schnell wie bei 3.1. SSH-Sitzung, „Einstellungen“, „Verlauf“ und „Zentrale verwalten“ öffnen sich ohne leere Fenster.
