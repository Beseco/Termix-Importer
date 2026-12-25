# Anmeldeprofile

Mit **Anmeldeprofilen** verbindet sich jeder Admin mit seiner **eigenen** Standard-Anmeldung, z. B. „Tier 3“ für normale Server und „Tier 0“ für Domänencontroller. Am Host steht nur der Name des Profils. Benutzername und Passwort bleiben bei jedem selbst.

## Kurz erklärt

- **Profile legt jeder selbst an:** Einstellungen → **Anmeldeprofile**.
- **Am Host wird nur das Profil gewählt:** Host bearbeiten → Abschnitt **Anmeldung** → „Anmeldeprofil“ → z. B. „Tier 3“. Das gilt für alle Kollegen.
- **Beim Verbinden** nimmt jeder Explorer **sein eigenes** Profil mit genau diesem Namen (Groß-/Kleinschreibung und Leerzeichen egal).
- **Fehlt das Profil** bei einem Kollegen, fragt der Explorer Benutzer und Passwort ab und weist darauf hin, das Profil in den Einstellungen anzulegen.
- Das gilt für das eingebaute **SSH-Terminal**, den **Dateibrowser**, **Remote Desktop** (im Tab und im eigenen Fenster bzw. mstsc) und für **Sprung-Hosts**.

## Ein Profil anlegen

| Feld | Bedeutung |
|---|---|
| Name | z. B. „Standard“, „Tier 3“, „Tier 2“, „Tier 1“, „Tier 0“. Kein Komma. |
| Benutzername | Ihr Konto für diese Stufe, z. B. `adm-t3-mustermann`. |
| Domäne | Optional, nur für Remote Desktop (z. B. `CORP`). |
| Anmeldeart | **Passwort** · **SSH-Schlüssel über den SSH-Agenten** (auch Bitwarden) · **SSH-Schlüssel (in Raxoon gespeichert)** · **Jedes Mal fragen** |
| Passwort darf gespeichert werden | Nur bei „Passwort“. Aus = das Passwort wird **nie** gespeichert. |

Nach „Profile speichern“ lässt sich bei erlaubtem Speichern das Passwort direkt hinterlegen – oder beim ersten Verbinden mit dem Kästchen **„Passwort merken“**.

## Wo liegt was?

| Was | Wo |
|---|---|
| Profilliste (Name, Benutzer, Domäne, Regeln) | Nur auf diesem PC, pro Windows-Benutzer (`%APPDATA%\Raxoon\logins.json`) |
| Passwort eines Profils | Nur in der **Windows-Anmeldeinformationsverwaltung** (Eintrag `Raxoon/login/<name>`) – und nur, wenn das Profil es erlaubt |
| In Raxoon gespeicherter SSH-Schlüssel samt Passphrase | Nur auf diesem PC, verschlüsselt für den eigenen Windows-Benutzer (Windows-Datenschutz DPAPI, Ordner `%APPDATA%\Raxoon\keys`) |
| Profilwahl am Host | In Termix als Tag `anmeldung:<Name>` (z. B. `anmeldung:Tier 3`). Für alle sichtbar, **kein Geheimnis**. |
| Passwörter in Termix | **Keine.** Wird am Host ein Anmeldeprofil gewählt, entfernt der Explorer ein dort gespeichertes Host-Passwort. |

Warum ein Tag? Termix verwirft beim Speichern keine Tags – egal, ob der Host im Explorer, in der Termix-Weboberfläche oder vom Sync gespeichert wird. Den Tag bitte nicht von Hand umbenennen; besser im Host-Dialog unter „Anmeldung“ wählen.

## Tier 0: Passwort nie speichern

Ist **„Passwort darf gespeichert werden“** aus:

- wird das Passwort bei **jeder** Verbindung abgefragt,
- nach der Anmeldung sofort verworfen – nicht im Windows-Speicher, nicht in Termix, nicht im Tab, nicht im Protokoll,
- gibt es kein Kästchen „Passwort merken“,
- ist am Host die Anmeldeart „Passwort am Host“ gesperrt, solange das Profil gewählt ist,
- und ein früher gespeichertes Passwort dieses Profils wird beim Speichern der Profile gelöscht.

