#!/bin/sh
# Setzt aus dem Ergebnis von tools/vorabpruefung.sh die Dateien für das Testprogramm zusammen:
#   build/testprogramm/download/Raxoon-3.0-<commit>.exe, raxoon-zentrale-paket-3.0-<commit>.zip, SHA256SUMS.txt
# Zuerst tools/vorabpruefung.sh ausführen.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
B=build/testprogramm
rev=$(git rev-parse --short HEAD)
[ -f $B/Raxoon.exe ] && [ -f $B/raxoon-zentrale ] || { echo "Erst tools/vorabpruefung.sh ausführen." >&2; exit 1; }
rm -rf $B/paket $B/download; mkdir -p $B/paket/raxoon-zentrale/data $B/download
touch $B/paket/raxoon-zentrale/data/.keep
mkdir -p $B/paket/raxoon-zentrale/sync && cp tools/zentrale-paket/sync/* $B/paket/raxoon-zentrale/sync/
cp $B/raxoon-zentrale tools/zentrale-paket/Dockerfile tools/zentrale-paket/compose.yaml tools/testdaten-zentrale.sh $B/paket/raxoon-zentrale/
cp docs/test/raxoon-3.0-testprogramm-8.md $B/paket/raxoon-zentrale/ANLEITUNG.md
cat docs/test/raxoon-3.0-testprogramm-7.md >> $B/paket/raxoon-zentrale/ANLEITUNG.md
cat docs/test/raxoon-3.0-testprogramm-6.md docs/test/raxoon-3.0-testprogramm-5.md docs/test/raxoon-3.0-testprogramm-4.md >> $B/paket/raxoon-zentrale/ANLEITUNG.md
docker run --rm --volumes-from klaus -w "$ROOT" -e GOOS=linux -e GOARCH=amd64 -e CGO_ENABLED=0 golang:1.26 \
	go build -buildvcs=false -trimpath -ldflags '-s -w' -o $B/paket/raxoon-zentrale/raxoon-anmelden ./tools/raxoon-anmelden
cp $B/Raxoon.exe $B/download/Raxoon-3.0-$rev.exe
(cd $B/paket && tar -cf - raxoon-zentrale | gzip -9 > ../download/raxoon-zentrale-paket-3.0-$rev.tar.gz)
(cd $B/download && sha256sum * > SHA256SUMS.txt && cat SHA256SUMS.txt)
