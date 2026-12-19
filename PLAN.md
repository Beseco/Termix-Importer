# Projektplan: Termix Explorer

> Termix Explorer 2 (Windows-Programm für Termix-Hosts, Sync aus VMware/Proxmox/RDM/CSV/nmap).
> Stand: Version 2.12.0. Erledigt sind Offline-Betrieb (2.10), Tiers/Erreichbarkeit/Freigabe (2.11) und der zentrale Sync-Container (2.12).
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
- [ ] [wartet] Klären, ob die Proxmox-Tags im Cluster gepflegt werden (ohne Tags greift nur der Pool als Ordner) (Frage #1607)
- [ ] [wartet] Klären, ob das Repo auf git.lrafs.net privat ist (Frage #1608); dann `docker build` per `git clone` statt Git-Adresse dokumentieren (ab 2.13 ohne `:v2` hinter dem Tag). Bis dahin beschreibt die Wiki-Seite beide Wege

## Meilenstein 3: Ideen für später
- [ ] [wartet] Statusseite für den Sync-Container (Explorer zeigt „letzter Server-Sync“; braucht Port und Freigabe – bewusst zurückgestellt). Wartet auf die Entscheidung des Users, welcher Punkt als Nächstes kommt (Frage #1637)
- [ ] [wartet] Geräte, die nur eine Web-Oberfläche haben, in Tier/Erreichbarkeit einbeziehen (bisher bewusst ausgeklammert). Wartet auf dieselbe Entscheidung (Frage #1637)
