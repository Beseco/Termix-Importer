# Raxoon 3.3 – Testanleitung (Testprogramm 1)

Alles hier ist vorab automatisch geprüft, mit echter Test-Zentrale und echten Testservern. **Teil A** (Punkte 1 bis 4) kann nur ein echter Windows-PC zeigen und ist deshalb der wichtigste. Haken dran, wenn es so aussieht wie beschrieben. Sonst kurz notieren, was stattdessen passiert ist.

Für Teil A genügt die neue `Raxoon.exe`: altes Raxoon beenden, neue Datei starten. Die Zentrale kommt erst in Teil B an die Reihe.

Klappt etwas nicht: „Einstellungen → Programm → Fehlerbericht speichern“ und die Datei anhängen. Passwörter und Schlüssel stehen nicht darin.

# Teil A: Nur am echten Windows-PC prüfbar

## 1. Anmeldung mit einem Schlüssel aus Bitwarden

Vorher: Bitwarden ist gestartet und entsperrt, der SSH-Agent darin eingeschaltet, die Rückfrage steht auf „Immer“. Offene Fragen in Bitwarden schließen.

**So geht's**

1. Bitwarden hinter Raxoon legen und einen Server mit der Anmeldeart „SSH-Schlüssel über den SSH-Agenten“ verbinden. Nichts abbrechen.
2. In Bitwarden auf „Autorisieren“ klicken.
3. Dasselbe mit minimiertem Bitwarden und mit Bitwarden im Infobereich neben der Uhr.
4. Noch einmal verbinden, diesmal in Raxoon „Abbrechen“. Die Frage in Bitwarden schließen und neu verbinden.
5. „Dateien“ und den Live-Zustand desselben Servers öffnen, wenn möglich auch einen Server über einen Sprung-Host.

**Das solltest du sehen**

- [ ] Die Frage erscheint sofort, während Raxoon wartet, nicht erst nach „Abbrechen“.
- [ ] Das Bitwarden-Fenster kommt von selbst nach vorn (auch aus Punkt 3). Falls nicht: Bitte notieren, ob die Frage nach dem Öffnen von Bitwarden schon da ist.
- [ ] Nach „Autorisieren“ steht die Verbindung.
- [ ] Nach dem Abbrechen klappt der nächste Versuch.
- [ ] Bei Dateien, Live-Zustand und Sprung-Host geht es genauso, mit einer Frage je Server.

Zusätzlich hilfreich: Im Protokoll steht, wann die Anfrage an Bitwarden ging und wann eine Antwort kam, aber kein Schlüssel.

## 2. Eigener SSH-Schlüssel ohne Bitwarden

**So geht's**

1. „Mein Konto → Anmeldeprofile“: neues Profil, Anmeldeart „SSH-Schlüssel (in Raxoon gespeichert)“, „Profile speichern“.
2. Den privaten Schlüssel einfügen oder mit „Datei wählen…“ laden, dann „Schlüssel speichern“.
3. Am Server unter „Bearbeiten → Anmeldung“ dieses Profil wählen und verbinden.
4. Raxoon beenden, neu starten, noch einmal verbinden.
5. Im Windows-Explorer `%APPDATA%\Raxoon\keys` öffnen und die Datei darin mit dem Editor ansehen.

**Das solltest du sehen**

- [ ] Raxoon zeigt nur Typ und Fingerabdruck, nie den Schlüssel.
- [ ] Die Verbindung steht ohne Passwort und ohne Frage von Bitwarden, auch nach dem Neustart.
- [ ] Die Datei ist unlesbar; „PRIVATE KEY“ kommt darin nicht vor.

## 3. Konsole als Administrator

**So geht's**

1. „+“ neben den Tabs, „Als Administrator: PowerShell“, Windows mit „Ja“ antworten. `whoami /groups` eingeben.
2. Dasselbe noch einmal, diesmal „Nein“.
3. Wenn möglich mit einem normalen Windows-Konto: In der Nachfrage ein Administratorkonto angeben.
4. Mit offenem Administrator-Tab Raxoon sperren, tippen, entsperren. Danach den Tab schließen.

**Das solltest du sehen**

- [ ] Windows fragt nach und nennt Raxoon. Danach trägt der Tab das Schild „Administrator“.
- [ ] In der Ausgabe von `whoami /groups` steht „Hohe Verbindlichkeitsstufe“.
- [ ] Bei „Nein“ kommt eine verständliche Meldung, kein leerer Tab bleibt zurück.
- [ ] Mit einem anderen Administratorkonto klappt es ebenso.
- [ ] Beim Sperren kam nichts in der Konsole an.

