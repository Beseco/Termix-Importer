#!/bin/sh
# Gespeicherten SSH-Schlüssel gegen echte SSH-Server prüfen (OpenSSH, direkt und über Sprung-Host).
# Aufruf im Projektordner:  tools/test-schluessel.sh   Läuft in einem eigenen Docker-Netz und räumt danach auf.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-key
weg() { docker rm -f $N $N-sprung >/dev/null 2>&1 || true; docker network rm $N >/dev/null 2>&1 || true; docker volume rm $N >/dev/null 2>&1 || true; }
trap weg EXIT
weg
docker build -q -t $N tools/test-live >/dev/null
docker network create $N >/dev/null
docker volume create $N >/dev/null
# Wegwerf-Schlüssel mit dem echten ssh-keygen; „fremd“ ist auf den Servern nicht eingetragen.
docker run --rm -v $N:/k $N sh -ec '
	cd /k
	ssh-keygen -q -t ed25519 -N "" -f ed25519
	ssh-keygen -q -t ed25519 -N phrase -f ed25519-pass
	ssh-keygen -q -t rsa -b 4096 -N "" -f rsa
	ssh-keygen -q -t rsa -b 4096 -N phrase -f rsa-pass
	ssh-keygen -q -t rsa -b 4096 -m PEM -N "" -f rsa-pem
	cat *.pub > authorized
	ssh-keygen -q -t ed25519 -N "" -f fremd'
for c in $N $N-sprung; do
	docker run -d --name $c --network $N -v $N:/k:ro $N sh -c '
		install -d -m 700 -o tux -g tux /home/tux/.ssh && install -m 600 -o tux -g tux /k/authorized /home/tux/.ssh/authorized_keys
		exec /usr/sbin/sshd -D -e -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no' >/dev/null
done
sleep 1
# Hauptpaket unter Linux: updates.go ohne die Windows-eigene Zeile (siehe CLAUDE.md).
docker run --rm --network $N -e RAXOON_KEY_TEST=$N -e RAXOON_KEY_JUMP=$N-sprung -e RAXOON_KEYS=/k -v $N:/k:ro -e CGO_ENABLED=0 --volumes-from klaus \
	-v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod -w "$ROOT" golang:1.26 sh -c '
	mkdir -p frontend/dist; [ -f frontend/dist/index.html ] || touch frontend/dist/index.html
	sed "s/syscall.SysProcAttr{[^}]*}/syscall.SysProcAttr{}/" updates.go > /tmp/updates.go
	echo "{\"Replace\":{\"$PWD/updates.go\":\"/tmp/updates.go\"}}" > /tmp/o.json
	go test -overlay /tmp/o.json -count=1 -v -run LoginKeyReal .'
echo "Gespeicherter Schlüssel gegen echte Server: ok"
