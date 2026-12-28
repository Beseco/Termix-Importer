# Lokale Konsole, auch als Administrator

Das **„+“** neben den Tabs öffnet eine Konsole auf dem eigenen PC: PowerShell, PowerShell 7 (falls installiert) oder die Eingabeaufforderung. Über die Schnellsuche geht es auch.

## Als Administrator
Im selben Menü steht darunter **„Als Administrator: …“**. Windows fragt wie gewohnt nach. Der Tab heißt danach „Administrator: …“ und trägt ein orangefarbenes Schild.

- Nur diese Konsole bekommt Administratorrechte, Raxoon selbst nicht.
- Sie startet wie bei Windows üblich im Ordner `C:\Windows\System32`.
- Wer kein Administrator ist, kann in der Nachfrage ein anderes Konto angeben. Die Konsole läuft dann unter diesem Konto.
- Beim Schließen des Tabs oder von Raxoon endet auch die Konsole. Bei gesperrtem Raxoon kommt keine Eingabe an.
- PowerShell 7 erscheint hier nur, wenn es im Ordner „Programme“ installiert ist. Die Fassung aus dem Microsoft Store startet nur ohne Administratorrechte.

## Gut zu wissen
Solange ein Administrator-Tab offen ist, könnte ein Schadprogramm, das bereits unter dem eigenen Konto läuft, Tastendrücke an das Raxoon-Fenster schicken und so Befehle mit Administratorrechten auslösen. Ein solches Programm könnte außerdem in das laufende Raxoon eingreifen und die offene Konsole mitbenutzen. Oder es tauscht die Programmdatei von Raxoon aus, wenn sie in einem Ordner liegt, den das eigene Konto ändern darf; die nächste Nachfrage von Windows gälte dann dem falschen Programm. In einem Ordner, den nur Administratoren ändern dürfen (z. B. „Programme“), ist die Datei davor geschützt. Dann kann sich Raxoon aber nicht mehr selbst aktualisieren: Neue Fassungen muss ein Administrator dort ablegen.

Vor einem eigenen Administrator-Fenster schützt Windows besser. Deshalb: Administrator-Tabs nach der Arbeit schließen. Für besonders heikle Arbeiten ist ein eigenes Administrator-Fenster von Windows die bessere Wahl.

## Meldungen
| Meldung | Bedeutung |
|---|---|
| „Die Nachfrage von Windows wurde abgelehnt“ | Nachfrage mit „Nein“ beantwortet oder nicht rechtzeitig bestätigt |
| „keine Antwort nach 20 Sekunden“ | Die Konsole kam nicht hoch, oft wegen eines Virenscanners. „Erneut versuchen“ |
| „Die Sicherheitsprüfung ist fehlgeschlagen“ | Meist nach einem Update: Raxoon neu starten |
| „keine Administratorrechte vergeben“ | Die Benutzerkontensteuerung ist auf diesem PC ausgeschaltet oder das Konto hat keine Administratorrechte |
