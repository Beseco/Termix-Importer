# Raxoon 3.0 – Testprogramm 6: neuer Name, Logo und Übernahme der alten Einstellungen

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Das Programm heißt jetzt überall Raxoon. Dieses Testprogramm prüft vor allem, ob nichts vom bisherigen Termix Explorer verloren geht. Am besten auf einem PC, auf dem der Termix Explorer schon benutzt wurde.

1. **Logo und Name:** `Raxoon-3.0-<Stand>.exe` starten. Fenstertitel, Taskleistensymbol und Logo oben links zeigen Raxoon mit dem „R“ mit Maskenstreifen (Logo B). In der Taskleiste und im Tab ist das R auch klein gut erkennbar.
2. **Einstellungen übernehmen:** Beim ersten Start sollten die Server-Adresse, die Anmeldeprofile (Einstellungen → Anmeldeprofile) und die bereits gestellten Rückfragen zu Ordnern wie vorher da sein. Passwörter von Profilen, die du gespeichert hattest, sollten beim Verbinden nicht neu abgefragt werden. Der alte Ordner `%APPDATA%\TermixExplorer` bleibt unangetastet bestehen.
3. **Zweiter Start:** Programm schließen und wieder öffnen – nichts wird ein zweites Mal übernommen oder überschrieben; Änderungen, die du in Raxoon gemacht hast, bleiben.
4. **Installieren:** Einstellungen → „Installieren“. Das Programm liegt danach unter `%LOCALAPPDATA%\Programs\Raxoon`, im Startmenü steht „Raxoon“. Eine alte Verknüpfung „Termix Explorer“ ist weg.
5. Rückmeldung: ging etwas verloren (Profil, Passwort, Server), und wirkt das Logo klein gut lesbar?

### Technische Details

- Update-Weg (Entscheidung #2233, Vorschlag A): Die Update-Adressen bleiben (`git.lrafs.net/beubl/Termix-Explorer`, GitHub `Beseco/Termix-Importer`). Jedes Release hängt dieselbe EXE zusätzlich als `TermixExplorer.exe` mit `TermixExplorer.exe.sha256` an (Release-Aktion und `tools/publish-gitea.ps1`); `tools/vorabpruefung.sh` bricht ab, wenn das fehlt. Alte 2.x finden die Datei unter dem alten Namen, Raxoon zieht beim ersten Start in den neuen Programmordner um.
- Das Update selbst lässt sich erst mit einer echten Veröffentlichung prüfen (Tags pusht nur der User).
- Die Hinweise aus den Testprogrammen 4 und 5 gelten weiter.
