# Raxoon 3.0 – Testprogramm 8: Waschbär-Symbol, Einstellungen in Registern, Hello-Korrektur

> **Hinweis:** Die Testdateien der Version 3.0 sind in Klaus nicht mehr verfügbar – aktuelle Version auf GitHub.

Testprogramm 8 enthält alles aus Testprogramm 7 und dazu die Änderungen, die danach kamen:

- **Neues Symbol:** Waschbär mit Server-Visier statt des „R“ (Prüfschritt 13 unten, in der Hauptliste Schritt B1).
- **Einstellungen in fünf Registern:** Speicherort, Verbinden, Neue Hosts, Sicherheit, Programm (Prüfschritt 14).
- **Windows-Hello-Abfrage kommt nach vorn** (Prüfschritt 12) – **mit Einschränkung:** Das kleine Hilfsprogramm dafür konnte noch nicht auf Windows neu übersetzt werden (Todo #2274). Test 8 enthält darum nur die halbe Korrektur: Raxoon erlaubt dem Hello-Fenster, nach vorn zu gehen. Die feste Bindung des Fensters an Raxoon fehlt noch und kommt erst mit der echten Veröffentlichung (dort übersetzt die GitHub-Action das Hilfsprogramm). Erscheint das Hello-Fenster in Test 8 trotzdem manchmal hinter Raxoon, ist das **bekannt und kein neuer Fehler**.
- **Klare Meldung, wenn Bitwarden nicht läuft oder gesperrt ist** (Prüfschritt 15 unten).
- Außerdem: die Zentrale meldet beim Einrichtungsbefehl, wenn eine vorhandene Gruppe zum Verwalter hochgestuft wird, und weist beim Passwort-Zurücksetzen darauf hin, dass laufende Anmeldungen weiterlaufen.

### Prüfschritt 15: Anmeldung mit SSH-Schlüssel aus Bitwarden

Voraussetzung: ein Host mit Anmeldeprofil „SSH-Schlüssel über den SSH-Agenten“ (Bitwarden-SSH-Agent an).

1. Bitwarden **beenden**. Den Host als Terminal öffnen → es erscheint „SSH-Schlüssel nicht verfügbar – Der SSH-Agent ist nicht erreichbar … Bitte Bitwarden starten und entsperren“ mit den Knöpfen **Nochmal versuchen** und **Abbrechen**.
2. Bitwarden starten, aber **gesperrt** lassen → „Nochmal versuchen“: Meldung „Der SSH-Agent hat keine Schlüssel freigegeben. Ist Bitwarden gesperrt?“.
3. Bitwarden entsperren → „Nochmal versuchen“: Das Terminal verbindet, **ohne Raxoon neu zu starten**.
4. Dasselbe mit „Dateien“ (Dateiübertragung) und mit einem Host, der über einen Sprung-Host geht (Meldung beginnt dann mit „Sprunghost …“).
5. Bei „Verbinden“ im externen Terminal-Fenster (Einstellung) erscheint bei geschlossenem Bitwarden dieselbe Meldung als Hinweis, statt dass ein leeres Fenster aufgeht.
6. Ist der Schlüssel in Bitwarden der falsche: eigene Meldung „SSH-Schlüssel abgelehnt – Ist der richtige Schlüssel in Bitwarden hinterlegt?“.

### Programmsymbol (Todo #2291)
Das neue Paket bettet das Symbol jetzt in die EXE ein (vorher zeigte Windows nur das Standard-Symbol).
1. Im Explorer: `Raxoon.exe` zeigt den **Waschbären** (Ansicht „Große Symbole“).
2. Raxoon starten: Der Waschbär steht in der **Taskleiste**, in der **Fensterleiste** und bei **Alt+Tab**.
3. Fenster 150 % Skalierung / zweiter Bildschirm: Darstellung und Schärfe wie bisher (das Manifest ist dasselbe wie im Release).

**Wer Testprogramm 7 schon begonnen hat:** Nur Teil A (neues Paket starten – die Daten der Zentrale bleiben), das Logo (Schritt 13), die Register (Schritt 14) und – falls du die Abfrage prüfen willst – Schritt 12 wiederholen. Der Rest gilt unverändert.

Die folgenden Seiten sind die Anleitung von Testprogramm 7 mit allen Schritten, danach die älteren Anleitungen.

---