„Jedes Mal fragen“ verhält sich genauso.

## Anmeldung im Host-Dialog

Abschnitt **Anmeldung**, Feld „Art der Anmeldung“:

- **Keine** – der Explorer fragt beim Verbinden.
- **Passwort am Host** – in Termix am Host gespeichert. Das Feld ist nur zum Schreiben: **leer lassen = unverändert**. „Passwort entfernen“ löscht es beim Speichern.
- **Termix-Anmeldung** – ein Credential aus Termix (oder „vom Ordner geerbt“).
- **Anmeldeprofil** – siehe oben.

Gespeicherte Passwörter werden nie angezeigt und beim Speichern nur mitgeschickt, wenn etwas Neues eingegeben wurde.

## Sync-Profile

Im Sync-Profil unter **Anmeldung** lässt sich ein **Anmeldeprofil für neue Hosts** eintragen. In der Tabelle **Ordner-Zuordnung** kann jeder Zielordner ein eigenes Anmeldeprofil bekommen; es geht dort vor. Die angelegten Hosts bekommen dann den Tag `anmeldung:<Name>`. Hat ein Host schon ein Profil (von Hand gewählt), bleibt es. Das gilt auch für den Zentralen Sync, denn die Einstellungen werden mit exportiert (das Profil pro Ordner ab Raxoon 3.2).

## Hosts ohne Profil

Wie bisher: Anmeldung aus Termix (Host-Passwort, Credential, geteilter Host). Fehlt dort ein Passwort, fragt der Tab. Mit **„Passwort merken“** legt der Explorer es für **diesen Host** in der Windows-Anmeldeinformationsverwaltung ab (`Raxoon/hostlogin/<ssh|rdp>/<Host-ID>`).

Bei Remote Desktop (RDP) merkt sich der Explorer das Passwort erst nach erfolgreicher Verbindung. Er verwendet es nur, solange Termix-Server, Host-Adresse und Port gleich bleiben. Wenn du den Host im Explorer löschst oder sein Anmeldeprofil wechselst, entfernt der Explorer das gemerkte Passwort.

Unter **„Anmeldeprofile“** kannst du mit **„Gemerkte Host-Passwörter entfernen“** alle ohne Profil gemerkten Passwörter auf diesem Rechner auf einmal löschen. Gespeicherte Profil-Passwörter bleiben erhalten.

## Sprung-Hosts

Ein Sprung-Host mit eigenem Anmeldeprofil nutzt das Profil gleichen Namens. Ist dessen Passwort nicht gespeichert (z. B. Tier 0), geht der Sprung nur mit SSH-Schlüssel – **oder** wenn Ziel und Sprung-Host dasselbe Profil haben: dann gilt das eingetippte Passwort für beide. Bevor der Explorer es zum ersten Mal an den Sprung-Host schickt, fragt er nach (einmal je Sprung-Host, Adresse und Profil).

## SSH-Schlüssel in Raxoon speichern (ohne Bitwarden)

Wer Bitwarden nicht nutzt, hinterlegt seinen persönlichen SSH-Schlüssel direkt im Anmeldeprofil:

1. Mein Konto → **Anmeldeprofile** → Anmeldeart **SSH-Schlüssel (in Raxoon gespeichert)** wählen und **Profile speichern**.
2. Den privaten Schlüssel einfügen oder mit **Datei wählen…** laden. Hat er eine Passphrase, diese dazu eintragen.
3. **Schlüssel speichern**. Raxoon prüft sofort, ob der Schlüssel lesbar ist und die Passphrase passt, und zeigt danach Typ und Fingerabdruck. Zum Vergleichen: `ssh-keygen -lf <Datei>`.

Gut zu wissen:

