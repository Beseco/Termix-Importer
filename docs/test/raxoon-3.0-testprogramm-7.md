# Raxoon 3.0 – Testprogramm 7: Zentrale direkt in Raxoon verwalten

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Benutzer, Gruppen, AD-Gruppen und Freigaben pflegst du jetzt in Raxoon selbst, ohne Befehle am Server. Am Server brauchst du nur noch einen einzigen Befehl: den ersten Verwalter anlegen.

**Zentrale aktualisieren:** Das neue Paket entpacken (wie bisher), im Ordner `raxoon-zentrale` mit `docker compose up --build -d` neu starten. Die Daten im Volume bleiben erhalten.

1. **Ersten Verwalter anlegen** (auf dem Docker-Rechner, im Ordner `raxoon-zentrale`):
   `docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <dein Konto>`
   Das Konto ohne Domäne angeben, z. B. `mustermann`. Die Ausgabe nennt ein **Startpasswort** – notieren. Die Gruppe „Zentrale-Betreiber“ wird dabei angelegt, falls es sie noch nicht gibt. (Mit den Beispieldaten aus `testdaten-zentrale.sh` gibt es schon den Verwalter `Verwalter` / `Test-Verwalter-1`.)
2. **In Raxoon anmelden:** `Raxoon-3.0-<Stand>.exe` starten, Speicherort Zentrale (wie in Testprogramm 6), mit diesem Konto und dem Startpasswort anmelden. Links erscheint der neue Punkt **„Zentrale verwalten“**. Als normaler Kollege (z. B. `Kollege`) ist er nicht zu sehen.
3. **Eigenes Passwort setzen:** Zentrale verwalten → Benutzer → bei deinem Konto das Schlüssel-Symbol → eigenes Passwort eintragen. Danach fragt Raxoon die Anmeldung neu ab.
4. **Benutzer anlegen:** Benutzer → „Benutzer anlegen“, Konto `Testperson`, Startpasswort steht schon drin (notieren), Gruppe noch keine. Anlegen.
5. **Gruppe anlegen und AD-Gruppe verknüpfen:** Gruppen → „Gruppe anlegen“, Name `Testgruppe`, bei „Verknüpfte AD-Gruppe“ einen vollständigen Namen eintragen, z. B. `CN=Raxoon-Nutzer,OU=Gruppen,DC=firma,DC=local` (unter dem Feld steht, wie man ihn findet). Ein Kurzname wie `Raxoon-Nutzer` wird abgelehnt. Bei Mitglieder `Testperson` ankreuzen. Anlegen.
6. **Ordner freigeben, wo man arbeitet:** Zur Hostliste. Rechtsklick auf einen Ordner (z. B. „Firma / Server“) → **„Freigaben…“** → Gruppe `Testgruppe`, „Verbinden“, „Freigeben“. Dasselbe geht bei einem einzelnen Server (Rechtsklick → „Freigaben…“) und unter Zentrale verwalten → Freigaben.
7. **Ergebnis prüfen:** Raxoon schließen, neu starten, als `Testperson` anmelden. Die Server des Ordners sind sichtbar (Tier 3 und 2 verbindbar, Tier 1 und 0 ausgegraut).
8. **Freigabe entziehen:** Wieder als Verwalter: Freigaben → die Freigabe von `Testgruppe` löschen (mit Rückfrage). Als `Testperson` neu angemeldet ist der Ordner weg.
9. **Löschen mit Rückfrage:** Benutzer `Testperson` und Gruppe `Testgruppe` löschen. Beide Male kommt eine Rückfrage.
10. **Tier-Konten und Export:** Zentrale verwalten → „Tier-Konten & Export“. Die Tabelle zeigt, welches Konto welchen Tier sieht (`T0-Nachname` → Tier 0 usw.). Unten „Alle Server eines Tiers“, Tier 0, „Exportdatei speichern …“ – die Datei lässt sich wie in Teil D der Prüfliste am Tier-0-PC öffnen; der öffentliche Schlüssel steht direkt darunter.
11. **Protokoll:** Zentrale verwalten → Protokoll zeigt deine Änderungen mit deinem Konto als „Wer“, den Einrichtungsbefehl als „Befehl im Container“.
12. **Windows-Hello-Abfrage vorne (nur Windows-PC mit PIN, Fingerabdruck oder Gesicht):** App-Sperre einschalten (Einstellungen, Methode „Windows Hello“), Raxoon sperren lassen und entsperren. Das Fenster „Windows-Sicherheit“ muss **vor** Raxoon erscheinen, ohne dass du es suchen musst. Dasselbe beim Start von Raxoon und beim Freigeben gespeicherter Passwörter, wenn dort Hello abgefragt wird. Hinweis: Die volle Wirkung (Dialog fest an das Raxoon-Fenster gebunden) hat nur ein neu übersetztes Hilfsprogramm; mit dem alten erlaubt Raxoon ihm zumindest, nach vorn zu gehen.
13. **Neues Symbol (Waschbär mit Server-Visier):** Er erscheint in der Datei im Explorer, auf einer Desktop-Verknüpfung, in der Taskleiste (laufend, klein – erkennbar als Waschbär mit dunklem Visier und türkisen Lämpchen), in der Fensterleiste und oben links in Raxoon sowie auf dem Sperrbildschirm. Falls noch das alte Bild kommt: Verknüpfung neu anlegen bzw. Windows-Symbol-Zwischenspeicher leeren (Neustart genügt meist). Hinweis Nutzungsrechte (#2216): Das Bild stammt aus einem Bildgenerator des Projektleiters – bitte die Nutzungsbedingungen des Dienstes für die Verwendung als Programmsymbol prüfen.
14. **Einstellungen in Registern:** Einstellungen öffnen. Oben stehen fünf Register: Speicherort, Verbinden, Neue Hosts, Sicherheit, Programm. Prüfe, dass in jedem die richtigen Abschnitte stehen (Speicherort mit Exportdatei bzw. Termix-Server nur je nach Wahl; Verbinden mit Anmeldeprofilen; Programm mit Updates und Darstellung). Ändere in zwei verschiedenen Registern je eine Kleinigkeit (z. B. Darstellung und eine Verbinden-Option), wechsle zur Hostliste und zurück: beides ist gespeichert. Beim nächsten Öffnen ist das zuletzt gewählte Register wieder offen. Ein roter Punkt am Register zeigt einen Fehler dort (z. B. fehlgeschlagener Verbindungstest).
15. Rückmeldung: Ist die Seite verständlich? Fehlt dir etwas beim Verwalten?

### Technische Details

- Neu in der Zentrale: `GET /api/v1/admin/targets` (alle Ordner und Server mit Name, Adresse, Ordner, Tier – damit Verwalter auch an Einträgen freigeben können, die sie selbst nicht sehen) und `GET /api/v1/admin/settings` (Anmeldeweg, Tier-Kontoschema, Standard-Tier, Domänen, AD-Basis-DN). Beide nur für Verwalter (403 sonst). Das Kontoschema bleibt in `RAXOON_CONFIG_FILE` einstellbar; die Oberfläche zeigt es nur an.
- Befehl `raxoon-zentrale benutzer-anlegen [--admin] [--ohne-passwort] <Konto>`: schreibt direkt in die Datenbank (`RAXOON_DB`, Standard `/data/raxoon.db`), legt bei `--admin` die Gruppe „Zentrale-Betreiber“ (Merkmal admin) an und nimmt das Konto auf. Im Passwortmodus setzt er jedes Mal ein neues Startpasswort (taugt auch zum Zurücksetzen); im AD-Modus kein Passwort. Eintrag im Protokoll als „Befehl im Container“.
- Raxoon reicht nur Verwaltungswege durch (`me`, `users`, `groups`, `grants`, `devices`, `audit`, `admin/…`, `export/key`, Export über eigenen Weg mit Speichern-Dialog), mit der normalen Sitzung des Benutzers, nicht mit dem Betreiber-Token. Die Zentrale prüft jede Anfrage; die Oberfläche blendet nur aus.
- Nach jeder Änderung lädt die Hostliste neu. Andere angemeldete Kollegen sehen Änderungen beim nächsten Laden.
- Der Reiter „Geräte“ erscheint nur, wenn die Geräteanmeldung an ist (`RAXOON_AUTH=geraet` oder Testmodus).
