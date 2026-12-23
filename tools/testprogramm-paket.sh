#!/bin/sh
# Setzt aus dem Ergebnis von tools/vorabpruefung.sh die Dateien für das Testprogramm zusammen:
#   build/testprogramm/download/Raxoon-<version>-<commit>.exe, raxoon-zentrale-paket-<version>-<commit>.tar.gz, SHA256SUMS.txt
# Die Versionsnummer kommt aus app.go. Zuerst tools/vorabpruefung.sh ausführen.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
B=build/testprogramm
v=$(sed -n 's/^const Version = "\(.*\)"/\1/p' app.go)
[ -n "$v" ] || { echo "Versionsnummer in app.go nicht gefunden." >&2; exit 1; }
# Testprogramm-Nummer der aktuellen Anleitung (docs/test/raxoon-<serie>-testprogramm-<n>.md)
serie=$(echo "$v" | cut -d. -f1-2)
rev=$(git rev-parse --short HEAD)
[ -f $B/Raxoon.exe ] && [ -f $B/raxoon-zentrale ] || { echo "Erst tools/vorabpruefung.sh ausführen." >&2; exit 1; }
rm -rf $B/paket $B/download; mkdir -p $B/paket/raxoon-zentrale/data $B/download
touch $B/paket/raxoon-zentrale/data/.keep
mkdir -p $B/paket/raxoon-zentrale/sync && cp tools/zentrale-paket/sync/* $B/paket/raxoon-zentrale/sync/
cp $B/raxoon-zentrale tools/zentrale-paket/Dockerfile tools/zentrale-paket/compose.yaml tools/testdaten-zentrale.sh $B/paket/raxoon-zentrale/
# Anleitung: aktuelles Testprogramm zuerst, danach die Anleitungen der Vorgänger-Serie (3.0).
cp docs/test/raxoon-$serie-testprogramm-1.md $B/paket/raxoon-zentrale/ANLEITUNG.md
cat docs/test/raxoon-3.0-testprogramm-9.md docs/test/raxoon-3.0-testprogramm-8.md >> $B/paket/raxoon-zentrale/ANLEITUNG.md
cat docs/test/raxoon-3.0-testprogramm-7.md >> $B/paket/raxoon-zentrale/ANLEITUNG.md
cat docs/test/raxoon-3.0-testprogramm-6.md docs/test/raxoon-3.0-testprogramm-5.md docs/test/raxoon-3.0-testprogramm-4.md >> $B/paket/raxoon-zentrale/ANLEITUNG.md
docker run --rm --volumes-from klaus -w "$ROOT" -e GOOS=linux -e GOARCH=amd64 -e CGO_ENABLED=0 golang:1.26 \
	go build -buildvcs=false -trimpath -ldflags '-s -w' -o $B/paket/raxoon-zentrale/raxoon-anmelden ./tools/raxoon-anmelden
cp $B/Raxoon.exe $B/download/Raxoon-$v-$rev.exe
(cd $B/paket && tar -cf - raxoon-zentrale | gzip -9 > ../download/raxoon-zentrale-paket-$v-$rev.tar.gz)
(cd $B/download && sha256sum * > SHA256SUMS.txt && cat SHA256SUMS.txt)
