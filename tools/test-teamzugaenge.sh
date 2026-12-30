#!/bin/sh
# Team-Zugänge gegen eine echte Zentrale und echte SSH- und VNC-Server prüfen (Passwort und Schlüssel, direkt und über Sprung-Host).
# Aufruf im Projektordner:  tools/test-teamzugaenge.sh   Läuft in einem eigenen Docker-Netz und räumt danach auf.
# Die Zentrale läuft aus ihrem eigenen Image mit eigenem Datenspeicher, nie mit den Volumes von Klaus (sie schreibt nach /data).
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-team
weg() { docker rm -f -v $N $N-sprung $N-vnc $N-zentrale >/dev/null 2>&1 || true; docker network rm $N >/dev/null 2>&1 || true; docker volume rm $N >/dev/null 2>&1 || true; }
trap weg EXIT
weg
docker build -q -t $N tools/test-live >/dev/null &
ssh=$!
docker build -q -t $N-vnc tools/test-vnc >/dev/null &
vnc=$!
docker build -q -t $N-zentrale -f cmd/raxoon-zentrale/Dockerfile . >/dev/null
wait $ssh; wait $vnc
docker network create $N >/dev/null
docker volume create $N >/dev/null
# Wegwerf-Schlüssel; „fremd“ ist auf den Servern nicht eingetragen.
docker run --rm -v $N:/k $N sh -ec '
	cd /k
	ssh-keygen -q -t ed25519 -N "" -f team
	ssh-keygen -q -t rsa -b 3072 -N zweites-wort-4711 -f team-pass
	cat *.pub > authorized
	ssh-keygen -q -t ed25519 -N "" -f fremd
	od -An -N32 -tx1 /dev/urandom | tr -d " \n" > hauptschluessel
	chmod 400 hauptschluessel; chown 65532 hauptschluessel'
for c in $N $N-sprung; do
	docker run -d --name $c --network $N -v $N:/k:ro $N sh -c '
		install -d -m 700 -o tux -g tux /home/tux/.ssh && install -m 600 -o tux -g tux /k/authorized /home/tux/.ssh/authorized_keys
		exec /usr/sbin/sshd -D -e' >/dev/null
done
docker run -d --name $N-vnc --network $N $N-vnc >/dev/null
docker run -d --name $N-zentrale --network $N -v $N:/k:ro -e RAXOON_TRUST=test -e RAXOON_AUTH=geraet \
	-e RAXOON_ADMIN_TOKEN=betreiber-test-token-1234 -e RAXOON_MASTER_KEY_FILE=/k/hauptschluessel $N-zentrale >/dev/null
# Warten, bis die Zentrale wirklich antwortet. „Could not connect“ trotz laufender Zentrale: Docker-Netz unbrauchbar (CLAUDE.md).
docker run --rm --network $N golang:1.26 sh -c 'for i in $(seq 60); do curl -ksS -m 1 -o /dev/null "$1" 2>/tmp/f && exit 0; sleep 1; done; cat /tmp/f; exit 1' sh https://$N-zentrale:8443/ ||
	{ echo "Die Zentrale antwortet nicht:" >&2; docker ps -a --filter name=$N-zentrale >&2; docker logs $N-zentrale >&2; exit 1; }
docker logs $N-zentrale 2>&1 | grep Team-Zug
# Hauptpaket unter Linux: updates.go ohne die Windows-eigene Zeile (siehe CLAUDE.md).
docker run --rm --network $N -e RAXOON_TEAM_ZENTRALE=https://$N-zentrale:8443 -e RAXOON_TEAM_SERVER=$N -e RAXOON_TEAM_SPRUNG=$N-sprung -e RAXOON_TEAM_VNC=$N-vnc -e RAXOON_KEYS=/k \
	-v $N:/k:ro -e CGO_ENABLED=0 --volumes-from klaus \
	-v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod -w "$ROOT" golang:1.26 sh -c '
	mkdir -p frontend/dist; [ -f frontend/dist/index.html ] || touch frontend/dist/index.html
	sed "s/syscall.SysProcAttr{[^}]*}/syscall.SysProcAttr{}/" updates.go > /tmp/updates.go
	echo "{\"Replace\":{\"$PWD/updates.go\":\"/tmp/updates.go\"}}" > /tmp/o.json
	go test -overlay /tmp/o.json -count=1 -v -run TeamLoginReal .'
echo "Team-Zugänge gegen echte Zentrale und Server: ok"
