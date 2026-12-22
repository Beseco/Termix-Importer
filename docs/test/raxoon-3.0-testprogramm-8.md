# Raxoon 3.0 – Testprogramm 8: Waschbär-Symbol, Einstellungen in Registern, Hello-Korrektur

Testprogramm 8 enthält alles aus Testprogramm 7 und dazu die Änderungen, die danach kamen:

- **Neues Symbol:** Waschbär mit Server-Visier statt des „R“ (Prüfschritt 13 unten, in der Hauptliste Schritt B1).
- **Einstellungen in fünf Registern:** Speicherort, Verbinden, Neue Hosts, Sicherheit, Programm (Prüfschritt 14).
- **Windows-Hello-Abfrage kommt nach vorn** (Prüfschritt 12) – **mit Einschränkung:** Das kleine Hilfsprogramm dafür konnte noch nicht auf Windows neu übersetzt werden (Todo #2274). Test 8 enthält darum nur die halbe Korrektur: Raxoon erlaubt dem Hello-Fenster, nach vorn zu gehen. Die feste Bindung des Fensters an Raxoon fehlt noch und kommt erst mit der echten Veröffentlichung (dort übersetzt die GitHub-Action das Hilfsprogramm). Erscheint das Hello-Fenster in Test 8 trotzdem manchmal hinter Raxoon, ist das **bekannt und kein neuer Fehler**.
- Außerdem: die Zentrale meldet beim Einrichtungsbefehl, wenn eine vorhandene Gruppe zum Verwalter hochgestuft wird, und weist beim Passwort-Zurücksetzen darauf hin, dass laufende Anmeldungen weiterlaufen.

**Wer Testprogramm 7 schon begonnen hat:** Nur Teil A (neues Paket starten – die Daten der Zentrale bleiben), das Logo (Schritt 13), die Register (Schritt 14) und – falls du die Abfrage prüfen willst – Schritt 12 wiederholen. Der Rest gilt unverändert.

Die folgenden Seiten sind die Anleitung von Testprogramm 7 mit allen Schritten, danach die älteren Anleitungen.

---

