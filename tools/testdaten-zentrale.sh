#!/bin/sh
# Legt in einer laufenden Raxoon-Zentrale die Beispieldaten für das Abnahmebeispiel an:
# Benutzer „Nachname“, „T0-Nachname“, „Kollege“ und „Verwalter“, Server in Tier 0–3, Gruppen mit Freigaben.
# Aufruf: RAXOON_ADMIN_TOKEN=… ./testdaten-zentrale.sh [https://127.0.0.1:18443]
# Das Zertifikat der Zentrale wird hier nicht geprüft (nur für den lokalen Test).
set -eu
api="${1:-https://127.0.0.1:18443}/api/v1"
: "${RAXOON_ADMIN_TOKEN:?Bitte RAXOON_ADMIN_TOKEN setzen}"
T="Authorization: Bearer $RAXOON_ADMIN_TOKEN"

post() { # Pfad Daten -> Kennnummer
	curl -ksS -f -H "$T" -H 'Content-Type: application/json' -d "$2" "$api/$1" | sed -n 's/.*"id":\([0-9][0-9]*\).*/\1/p' | head -1
}
post0() { curl -ksS -f -H "$T" -H 'Content-Type: application/json' -d "$2" -o /dev/null "$api/$1"; }

post folders '{"path":"Firma"}' >/dev/null
post folders '{"path":"Firma / Server"}' >/dev/null
post hosts '{"name":"Tier3-Arbeitsplatz","ip":"192.0.2.13","port":22,"folder":"Firma / Server","tags":["tier3"]}' >/dev/null
post hosts '{"name":"Tier2-Anwendungsserver","ip":"192.0.2.12","port":22,"folder":"Firma / Server","tags":["tier2"]}' >/dev/null
post hosts '{"name":"Tier1-Datenbankserver","ip":"192.0.2.11","port":22,"folder":"Firma / Server","tags":["tier1"]}' >/dev/null
post hosts '{"name":"Tier0-Domaenencontroller","ip":"192.0.2.10","port":3389,"folder":"Firma / Server","tags":["tier0"]}' >/dev/null

alle=$(post groups '{"name":"Alle Kollegen"}')
verw=$(post groups '{"name":"Verwalter"}')
betr=$(post groups '{"name":"Zentrale-Betreiber","admin":true}')
post grants "{\"groupId\":$alle,\"folder\":\"Firma\",\"perm\":\"connect\"}" >/dev/null
post grants "{\"groupId\":$verw,\"folder\":\"Firma\",\"perm\":\"manage\"}" >/dev/null

nach=$(post users '{"account":"Nachname"}')
t0=$(post users '{"account":"T0-Nachname"}')
koll=$(post users '{"account":"Kollege"}')
vw=$(post users '{"account":"Verwalter"}')
for u in "$nach" "$t0" "$koll" "$vw"; do post0 "groups/$alle/members" "{\"userId\":$u}"; done
post0 "groups/$verw/members" "{\"userId\":$nach}"
post0 "groups/$verw/members" "{\"userId\":$vw}"
post0 "groups/$betr/members" "{\"userId\":$vw}"
# Test-Passwörter für den Passwortmodus (RAXOON_AUTH=passwort). Nur für den Test!
put0() { curl -ksS -f -X PUT -H "$T" -H 'Content-Type: application/json' -d "$2" -o /dev/null "$api/$1"; }
put0 "users/$nach/password" '{"password":"Test-Nachname-1"}'
put0 "users/$t0/password" '{"password":"Test-T0-Nachname-1"}'
put0 "users/$koll/password" '{"password":"Test-Kollege-1"}'
put0 "users/$vw/password" '{"password":"Test-Verwalter-1"}'
echo "Beispieldaten angelegt (Benutzer: Nachname, T0-Nachname, Kollege, Verwalter; Test-Passwörter: Test-<Name>-1)."
