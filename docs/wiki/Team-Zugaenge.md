# Team-Zugänge: gemeinsame Passwörter und Schlüssel

Manche Geräte, etwa Switche, haben nur ein gemeinsames Konto. Ein **Team-Zugang** bewahrt dessen Passwort oder SSH-Schlüssel verschlüsselt in der Zentrale auf. Berechtigte Kollegen klicken auf „Verbinden“ und müssen das Passwort weder kennen noch eintippen.

Team-Zugänge gibt es nur mit der **Zentrale ab Version 3.3**, nicht mit Termix und nicht am Einzelplatz. Der Betreiber schaltet sie einmalig ein (Seite „Zentrale einrichten“, Abschnitt „Team-Zugänge einschalten“).

## Anlegen (Admins der Zentrale)

1. **Zentrale verwalten → Team-Zugänge → Team-Zugang anlegen**.
2. Name, Art (Passwort oder SSH-Schlüssel) und Benutzername am Gerät eintragen. Ohne Benutzername gilt der am Server eingetragene.
3. **Tier (Schutzstufe)** wählen: der Tier der Geräte, für die der Zugang gilt. Benutzen kann ihn nur ein Konto, das diesen Tier verbinden darf, zum Beispiel `T0-nachname` bei Tier 0. Das gilt auch dann, wenn der Zugang an einem Server mit anderem Tier hängt.
4. **Gruppen** wählen, die den Zugang benutzen dürfen. Ohne Gruppe kann sich niemand damit verbinden, auch kein Admin.

Der gespeicherte Inhalt wird **nie wieder angezeigt**, auch Admins nicht. Zum Ändern den Zugang bearbeiten und einen neuen Wert eintragen; ein leeres Feld lässt den alten stehen.

Beim **Löschen** nennt Raxoon die betroffenen Server. Am Gerät selbst ändert sich dadurch nichts: Das alte Passwort dort bei Bedarf selbst ändern.

## Einem Server zuordnen

Server **bearbeiten → Anmeldung → Team-Zugang**. Zur Auswahl stehen nur Zugänge, die du selbst benutzen darfst. Es müssen also Gruppe und Tier zu deinem angemeldeten Konto passen. Nötig ist außerdem das Recht „Verwalten“ am Server. Ein SSH-Schlüssel steht nur bei SSH-Servern zur Wahl.

Ändert jemand, der den Zugang nicht benutzen darf, die Adresse oder den Weg zum Server, löst die Zentrale die Zuordnung. Raxoon weist darauf hin. So kann niemand das Passwort an ein fremdes Gerät umleiten.

## Welche Anmeldung gilt?

1. **Team-Zugang**, wenn einer am Server steht
2. **Anmeldeprofil** des Servers
3. Benutzer am Server bzw. eigenes Konto

Die Serveransicht zeigt, welcher Team-Zugang gilt und ob du ihn benutzen darfst. Klappt er nicht, wechselt Raxoon **nie still** zu einer anderen Anmeldung. Es nennt den Grund und bietet **Mit eigener Anmeldung** an. Diese Wahl gilt nur für diesen Tab.

Team-Zugänge gelten für Terminal, Dateiübertragung, Live-Zustand, Remote Desktop, VNC und Sprung-Hosts. Ein Sprung-Host braucht seinen eigenen Team-Zugang; der des Zielservers gilt dort nicht.

SSH-Sitzungen mit Team-Zugang öffnen immer als Tab in Raxoon, auch wenn „Sitzungen in eigenen Fenstern öffnen“ eingeschaltet ist.

## Meldungen

| Meldung | Was tun? |
|---|---|
| „Du bist in keiner Gruppe, die diesen Team-Zugang benutzen darf“ | Ein Admin der Zentrale nimmt dich in eine berechtigte Gruppe auf |
| „Dieser Team-Zugang gehört zu Tier …“ | Mit dem passenden Konto anmelden, z. B. `T0-nachname`. Stimmt der Tier nicht, ändert ihn ein Admin unter „Team-Zugänge“ |
| „Er wurde gelöscht oder ist diesem Server nicht mehr zugeordnet“ | Serverliste neu laden, Zugang neu zuordnen |
| Es fehlt der Hauptschlüssel, oder er passt nicht | Betreiber der Zentrale informieren |
| „Die Zentrale ist nicht erreichbar“ | Ohne Zentrale gibt es keinen Team-Zugang. Netz oder VPN prüfen, notfalls eigene Anmeldung |
| „… hat das Passwort des Team-Zugangs abgelehnt“ | Passwort wurde am Gerät geändert: Ein Admin ersetzt es unter „Team-Zugänge“ |
| Remote Desktop: „Verbindung nicht möglich“ | Gerät aus oder Zugang falsch. Windows unterscheidet das hier nicht |

## Sicherheit

- Raxoon holt den Zugang erst beim Verbinden und hält ihn nur im Arbeitsspeicher. Er steht in keiner Datei, nicht in der Windows-Anmeldeinformationsverwaltung, nicht im Protokoll und nicht im Fehlerbericht.
- Der Tier hängt am Zugang, nicht nur am Server. Ein normales Konto kommt deshalb auch durch Umhängen des Zugangs oder Ändern des Tier-Tags nicht an ein Tier-0-Passwort.
- Jeder Abruf steht mit Konto und Server im Protokoll der Zentrale („zugang-abruf“).
- **Grenze des Schutzes:** Zum Verbinden muss das Passwort auf den PC des Kollegen. Wer technisch versiert ist und es darauf anlegt, kann es dort auslesen. Verlässt jemand das Team, das Passwort am Gerät ändern.
- Für **VNC** ein eigenes Passwort verwenden: Es ist unterwegs nur schwach geschützt.
- Für das Team einen eigenen SSH-Schlüssel erzeugen, nie einen persönlichen hinterlegen.
