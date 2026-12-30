# Raxoon-Zentrale @VERSION@

Der gemeinsame Server für Raxoon im Team. Fertig gebaut für Linux (x86-64), kein Quellcode nötig.
Gebraucht werden Docker und Docker Compose.

## Starten

```bash
cp .env.example .env      # dann .env ausfüllen (mindestens das Betreiber-Token)
chmod 600 .env
docker compose up --build -d
docker compose logs raxoon-zentrale   # zeigt den Zertifikat-Fingerabdruck
```

Ersten Verwalter anlegen (Konto ohne Domäne):

```bash
docker compose exec raxoon-zentrale /server benutzer-anlegen --admin <Konto>
```

In der `.env.example` steht `RAXOON_LISTEN=127.0.0.1:18443`: Die Zentrale ist dann nur auf diesem Rechner
erreichbar. Für Kollegen im Netz `RAXOON_LISTEN=18443` eintragen. Ohne den Eintrag startet Compose nicht.

## Team-Zugänge einschalten (freiwillig)

Gemeinsame Passwörter und SSH-Schlüssel, z. B. für Switche, bewahrt die Zentrale verschlüsselt auf.
Dafür braucht sie einen Hauptschlüssel, der nur als Datei auf diesem Server liegt. Einmalig:

```bash
(umask 077; openssl rand -hex 32 > sync/hauptschluessel.txt)
sudo chown 65532 sync/hauptschluessel.txt     # der Benutzer, unter dem die Zentrale läuft
echo 'RAXOON_MASTER_KEY_FILE=/config/hauptschluessel.txt' >> .env
docker compose up --build -d
docker compose logs raxoon-zentrale | grep Team-Zugänge   # „eingeschaltet“
```

**Den Hauptschlüssel zusätzlich an einem anderen sicheren Ort aufbewahren** (z. B. Passwort-Tresor), getrennt von den
Sicherungen der Zentrale. Er ist in keiner Sicherung enthalten. Ohne ihn sind die gespeicherten Zugänge verloren.
Nicht überschreiben, solange Zugänge gespeichert sind. Ohne Eintrag in der `.env` bleibt die Funktion aus.

## Läuft sie?

Die Adresse mit Port im Browser öffnen (z. B. `https://<server>:18443/`): Die Statusseite zeigt
„läuft“ und die Version. Die Zertifikatswarnung ist beim selbst erzeugten Zertifikat normal.

## Aktualisieren

**Zuerst prüfen: Steht `RAXOON_LISTEN` in der `.env`?** Ältere Installationen haben den Eintrag oft nicht.
Für Kollegen im Netz `RAXOON_LISTEN=18443`, nur für diesen Rechner `RAXOON_LISTEN=127.0.0.1:18443`.
Fehlt er, bricht `docker compose` mit einem Hinweis ab; die laufende Zentrale bleibt dabei unverändert.

Vorher in Raxoon eine Sicherung anlegen. Dann das neue Paket an derselben Stelle entpacken
(`.env`, eigene Dateien in `sync/` und das Datenvolumen bleiben) und neu starten:

```bash
tar xzf raxoon-zentrale-<neue Version>.tar.gz
cd raxoon-zentrale && docker compose up --build -d
```

**Ohne neues Server-Paket (ab 3.3):** Das Update-Paket `raxoon-zentrale-update-<Version>.rxu` enthält nur das neue
Programm. Die Zentrale prüft die Unterschrift, sichert die Datenbank, wechselt selbst und kehrt bei einem Fehlstart zur
bisherigen Version samt Daten zurück. **Von 3.2 auf 3.3 geht es noch einmal nur über den Weg oben**, 3.2 kennt
Update-Pakete nicht.

Am einfachsten in Raxoon: **Zentrale verwalten → Aktualisieren → „Update-Paket wählen…“** (nur Admins der Zentrale).
Direkt am Server geht es so:

```bash
docker compose cp raxoon-zentrale-update-<Version>.rxu raxoon-zentrale:/data/update.rxu
docker compose exec raxoon-zentrale /server update-einspielen /data/update.rxu
docker compose logs -f raxoon-zentrale
```

Eigene Änderungen an `compose.yaml` und an den Beispieldateien in `sync/` werden dabei überschrieben.

## Prüfsumme

Vor dem Entpacken: `sha256sum -c raxoon-zentrale-@VERSION@.tar.gz.sha256`