- **Der Schlüssel verlässt den PC nie.** Er steht nicht in Termix, nicht in der Zentrale, nicht im Protokoll und nicht in der Datei für die Kollegen. Auch Raxoon zeigt ihn nicht mehr an, es gibt nur **Ersetzen** und **Entfernen**. Er ist an deinen Windows-Benutzer auf diesem PC gebunden: Bewahre die ursprüngliche Datei sicher auf, für einen neuen PC brauchst du sie wieder.
- Er gilt im Terminal, bei der Dateiübertragung, beim Live-Zustand und an Sprung-Hosts mit diesem Profil. **Bitwarden wird dabei nicht gefragt**, auch andere Schlüssel aus `.ssh` probiert Raxoon dann nicht.
- Beim **Umbenennen** des Profils geht der Schlüssel mit. Beim **Löschen** des Profils, beim Wechsel der Anmeldeart oder wenn das Speichern verboten wird, löscht Raxoon ihn.
- Unterstützt werden Ed25519, RSA und ECDSA im OpenSSH- und PEM-Format. PuTTY-Schlüssel (`.ppk`) vorher in PuTTYgen über „Conversions → Export OpenSSH key“ umwandeln.
- **Remote Desktop und VNC** kennen keine SSH-Schlüssel, dort fragt Raxoon das Passwort ab.
- **Eigene Terminal-Fenster** (Einstellung „Sitzungen in eigenen Fenstern öffnen“) können den Schlüssel nicht nutzen: Dafür müsste er unverschlüsselt auf der Platte liegen. Raxoon sagt das und bittet, die Sitzung als Tab zu öffnen.

| Meldung | Was tun? |
|---|---|
| „Der Server hat den in Raxoon gespeicherten SSH-Schlüssel abgelehnt“ | Öffentlichen Teil auf dem Server beim richtigen Benutzer eintragen (`~/.ssh/authorized_keys`), Benutzername im Profil prüfen |
| „… kein lesbarer SSH-Schlüssel gespeichert“ | Schlüssel im Profil hinterlegen oder ersetzen |

In beiden Fällen geht es mit **Mit Passwort anmelden** auch ohne Schlüssel weiter.

## SSH-Schlüssel über Bitwarden

Der Explorer fragt SSH-Schlüssel beim Windows-SSH-Agenten an, über die Pipe `\\.\pipe\openssh-ssh-agent`. Dort meldet sich auch der **SSH-Agent der Bitwarden-Desktop-App** an. Es muss nichts im Explorer eingestellt werden.

So geht's:

1. Bitwarden-Desktop: Einstellungen → **SSH-Agent aktivieren**; Schlüssel als Eintrag „SSH-Schlüssel“ ablegen.
2. Den Windows-Dienst **„OpenSSH Authentication Agent“** (`ssh-agent`) **beenden und auf „Deaktiviert“ stellen** (als Administrator, z. B. `services.msc`). Sonst belegt er die Pipe und Bitwarden kann sich nicht anmelden.
3. Bitwarden neu starten. Im Anmeldeprofil „SSH-Schlüssel über den SSH-Agenten“ wählen.
4. Beim Verbinden fragt Bitwarden ggf. nach, ob der Schlüssel benutzt werden darf – Bitwarden muss dafür entsperrt sein. Dort auf **Autorisieren** klicken. Die Frage erscheint im Bitwarden-Fenster; liegt es hinter Raxoon oder im Infobereich neben der Uhr, bitte dort öffnen. Bei mehreren Verbindungen fragt Bitwarden nacheinander. Nach „Abbrechen“ in Raxoon kann die alte Frage in Bitwarden noch offen stehen: erst schließen, dann neu verbinden.

5. **Bitwarden muss im Hintergrund laufen**, solange man sich verbindet: in den Bitwarden-Einstellungen Autostart einschalten und beim Schließen „in den Infobereich“ (Tray) minimieren statt beenden.

