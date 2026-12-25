# Projektplan: Termix Explorer

> Termix Explorer 2 (Windows-Programm für Termix-Hosts, Sync aus VMware/Proxmox/RDM/CSV/nmap).
> Stand: 2026-12-20. Version 2.12.0. Erledigt sind Offline-Betrieb (2.10), Tiers/Erreichbarkeit/Freigabe (2.11) und der zentrale Sync-Container (2.12).
> Änderungen nach 2.12.0 liegen auf klaus/entwicklung, noch nicht veröffentlicht.
> Die alten Entwurfs- und Planungsdokumente wurden beim Aufräumen ausgewertet und entfernt (siehe Git-Verlauf vor diesem Stand).

Status-Tags: `[offen]` `[läuft]` `[wartet]` (auf den User) `[erledigt]`

## Meilenstein 1: Repo aufgeräumt
- [x] [erledigt] Alte Version 1 entfernt (im Tag `v1-final` abrufbar), Version 2 liegt im Hauptordner
- [ ] [wartet] Aufgeräumtes Repo prüfen, Merge freigeben, Tag `v1-final` pushen (nur der Mensch)

## Meilenstein 2: Zentraler Sync-Container absichern
- [x] [erledigt] Container-Image `termix-sync` einmal wirklich bauen und mit `SYNC_ONCE=1` gegen eine Test-Termix-Instanz laufen lassen (war im Plan vorgesehen, Nachweis fehlt) – 2026-12-19 gebaut und gegen echtes Termix getestet (Lauf 1: 3 neu, Lauf 2: 0 Änderungen, Exit 0)
- [x] [erledigt] Sicherheitsprüfung des Sync-Containers (Todo #1605)
- [x] [erledigt] Lücken-Scan ohne Befund (Todo #1624)
- [x] [erledigt] Warnung, wenn Verbindungen ohne Zertifikatsprüfung laufen (Log, Start, Export) – ac6780e
- [x] [erledigt] Compose-Vorlage gibt Profil-Geheimnisse an den Container weiter – cb43eb0
- [x] [erledigt] Anleitung nennt, wer die Profildatei ändern darf und welche Rechte der Benutzer „sync“ braucht – 2edd562
- [x] [erledigt] Server-Sync überspringt Profile mit gleichem Passwort-Variablennamen – 95e05a9
- [x] [erledigt] Server-Sync schreibt je Profil den Zielserver ins Log (Umleitung der Passwörter fällt auf) (Todo #1634)
- [x] [erledigt] Wackelnder Einbettungs-Test stabilisiert (Test wiederholt sich nur bei genau diesem Ergebnis, max. 3x) – 482b0fd (Todo #1662)
- [x] [erledigt] Automatische Tests für den Start des Sync-Containers – 3729a32 (Todo #1663)
- [x] [erledigt] Pfade für Bau und Veröffentlichung geprüft, keine Abweichung gefunden – 599f4b6 (Todo #1665)
- [x] [erledigt] Passwortreste mit Sonderzeichen im Sync-Protokoll behoben – e6c8aa2 (Todo #1685)
- [x] [erledigt] Gegenprüfung (Todo #1667): freigabereif
- [x] [erledigt] Windows-Bau vorab auf der Test-VM geprüft (EXE ca. 25,8 MB, `go vet` ohne Meldung; Befehl in CLAUDE.md) – fd005db (Todo #1686)
- [ ] [wartet] Wiki-Seite „Zentraler Sync“ samt Seitenleiste auf git.lrafs.net anlegen (Wiki liegt außerhalb dieses Repos). Die Seite liegt fertig in `docs/wiki`; Übernahme durch den User (Todo #1618)
- [x] [erledigt] Antwort des Users (Frage #1607): Die Proxmox-Tags werden im Cluster gepflegt, Ordner aus Tags greifen.
- [x] [erledigt] Antwort des Users (Frage #1608): Das Repo auf git.lrafs.net ist derzeit öffentlich. Der Build per Git-Adresse bleibt dokumentiert; der Weg per `git clone` bleibt als Alternative in der Wiki-Seite stehen.

## Anmeldeprofile
- [x] [erledigt] Umsetzung: Anmeldeprofile (Tier 0–3), Abschnitt „Anmeldung“ im Host-Dialog, Layout-Fix – a7b0d7c (Todo #1807); Nachbesserung: am Host gespeicherte Passwörter aller Protokolle werden entfernt, „Keine“ löscht das Passwort – 5ea377b
- [x] [erledigt] Sicherheitsprüfung der Anmeldeprofile (#1820) samt Nacharbeiten zur Rückfrage (#1834, 2cbb4e3) und zu gemerkten Host-Passwörtern (#1836, e52f878)
- [x] [erledigt] Test auf echtem Windows-PC bestanden, Rückmeldung „Passt“ (Todo #1818); Bitwarden nicht einzeln bestätigt

## Meilenstein 3: Statusseite und Geräte mit Web-Oberfläche

Vor der Veröffentlichung von 2.13 stehen noch drei Tests durch den User aus – Anlegen von Hosts und Ordnern (#2102), Statusseite unter Windows (#1866) und Erreichbarkeit von Geräten mit Web-Oberfläche (#1878). Die Anmeldeprofile (#1818) sind bestanden.

Voraussetzung für diese Tests: Der neue Entwicklungsstand muss erst auf den internen Git-Server hochgeladen werden, sonst holt die Test-Anleitung am Windows-PC nichts. Das kann nur der User (Todo #1979, Branch `klaus/entwicklung`, kein Merge nach `main` nötig).

- Entscheidung des Users (Frage #1637): „Beides, Statusseite zuerst“. Reihenfolge: erst die Statusseite, danach Geräte mit Web-Oberfläche.
- [x] [erledigt] Statusseite für den Sync-Container (Explorer zeigt „letzter Server-Sync“). Weg ohne Port: Status wird in Termix abgelegt (siehe `docs/konzepte/entscheidungshilfe-meilenstein-3.md`). Schritte:
  1. [x] [erledigt] Sync-Ergebnis je Profil erfassen
  2. [x] [erledigt] Status nach jedem Lauf in Termix ablegen (Host mit Tag `termix-sync:status`, `SYNC_STATUS=0` schaltet ab)
  3. [x] [erledigt] Anzeige im Explorer (Karte auf der Sync-Seite, Statushost aus der Hostliste gefiltert; wartet auf Test unter Windows)
  4. [x] [erledigt] Anleitung im Wiki „Zentraler Sync“ (Abschnitt „Statuseintrag in Termix“) und Hinweis im Entwurf „Was ist neu in 2.13“
  5. [x] [erledigt] Korrektur: Statuseintrag wird nur mit allen festen Kennzeichen erkannt (Tag, 127.0.0.1, Port 1, Benutzer termix-sync-status); Anleitung und Entwurf ergänzt – 9d3a9ce (Todo #1901, Todo #1910)
- [x] [erledigt] Geräte mit reiner Web-Oberfläche über den ersten Web-Port auf Erreichbarkeit prüfen und bei „Nur erreichbare“ berücksichtigen.

## Hosts und Ordner im Explorer anlegen (vor dem weiteren Testen von 2.13)
- [x] [erledigt] Knöpfe „Neuer Host“ und „Neuer Ordner“, Ordner-Kontextmenü „Neuer Host hier…“ / „Unterordner anlegen…“; Anlegen über die Termix-Wege für Hosts und (leere) Ordner – b71ccc2 (Todo #2100)
- [x] [erledigt] Test-EXE `testbuilds/2.13-b71ccc2`, Abnahme-Anleitung Teil D
- [x] [erledigt] Frisches, geprüftes Testprogramm mit allen Korrekturen aus Sicherheitsprüfung und Durchlauf am echten Termix: `testbuilds/2.13-b8e04b0` samt neuem Sync-Paket (Todo #2113, #2120); inzwischen durch `2.13-53f4536` ersetzt
- [x] [erledigt] Aktuelles Testprogramm `testbuilds/2.13-53f4536` mit Sync-Paket und Prüfsummen zum Herunterladen in Klaus bereitgestellt; Abnahme-Anleitung angepasst (nur noch C und D offen, neue Schritte D5 und D5b); `2.13-b8e04b0` ist überholt (Todo #2177)
- [x] [erledigt] Am echten Termix geklärt und behoben: Neue Remote-Desktop-/VNC-/Telnet-Hosts werden jetzt dort wirklich eingeschaltet (vorher stand der Schalter auf „aus“), ihr Passwort liegt dort, wo Termix es beim Verbinden sucht, und „Passwort entfernen“ sowie der Wechsel auf „Keine“/Anmeldeprofil löschen Passwörter und Schlüssel jetzt wirklich (Todo #2119)
- [x] [erledigt] Sicherheitslücke geschlossen: Manipulierte Hostnamen, Adressen oder Benutzernamen aus Termix können beim Öffnen im eigenen Terminal-Fenster keine fremden Befehle mehr starten; der Explorer bricht dann mit einer verständlichen Meldung ab (Todo #2122). Braucht ein neues Testprogramm (#2120)
- [x] [erledigt] Beim Wechsel auf ein Anmeldeprofil bleibt kein Passwort des Hosts mehr in Termix: auch das Sudo-Passwort wird entfernt (am echten Termix geprüft), verknüpfte Zugangsdaten bei Remote-Desktop/VNC/Telnet werden gelöst und ein auf dem PC gemerktes Passwort wird gleich beim ersten Wechsel vergessen. Das Autostart-Passwort gibt es in Termix nicht mehr (Todo #2123)
- [ ] [wartet] Test auf echtem Windows-PC mit echtem Termix (Teil D der Abnahme-Anleitung, Todo #2102)
- [x] [erledigt] Unterordner werden jetzt wie im aktuellen Termix mit „ / “ getrennt („Server / Linux“); mit „\“ oder „/“ Eingetipptes wird umgewandelt, ältere Ordner mit „\“ benennt der Explorer nur nach einmaliger Rückfrage um, damit sie in Termix verschachtelt erscheinen (Todo #2103, #2176). Braucht ein neues Testprogramm.
- [x] [erledigt] Nachbesserungen aus der Sicherheitsprüfung: Regeln „Zugangsdaten je Ordner“ aus älteren Sync-Profilen gelten wieder, auch im Server-Sync (widersprüchliche Regeln stoppen das Profil mit Meldung); beim Umbenennen alter Ordner werden vorhandene Zielordner übersprungen und gemeldet; ein eingetipptes Passwort geht erst nach Rückfrage auch an den Sprung-Host; gleichzeitig gemerkte Passwörter gehen nicht mehr verloren (Todo #2176). Braucht ein neues Testprogramm (#2177)

## Nach 2.13

- [x] [erledigt] Entscheidung des Users (Frage #1912): „Erst einmal nichts Neues, bis 2.13 draußen ist“. Vorschläge des Ideengebers, zurückgestellt:
  - Vorab-Prüfungen vor einer Veröffentlichung mit einem Befehl ausführen
  - Versionsnummer und Update-Adressen vor dem Release automatisch gegenprüfen
  - Programm schneller starten, weil Seiten erst bei Bedarf geladen werden

## Meilenstein 3.0: Raxoon – Explorer fürs Team

- [x] [erledigt] Konzept festgelegt: Raxoon wird eigenständig, Termix bleibt als ein Speicherort erhalten. Entschieden sind die Zentrale mit Gruppen und den Rechten „Verbinden“/„Verwalten“, die Erkennung über die Windows-Anmeldung (zuerst per Geräteschlüssel, dann über AD), die Regel für Tier-Konten mit dem durchgerechneten Beispiel „Nachname“/„T0-Nachname“, die unterschriebene Exportdatei für Tier 0, der Einzelplatz-Modus und der Update-Übergang (`docs/konzepte/raxoon-3.0.md`, Todo #2218, deckt Idee #272 ab)
- [x] [erledigt] Zwischenschicht für Speicherorte: Der Explorer holt und ändert Server nur noch über eine gemeinsame Schnittstelle. Termix ist die erste Umsetzung (läuft unverändert weiter), Offline-Kopie und Hostdatei sind nur-lesende Umsetzungen. Für Nutzer ändert sich nichts (Todo #2219)
- [x] [erledigt] Die Zentrale speichert Server und Ordner dauerhaft ohne Passwörter und ist verschlüsselt erreichbar (Todo #2220)
- [x] [erledigt] Die Zentrale erkennt Kollegen an ihrem Windows-Namen, kennt Gruppen mit Freigaben („Verbinden“/„Verwalten“) und nennt das passende Tier-Konto; Rechte werden auf dem Server geprüft, das Beispiel „Nachname“/„T0-Nachname“ ist als Test abgesichert (Todo #2221)
- [x] [erledigt] Der Explorer kann die Zentrale als Speicherort benutzen: Adresse und Zertifikat-Fingerabdruck werden einmal bestätigt, danach sieht man nur die freigegebenen Server, Einträge ohne Verwalten-Recht sind gesperrt, nicht verbindbare ausgegraut, und beim Verbinden wird automatisch das Tier-Konto benutzt. Der Termix-Modus bleibt unverändert (Todo #2222)
- [x] [erledigt] Alle Vorab-Prüfungen vor einem Testprogramm laufen mit einem Befehl (`tools/vorabpruefung.sh`): Versionsnummer, Update-Adressen, Bau, Tests, Windows-Vorabbau. Weicht Version oder Adresse ab, bricht er mit klarer Meldung ab (Todo #2223, Ideen #222/#223)
- [x] [erledigt] Erstes Testprogramm mit Zentrale ist gebaut und zum Herunterladen bereit (Windows-Programm, Zentrale als Docker-Paket mit Beispieldaten, Prüfsummen, Anleitung `docs/test/raxoon-3.0-testprogramm-1.md`). Das Abnahmebeispiel „Nachname“/„T0-Nachname“ wurde gegen die laufende Zentrale mit allen vier Beispielbenutzern nachgewiesen; der Test am Windows-PC folgt mit der Testliste am Meilenstein-Ende (Todo #2223)
- [x] [erledigt] Anmeldung an der Zentrale mit eigenem Passwort (sicher gespeichert, Sperre nach Fehlversuchen) oder über das Active Directory mit Konto und Passwort; Gruppen der Zentrale lassen sich mit AD-Gruppen verknüpfen (auch verschachtelt), die Freigaben folgen dann dem AD. Der unsichere Geräteweg aus dem ersten Testprogramm ist dabei aus und nur noch als Testmodus mit Warnung einschaltbar. Der Explorer fragt Konto und Passwort ab. Geprüft gegen einen echten LDAP-Testserver; der Test am echten AD steht noch aus (Anleitung `docs/test/raxoon-3.0-testprogramm-2.md`, Test C). Anmeldung ganz ohne Passworteingabe (Kerberos) folgt später (Todo #2224)
- [x] [erledigt] Unterschriebene Exportdatei für Tier 0: Ein Verwalter holt in der Zentrale die Server eines Tiers oder einer Gruppe als Datei, die die Zentrale unterschreibt (ohne Kennwörter und Notizen). Der Explorer ohne Zugang zur Zentrale öffnet sie nur lesend, zeigt den Fingerabdruck des hinterlegten Schlüssels und lehnt veränderte Dateien, fremde Unterschriften und ältere Stände mit verständlicher Meldung ab; eine abgelaufene Datei wird mit Warnung angezeigt. Ein Administrator kann den Schlüssel PC-weit festlegen. Anleitung `docs/test/raxoon-3.0-testprogramm-3.md` (Todo #2225)
- [x] [erledigt] Übernahme aus Termix und Sync in der Zentrale: Die Zentrale holt Server, Ordner und Merkmale (Tier, Anmeldeprofil) einmalig aus Termix – erst als Vorschau, dann mit `--schreiben`; Passwörter und Schlüssel werden nie übernommen, ein zweiter Lauf legt nichts doppelt an, Ordner mit „\“ werden gemeldet statt still umbenannt. Der automatische Abgleich aus VMware, Proxmox und Dateien schreibt jetzt direkt in die Zentrale (läuft im Container der Zentrale mit, Termix bleibt als Ziel möglich), die Anzeige „letzter Server-Sync“ funktioniert auch damit. Anleitung `docs/test/raxoon-3.0-testprogramm-4.md` (Todo #2226)
- [x] [erledigt] Übernahme aus Termix auch ohne Serverbefehl: Die Zentrale bietet Verwaltern „Vorschau“ und „Übernehmen“ als Schnittstelle an (Raxoon liest Termix selbst und schickt Server und Ordner), auf Wunsch mit Freigaben für Gruppen in einem Zug; Geheimnisse verwirft die Zentrale selbst, zweiter Lauf legt nichts doppelt an, jede Übernahme steht im Protokoll (Todo #2308, Oberfläche in Raxoon folgt)
- [x] [erledigt] Übernahme aus Termix in Raxoon: Neues Register „Zentrale verwalten → Aus Termix übernehmen" führt in vier Schritten durch Termix-Zugang, Vorschau, Freigaben je Ordner (Verbinden oder Verwalten für Gruppen) und Übernehmen mit Rückfrage; Passwörter und Schlüssel werden vor dem Senden entfernt (Todo #2309)
- [x] [erledigt] Raxoon speichert am Einzelplatz Server und Ordner für den eigenen Windows-Benutzer. Eine vorhandene Termix-Liste lässt sich auf Wunsch übernehmen (Todo #2227).
- [x] [erledigt] Umbenennung in Raxoon: Name im Programm, Datenordner und gespeicherte Zugangsdaten werden aus dem alten Namen übernommen (alter Ordner bleibt), ein altes Programm zieht beim ersten Start nach Raxoon um. Symbol ist der Waschbär mit Server-Visier (freigestellt, Windows-Symbol 16–256 px, für 16/24 px vereinfacht; Vorlage in `docs/logo/`), als Programm-, Fenster-, Taskleisten- und Oberflächen-Symbol eingebaut; das frühere „R“ (Logo B) entfällt (Todo #2272). Update-Weg (vom User gewählt, Todo #2233): die alten Adressen bleiben, jedes Release hängt dieselbe Datei zusätzlich als `TermixExplorer.exe` an, die Vorab-Prüfung achtet darauf (Todo #2228)
- [x] [erledigt] Ausgewählte Anmeldeprofile ohne Passwörter im Team weitergeben und vor dem Einlesen prüfen. Bei gleichen Namen kann man überspringen, ersetzen oder umbenennen (Todo #2229).
- [x] [erledigt] Leere Ordner samt leeren Unterordnern am Einzelplatz und in der Zentrale nach Rückfrage löschen (Todo #2230).
- [x] [erledigt] Verwaltung der Zentrale direkt in Raxoon: Verwalter pflegen unter „Zentrale verwalten“ Benutzer (anlegen, umbenennen, löschen, Passwort setzen, Gruppen), Gruppen (mit AD-Gruppe per vollständigem Namen und Mitgliedern), Freigaben an Ordnern und Servern (auch per Rechtsklick „Freigaben…“ in der Hostliste), Geräte, die Exportdatei für Tier 0 und sehen Tier-Kontoschema und Protokoll. Löschen immer mit Rückfrage; die Zentrale prüft die Rechte selbst. Der erste Verwalter entsteht mit einem einzigen Befehl im Container. Anleitung `docs/test/raxoon-3.0-testprogramm-7.md` (Todo #2270)
- [x] [erledigt] Einstellungen in fünf Register gegliedert (Speicherort, Verbinden, Neue Hosts, Sicherheit, Programm); zuletzt gewähltes Register wird gemerkt, Fehler zeigen einen roten Punkt, Speichern beim Verlassen gilt für alle Register (Todo #2276)
- [x] [erledigt] Die Windows-Hello-Abfrage soll beim Entsperren vor Raxoon erscheinen statt dahinter: Raxoon gibt dem Hilfsprogramm das Vordergrundrecht und sein Fenster mit, das Hilfsprogramm bindet den Dialog daran. Das Hilfsprogramm muss dafür auf Windows neu übersetzt werden (`go generate ./internal/rdphost`, geschieht im Release automatisch). Prüfschritt 12 in `docs/test/raxoon-3.0-testprogramm-7.md` (Todo #2271)
- [x] [erledigt] Klare Meldung bei Anmeldung per SSH-Schlüssel, wenn Bitwarden nicht läuft oder gesperrt ist (Agent nicht erreichbar / keine Schlüssel / Schlüssel abgelehnt), mit „Nochmal versuchen“ und „Abbrechen“ für Terminal, Dateiübertragung, Sprung-Hosts; beim externen Terminal Vorprüfung. Prüfschritt 15 in `docs/test/raxoon-3.0-testprogramm-8.md` (Todo #2288)
- [x] [erledigt] Das Waschbär-Symbol steckt jetzt auch in den Testprogrammen (Taskleiste, Fenster, Alt+Tab, Explorer): die Vorab-Prüfung bettet Symbol, Manifest und Versionsinfo ein und bricht ab, wenn das Symbol in der EXE fehlt. Das Release über `wails build` hatte es schon (Todo #2291)
- [x] [erledigt] Dauerhafte Verbindungsanzeige unten in der Seitenleiste: farbiger Punkt mit „Zentrale · Adresse · angemeldet als Konto (Rolle Verwalter)“, „Offline-Kopie vom …“ (gelb, versucht es minütlich neu), „Einzelplatz“, „Exportdatei“, „Hostdatei“, „Termix“ oder „nicht angemeldet“. Klick öffnet Menü: Abmelden, Als anderer Benutzer anmelden, Neu verbinden, Speicherort ändern. Prüfschritt 16 in `docs/test/raxoon-3.0-testprogramm-9.md` (Todo #2292)
- [x] [erledigt] Drei getrennte Bereiche: „Mein Konto“ (Konto, Rolle, Gruppen, Passwort selbst ändern ohne AD, bei AD Hinweis, Anmeldeprofile), „Einstellungen“ (nur dieser PC) und „Zentrale verwalten“ mit neuem Register „Server“ (nur lesen). Prüfschritt 17 in `docs/test/raxoon-3.0-testprogramm-9.md` (Todo #2293)

## Veröffentlichung 3.x (Meilenstein 3.1, Todo #2316)
- [x] [erledigt] Bauweg: Die GitHub-Aktion (`.github/workflows/release-v2.yml`, Name bleibt) baut jetzt Tags `v2.*` und `v3.*`; `Raxoon.exe` und die Kopie `TermixExplorer.exe` (je mit Prüfsumme) hängen weiter am Release. Die Vorab-Prüfung bricht ab, wenn `v3.*` fehlt.
- [x] [erledigt] Update-Übergang mit Tests belegt (`internal/update/uebergang_test.go`): Der Auswahlweg des alten Explorers (Stand v2.13.1) ist als Vorlage nachgebaut und findet gegen eine Release-Liste mit Raxoon-3-Dateien `TermixExplorer.exe` von 3.x und hält sie für neuer; Vorabversionen (Bindestrich) erreichen weder alte Explorer noch Raxoon; Raxoon hält sich selbst nicht für veraltet; ohne die Kopie `TermixExplorer.exe` fände ein alter Explorer nichts.
- [x] [erledigt] Versionsnummer auf 3.1.0 gesetzt (`app.go`, `wails.json`); Vorab-Prüfung komplett grün (Todo #2316). Tag zum Veröffentlichen: `v3.1.0`.
- [x] [erledigt] Version 3.1.1 eingetragen (`app.go`, `wails.json`). 3.1.0 wurde nie veröffentlicht: Der Bau scheiterte unter Windows an zwei Tests (behoben). Tag zum Veröffentlichen: `v3.1.1` (Todo #2427).
- [x] [erledigt] Raxoon beendet sich nicht mehr, wenn nach der Windows-Hello-Abfrage der Tastaturfokus nicht sofort zurückkommt (wahrscheinliche Ursache des Abbruchs in der Testversion 3.1.1-beta.1). Fällt Windows Hello aus, fragt Raxoon nach dem Windows-Kennwort und bleibt bis dahin gesperrt; Protokoll in `%APPDATA%\Raxoon\raxoon.log`; eigene Windows-Prüfung auf GitHub ohne Veröffentlichung (Todo #2485).
- [x] [erledigt] Das Server-Paket der Zentrale hängt künftig bei jeder Veröffentlichung auf GitHub mit an, mit Prüfsumme und Kurzanleitung; der Updater nimmt weiter nur das Windows-Programm. Auf der Release-Seite zeigt sich das erstmals mit der nächsten Testversion (Todo #2486)
- [wartet] Bestätigung am Windows-PC mit Testversion `v3.1.1-beta.2`: Prüfschritt 9 in `docs/test/raxoon-3.1-testprogramm-1.md` (Todo #2485)
- **Was der User zum Veröffentlichen tut:** (1) Vorab-Prüfung `tools/vorabpruefung.sh` grün; (2) Tag exakt `v<Version aus app.go>` (z. B. `v3.1.0`) auf `main` setzen und pushen – der Tag muss zur Versionsnummer in `app.go` passen, sonst bricht die Aktion ab; (3) Aktion abwarten, auf der Release-Seite müssen `Raxoon.exe`, `TermixExplorer.exe`, `raxoon-zentrale-<Version>.tar.gz` und die drei `.sha256` stehen; (4) auf einem PC mit altem Explorer 2.x „Nach Updates suchen“ prüfen. Test-Version vorher als Tag mit Bindestrich (z. B. `v3.1.0-beta.1`): wird als Vorabversion veröffentlicht und erreicht das Team nicht.
- [x] [erledigt] Die Zentrale gibt auf Anforderung eines Verwalters eine vollständige Sicherung als Datei aus (im laufenden Betrieb, mit Protokolleintrag) und spielt eine Sicherung wieder ein: Datei wird geprüft (kaputt, fremd oder von einer neueren Zentrale → abgelehnt, nichts verändert), vorher legt die Zentrale automatisch eine Sicherung des aktuellen Stands an; kein Neustart nötig. Anleitung mit Hinweis, was nicht in der Sicherung steckt (Zertifikat, Exportschlüssel), in der Zentrale-Anleitung (Todo #2310).
- [x] [erledigt] Verwalter können Änderungen im Protokoll nach Zeitraum, Person, Art und Suchwort finden und alle Treffer für Excel speichern (Todo #2312).
- [x] [erledigt] Verwalter können die Zentrale in Raxoon auf ihrem PC sichern und nach Rückfrage wiederherstellen (Todo #2311).
- [x] [erledigt] App-Sperre zentral vorschreiben: Verwalter stellen unter „Zentrale verwalten → Vorgaben“ ein, dass die Sperre Pflicht ist und höchstens nach X Minuten Inaktivität greift (mit Protokolleintrag). Raxoon schaltet die Sperre ein, graut sie aus (kürzere Zeiten bleiben wählbar), merkt sich die Vorgabe und hält sie auch ohne Verbindung zur Zentrale und trotz Änderung der Einstellungsdatei ein (Todo #2313; Prüfschritt 3 in `docs/test/raxoon-3.1-testprogramm-1.md`).
- [x] [erledigt] Lokale Konsole, Teil 1: Raxoon kann PowerShell, PowerShell 7 (falls installiert) oder die Eingabeaufforderung unsichtbar im Hintergrund starten und ihre Ein- und Ausgabe wie bei SSH an ein Terminal reichen; beim Schließen und bei `exit` wird alles sauber beendet („Sitzung beendet“). Menü und Tab folgen in Teil 2 (Todo #2314; Prüfschritt 4 in `docs/test/raxoon-3.1-testprogramm-1.md`).
- [x] [erledigt] Lokale Konsole, Teil 2: Neben den Tabs öffnet das „+“ eine lokale PowerShell, PowerShell 7 (nur wenn installiert) oder Eingabeaufforderung als eigener Tab „… (lokal)“ mit eigenem Symbol; auch über die Schnellsuche. Größe, Kopieren/Einfügen und Schrift wie bei SSH, mehrere Tabs möglich, die App-Sperre deckt sie wie SSH-Tabs ab (Todo #2315; Prüfschritt 5 in `docs/test/raxoon-3.1-testprogramm-1.md`).
- [x] [erledigt] Mehrzeiliges Einfügen im Terminal (Rechtsklick und Strg+Umschalt+V) verhält sich wie in Windows Terminal: Zeilenenden werden vereinheitlicht und geschütztes Einfügen (Bracketed Paste) genutzt, so läuft ein ganzer Befehlsblock zuverlässig; Prüfschritt 8 in `docs/test/raxoon-3.1-testprogramm-1.md` (Todo #2431)
- [x] [erledigt] Veröffentlichungs-Checkliste für den User (`docs/veroeffentlichung-checkliste.md`: vorher, veröffentlichen, danach, zurückrollen), Versionshinweise-Entwurf für Raxoon 3 (`docs/release-notes/v3-entwurf.md`) und Wiki-Vorlagen: Zentrale einrichten, Termix übernehmen, Sicherung und Wiederherstellung, App-Sperre-Richtlinie; „Zentraler Sync“ auf Raxoon-Namen und neuen Bau-Tag geprüft (Todo #2317)
- [wartet] Wiki-Seiten aus `docs/wiki` auf git.lrafs.net übernehmen (Übernahme durch den User, wie bei Todo #1618)

## Meilenstein 3.2: Sicherer Start und robuster Alltag
Der Stand liegt auf dem Arbeits-Branch. Die Versionsnummer ist nur im Testbau gesetzt (aktueller Teststand 3.2.5, mit allen Punkten unten).

- [x] [erledigt] Neue Benutzer müssen ihr Startpasswort sofort ändern
  - [x] [erledigt] Teil 1: Die Zentrale gibt nach einem vergebenen Startpasswort nichts heraus, bis ein eigenes Passwort gesetzt ist (Todo #2489)
  - [x] [erledigt] Teil 2: Raxoon fragt beim ersten Anmelden nach einem eigenen Passwort (Todo #2490)
- [x] [erledigt] Bei einem Ausfall der Zentrale erscheint die letzte Serverliste nach wenigen Sekunden und der Hinweis nennt den wahren Grund (nicht erreichbar, Störung, geändertes Zertifikat). Lehnt die Zentrale den Zugriff ab, wird keine alte Liste gezeigt und die gemerkte gelöscht; nach Anmeldung eines anderen Kontos erscheint nie die Liste des Vorgängers (Todo #2491)
- [x] [erledigt] Raxoon zeigt die Serverliste früher an und lädt andere Seiten und Sitzungsfenster anschließend im Leerlauf oder beim Öffnen (Todo #2492)
- [x] [erledigt] App-Sperre dichter: Ein gesperrtes Raxoon gibt keine Tastatureingaben mehr an offene Konsolen weiter und verdeckt auch offene oder gerade ladende Fenster; nach dem Entsperren geht es an derselben Stelle weiter (Todo #2495)
- [x] [erledigt] Raxoon löscht die gemerkte Serverliste auch dann, wenn die Zentrale eine laufende Anmeldung beendet (z. B. Konto gelöscht) oder ein neues Passwort verlangt; sie erscheint dann auch ohne Netz nicht wieder (Todo #2496)
- [x] [erledigt] Passwortwechsel an der Zentrale abgesichert: Eine Anmeldung mit dem alten Passwort, die genau während des Wechsels läuft, wird abgelehnt; falsche Eingaben beim Wechsel stehen im Protokoll (Todo #2497)
- [x] [erledigt] Testprogramm 3.2 (Test 1) mit passender Zentrale und Anleitung steht bei den Downloads (Todo #2494)
- [x] [erledigt] Fehler aus dem Test behoben: Im Testprogramm fehlte das Raxoon-Symbol oben links in der Titelleiste; der GitHub-Bau war nicht betroffen. Die Vorabprüfung achtet jetzt darauf; neuer Teststand 3.2.1 (Todo #2502)
- [x] [erledigt] Fehler aus dem Test behoben: Ein Update trennt die Zentrale nicht mehr unbemerkt vom Netz. Fehlt die Einstellung zur Erreichbarkeit, bricht es mit Hinweis ab und die alte Zentrale läuft weiter; Raxoon nennt bei „Verbindung verweigert“ die mögliche Ursache (Todo #2504)
- [x] [erledigt] Wunsch des Users nach dem Teststand: Die Zentrale zeigt ihre Version auf einer Statusseite im Browser, Raxoon zeigt sie in Verbindungsanzeige, Einstellungen und Verwaltung. (Todo #2503)
- [x] [erledigt] Fehler aus dem Test behoben: Meldungen erscheinen unten rechts statt über „Abmelden“ und „Konto wechseln“, rücken neben ein offenes Seitenpanel und lassen sich per „X“ oder Klick schließen. (Todo #2505)
- [x] [erledigt] Fehler aus dem Test behoben: Admins der Zentrale können direkt Server und Ordner anlegen (auch in einer leeren Zentrale); wer kein Admin ist, sieht beim Anlegen nur die Ordner, die er verwalten darf. „Verwalter“ heißt jetzt „Admin der Zentrale“. (Todo #2506)
- [x] [erledigt] Fehler aus dem Test behoben: „Alle Kollegen“ ist eine eingebaute Gruppe, die automatisch jeden Benutzer enthält (auch neue) und sich nicht ändern oder löschen lässt; die Tier-Regel gilt weiter. (Todo #2508)
- [x] [erledigt] Wunsch des Users aus dem Test: Bei der Zentrale angemeldet bleiben. Mit eingeschalteter App-Sperre gibt es bei der Anmeldung das Häkchen „Angemeldet bleiben“; nach einem Neustart genügt dann die Windows-PIN. Das Passwort wird nie gespeichert, Admins legen die Höchstdauer fest (Standard 7 Tage) und können Anmeldungen jederzeit beenden. (Todo #2509)
- [x] [erledigt] Fehler aus dem Test behoben: „Verbinden“, „Neuer Host“ und „Neuer Ordner“ bleiben auch im kleinen Fenster oben sichtbar; Filter, Reiter und Tags brechen um, statt abgeschnitten zu werden (Todo #2511)
- [x] [erledigt] Testprogramm 3.2.2 mit passender Zentrale und gekürzter Anleitung steht bei den Downloads (Todo #2510)
- [x] [erledigt] Fehler aus dem Test behoben: Mit Zentrale bleibt das am Server gewählte Anmeldeprofil jetzt gespeichert, und beim Verbinden gilt der Benutzer aus Profil oder Server; das eigene Konto wird nur eingesetzt, wenn dort nichts steht. Testprogramm 3.2.3 mit passender Zentrale steht bei den Downloads (Todo #2512)
- [x] [erledigt] Fehler aus dem Test behoben: Mit Zentrale schreibt der Sync am PC jetzt in die Zentrale statt nach Termix und bietet dort keine Termix-Zugangsdaten mehr an. Pro Ordner lässt sich ein Anmeldeprofil wählen (Todo #2513)
- [x] [erledigt] Fehler aus dem Test behoben: Verbinden dreht sich nicht mehr endlos. Raxoon wartete ohne Zeitgrenze auf den SSH-Schlüssel aus Bitwarden; jetzt zeigt es an, worauf es wartet, meldet sich nach Ablauf mit „Erneut versuchen“ und bietet „Mit Passwort anmelden“ an. Abfragen erscheinen vor einem offenen Seitenpanel, und das „Ja“ zur Rückfrage für gespeicherte Passwörter wird unter Windows endlich erkannt. Testprogramm 3.2.5 mit passender Zentrale steht bei den Downloads (Todo #2521)

## Meilenstein 3.3: Serveransicht, Schlüssel und Team-Zugänge, VNC, Admin-Konsole und Update ohne Internet
- [x] [erledigt] VNC-Server öffnen sich als eigener Tab in Raxoon, mit Maus, Tastatur und Zwischenablage, auch ohne Termix und über Sprung-Hosts. Falsches Passwort, ausgeschalteter Server und Abbruch werden verständlich gemeldet; bei gesperrtem Raxoon ist kein Bild zu sehen und keine Eingabe kommt durch. Geprüft gegen echte VNC-Server; der Eindruck am Windows-PC folgt mit dem Testprogramm (Todo #2533)
- [x] [erledigt] Serveransicht beim Anklicken (Todo #2523)
  - [x] [erledigt] Stufe 1: Ein Klick auf einen Server zeigt rechts alle Eckdaten, dazu mit Zentrale „Erstellt/Geändert von … vor …“ und große Knöpfe zum Verbinden, Bearbeiten, Freigeben und Anlegen. Doppelklick verbindet wie bisher; mehrere Server wählt man über die Kästchen oder mit Strg
  - [x] [erledigt] Stufe 2: Für Linux-Server zeigt ein Knopf CPU, Arbeitsspeicher, Laufwerke, Netzwerk, Laufzeit und Temperaturen, laufend erneuert, solange die Ansicht offen ist. Auf dem Server wird nichts installiert oder verändert, und nichts wird gespeichert oder an die Zentrale geschickt. Falsches Passwort, ausgeschalteter Server, kein Linux und gesperrtes Bitwarden werden verständlich gemeldet
