# Zentrale einrichten

Die **Zentrale** ist der gemeinsame Server für Raxoon im Team. Dort steht, welche Server es gibt, welche Gruppen es gibt und wer welchen Ordner verbinden oder verwalten darf. Ein Kollege sieht ohne Freigabe nichts.

Diese Seite richtet sich an Admins. Den Alltag mit der Zentrale (Gruppen, Freigaben, Benutzer) beschreibt der Bereich **„Zentrale verwalten“** in Raxoon selbst.

## Was du brauchst

- Einen Rechner oder Server mit **Docker** und **Docker Compose**, der im Netz der Kollegen erreichbar ist.
- Das **Zentrale-Paket** `raxoon-zentrale-<Version>.tar.gz` (siehe unten „Paket herunterladen“).
- Ein **Betreiber-Token** mit mindestens 16 Zeichen. Es ist der Generalschlüssel für die Zentrale: sicher aufbewahren.
- Entscheidung: **Anmeldung mit eigenem Passwort** (Standard, ohne AD) oder **über das Active Directory**.

## Paket herunterladen

Auf GitHub unter [Releases](https://github.com/Beseco/Termix-Importer/releases) bei der gewünschten Version die Dateien `raxoon-zentrale-<Version>.tar.gz` und `raxoon-zentrale-<Version>.tar.gz.sha256` herunterladen und auf den Server legen. Dort prüfen und entpacken:

```bash
sha256sum -c raxoon-zentrale-<Version>.tar.gz.sha256
tar xzf raxoon-zentrale-<Version>.tar.gz
cd raxoon-zentrale
```

Das Paket enthält eine Kurzanleitung (`README.md`) und läuft auf Linux (x86-64).

## Schritt 1: Starten

```bash
cp .env.example .env    # Betreiber-Token eintragen
chmod 600 .env
docker compose up --build -d
```

Die `.env` muss `RAXOON_LISTEN` enthalten. Aus der Vorlage steht dort `127.0.0.1:18443`: Der Port ist nur auf diesem Rechner offen. Für Kollegen im Netz `RAXOON_LISTEN=18443` eintragen. Dann ist die Zentrale im Netz erreichbar.

## Aktualisieren

> **Zuerst prüfen: Steht `RAXOON_LISTEN` in der `.env`?** Ältere Installationen haben den Eintrag oft nicht. Für Kollegen im Netz `RAXOON_LISTEN=18443`, nur für diesen Rechner `RAXOON_LISTEN=127.0.0.1:18443`.

Fehlt der Eintrag, bricht `docker compose` mit einem Hinweis ab. Die laufende Zentrale bleibt dabei unverändert und erreichbar; nach dem Ergänzen den Befehl einfach wiederholen.

Vorher in Raxoon eine Sicherung anlegen (siehe Seite „Sicherung und Wiederherstellung“). Dann das neue Paket an derselben Stelle entpacken (`.env`, eigene Dateien in `sync/` und das Datenvolumen bleiben) und neu starten:

```bash
tar xzf raxoon-zentrale-<neue Version>.tar.gz
cd raxoon-zentrale && docker compose up --build -d
```

### Ohne Konsole und ohne Internet (ab 3.3)

> **Der Schritt von 3.2 auf 3.3 braucht noch einmal den Weg über die Konsole (oben).** Eine Zentrale 3.2 kennt Update-Pakete nicht. Erst ab 3.3 kann sie sich selbst aktualisieren.

Ab 3.3 gibt es zu jeder Version ein **Update-Paket** `raxoon-zentrale-update-<Version>.rxu`. Es enthält nur das neue Programm, keine Daten und keine Einstellungen. So geht es in Raxoon, auch wenn der Server kein Internet hat:

1. Das Update-Paket auf einem PC mit Internet von der Release-Seite herunterladen und auf den eigenen PC legen.
2. **„Zentrale verwalten → Aktualisieren“** öffnen (nur für Admins der Zentrale) und **„Update-Paket wählen…“** drücken. Die Zentrale prüft das Paket; noch ist nichts verändert.
3. Raxoon zeigt die alte und die neue Version. Mit **„Jetzt aktualisieren“** bestätigen.
4. Raxoon zeigt den Fortschritt und meldet, ob die neue Version läuft oder die Zentrale zur bisherigen zurückgekehrt ist, mit dem Grund. Nach sechs Minuten ohne Antwort hört es auf zu warten; das Update auf dem Server läuft davon unabhängig weiter.
5. Danach neu anmelden. Das gilt für alle Kollegen, außer mit „Angemeldet bleiben“. Offene Verbindungen zu Servern laufen weiter.

Am besten einen Zeitpunkt wählen, zu dem niemand gerade etwas in der Zentrale ändert. Es läuft immer nur ein Update gleichzeitig. Jeder Versuch steht im Protokoll der Zentrale, auch ein abgelehnter („update-hochgeladen“, „update-abgelehnt“).

Was die Zentrale dabei selbst tut:

1. Sie prüft das Paket. Angenommen wird nur eines mit unserer Unterschrift, mit höherer Version und für das passende System.
2. Sie sichert die Datenbank nach `/data/sicherungen/vor-update-…` und startet die neue Version. So lange, meist unter einer Minute, ist sie nicht erreichbar.
3. Arbeitet die neue Version nicht innerhalb von 90 Sekunden, kehrt die Zentrale **von selbst zur bisherigen Version und zu den Daten von vor dem Update** zurück. Dasselbe gilt nach einem Stromausfall mitten im Wechsel. Ein gescheitertes Update wird nicht von selbst wiederholt.

Das Ergebnis steht im Protokoll der Zentrale (Eintrag „update“). Die Sicherungen von vor dem Update löscht die Zentrale nicht.

- **Einstellungen ändern sich durch ein Update-Paket nicht.** Braucht eine Version neue Einträge in der `compose.yaml`, steht das in den Versionshinweisen.
- **Nötig ist freier Platz** für zwei Kopien der Datenbank plus 64 MB, sonst lehnt die Zentrale ab.
- **Zurück auf eine ältere Version** geht nicht mit einem Update-Paket. Eine ältere Zentrale öffnet außerdem keine Datenbank, die eine neuere umgebaut hat. Dafür braucht es die Sicherung von vor dem Update.

## Schritt 2: Zertifikat prüfen

Beim ersten Start erzeugt die Zentrale ein eigenes Zertifikat und schreibt seinen Fingerabdruck (SHA-256) ins Protokoll:

```bash
docker compose logs raxoon-zentrale
```

Diesen Fingerabdruck bestätigen die Kollegen beim ersten Verbinden in Raxoon. Danach merkt sich Raxoon ihn und lehnt jedes andere Zertifikat ab. Ein eigenes Zertifikat (z. B. von der internen Zertifizierungsstelle) wird über die Einstellungen `RAXOON_TLS_CERT_FILE` und `RAXOON_TLS_KEY_FILE` in der `.env` eingetragen (Dateien in den Ordner `sync` legen, im Container `/config`). Der Fingerabdruck ändert sich dann, und alle Kollegen bestätigen ihn einmal neu.

## Läuft die Zentrale? Adresse im Browser öffnen

Die Adresse der Zentrale mit Port in Edge, Chrome oder Firefox öffnen, z. B. `https://zentrale.firma.lan:18443/`. Es erscheint eine kurze Statusseite mit „Raxoon-Zentrale läuft“ und der Version. Sie braucht keine Anmeldung und bietet keine Bedienung.

Der Browser warnt beim ersten Mal, weil das Zertifikat selbst erzeugt ist („Erweitert“ → „Weiter zur Seite“). Browser bekommen dabei ein eigenes, zweites Zertifikat, weil sie das Zertifikat für Raxoon nicht verarbeiten können. Sein Fingerabdruck steht im Protokoll unter „Zertifikat für den Browser“. **In Raxoon bestätigt wird immer der andere Fingerabdruck** (Schritt 2). Mit einem eigenen Zertifikat (`RAXOON_TLS_CERT_FILE`) gilt dieses für Raxoon und Browser.

Raxoon zeigt dieselbe Version unten links in der Verbindungsanzeige, unter **Einstellungen → Speicherort** und in **„Zentrale verwalten“**. Ist die Zentrale älter als Raxoon, erscheint ein Hinweis, sie zu aktualisieren.

## Schritt 3: Anmeldeweg wählen

In der `.env` unter `RAXOON_AUTH`:

- **`passwort`** (Standard): Jeder Benutzer hat ein eigenes Passwort, das die Zentrale nur als Hash speichert. Ein Verwalter setzt es, der Benutzer kann es selbst ändern (Raxoon: „Mein Konto“).
- **`ldap`**: Anmeldung über das Active Directory. Dafür die Einstellungen `RAXOON_LDAP_URL`, `RAXOON_LDAP_BASE_DN` und ein Dienstkonto eintragen. Die Verbindung ist nur verschlüsselt (LDAPS oder StartTLS).

Die Geräteanmeldung ohne Passwort ist im Passwort- und AD-Modus abgeschaltet.

### Angemeldet bleiben

Ist in Raxoon die **App-Sperre** eingeschaltet (selbst gewählt oder von der Zentrale vorgeschrieben), bietet die Anmeldung das Häkchen **„Angemeldet bleiben“** an. Nach einem Neustart genügt dann das Entsperren mit Windows-PIN oder Windows-Passwort. Ohne App-Sperre gibt es das Häkchen nicht; wird sie später abgeschaltet, löscht Raxoon die gemerkte Anmeldung.

- **Das Passwort wird nie gespeichert.** Raxoon merkt sich nur einen Schlüssel der Zentrale in der Windows-Anmeldeinformationsverwaltung. Die Zentrale kann ihn jederzeit ungültig machen.
- **Dauer:** Nach der eingestellten Zeit fragt Raxoon wieder nach dem Passwort. Standard sind 7 Tage ab der letzten Passworteingabe. Ändern unter **„Zentrale verwalten → Vorgaben“** (bis 90 Tage; 0 = nicht erlaubt).
- **Beenden:** Ein neues Passwort durch einen Admin, Löschen oder Umbenennen des Kontos und **„Anmeldungen beenden“** in der Benutzerliste (z. B. Notebook verloren) wirken sofort auf allen PCs. Ändert jemand sein Passwort selbst, bleibt nur der PC angemeldet, an dem er es geändert hat. Auch „Abmelden“ in Raxoon beendet die gemerkte Anmeldung.
- **Im AD-Modus** geht es nur mit eingetragenem Dienstkonto. Ein neues AD-Passwort oder ein gesperrtes AD-Konto beendet die gemerkte Anmeldung. Das Dienstkonto muss dafür das Attribut `pwdLastSet` lesen dürfen (im AD üblich); sonst bemerkt die Zentrale ein neues AD-Passwort nicht.
- Nach dem Einspielen einer Sicherung meldet sich jeder einmal neu an.

## Schritt 4: Ersten Admin der Zentrale anlegen

Im laufenden Container:

```bash
docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <Konto>
```

Das Konto ohne Domäne eingeben, z. B. `Nachname`. Der Befehl legt die Gruppe „Zentrale-Betreiber“ an und nimmt das Konto auf. Im Passwortmodus zeigt er ein Startpasswort. Jeder neue Aufruf setzt ein neues Passwort; so lässt sich ein vergessenes Passwort zurücksetzen. Mit `--ohne-passwort` entfällt das Startpasswort (z. B. im AD-Modus).

## Schritt 5: Admin der Zentrale in Raxoon

Ein **Admin der Zentrale** (Gruppe mit dem Merkmal „Admin-Gruppe“, z. B. „Zentrale-Betreiber“) pflegt Benutzer, Gruppen und Freigaben und darf **alle Server und Ordner anlegen, ändern und löschen**, auch ohne eigene Freigabe. **Verbinden** kann auch er nur, wenn eine seiner Gruppen eine Freigabe „Verbinden“ hat. Eine Gruppe mit der Freigabe „Verwalten“ pflegt nur die Server in ihrem Ordner, nicht die Zentrale.

1. Raxoon starten, Adresse der Zentrale eingeben und den Fingerabdruck bestätigen.
2. Mit dem Konto und dem Startpasswort anmelden. Im AD-Modus mit dem AD-Konto.
3. Im Passwortmodus fordert Raxoon direkt zum Wechsel auf. Ein eigenes Passwort mit mindestens 10 Zeichen zweimal eingeben und **„Passwort speichern“** wählen. Danach erscheint die Serverliste.
4. Unter **„Zentrale verwalten“** einrichten:
   - **Gruppen**, z. B. „Admins“, „Server-Team“, „Tier-0-Verwaltung“.
   - Die Gruppe **„Alle Kollegen“** ist schon da. Sie enthält automatisch jeden Benutzer (auch neue) und lässt sich nicht ändern oder löschen. Eine Freigabe an sie gilt also für alle; die Tier-Regel bleibt: Ein Konto wie `T0-Nachname` sieht über „Verbinden“ weiterhin nur Tier 0. Vorsicht mit „Verwalten“ an „Alle Kollegen“: Dann darf jeder die Server ändern und löschen.
   - **Benutzer** und ihre Gruppen. Im AD-Modus Gruppen mit einer AD-Gruppe über den vollständigen Namen (DN) verknüpfen, z. B. `CN=Raxoon-Admins,OU=Gruppen,DC=firma,DC=local`.
   - **Freigaben** an Ordnern oder einzelnen Servern: Gruppe mit „Verbinden“ oder „Verwalten“. Auch per Rechtsklick auf Ordner oder Server → „Freigaben…“.
5. Optional: **„Aus Termix übernehmen“** holt vorhandene Server aus Termix (siehe Seite „Termix übernehmen“).
6. Eine **Sicherung** anlegen, bevor der Betrieb beginnt (siehe Seite „Sicherung und Wiederherstellung“).

## Team-Zugänge einschalten (ab 3.3, freiwillig)

Gemeinsame Passwörter und SSH-Schlüssel, z. B. für Switche, kann die Zentrale verschlüsselt aufbewahren. Nur berechtigte Gruppen bekommen sie, nur zum Verbinden mit einem zugeordneten Server, und jeder Abruf steht im Protokoll. Dafür braucht die Zentrale einen **Hauptschlüssel**, der nur als Datei auf dem Server liegt. Einmalig im Ordner `raxoon-zentrale`:

```bash
(umask 077; openssl rand -hex 32 > sync/hauptschluessel.txt)
sudo chown 65532 sync/hauptschluessel.txt     # der Benutzer, unter dem die Zentrale läuft
echo 'RAXOON_MASTER_KEY_FILE=/config/hauptschluessel.txt' >> .env
docker compose up --build -d
docker compose logs raxoon-zentrale | grep Team-Zugänge   # „eingeschaltet“
```

> **Den Hauptschlüssel zusätzlich an einem anderen sicheren Ort aufbewahren**, z. B. im Passwort-Tresor und getrennt von den Sicherungen. Er ist in keiner Sicherung enthalten. Ohne ihn sind die gespeicherten Zugänge verloren.

Danach geht es in Raxoon weiter: **Zentrale verwalten → Team-Zugänge** (siehe Seite „Team-Zugänge“).

- **Ohne Hauptschlüssel** bleibt die Funktion aus. Alles andere läuft wie bisher, eine vorhandene `.env` braucht keine Änderung.
- **Passt der Hauptschlüssel nicht** zu den gespeicherten Zugängen, meldet die Zentrale das, gibt nichts heraus und überschreibt nichts. Die übrige Zentrale läuft weiter. Abhilfe: den ursprünglichen Schlüssel wieder einsetzen. Ist er endgültig verloren, die alten Zugänge löschen und mit einem neuen Schlüssel neu anlegen.
- **Wer darf was:** Zugänge anlegen, ändern, löschen und Gruppen zuordnen dürfen nur Admins der Zentrale. Einem Server zuordnen darf sie, wer den Server verwaltet, in einer berechtigten Gruppe ist **und** ein Konto benutzt, das zum Tier des Zugangs passt. Ändert jemand ohne diese Berechtigung Adresse, Ports, Verbindungsart oder Sprung-Hosts, löst die Zentrale die Zuordnung. So kann niemand das Passwort an eine fremde Adresse umleiten.
- **Grenze des Schutzes:** Wer sich mit einem Team-Zugang verbinden darf, bekommt das Passwort auf seinen PC. Scheidet jemand aus der Gruppe aus, das Passwort am Gerät ändern.

## Was in der Zentrale nicht steht

Die Zentrale speichert keine persönlichen Passwörter für Server und keine persönlichen Schlüssel. Die einzige Ausnahme sind die gemeinsamen Team-Zugänge (siehe oben), verschlüsselt und nur, wenn sie eingeschaltet sind. Die Anmeldung an den Servern läuft über Anmeldeprofile und die Anmeldung der Kollegen (siehe Seite „Anmeldeprofile“). Freitexte wie Notizen und Tags dürfen keine Geheimnisse enthalten.

## Wenn die Zentrale ausfällt

Raxoon zeigt nach wenigen Sekunden die zuletzt gesehene Serverliste („Offline-Kopie vom …“) und versucht es jede Minute neu. Verbinden geht weiter (Kennwörter werden abgefragt), Ändern erst wieder mit Verbindung.

| Unten links steht | Bedeutung |
| --- | --- |
| Zentrale nicht erreichbar | Server, Netz oder VPN prüfen |
| Zentrale meldet eine Störung | Der Server antwortet mit einem Fehler: Protokoll der Zentrale ansehen |
| Zertifikat der Zentrale geändert | Nur bestätigen, wenn das Zertifikat absichtlich erneuert wurde |
| Zentrale · Zugriff abgelehnt | Konto oder Freigabe prüfen. Es wird keine alte Liste gezeigt |

Meldet sich auf demselben PC ein anderes Konto an, wird die gemerkte Liste des vorherigen Kontos gelöscht.

Raxoon löscht die gemerkte Liste außerdem, sobald es merkt, dass die Zentrale eine laufende Anmeldung beendet hat (z. B. Konto gelöscht, neues Startpasswort) oder zuerst ein eigenes Passwort verlangt. Läuft eine Anmeldung nur normal ab, bleibt die Liste erhalten.

- **Nach einem Neustart der Zentrale** gelten alle Anmeldungen als beendet, außer mit „Angemeldet bleiben“: Dann meldet sich Raxoon von selbst wieder an. Ohne das Häkchen fehlt, wenn Raxoon dabei angemeldet war, die gemerkte Liste bis zur nächsten Anmeldung. Dasselbe gilt ohne das Häkchen im AD-Modus, wenn die Zentrale die AD-Gruppen nicht nachprüfen kann.
- **Grenze des Schutzes:** Raxoon erfährt vom Entzug nur über die laufende Anmeldung. Wer sich danach nicht mehr mit der Zentrale verbindet oder wessen Anmeldung schon vorher abgelaufen oder beendet war (auch durch Schließen von Raxoon), kann die alte Liste ohne Netz weiter sehen. Sie enthält keine Passwörter, aber Namen, Adressen und Notizen. Scheidet jemand aus, deshalb auch den PC einziehen oder das Windows-Konto sperren und wichtige Kennwörter auf den Servern ändern.

## Typische Fehler

- **Raxoon meldet „Verbindung verweigert“**: Läuft die Zentrale (`docker compose ps`)? Zeigt die Spalte „PORTS“ `127.0.0.1:18443`, ist sie nur auf dem Server selbst erreichbar: in der `.env` `RAXOON_LISTEN=18443` eintragen und `docker compose up -d`.
- **Compose bricht mit „RAXOON_LISTEN … fehlt in der .env“ ab**: Eintrag ergänzen (siehe „Aktualisieren“).
- **Compose bricht beim Start mit „Betreiber-Token setzen“ ab**: `RAXOON_ADMIN_TOKEN` ist nicht gesetzt oder kürzer als 16 Zeichen.
- **Fingerabdruck stimmt nicht**: Die Zentrale hat ein neues Zertifikat bekommen (z. B. durch Löschen des Datenvolumes). Den neuen Fingerabdruck aus dem Protokoll prüfen und in Raxoon neu bestätigen.
- **„Gerät wartet auf Freigabe“**: Nur im alten Geräte-Modus. Im Passwort- oder AD-Modus gibt es das nicht.
- **Kollege sieht keine Server**: Gruppe und Freigabe prüfen. Ohne „Verbinden“ oder „Verwalten“ bleibt ein Server unsichtbar.

## Technische Details

- Das Paket baut `tools/zentrale-release-paket.sh` aus den Vorlagen in `tools/zentrale-paket`. Die Daten liegen im Volume `daten` unter `/data`.
- Update-Paket ohne Raxoon direkt am Server einspielen (ab 3.3), im Ordner `raxoon-zentrale`:
  ```bash
  docker compose cp raxoon-zentrale-update-<Version>.rxu raxoon-zentrale:/data/update.rxu
  docker compose exec raxoon-zentrale /server update-einspielen /data/update.rxu
  docker compose logs -f raxoon-zentrale    # Fortschritt und Ergebnis
  ```
  Die Datei `/data/update.rxu` ist nur eine Kopie und darf überschrieben werden.
- Umgebungsvariablen: `RAXOON_ADMIN_TOKEN` oder `RAXOON_ADMIN_TOKEN_FILE` (Docker-Secret bevorzugen), `RAXOON_LISTEN`, `RAXOON_AUTH`, `RAXOON_TRUST` (nur Testmodus), `RAXOON_LDAP_*`, `RAXOON_TLS_CERT_FILE`, `RAXOON_TLS_KEY_FILE`, `RAXOON_EXPORT_KEY_FILE`, `RAXOON_MASTER_KEY_FILE` (Team-Zugänge), `RAXOON_CONFIG_FILE` (Tier-Regeln).
- Die vollständige API-Beschreibung steht in `cmd/raxoon-zentrale/README.md`.
