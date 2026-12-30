#!/bin/sh
# Live-Zustand gegen echte SSH-Server prüfen (Debian mit OpenSSH, direkt und über Sprung-Host).
# Aufruf im Projektordner:  tools/test-live.sh   Läuft in einem eigenen Docker-Netz und räumt danach auf.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-live
weg() { docker rm -f $N $N-sprung >/dev/null 2>&1 || true; docker network rm $N >/dev/null 2>&1 || true; }
trap weg EXIT
weg
docker build -q -t $N tools/test-live >/dev/null
docker network create $N >/dev/null
docker run -d --name $N --network $N $N >/dev/null
docker run -d --name $N-sprung --network $N $N >/dev/null
sleep 1
# Hauptpaket unter Linux: updates.go ohne die Windows-eigene Zeile (siehe CLAUDE.md).
docker run --rm --network $N -e RAXOON_LIVE_TEST=$N -e RAXOON_LIVE_JUMP=$N-sprung -e CGO_ENABLED=0 --volumes-from klaus \
	-v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod -w "$ROOT" golang:1.26 sh -c '
	mkdir -p frontend/dist; [ -f frontend/dist/index.html ] || touch frontend/dist/index.html
	sed "s/syscall.SysProcAttr{[^}]*}/syscall.SysProcAttr{}/" updates.go > /tmp/updates.go
	echo "{\"Replace\":{\"$PWD/updates.go\":\"/tmp/updates.go\"}}" > /tmp/o.json
	go test -overlay /tmp/o.json -count=1 -v -run LiveReal .'
echo "Live-Zustand gegen echte Server: ok"
