# Raxoon 3 – Entwurf: Was ist neu

> Entwurf vom 2026-12-23. Grundlage sind alle Änderungen seit Version 2.12.0, einschließlich der Inhalte des nie veröffentlichten Stands 2.13.
> Die Version heißt **3.1.1**. 3.1.0 wurde nie veröffentlicht: Der Bau scheiterte unter Windows an zwei Tests (behoben). Vor dem Veröffentlichen die Punkte unten am Ende prüfen.

## Was ist neu?

Der Termix Explorer heißt jetzt **Raxoon**. Raxoon ist eine einzelne Datei (`Raxoon.exe`), ohne Installation und ohne Adminrechte. Es kann die Hosts aus drei Orten nutzen:

- **Einzelplatz:** Die Server liegen auf deinem PC. Niemand sonst muss etwas einrichten.
- **Termix:** Wie bisher. Termix läuft unverändert weiter.
- **Zentrale:** Ein gemeinsamer Server für das Team. Dort steht, wer welche Server sehen und verbinden darf. Ein Kollege sieht nur das, was für seine Gruppen freigegeben ist.

### Zentrale und Anmeldung

- **Anmeldung an der Zentrale** mit eigenem Passwort oder über das Active Directory (Konto und Passwort). Nach mehreren Fehlversuchen wird das Konto kurz gesperrt.
- **Tier-Konten:** Raxoon nennt das passende Konto für den Tier, z. B. `T0-Nachname` für Tier 0. Beim Verbinden wird es automatisch benutzt.
- **Freigaben:** Gruppen bekommen Ordner oder einzelne Server mit dem Recht „Verbinden“ oder „Verwalten“. Die Zentrale prüft die Rechte selbst.
- **Zentrale verwalten** (nur für Verwalter): Benutzer, Gruppen, Freigaben, Geräte, die Exportdatei für Tier 0, das Protokoll und die Vorgaben.
- **Exportdatei für Tier 0:** Ein Verwalter holt die Server eines Tiers oder einer Gruppe als Datei, die die Zentrale unterschreibt. Sie enthält keine Kennwörter und keine Notizen. Wer keinen Zugang zur Zentrale hat, kann sie nur lesen und sieht, ob sie verändert wurde.
- **Anmeldeprofile** (z. B. „Tier 3“, „Tier 0“): Jeder legt seine Standard-Anmeldung einmal an. Am Server wählt man nur den Profilnamen, Passwörter stehen nie in Termix. Tier 0 fragt das Passwort jedes Mal ab und speichert es nirgends.

### Übernahme aus Termix in die Zentrale

- **„Zentrale verwalten → Aus Termix übernehmen“:** In vier Schritten (Termix-Zugang, Vorschau, Freigaben je Ordner, Übernehmen) werden die vorhandenen Server und Ordner in die Zentrale geholt. Es braucht dafür keinen Befehl am Server.
- **Vorschau zuerst:** Man sieht, was neu ist und was schon vorhanden ist. Nichts wird doppelt angelegt, wenn man den Vorgang wiederholt.
- **Keine Geheimnisse:** Passwörter und Schlüssel werden nie übertragen.
- **Alte Ordner mit „\“** werden nur gemeldet, nicht still umbenannt.

### Sicherung und Protokoll der Zentrale

- **Sicherung:** Verwalter sichern die Zentrale mit einem Klick („Sicherung speichern…“), auch während sie läuft. Ein Eintrag steht im Protokoll.
- **Wiederherstellen:** „Aus Sicherung wiederherstellen…“ nach einer Rückfrage. Eine ungültige Datei wird abgelehnt, und die Daten bleiben unverändert. Vorher legt die Zentrale automatisch eine Sicherung des aktuellen Stands an.
- **Protokoll durchsuchen:** Änderungen lassen sich nach Zeitraum, Person, Art und Suchwort finden. Alle Treffer können als Excel-Datei gespeichert werden.

### App-Sperre von der Zentrale

- **Vorgabe „App-Sperre ist Pflicht“:** Verwalter legen unter „Zentrale verwalten → Vorgaben“ fest, dass die App-Sperre an ist und höchstens nach einer bestimmten Zeit ohne Eingabe greift (bis 24 Stunden).
- Raxoon schaltet die Sperre dann ein und graut den Schalter aus. Kürzere Zeiten bleiben wählbar.
- Die Vorgabe gilt auch ohne Verbindung zur Zentrale und wenn jemand die Einstellungsdatei von Hand ändert.

### Lokale Konsole

- **„+“ neben den Tabs** oder die Schnellsuche (Strg+K) öffnet eine **PowerShell**, **PowerShell 7** (nur, wenn installiert) oder die **Eingabeaufforderung** als eigenen Tab „… (lokal)“.
- Die Konsole läuft mit deinen normalen Rechten, ohne sichtbares schwarzes Fenster. Größe, Kopieren und Einfügen und Schrift funktionieren wie bei SSH.
- Mehrzeiliger Text lässt sich per Rechtsklick und Strg+Umschalt+V wie in Windows Terminal einfügen: ganze Befehlsblöcke laufen sauber durch, ohne doppelte Eingaben.
- Mehrere Tabs sind möglich. Die App-Sperre deckt die Konsolen wie SSH-Tabs ab.

### Hosts und Ordner (auch in Termix)

