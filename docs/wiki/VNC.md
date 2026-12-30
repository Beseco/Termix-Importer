# VNC-Server öffnen

„Verbinden“ öffnet einen Server vom Typ **VNC** als eigenen Tab in Raxoon. Ein Zusatzprogramm oder Termix ist nicht nötig.

## Server eintragen
„Neuer Host“, Verbindungstyp **VNC**, Adresse und Port (meist 5900). Sprung-Hosts gelten wie bei SSH.

## Anmeldung
Raxoon nimmt das Passwort aus dem Anmeldeprofil des Servers, aus Termix oder das gemerkte Passwort. Sonst fragt es im Tab.

- VNC kennt meist keinen Benutzernamen und wertet **nur die ersten 8 Zeichen** des Passworts aus.
- Bitte ein eigenes VNC-Passwort verwenden, nie das Kennwort eines Windows- oder Admin-Kontos.
- Verlangt der Server eine andere Anmeldeart (z. B. RealVNC-Konto, Windows-Anmeldung bei UltraVNC, Mac-Benutzerkonto), sagt Raxoon das. Dann am Server die Anmeldung mit VNC-Passwort einschalten.

## Zwischenablage
- **PC → Server:** Strg+V im Tab überträgt den Text und fügt ihn ein. Der Knopf „Zwischenablage senden“ überträgt nur; danach auf dem Server einfügen. Ungefragt schickt Raxoon nichts.
- **Server → PC:** Was du auf dem Server kopierst, steht auf dem PC bereit, solange der Tab vorne ist.

## Sicherheit
VNC überträgt Bild und Eingaben **ohne Verschlüsselung**. Der Tab weist darauf hin. Außerhalb des eigenen Netzes einen Sprung-Host eintragen: Bis dorthin ist die Verbindung dann verschlüsselt.

Ist Raxoon gesperrt, ist kein Bild zu sehen und keine Eingabe erreicht den Server. Die Sitzung läuft weiter.

## Meldungen
| Meldung | Bedeutung |
|---|---|
| „nimmt keine VNC-Verbindung an“ | Server läuft, aber dort lauscht kein VNC-Dienst, oder der Port ist falsch |
| „antwortet nicht“ | Server aus oder aus diesem Netz nicht erreichbar |
| „nach zu vielen falschen Passwörtern“ | Der Server sperrt vorübergehend. Kurz warten |
