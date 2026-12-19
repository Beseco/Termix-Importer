# Projektplan: Termix Explorer

> Termix Explorer 2 (Windows-Programm für Termix-Hosts, Sync aus VMware/Proxmox/RDM/CSV/nmap).
> Stand: Version 2.12.0. Erledigt sind Offline-Betrieb (2.10), Tiers/Erreichbarkeit/Freigabe (2.11) und der zentrale Sync-Container (2.12).
> Die alten Entwurfs- und Planungsdokumente wurden beim Aufräumen ausgewertet und entfernt (siehe Git-Verlauf vor diesem Stand).

Status-Tags: `[offen]` `[läuft]` `[wartet]` (auf den User) `[erledigt]`

## Meilenstein 1: Repo aufgeräumt
- [x] [erledigt] Alte Version 1 entfernt (im Tag `v1-final` abrufbar), Version 2 liegt im Hauptordner
- [ ] [wartet] Aufgeräumtes Repo prüfen, Merge freigeben, Tag `v1-final` pushen (nur der Mensch)

## Meilenstein 2: Zentraler Sync-Container absichern
- [x] [erledigt] Container-Image `termix-sync` einmal wirklich bauen und mit `SYNC_ONCE=1` gegen eine Test-Termix-Instanz laufen lassen (war im Plan vorgesehen, Nachweis fehlt) – 2026-12-19 gebaut und gegen echtes Termix getestet (Lauf 1: 3 neu, Lauf 2: 0 Änderungen, Exit 0)
- [ ] [offen] Wiki-Seite „Zentraler Sync“ samt Seitenleiste auf git.lrafs.net anlegen (Wiki liegt außerhalb dieses Repos)
- [ ] [offen] Klären, ob die Proxmox-Tags im Cluster gepflegt werden (ohne Tags greift nur der Pool als Ordner)
- [ ] [offen] Klären, ob das Repo auf git.lrafs.net privat ist; dann `docker build` per `git clone` statt Git-Adresse dokumentieren (ab 2.13 ohne `:v2` hinter dem Tag)

## Meilenstein 3: Ideen für später
- [ ] [offen] Statusseite für den Sync-Container (Explorer zeigt „letzter Server-Sync“; braucht Port und Freigabe – bewusst zurückgestellt)
- [ ] [offen] Geräte, die nur eine Web-Oberfläche haben, in Tier/Erreichbarkeit einbeziehen (bisher bewusst ausgeklammert)
