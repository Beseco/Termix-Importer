# Raxoon 3.0 – Testprogramm 9 (Entwurf): Verbindungsanzeige

Enthält alles aus Testprogramm 8 und dazu:

### Prüfschritt 16: Anzeige, womit Raxoon verbunden ist (Todo #2292)
Unten in der Seitenleiste der Hostübersicht steht eine kleine Anzeige mit farbigem Punkt.
1. **Zentrale, angemeldet:** grüner Punkt, „Zentrale · Adresse“ und „angemeldet als <Konto>“ (bei Verwaltern zusätzlich „Rolle Verwalter“).
2. **Klick auf die Anzeige** öffnet ein Menü: Abmelden, Als anderer Benutzer anmelden, Neu verbinden, Speicherort ändern.
3. **Abmelden** → Anmeldemaske erscheint, Anzeige wird rot „Zentrale · nicht angemeldet“. Mit einem anderen Konto (z. B. T0-Nachname statt Nachname) anmelden → Anzeige zeigt das neue Konto, **ohne Neustart**.
4. **Zentrale ausschalten** (Docker stoppen) → spätestens nach etwa einer Minute wird der Punkt gelb: „Offline-Kopie vom <Datum, Uhrzeit> · Server nicht erreichbar“. Zentrale wieder starten → „Neu verbinden“ (oder kurz warten) → wieder grün.
5. **Speicherort ändern** springt in Einstellungen → Speicherort.
6. Einzelplatz: „Einzelplatz · nur dieser PC“; Exportdatei: „Exportdatei · nur lesen · Stand …“; Hostdatei: „Hostdatei“.
