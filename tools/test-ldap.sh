#!/bin/sh
# Startet einen Test-LDAP (OpenLDAP mit TLS) im Docker, legt Beispielkonten und verschachtelte
# Gruppen an und prüft die LDAP-Anmeldung der Zentrale dagegen. Räumt danach alles auf.
# Aufruf im Projektordner auf der Klaus-VM:  tools/test-ldap.sh
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
P=test-termix-explorer-ldap
NET=$P-netz
aufraeumen() { docker rm -f $P >/dev/null 2>&1 || true; docker network rm $NET >/dev/null 2>&1 || true; [ -z "$tmp" ] || rm -rf "$tmp"; }
[ -n "${BEHALTEN:-}" ] || trap aufraeumen EXIT
tmp=
aufraeumen

docker network create $NET >/dev/null
# Eigene Test-CA und Serverzertifikat (das im Abbild mitgelieferte ist abgelaufen).
mkdir -p build
tmp=$(mktemp -d "$ROOT/build/ldap-test.XXXXXX")
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 2 -subj /CN=Test-CA \
	-keyout "$tmp/ca.key" -out "$tmp/ca.crt" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj /CN=ldap.firma.test \
	-keyout "$tmp/ldap.key" -out "$tmp/ldap.csr" 2>/dev/null
printf 'subjectAltName=DNS:ldap.firma.test\n' > "$tmp/ext"
openssl x509 -req -in "$tmp/ldap.csr" -CA "$tmp/ca.crt" -CAkey "$tmp/ca.key" -CAcreateserial -days 2 \
	-extfile "$tmp/ext" -out "$tmp/ldap.crt" 2>/dev/null
docker create --name $P --network $NET --hostname ldap.firma.test \
	-e LDAP_ORGANISATION=Firma -e LDAP_DOMAIN=firma.test -e LDAP_ADMIN_PASSWORD=admin-passwort-1 \
	-e LDAP_TLS_VERIFY_CLIENT=never -e LDAP_TLS_CRT_FILENAME=ldap.crt -e LDAP_TLS_KEY_FILENAME=ldap.key \
	-e LDAP_TLS_CA_CRT_FILENAME=ca.crt osixia/openldap:1.5.0 >/dev/null
for f in ca.crt ldap.crt ldap.key; do docker cp "$tmp/$f" $P:/container/service/slapd/assets/certs/$f >/dev/null; done
docker start $P >/dev/null
for i in $(seq 1 90); do # erst nach der Ersteinrichtung (Neustart des Dienstes) Daten anlegen
	docker logs $P 2>&1 | grep -q 'slapd starting' && \
	docker exec $P ldapsearch -x -H ldap://localhost -b dc=firma,dc=test -D cn=admin,dc=firma,dc=test -w admin-passwort-1 -s base >/dev/null 2>&1 && break
	sleep 1
done
docker exec -i $P ldapadd -x -H ldap://localhost -D cn=admin,dc=firma,dc=test -w admin-passwort-1 >/dev/null <<'LDIF'
dn: ou=benutzer,dc=firma,dc=test
objectClass: organizationalUnit
ou: benutzer

dn: ou=gruppen,dc=firma,dc=test
objectClass: organizationalUnit
ou: gruppen

dn: ou=dienste,dc=firma,dc=test
objectClass: organizationalUnit
ou: dienste

dn: cn=svc-raxoon,ou=dienste,dc=firma,dc=test
objectClass: inetOrgPerson
cn: svc-raxoon
sn: Dienst
uid: svc-raxoon
userPassword: dienst-passwort-1

dn: uid=nachname,ou=benutzer,dc=firma,dc=test
objectClass: inetOrgPerson
cn: Nachname
sn: Nachname
uid: nachname
userPassword: nachname-ad-1

dn: uid=t0-nachname,ou=benutzer,dc=firma,dc=test
objectClass: inetOrgPerson
cn: T0-Nachname
sn: Nachname
uid: t0-nachname
userPassword: t0-nachname-ad-1

dn: cn=raxoon-verwalter,ou=gruppen,dc=firma,dc=test
objectClass: groupOfNames
cn: raxoon-verwalter
member: uid=nachname,ou=benutzer,dc=firma,dc=test

dn: cn=raxoon-admins,ou=gruppen,dc=firma,dc=test
objectClass: groupOfNames
cn: raxoon-admins
member: cn=raxoon-verwalter,ou=gruppen,dc=firma,dc=test
member: uid=t0-nachname,ou=benutzer,dc=firma,dc=test
LDIF
# Wie im AD: angemeldete Konten dürfen das Verzeichnis lesen (Passwörter nicht).
docker exec -i $P ldapmodify -Q -Y EXTERNAL -H ldapi:/// >/dev/null <<'LDIF'
dn: olcDatabase={1}mdb,cn=config
changetype: modify
delete: olcAccess
olcAccess: {2}
-
add: olcAccess
olcAccess: {2}to * by self read by dn="cn=admin,dc=firma,dc=test" write by users read by * none
LDIF
for url in ldaps://ldap.firma.test:636 ldap://ldap.firma.test:389; do
	echo "== LDAP-Test über $url"
	docker run --rm --volumes-from klaus --network $NET -w "$ROOT" \
		-e RAXOON_TEST_LDAP_URL=$url -e RAXOON_TEST_LDAP_CA="$tmp/ca.crt" \
		golang:1.26 sh -c "go test -count=1 -run 'TestLDAPIntegration' -v ./internal/zentrale >/tmp/out 2>&1; r=\$?; grep -v '^go: downloading' /tmp/out; exit \$r"
done
