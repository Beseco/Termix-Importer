# App-Sperre-Richtlinie

Verwalter können festlegen, dass die **App-Sperre** in Raxoon für alle Kollegen an sein muss. Die Vorgabe kommt von der Zentrale und lässt sich am PC nicht abschalten.

## Vorgabe einstellen

1. In Raxoon **„Zentrale verwalten → Vorgaben“** öffnen (das Register sehen nur Verwalter).
2. **„App-Sperre ist Pflicht“** einschalten.
3. Die **Leerlaufzeit** eintragen: Nach so vielen Minuten ohne Eingabe sperrt Raxoon von selbst. Höchstwert ist ein Tag (1440 Minuten), „keine Grenze“ ist möglich.
4. Speichern. Die Änderung steht im Protokoll als „richtlinie-speichern“.

## Was der Kollege sieht

- Raxoon schaltet die App-Sperre ein. Der Schalter unter **Einstellungen → Sicherheit** ist an und ausgegraut, mit dem Hinweis „Von der Zentrale vorgeschrieben“.
- Die Zeit lässt sich nur auf Werte bis zur Vorgabe wählen. Kürzere Zeiten sind erlaubt.
- Beim Sperren mit Windows-Taste + L, beim Start und nach der Leerlaufzeit verlangt Raxoon die Entsperrung mit Windows Hello oder dem Windows-Passwort.

## Ohne Verbindung und bei Änderungen

- Die Vorgabe wird auf dem PC gemerkt. Ist die Zentrale nicht erreichbar, gilt sie weiter.
- Wer die Einstellungsdatei von Hand ändert (z. B. `appLock` auf `false`), erreicht damit nichts: Die Sperre bleibt an.

## Vorgabe aufheben

Ein Verwalter schaltet „App-Sperre ist Pflicht“ aus. Danach lädt der Kollege die Serverliste neu (oder startet Raxoon neu), und der Schalter ist wieder frei wählbar.

## Hinweise

- Die **lokale Konsole** und SSH-Tabs werden von der Sperre genauso verdeckt wie andere Tabs. In der Sperre lässt sich keine neue Konsole öffnen.
- Ein Kollege ohne Verwalterrecht sieht das Register „Vorgaben“ nicht.

## Technische Details

- Die Vorgabe steht in der Zentrale als Richtlinie (`PUT /api/v1/admin/policy`) und wird mit `/api/v1/me` an jeden angemeldeten Benutzer ausgeliefert.
- Raxoon merkt sich die letzte Vorgabe lokal, damit sie auch ohne Zentrale und nach Änderung der `settings.json` gilt.
