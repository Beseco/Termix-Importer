#!/bin/sh
# Unterschreibt das Programm aus dem fertigen Server-Paket als Update-Paket (Update der Zentrale ohne Internet):
#   <Ordner>/raxoon-zentrale-<Version>.tar.gz  ->  <Ordner>/raxoon-zentrale-update-<Version>.rxu
# Aufruf im Projektordner:  RAXOON_RELEASE_KEY=… tools/zentrale-update-paket.sh <Version> <Ordner>
# Der geheime Schlüssel kommt nur aus der Umgebung (GitHub-Secret) und wird nie ausgegeben.
set -eu
[ $# = 2 ] || { echo "Aufruf: $0 <Version> <Ordner>" >&2; exit 1; }
v=$1
cd "$(dirname "$0")/.."
dir=$(cd "$2" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
flags=
if [ -n "${RAXOON_TEST_UPDATE_KEY:-}" ]; then
	[ -z "${GITHUB_ACTIONS:-}" ] || { echo "ABBRUCH: Ein Testschlüssel ist in einer Veröffentlichung nicht erlaubt." >&2; exit 1; }
	flags="-X termix-explorer/internal/zentraleupdate.testKey=$RAXOON_TEST_UPDATE_KEY"
fi
# Der Übersetzer bekommt den geheimen Schlüssel nicht zu sehen.
env -u RAXOON_RELEASE_KEY CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "$flags" -o "$tmp/updatepaket" ./tools/updatepaket
tar -xzf "$dir/raxoon-zentrale-$v.tar.gz" -C "$tmp" raxoon-zentrale/raxoon-zentrale
"$tmp/updatepaket" packen "$tmp/raxoon-zentrale/raxoon-zentrale" "$v" "$dir"