- **Neue Hosts und Ordner anlegen:** „Neuer Host“, „Neuer Ordner“ und im Kontextmenü eines Ordners „Neuer Host hier…“ bzw. „Unterordner anlegen…“. Der Host-Dialog hat einen Abschnitt „Anmeldung“: Keine, Passwort am Host, Termix-Anmeldung oder Anmeldeprofil.
- **„Passwort merken“** bei der Passwortabfrage im Terminal, Dateibrowser und Remote Desktop, sofern das Anmeldeprofil es erlaubt. Abgelegt wird es in der Windows-Anmeldeinformationsverwaltung.
- **Unterordner** werden wie in Termix mit „ / “ getrennt („Server / Linux“). Alte Ordner mit „\“ werden erst nach einer Rückfrage umbenannt.
- **Auch Geräte mit reiner Web-Oberfläche** erscheinen unter „Nur erreichbare“.
- **Sync-Seite:** Oben steht, wann der Server-Sync zuletzt lief, wie viele Profile er abgeglichen hat und ob Fehler auftraten. Läuft er seit über 24 Stunden nicht, erscheint eine gelbe Warnung.

### Sicherheit

- **Rückfrage vor dem ersten Senden:** Bevor ein gespeichertes Profil-Passwort an eine Adresse geht, fragt Raxoon einmal nach.
- **Rückfrage beim Sprung-Host**, wenn Ziel und Sprung-Host dasselbe Anmeldeprofil haben.
- **Manipulierte Hostnamen** aus Termix können beim Öffnen im eigenen Terminal keine fremden Befehle mehr starten.
- **Gemerkte Passwörter** gelten nur für denselben Server, dieselbe Adresse und denselben Port. Mit „Gemerkte Host-Passwörter entfernen“ lassen sie sich auf einmal löschen.
- **Warnung bei abgeschalteter Zertifikatsprüfung** bei vCenter- oder Proxmox-Verbindungen (im Protokoll, beim Start und beim Export).
- **Keine Passwörter an das falsche System:** Haben zwei Profile denselben Geheimnis-Namen, werden beide übersprungen und im Protokoll gemeldet.

## Was passiert beim Update?

- **Alter Explorer (2.x):** „Nach Updates suchen“ findet Raxoon 3 als `TermixExplorer.exe`. Das ist dieselbe Datei wie `Raxoon.exe`, nur unter dem alten Namen. Nach dem Update startet Raxoon.
- **Einstellungen und Daten:** Beim ersten Start kopiert Raxoon die Einstellungen aus dem alten Datenordner `%APPDATA%\TermixExplorer` in `%APPDATA%\Raxoon`. Der alte Ordner bleibt unverändert erhalten.
- **Gespeicherte Zugangsdaten:** Sie werden aus dem alten Namen übernommen.
- **Termix:** Alle Hosts, Ordner und Tags bleiben in Termix, wie sie waren. Raxoon ändert dort nur, was du selbst änderst.
- **Symbol:** Raxoon hat ein neues Symbol (Waschbär mit Server-Visier). Das frühere „R“ entfällt.
- **Zentrale:** Die Zentrale selbst ist neu. Wer schon eine Zentrale betreibt, übernimmt die Daten über die Sicherung oder über „Aus Termix übernehmen“.

## Bekannte Einschränkungen

- **Anmeldung ohne Passworteingabe (Kerberos)** ist noch nicht eingebaut. Die Zentrale fragt Konto und Passwort ab. Kerberos kommt später.
- **Test am echten Active Directory** steht noch aus. Die Anmeldung gegen einen echten LDAP-Testserver ist geprüft.
- **Anmeldung über Geräteschlüssel** (ohne Passwort) ist nicht mehr der Standard. Mit Passwort oder AD ist sie aus; nur der Testmodus erlaubt sie zusätzlich, mit Warnung.
- **Lokale PowerShell 7** erscheint nur, wenn sie installiert ist.
- **Remote Desktop:** Ein gemerktes Passwort wird erst nach erfolgreicher Verbindung gespeichert.
- **Sicherungsdatei:** Sie enthält Passwort-Hashes, aber kein Zertifikat und keinen Exportschlüssel der Zentrale. Die Datei wie einen Passwort-Tresor behandeln.

## Für Verwalter und Admins

- **Zentrale einrichten:** Anleitung im Wiki-Eintrag „Zentrale einrichten“ (Vorlage in `docs/wiki/Zentrale-einrichten.md`).
- **Übernahme aus Termix:** Wiki-Eintrag „Termix übernehmen“ (`docs/wiki/Termix-uebernehmen.md`).
- **Sicherung und Wiederherstellung:** Wiki-Eintrag „Sicherung und Wiederherstellung“ (`docs/wiki/Sicherung-und-Wiederherstellung.md`).
- **Sync-Container:** Der Bau-Befehl nennt jetzt den Tag der Veröffentlichung, nicht mehr `:v2` (Anleitung „Zentraler Sync“).
- **Profildatei und Rechte** des Sync-Containers prüfen, wie in der Anleitung „Zentraler Sync“ beschrieben.

## Vor dem Veröffentlichen offen

- Versionsnummer in `app.go` und `wails.json` setzen (Frage an den User). Der Tag muss genau dazu passen.
- Tests am Windows-PC mit echtem Termix und echter Zentrale (Testprogramm 9 und Prüfschritte in `docs/test/raxoon-3.1-testprogramm-1.md`) sind abgenommen.
- Die Wiki-Seiten auf git.lrafs.net übernehmen (liegen in `docs/wiki`, Übernahme durch den User).
- Die Checkliste `docs/veroeffentlichung-checkliste.md` ist vollständig abgearbeitet.
