# Termix übernehmen

Wer schon Server in Termix hat, holt sie mit wenigen Klicks in die Zentrale. Die Übernahme läuft in Raxoon, ohne Befehl am Server. Sie ist für Verwalter gedacht.

## Was wird übernommen?

- **Server** mit Name, Adresse, Protokoll und Port
- **Ordner** (Unterordner mit „ / “ als Trenner, z. B. „Server / Linux“)
- **Merkmale**: Tier und Anmeldeprofil

**Nicht** übernommen werden Passwörter, Schlüssel und sonstige Geheimnisse. Die Zentrale verwirft sie selbst, auch wenn sie in den Daten stecken. Nach der Übernahme meldet sich jeder Kollege mit seinem eigenen Anmeldeprofil.

## Schritt für Schritt

1. In Raxoon **„Zentrale verwalten“** öffnen und das Register **„Aus Termix übernehmen“** wählen. Das Register sehen nur Verwalter.
2. **Termix-Zugang wählen.** Ist Termix in den Einstellungen schon hinterlegt, steht „Gespeicherte Termix-Verbindung nutzen“ zur Wahl. Sonst Adresse und API-Key eingeben. Der API-Key wird nicht gespeichert. Den Key findet man in Termix unter Profil → API-Keys.
3. **Vorschau laden.** Die Zahlen zeigen, was neu ist, was schon in der Zentrale steht und was gemeldet wird. Die Liste ist je Ordner aufklappbar. Ordner in alter Schreibweise mit „\“ werden nur gemeldet, nicht umbenannt. In der Zentrale ist in dieser Phase noch nichts angelegt.
4. **Freigaben je Ordner.** Beim obersten Ordner eine Gruppe und „Verbinden“ oder „Verwalten“ wählen und „Hinzufügen“. Gilt für alle Unterordner. Man kann auch ohne Freigabe weitermachen und sie später in „Freigaben“ setzen.
5. **Übernehmen.** Nach einer Rückfrage legt die Zentrale Server und Freigaben an. Das Ergebnis steht im Protokoll.

## Zweiter Lauf

Die Übernahme lässt sich wiederholen. Ein zweiter Lauf legt nichts doppelt an: Die Vorschau zeigt „0 neu“ und alle Server als „schon vorhanden“. Neue Server in Termix kommen beim nächsten Lauf dazu.

## Wenn etwas nicht klappt

- **„Termix hat den API-Key abgelehnt“**: Key falsch oder abgelaufen. Neuen Key in Termix anlegen.
- **„nicht erreichbar“**: Adresse prüfen, Termix läuft nicht oder ist vom Rechner aus nicht erreichbar.
- **Register fehlt**: Anmeldung ist kein Verwalter. Als Verwalter anmelden.
- Jede Meldung hat „Nochmal versuchen“.

## Was sich in Termix ändert

Nichts. Die Übernahme liest nur aus Termix. Termix bleibt als Speicherort erhalten, nur die Zentrale wird zum gemeinsamen Ort für die Freigaben.

## Technische Details

- Raxoon liest Termix selbst (ohne Geheimnisse) und schickt Server und Ordner an die Zentrale: `POST /api/v1/admin/import/plan` für die Vorschau, `…/apply` für das Übernehmen.
- Ordner mit „\“ bleiben unverändert. Das Umbenennen geschieht nur mit Rückfrage in Raxoon.
- Befehl am Server als Alternative: `raxoon-zentrale uebernahme` (Vorschau); mit `--schreiben` wird übernommen.