## 4. VNC: Bild und Tastatur

**So geht's**

1. „Neuer Host“, Typ VNC, Adresse und Port (meist 5900), verbinden. Es muss ein Server mit eigenem VNC-Passwort sein.
2. Text mit Umlauten, `@`, `€`, `\` und `|` tippen, Maus und Mausrad benutzen, das Fenster kleiner und größer ziehen.
3. Text auf dem PC kopieren und im Tab mit Strg+V einfügen, dann umgekehrt.
4. Ein falsches Passwort eingeben.

**Das solltest du sehen**

- [ ] Das Bild ist scharf und flüssig genug zum Arbeiten und passt sich dem Fenster an.
- [ ] Alle Zeichen kommen richtig an, Kopieren geht in beide Richtungen.
- [ ] Beim falschen Passwort fragt Raxoon verständlich noch einmal.

# Teil B: Mit der Zentrale

## 5. Zentrale von 3.2 auf 3.3 (noch einmal über die Konsole)

**So geht's**

1. In Raxoon „Zentrale verwalten → Sicherung“ eine Sicherung speichern. Sie ist auch der Weg zurück auf 3.2.
2. Zentrale-Paket auf den Server legen, dorthin, wo der Ordner `raxoon-zentrale` liegt, und entpacken: `tar xzf raxoon-zentrale-paket-3.3.0-….tar.gz`. Einstellungen und Daten bleiben erhalten.
3. `cd raxoon-zentrale && docker compose up --build -d`

**Das solltest du sehen**

- [ ] `https://<Server>:18443/` im Browser zeigt Version 3.3.0.
- [ ] Server, Benutzer, Gruppen und Freigaben sind noch da.

## 6. Serveransicht

**So geht's:** Einen Linux-Server einmal anklicken, dann „Live-Zustand abfragen“. Danach einen Server doppelt anklicken.

**Das solltest du sehen**

- [ ] Rechts stehen die Eckdaten, darunter wer den Eintrag wann angelegt und geändert hat.
- [ ] Die Werte passen zum Server und erneuern sich alle paar Sekunden.
- [ ] Der Doppelklick verbindet wie bisher.

## 7. Team-Zugang

**So geht's**

1. Auf dem Server im Ordner `raxoon-zentrale` einmalig den Hauptschlüssel anlegen (Abschnitt „Team-Zugänge einschalten“ in der `README.md` des Pakets). Den Schlüssel zusätzlich im Passwort-Tresor ablegen.
2. „Zentrale verwalten → Team-Zugänge → Team-Zugang anlegen“: Passwort eines Testgeräts, passender Tier, eine Gruppe mit dem Testkonto.
3. Am Server unter „Bearbeiten → Anmeldung“ diesen Team-Zugang wählen.
4. Als Testkonto verbinden, einmal per SSH und einmal per Remote Desktop.
5. Das Testkonto aus der Gruppe nehmen und noch einmal verbinden.

**Das solltest du sehen**

- [ ] Die Verbindung steht ohne Passwortabfrage. Remote Desktop mit Team-Zugang ist vorab nicht an echtem Windows geprüft, bitte genau hinsehen.
- [ ] Das Passwort ist nirgends zu sehen, auch nicht für Admins.
- [ ] Ohne die Gruppe nennt Raxoon den Grund und bietet „Mit eigener Anmeldung“ an.

## 8. Zentrale aus Raxoon aktualisieren

**So geht's:** Das Probe-Update (`raxoon-zentrale-probe-update-3.3.1-….rxu`) auf den PC laden. „Zentrale verwalten → Aktualisieren → Update-Paket wählen…“, dann „Jetzt aktualisieren“.

**Das solltest du sehen**

- [ ] Vorher stehen 3.3.0 und 3.3.1 da, danach der Fortschritt und nach etwa einer Minute „aktualisiert“.
- [ ] Nach der neuen Anmeldung ist alles noch da. Dasselbe Paket noch einmal wird abgelehnt.

Das Probe-Update enthält dasselbe Programm mit höherer Nummer und passt nur zu dieser Test-Zentrale. Die Test-Zentrale nimmt später keine veröffentlichten Update-Pakete an: Auf die echte Version 3.3 geht es noch einmal wie in Punkt 5.
