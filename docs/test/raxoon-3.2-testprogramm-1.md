# Raxoon 3.2 – Testprogramm 1: Startpasswort, Ausfall der Zentrale, Programmstart

Die Versionsnummer (3.2.0, ab dem Fehlerstand 3.2.1) ist nur im Testbau gesetzt. Ab 3.2.1 steht oben links in der Titelleiste, vor „Raxoon“, das Raxoon-Symbol. Zum Testen reichen eine Test-Zentrale und ein Windows-PC.

## Vorbereitung: zuerst die Zentrale aktualisieren

Die Zentrale muss vor Raxoon aktualisiert werden. Eine alte Zentrale verlangt kein eigenes Passwort.

**So geht's**
1. Vorher in Raxoon unter „Zentrale verwalten → Sicherung“ eine Sicherung speichern.
2. Das Zentrale-Paket auf den Server legen und dort entpacken, wo der Ordner `raxoon-zentrale` schon liegt: `tar xzf raxoon-zentrale-paket-….tar.gz`. Deine Datei `.env` und die Daten bleiben erhalten.
3. `cd raxoon-zentrale`. **In der Datei `.env` muss `RAXOON_LISTEN=18443` stehen**, sonst ist die Zentrale nicht im Netz erreichbar. Dann `docker compose up --build -d`. Fehlt die Zeile, bricht der Befehl mit einem Hinweis ab; die alte Zentrale läuft weiter.
4. Bei einer neuen Zentrale: vorher in die Datei `.env` die Zeilen `RAXOON_ADMIN_TOKEN=<mindestens 16 Zeichen>` und `RAXOON_LISTEN=18443` schreiben, danach mit `docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <Konto>` den ersten Verwalter anlegen.

**Das solltest du sehen:** `docker compose ps` zeigt die Zentrale als laufend. Die bisherigen Server und Benutzer sind noch da. Nach dem Neustart musst du dich in Raxoon neu anmelden.

## 1. Startpasswort

Gilt für die Anmeldung mit eigenem Passwort, nicht für die Anmeldung über das Active Directory.

**So geht's**
1. Als Verwalter „Zentrale verwalten → Benutzer → Benutzer anlegen“: ein Testkonto mit Startpasswort (mindestens 10 Zeichen) anlegen und einer Gruppe mit Freigaben zuweisen.
2. Abmelden und mit dem Testkonto und dem Startpasswort anmelden.

**Das solltest du sehen:** „Eigenes Passwort festlegen“. Es erscheint keine Serverliste.

**So geht's**
1. Ein zu kurzes Passwort eingeben, dann zwei verschiedene, dann noch einmal das Startpasswort.
2. Danach ein neues Passwort (mindestens 10 Zeichen) zweimal eingeben und „Passwort speichern“ wählen.

**Das solltest du sehen:** Bei den falschen Eingaben lässt sich nicht speichern, mit Hinweis. Nach dem Speichern erscheint die Serverliste, ohne neue Anmeldung. Nach Abmelden gilt nur noch das neue Passwort.

**So geht's**
1. Als Verwalter beim Testkonto mit dem Schlüssel-Symbol ein neues Startpasswort setzen.
2. Am PC des Testkontos die Liste neu laden oder neu anmelden.

**Das solltest du sehen:** Die Liste verschwindet. Nach der Anmeldung mit dem neuen Startpasswort wird wieder ein eigenes Passwort verlangt.

## 2. Ausfall der Zentrale

**So geht's**
1. In Raxoon anmelden, bis die Serverliste zu sehen ist.
2. Den Ausfall nachstellen: auf dem Server im Ordner `raxoon-zentrale` `docker compose stop` ausführen.
3. In Raxoon die Liste neu laden. Danach Raxoon beenden und neu starten.

**Das solltest du sehen:** Nach wenigen Sekunden steht die letzte Serverliste da. Unten links steht „Offline-Kopie vom …“ mit „Zentrale nicht erreichbar“. Verbinden geht (Kennwort wird abgefragt), Ändern nicht.

**So geht's**
1. `docker compose start` ausführen und eine Minute warten oder „Erneut verbinden“ wählen.

**Das solltest du sehen:** Raxoon verlangt eine neue Anmeldung, weil der Neustart der Zentrale alle Anmeldungen beendet hat. War Raxoon beim Anhalten noch angemeldet, ist die gemerkte Liste dann gelöscht. Nach der Anmeldung ist alles wie vorher.

**So geht's**
1. Als Verwalter das Testkonto löschen, während es in Raxoon angemeldet ist.
2. Am PC des Testkontos die Liste neu laden, dann die Zentrale anhalten und Raxoon neu starten.

**Das solltest du sehen:** Keine alte Serverliste, auch nicht ohne Zentrale. Danach die Zentrale wieder starten.

## 3. Programmstart

**So geht's**
1. Raxoon beenden und neu starten. Die Zeit bis zur Serverliste mit der Version 3.1 vergleichen.
2. Direkt danach eine SSH-Sitzung öffnen und die Seiten „Einstellungen“, „Verlauf“ und „Zentrale verwalten“ anklicken.

**Das solltest du sehen:** Die Serverliste erscheint spürbar früher oder mindestens gleich schnell. Alle Seiten und Sitzungen öffnen sich ohne leere Fenster; höchstens ganz kurz „Lädt …“.

## 4. App-Sperre

**So geht's**
1. App-Sperre einschalten, eine SSH-Sitzung oder lokale Konsole öffnen und sperren.
2. Tippen und Enter drücken, dann entsperren.
3. Sperren, während ein Dialog offen ist (z. B. „Neuer Host“).

**Das solltest du sehen:** In der Sitzung ist nichts von dem Getippten angekommen. Während der Sperre liegt kein Fenster über dem Sperrbildschirm. Nach dem Entsperren geht es an derselben Stelle weiter.
