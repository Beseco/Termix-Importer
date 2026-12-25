# Raxoon 3.3 – Testanleitung (Entwurf)

Wird mit dem Testprogramm 3.3 vervollständigt (Todo #2546). Der erste Punkt steht fest und bleibt ganz oben, weil ihn nur ein echter Windows-PC mit Bitwarden zeigen kann.

## 1. Anmeldung mit einem Schlüssel aus Bitwarden

Vorher: Bitwarden ist gestartet und entsperrt, der SSH-Agent darin eingeschaltet, die Rückfrage steht auf „Immer“. Offene Fragen in Bitwarden schließen.

**So geht's**

1. Bitwarden hinter Raxoon legen und einen Server mit der Anmeldeart „SSH-Schlüssel über den SSH-Agenten“ verbinden. Nichts abbrechen.
2. In Bitwarden auf „Autorisieren“ klicken.
3. Dasselbe mit minimiertem Bitwarden und mit Bitwarden im Infobereich neben der Uhr.
4. Noch einmal verbinden, diesmal in Raxoon „Abbrechen“. Die Frage in Bitwarden schließen und neu verbinden.
5. „Dateien“ und den Live-Zustand desselben Servers öffnen, wenn möglich auch einen Server über einen Sprung-Host.

**Das solltest du sehen**

- [ ] Die Frage erscheint sofort, während Raxoon wartet, nicht erst nach „Abbrechen“.
- [ ] Das Bitwarden-Fenster kommt von selbst nach vorn (auch aus Punkt 3). Falls nicht: Bitte notieren, ob die Frage nach dem Öffnen von Bitwarden schon da ist.
- [ ] Nach „Autorisieren“ steht die Verbindung.
- [ ] Nach dem Abbrechen klappt der nächste Versuch.
- [ ] Bei Dateien, Live-Zustand und Sprung-Host geht es genauso, mit einer Frage je Server.

Klappt etwas nicht: „Einstellungen → Programm → Fehlerbericht speichern“ und die Datei anhängen. Im Protokoll steht, wann die Anfrage an Bitwarden ging und wann eine Antwort kam, aber kein Schlüssel.
