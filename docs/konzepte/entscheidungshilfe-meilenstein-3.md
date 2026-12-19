# Entscheidungshilfe: Was kommt als Nächstes?

Stand 2026-12-19. Es geht um die Frage #1637: Welche der beiden zurückgestellten Ideen wird zuerst angegangen? Gebaut wurde nichts, das hier ist nur eine Analyse.

## Kurzfassung

| | A: Statusseite für den Sync-Container | B: Geräte nur mit Web-Oberfläche |
|---|---|---|
| Nutzen | Man sieht im Explorer, ob der Server-Sync läuft und wann er zuletzt gelaufen ist | Drucker, Switches, NAS und Ähnliches erscheinen mit richtigem Status in „Nur erreichbare“ |
| Aufwand | ca. 2 Arbeitssitzungen (Variante ohne Port: 1–2) | ca. 1–2 Arbeitssitzungen |
| Risiko | Mittel: neuer Port oder neuer Schreibzugriff auf Termix | Niedrig: nur lesende Prüfung vom PC aus |
| Vom User/Admin nötig | Admin: Compose anpassen und Container neu starten (Variante mit Port zusätzlich Firewall) | Nichts, nur ein Test mit echten Geräten |
| Empfehlung | Danach | **Zuerst** |

## A: Statusseite für den Sync-Container

**Was bringt das?** Heute merkt niemand, wenn der Server-Sync stillsteht oder ein Profil jede Nacht fehlschlägt. Man müsste die Container-Logs auf dem Server lesen. Mit der Statusseite zeigt der Explorer „Letzter Server-Sync: vor 12 Minuten, 1 Profil mit Fehler“. Das hilft vor allem Admins, die sich auf den Sync verlassen.

**Zwei Wege:**

1. **Kleiner Web-Dienst im Container.** Der Container beantwortet eine Anfrage mit dem letzten Lauf und den Fehlern. Der Explorer fragt diese Adresse ab.
   - Neu: ein Port auf dem Server, in der Compose-Datei freigegeben, möglicherweise Firewall-Regel. Zusätzlich muss die Adresse im Explorer eingetragen werden.
   - Risiko: Der Dienst würde Profilnamen und Fehlertexte im Netz zeigen. Er braucht mindestens einen Zugriffsschlüssel und darf keine Passwörter enthalten (die Fehlertexte werden bereits davon bereinigt). Ein offener Port mehr ist immer eine Angriffsfläche.
2. **Status in Termix selbst ablegen (ohne Port).** Der Sync schreibt nach jedem Lauf eine Zeile in ein Feld in Termix (z. B. die Notiz eines Platzhalter-Hosts oder ein Tag mit Zeitstempel). Der Explorer liest das ohnehin mit.
   - Kein neuer Port, keine Firewall-Änderung, für Admins nichts Neues.
   - Nachteil: Es erscheint ein „künstlicher“ Eintrag in der Hostliste, den man ausblenden muss. Bei jedem Lauf wird in Termix geschrieben, und der Sync-Benutzer braucht dafür Rechte.

**Was die Termix-Schnittstelle hergibt:** Der Explorer kann Hosts samt Notiz und Tags lesen und ändern (sie kommen bei jeder Hostliste mit). Das Schreiben ist im Mock und in den Tests schon abgedeckt. Es gibt dagegen keine eigene Stelle für „Meldungen“ oder freie Schlüssel-Wert-Paare. Ein Platzhalter-Host wäre also eine Behelfslösung.

**Empfehlung innerhalb A:** Weg 2 (ohne Port). Er ist sicherer und für Admins einfacher.

### Technische Details (A)

- `cmd/termix-sync/main.go` kennt bisher nur Log-Ausgabe. `serversync.RunOnce` gibt nur die Anzahl der Fehler zurück. Für beide Wege müsste das Ergebnis je Profil (Zeitpunkt, Zahlen, Fehlertext) strukturiert zurückgegeben werden.
- Weg 1: `net/http`-Server in `cmd/termix-sync` (z. B. `SYNC_STATUS_PORT`, `SYNC_STATUS_TOKEN`), im Explorer ein Client samt Einstellung für die Adresse, Eintrag in `docker-compose.example.yml` und in `docs/wiki/Zentraler-Sync.md`.
- Weg 2: `termix.Client.UpdateHost` (PUT auf `/host/db/host/:id`) für Notiz bzw. Tags eines Platzhalter-Hosts; Anlegen über `BulkImport`. Der Explorer müsste den Platzhalter in `internal/hostsource` herausfiltern und in der Sync-Seite anzeigen. Der Sync läuft mit dem Sync-Benutzer, der den Platzhalter besitzen muss.
- Tests: Weg 1 mit `httptest`; Weg 2 gegen `internal/termixmock`.

