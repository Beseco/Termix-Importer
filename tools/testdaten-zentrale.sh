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

# „Alle Kollegen“ ist seit 3.2 eingebaut und enthält jeden Benutzer von selbst.
alle=$(curl -ksS -f -H "$T" "$api/groups" | tr '{' '\n' | grep '"name":"Alle Kollegen"' | sed -n 's/.*"id":\([0-9][0-9]*\).*/\1/p')
[ -n "$alle" ] || { echo "Gruppe „Alle Kollegen“ nicht gefunden (Zentrale älter als 3.2?)" >&2; exit 1; }
verw=$(post groups '{"name":"Verwalter"}')
betr=$(post groups '{"name":"Zentrale-Betreiber","admin":true}')
post grants "{\"groupId\":$alle,\"folder\":\"Firma\",\"perm\":\"connect\"}" >/dev/null
post grants "{\"groupId\":$verw,\"folder\":\"Firma\",\"perm\":\"manage\"}" >/dev/null

nach=$(post users '{"account":"Nachname"}')
t0=$(post users '{"account":"T0-Nachname"}')
koll=$(post users '{"account":"Kollege"}')
vw=$(post users '{"account":"Verwalter"}')
post0 "groups/$verw/members" "{\"userId\":$nach}"
post0 "groups/$verw/members" "{\"userId\":$vw}"
post0 "groups/$betr/members" "{\"userId\":$vw}"
# Test-Passwörter für den Passwortmodus (RAXOON_AUTH=passwort). Nur für den Test!
put0() { curl -ksS -f -X PUT -H "$T" -H 'Content-Type: application/json' -d "$2" -o /dev/null "$api/$1"; }
# Ein vom Verwalter gesetztes Passwort ist ein Startpasswort. Damit die Beispielkonten ohne
# Zwangswechsel nutzbar sind, meldet sich jedes einmal an und setzt sein Test-Passwort selbst.
konto() { # Kennnummer Konto
	start="Start-$2-1"
	neu="Test-$2-1"
	put0 "users/$1/password" "{\"password\":\"$start\"}"
	tok=$(curl -ksS -f -H 'Content-Type: application/json' -d "{\"account\":\"$2\",\"password\":\"$start\"}" "$api/auth/password" |
		sed -n 's/.*"token":"\([0-9a-f]*\)".*/\1/p')
	curl -ksS -f -H "Authorization: Bearer $tok" -H 'Content-Type: application/json' \
		-d "{\"old\":\"$start\",\"new\":\"$neu\"}" -o /dev/null "$api/me/password"
}
# Im AD-Modus gibt es keine Passwörter der Zentrale.
if curl -ksS -f "$api/auth/methods" | grep -q '"passwort"'; then
	konto "$nach" Nachname
	konto "$t0" T0-Nachname
	konto "$koll" Kollege
	konto "$vw" Verwalter
fi
echo "Beispieldaten angelegt (Benutzer: Nachname, T0-Nachname, Kollege, Verwalter; Test-Passwörter im Passwortmodus: Test-<Name>-1)."
