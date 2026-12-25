# Serveransicht und Live-Zustand

Ein **Klick** auf einen Server (in der Liste oder links im Baum) zeigt rechts seine Ansicht. Ein **Doppelklick** verbindet wie bisher. Mehrere Server wählt man über die Kästchen oder mit gedrückter Strg-Taste.

## Übersicht
Typ, Adresse, Ordner, Benutzer, Anmeldeprofil, Tier, Tags und Notizen, dazu die Knöpfe „Sitzung öffnen“, „Bearbeiten“, „Freigaben“ und „Neuer Eintrag hier“ (legt im selben Ordner an).

Mit der Zentrale steht darunter, wer den Eintrag wann angelegt und zuletzt geändert hat. Das sieht jeder, der den Server sehen darf. Das Protokoll selbst bleibt den Admins vorbehalten. Dafür muss auch die Zentrale auf Version 3.3 sein.

## Live-Zustand (nur Linux)
„Live-Zustand abfragen“ zeigt CPU, Arbeitsspeicher, Laufwerke, Netzwerk, Laufzeit, System und Temperaturen. Die Werte erneuern sich etwa alle fünf Sekunden, solange die Ansicht zu sehen und Raxoon nicht gesperrt ist. Was ein Server nicht meldet, fehlt einfach.

- Die Anmeldung ist dieselbe wie beim Verbinden: Anmeldeprofil, gemerktes Passwort, SSH-Schlüssel, Sprung-Host. Fehlt das Passwort, fragt Raxoon.
- Wer einen Server nicht verbinden darf (Freigabe, Tier), bekommt auch keinen Live-Zustand.
- Auf dem Server wird nichts installiert. Raxoon führt eine fest eingebaute Abfrage aus, die nur liest, ohne sudo.
- Die Werte bleiben im Fenster: Sie werden nicht gespeichert und nicht an die Zentrale geschickt. Die kleine CPU-Kurve beginnt bei jedem Öffnen neu.

## Meldungen
| Meldung | Bedeutung |
|---|---|
| „hat die Abfrage nicht verstanden“ | Kein Linux (z. B. Windows, Switch), oder das Konto darf keine Befehle ausführen |
| „antwortet nicht“, „nicht erreichbar“ | Server aus oder aus diesem Netz nicht erreichbar |
| „SSH-Agent … nicht geantwortet“ | Bitwarden entsperren und erneut versuchen, oder „Mit Passwort anmelden“ |