## B: Geräte nur mit Web-Oberfläche

**Was bringt das?** Es gibt Geräte, die man nur im Browser bedient (Drucker, Switches, NAS, Kameras). Im Explorer werden sie schon als Host mit Web-Eintrag geführt, aber die Erreichbarkeits-Anzeige ist für sie falsch oder leer. Dadurch fehlen sie bei „Nur erreichbare“ oder werden fälschlich als offline gezeigt. Nach der Änderung zeigt der Explorer auch für sie ehrlich grün oder rot.

**Was heute passiert:**
- **Tier** funktioniert schon über Tags, also für alle Hosts gleich. Für die Tier-Zuordnung ist nichts zu tun.
- **Erreichbarkeit** prüft nur den „normalen“ Port des Hosts (bei SSH meist 22). Hat ein Gerät keinen SSH-/RDP-Zugang, ist der Port leer oder falsch, und der Status bleibt „nicht geprüft“ oder wird „offline“.
- **Web-Adressen** sind pro Host als „Web-Endpunkte“ (Schema, Port, Pfad) gespeichert. Der Explorer prüft sie bisher nur für die Einbettung als Tab (`internal/web`), nicht für den Status.

**Was sich ändern müsste:** Für Hosts ohne eigenen Verbindungsport wird stattdessen der erste Web-Endpunkt geprüft. Am einfachsten reicht eine TCP-Prüfung auf dessen Port. Genauer wäre eine echte Web-Anfrage, die auch Geräte mit kaputter Oberfläche erkennt. Dazu kommt ein kleiner Hinweis in der Oberfläche („Prüfung über Web-Port 443“).

**Risiken:** Gering. Die Prüfung läuft vom PC aus und liest nur. Netzfreigaben ändern sich nicht. Zu bedenken: Geräte mit Web-Anfragen alle 30 Sekunden zu belasten (Cache von 60 Sekunden ist schon da) und Geräte mit selbst signiertem Zertifikat (für die Statusprüfung egal, solange nur die Erreichbarkeit zählt).

**Was User/Admins tun müssten:** Nichts am Server. Hilfreich wäre ein Test mit 2–3 echten Geräten dieser Art.

### Technische Details (B)

- `status.go` (`HostStatus`) baut `reach.Target{Address: h.IP, Port: h.Port}`; für Hosts ohne SSH/RDP/VNC/Telnet (`ConnectionType`, `Enable*`) ist `h.Port` unpassend. Änderung: Port aus `h.WebEndpoints[0].Port` (Standard 80/443 je nach `Scheme`) nehmen, wenn kein Verbindungs-Port gesetzt ist. `termix.WebEndpoint.URL` liefert die Adresse bereits.
- `internal/reach`: bei reiner TCP-Prüfung keine Änderung nötig. Für eine HTTP-Prüfung ein zweites Ziel-Feld oder eine `Probe`-Funktion (ähnlich `web.Probe`, 5 s Zeitlimit, keine Proxys).
- Termix' eigene Statusprüfung (`/host/status`) deckt solche Hosts oft nicht ab; dann greift ohnehin die lokale Prüfung.
- Frontend `HostsPage.tsx`: der Filter „Nur erreichbare“ nutzt `status.get(h.id)`; nur der Hinweistext zur Prüfart ist neu. Der Filter `kind` (ssh/rdp/web) ab Zeile ~369 ist schon vorbereitet.
- Tests: `internal/reach` mit gefälschtem `Dial` (vorhanden), plus ein Test für die Port-Auswahl.

## Empfehlung

**Zuerst B (Web-Geräte), danach A (Statusseite, Weg ohne Port).**

- B ist klein, sicher und braucht nichts von den Admins. Der Nutzen ist sofort im Alltag sichtbar, weil die Liste ehrlicher wird.
- A ist nützlich, berührt aber den Server (Compose, Rechte, womöglich Port). Das sollte erst kommen, wenn der Sync im Alltag wirklich im Einsatz ist. Bis dahin helfen die Container-Logs, in denen Fehler bereits ohne Passwörter stehen.
- Wenn der Sync-Container bereits produktiv läuft und Ausfälle schon aufgefallen sind, dreht sich die Reihenfolge um.
