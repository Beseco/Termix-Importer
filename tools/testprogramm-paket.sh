#!/bin/sh
# Baut und prüft die Dateien für ein Testprogramm:
#   build/testprogramm/download/Raxoon-<version>-<commit>.exe, raxoon-zentrale-paket-<version>-<commit>.tar.gz,
#   raxoon-zentrale-probe-update-<probe>-<commit>.rxu, SHA256SUMS.txt
# Aufruf im Projektordner:  tools/testprogramm-paket.sh <Version> <Version des Probe-Updates>   z. B. 3.3.0 3.3.1
# Gebaut wird aus einer Kopie des letzten Commits. Nur dort steht die Versionsnummer, app.go und wails.json bleiben unverändert.
# Zentrale und Probe-Update gehören zusammen: Der Wegwerfschlüssel entsteht hier und wird nicht aufgehoben.
# Eine veröffentlichte Zentrale nimmt das Probe-Update nicht an, die Test-Zentrale keine veröffentlichten Update-Pakete.
set -eu
[ $# = 2 ] || { echo "Aufruf: $0 <Version> <Version des Probe-Updates>" >&2; exit 1; }
v=$1; probe=$2
cd "$(dirname "$0")/.."
ROOT=$(pwd)
B=$ROOT/build/testprogramm
serie=$(echo "$v" | cut -d. -f1-2)
rev=$(git rev-parse --short HEAD)
[ -z "$(git status --porcelain)" ] || { echo "Es gibt Änderungen ohne Commit. Erst committen, sonst fehlen sie im Testprogramm." >&2; exit 1; }
A=docs/test/raxoon-$serie-testprogramm-1.md
[ -f "$A" ] || { echo "Anleitung $A fehlt." >&2; exit 1; }
rm -rf "$B/bau" "$B/paket" "$B/download"; mkdir -p "$B/paket" "$B/download" "$ROOT/build/.cache"
trap 'rm -rf "$B/bau" "$B/paket"' EXIT

git clone -q --no-hardlinks "$ROOT" "$B/bau"
cd "$B/bau"
sed -i "s/^const Version = \".*\"/const Version = \"$v\"/" app.go
sed -i "s/\"productVersion\": *\"[^\"]*\"/\"productVersion\": \"$v\"/" wails.json
ln -s "$ROOT/build/.cache" build/.cache
tools/vorabpruefung.sh

docker run --rm --volumes-from klaus -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOCACHE="$ROOT/build/.cache/go" -e GOPATH="$ROOT/build/.cache/gopath" -e GOFLAGS=-modcacherw \
	-w "$B/bau" golang:1.26 sh -c '
	set -e
	v=$1; probe=$2; p=$3; k=$(mktemp -d)
	go run -buildvcs=false ./tools/updatepaket erzeugen $k >/dev/null
	export RAXOON_TEST_UPDATE_KEY=$(tr -d "\r\n" < $k/raxoon-release-schluessel-OEFFENTLICH.txt)
	tools/zentrale-release-paket.sh $v $p
	tools/zentrale-release-paket.sh $probe $k/probe
	RAXOON_RELEASE_KEY=$(tr -d "\r\n" < $k/raxoon-release-schluessel-GEHEIM.txt) tools/zentrale-update-paket.sh $probe $k/probe
	cp $k/probe/*.rxu $p/probe.rxu
	tar -xzf $p/raxoon-zentrale-$v.tar.gz -C $p
	CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-s -w" -o $p/raxoon-zentrale/raxoon-anmelden ./tools/raxoon-anmelden
	rm -rf $k' sh "$v" "$probe" "$B/paket"
cp tools/testdaten-zentrale.sh "$B/paket/raxoon-zentrale/"
cp "$A" "$B/paket/raxoon-zentrale/ANLEITUNG.md"
cp build/testprogramm/Raxoon.exe "$B/download/Raxoon-$v-$rev.exe"
cp "$B/paket/probe.rxu" "$B/download/raxoon-zentrale-probe-update-$probe-$rev.rxu"
tar -C "$B/paket" --owner=0 --group=0 -czf "$B/download/raxoon-zentrale-paket-$v-$rev.tar.gz" raxoon-zentrale
cd "$B/download" && sha256sum * > SHA256SUMS.txt && cat SHA256SUMS.txt
