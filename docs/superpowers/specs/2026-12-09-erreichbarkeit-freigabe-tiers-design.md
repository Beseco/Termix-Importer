# Erreichbarkeit, Freigabe an Rollen, Tiers — Kurzentwurf

Termix Explorer v2, Version 2.11.0, Branch `feat/offline`.

## Warum

- Auf einem Tier-Jump-Host will Florian sehen, welche Server er **von diesem Rechner aus** überhaupt erreicht.
- Kollegen sollen dieselbe Hostliste sehen; heute sieht jeder nur seine eigenen und ihm freigegebene Termix-Hosts.
- Tiers (Tier 0 AD, 1, 2, 3 …) sollen ausprobiert werden, um zu vergleichen, was praktikabler ist als der reine
  Erreichbarkeitsfilter.

## Ansätze (besprochen)

1. Tier per Tag, Tier im Explorer wählen — keine Prüfung fremder Netze, braucht Tags.
2. Ohne Tier-Einstellung: „Nur erreichbare anzeigen“ — kein Pflegeaufwand, prüft aber alles.
3. Tier über Termix-Ordner — wie 1, verbraucht aber die Ordnerstruktur. Verworfen.

Entscheidung: **2 zuerst, 1 zusätzlich** zum Vergleich. Freigabe an Rollen dazu.

## A) Nur erreichbare anzeigen (abgestimmt)

- Schalter in der Hostübersicht neben der Suche; Einstellung pro Rechner gespeichert (`OnlyReachable`).
- Eingeschaltet: Status jedes Hosts per TCP-Check **von diesem PC** auf den Verbindungsport; der Termix-Status wird
  ignoriert (er zeigt die Sicht des Termix-Servers).
- Nicht erreichbare Hosts werden ausgeblendet; noch nicht geprüfte bleiben sichtbar.
- Fußzeile: „N von M erreichbar von diesem PC“. Funktioniert auch im Offline-/Dateimodus.

## B) Auswahl an Rolle freigeben (abgestimmt)

- Knopf in Werkzeugleiste und Kontextmenü für die markierten Hosts → Dialog mit Termix-Rollen (Mehrfachauswahl) →
  „Freigeben“. Nutzt dieselbe Termix-Freigabe wie der Import (`POST /rbac/host/{id}/share`, targetType role).
- Ergebnis: „X freigegeben, Y fehlgeschlagen“ mit Grund des ersten Fehlers (z. B. Host gehört einem anderen).
- Offline gesperrt. Nicht enthalten: Freigaben entfernen (Termix-Weboberfläche).

## C) Tiers (meine Entscheidungen, zum Ausprobieren)

- Ein Host gehört zu einem Tier über einen **Tag**, der mit „tier“ beginnt (Groß/Klein egal), z. B. `tier0`,
  `Tier 1`, `tier-2`. Ein Host darf mehrere Tier-Tags haben.
- Einstellung pro Rechner `Tier`: leer = alle Hosts. In der Hostübersicht ein Auswahlfeld „Tier: Alle / tier0 / …“
  mit allen Tier-Tags, die in der Hostliste vorkommen.
- Ist ein Tier gewählt: Liste zeigt nur Hosts mit diesem Tag; die Statusprüfung (Termix und lokal) läuft **nur**
  für diese Hosts. Kombinierbar mit A.
- Zuweisen: Aktion „Tier zuweisen…“ für die Auswahl setzt einen Tier-Tag und entfernt andere Tier-Tags; „Kein Tier“
  entfernt alle. Offline gesperrt. Sync-Profile können Tags wie bisher mitsetzen.
- Die Offline-Hostliste enthält die Tags; im Dateimodus wirkt der Tier-Filter genauso.

## Nicht-Ziele

- Keine harte Sperre: der Tier-Filter ist Übersicht, kein Sicherheitsmechanismus.
- Keine Geräte nur mit Web-Oberfläche (eigenes Thema).

## Dem Umsetzer überlassen

- Genaue Platzierung der Bedienelemente in der Werkzeugleiste, Icons, Texte im Stil der bestehenden Oberfläche.