Ist Bitwarden geschlossen oder gesperrt, zeigt Raxoon eine klare Meldung („Der SSH-Agent ist nicht erreichbar …“ bzw. „… hat keine Schlüssel freigegeben“) mit **Nochmal versuchen**. Nach dem Starten oder Entsperren genügt ein Klick darauf, Raxoon muss nicht neu gestartet werden. Das gilt für Terminal, Dateiübertragung und Sprung-Hosts; beim externen Terminal-Fenster prüft Raxoon vorher, ob der Agent erreichbar ist. Lehnt der Server den Schlüssel ab, kommt eine eigene Meldung: dann ist in Bitwarden vermutlich der falsche Schlüssel hinterlegt.

Antwortet Bitwarden gar nicht (z. B. weil es gesperrt ist und auf das Entsperren wartet), zeigt Raxoon das beim Verbinden an und bricht nach 30 Sekunden mit einer Meldung ab. Für die Bestätigung in Bitwarden ist 60 Sekunden Zeit. Mit **Mit Passwort anmelden** geht es auch ohne Schlüssel weiter. Woran ein Aufbau hing, steht in `%APPDATA%\Raxoon\raxoon.log` (ohne Passwörter und Schlüssel), auch wann die Anfrage an Bitwarden ging und wann die Antwort kam.

Prüfen in PowerShell: `ssh-add -L` listet die Schlüssel aus Bitwarden.

Hinweis: Mit Schlüsseln geht nur SSH. Für Remote Desktop fragt der Explorer bei einem Agent-Profil das Passwort ab.

## Sicherheit: Rückfrage vor dem ersten Senden

Welches Profil ein Host nutzt, steht als Tag `anmeldung:<Name>` in Termix – für alle sichtbar und für jeden änderbar, der den Host dort bearbeiten darf. Auch die Adresse des Hosts lässt sich dort ändern. Damit niemand dein gespeichertes Passwort auf einen fremden Rechner umleiten kann, fragt der Explorer **einmal je Host, Adresse und Profil** nach, bevor er ein **gespeichertes** Passwort schickt („Soll dein gespeichertes Passwort dieses Profils an diese Adresse geschickt werden?“). Deine Zustimmung wird nur auf diesem Rechner gemerkt (nur als Prüfsumme, ohne Passwort). Ändert sich die Adresse, fragt er erneut. Bei „Nein“ gibst du das Passwort selbst ein.

Das gilt für SSH, Dateibrowser, Remote Desktop und Sprung-Hosts. Ein selbst eingetipptes Passwort geht ohne Rückfrage nur an den Host, für den du es eingibst; für einen Sprung-Host mit demselben Profil fragt der Explorer nach. SSH-Schlüssel (SSH-Agent oder in Raxoon gespeichert) sind davon nicht betroffen: Ein Server bekommt den privaten Schlüssel nie zu sehen.

Empfehlung: Passwörter hoher Stufen (Tier 0/1) gar nicht speichern („Speichern verboten“) oder den SSH-Agent nutzen. Prüfe die Adresse in der Rückfrage, bevor du mit „Ja“ bestätigst.

## Profile im Team weitergeben

Speichere deine Änderungen und wähle **Profile weitergeben…**. Markiere die gewünschten Profile und speichere die JSON-Datei. Sie enthält Benutzernamen, Domänen, Anmeldearten und die Regel zum Speichern, aber keine Passwörter und keine SSH-Schlüssel. Kollegen mit Raxoon 3.2 oder älter können Dateien nicht einlesen, in denen ein Profil mit „SSH-Schlüssel (in Raxoon gespeichert)“ steht. Öffne eine erhaltene Datei mit **Profile einlesen…** und prüfe die Vorschau. Gleichnamige Profile werden zunächst übersprungen. Mit **Umbenennen** behältst du beide Profile. **Ersetzen** entfernt auch das bisherige lokale Passwort und den lokalen SSH-Schlüssel. Erst **Profile übernehmen** speichert die Auswahl. Passe danach bei Bedarf den Benutzernamen an und gib dein eigenes Passwort ein.
