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

Eigene Änderungen an `compose.yaml` und an den Beispieldateien in `sync/` werden dabei überschrieben.

## Prüfsumme

Vor dem Entpacken: `sha256sum -c raxoon-zentrale-@VERSION@.tar.gz.sha256`
