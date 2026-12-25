#!/bin/sh
# VNC gegen echte Server prüfen (TigerVNC, x11vnc, SSH-Sprung-Host in einem Container): erst Go, dann der Tab im Browser.
# Aufruf im Projektordner nach „npm run build“ in frontend/:  tools/test-vnc.sh
# Läuft auf der Klaus-VM in einem eigenen Docker-Netz und räumt danach auf. SHOTS=<Ordner im Projekt> für Bildschirmfotos.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-vnc
PWV=1.66.1
weg() { docker rm -f $N $N-go >/dev/null 2>&1 || true; docker network rm $N >/dev/null 2>&1 || true; }
trap weg EXIT
weg
docker build -q -t $N tools/test-vnc >/dev/null 2>&1
docker network create $N >/dev/null
docker run -d --name $N --network $N $N >/dev/null
sleep 4
in_go() { docker run --network $N -e RAXOON_VNC_TEST=$N --volumes-from klaus -v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod -w "$ROOT" "$@"; }
in_go --rm golang:1.26 go test -count=1 -v -run Real ./internal/vnc
in_go -d --name $N-go -e RAXOON_VNC_BRIDGE=:7000 golang:1.26 go test -count=1 -timeout 5m -run Bridge ./internal/vnc >/dev/null
sleep 4
docker run --rm --network $N --volumes-from klaus -v test-termix-explorer-pw:/pw -e NODE_PATH=/pw/node_modules -e VNC_BRIDGE=$N-go:7000 -e SHOTS="${SHOTS:-}" \
	-w "$ROOT/frontend" mcr.microsoft.com/playwright:v$PWV-noble sh -c "[ -d /pw/node_modules/playwright ] || (cd /pw && npm i --silent playwright@$PWV); node tests/vnc.cjs"
# Kamen die Tastendrücke und die Zwischenablage wirklich auf dem Server an?
docker exec $N cat /tmp/getippt1 | tr '\n' '|' | grep -q 'Hallo Raxoon|Text vom PC|' || { echo "Eingaben an TigerVNC fehlen"; exit 1; }
docker exec $N cat /tmp/getippt3 | grep -q 'Hallo Raxoon' || { echo "Eingaben an x11vnc fehlen"; exit 1; }
echo "VNC gegen echte Server: ok"
