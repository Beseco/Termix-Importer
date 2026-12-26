#!/bin/sh
# Baut das Server-Paket der Zentrale, das bei jeder Veröffentlichung auf GitHub mit anhängt:
#   <Zielordner>/raxoon-zentrale-<Version>.tar.gz und .sha256
# Aufruf im Projektordner:  tools/zentrale-release-paket.sh <Version> <Zielordner>
# Braucht Go. Läuft in der Release-Aktion (Linux) und in tools/vorabpruefung.sh.
set -eu
[ $# = 2 ] || { echo "Aufruf: $0 <Version> <Zielordner>" >&2; exit 1; }
v=$1
case "$v" in *[!0-9A-Za-z.-]*|'') echo "Ungültige Version: $v" >&2; exit 1 ;; esac
cd "$(dirname "$0")/.."
mkdir -p "$2"
out=$(cd "$2" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Ordnername ohne Version: Beim Update wird darüber entpackt, .env und Datenvolumen bleiben.
p=$tmp/raxoon-zentrale
mkdir -p "$p/data" "$p/sync"
touch "$p/data/.keep"
flags="-s -w -X main.version=$v"
# Nur für Tests: statt des Release-Schlüssels gilt ein Wegwerfschlüssel. Solche Programme warnen beim Start.
if [ -n "${RAXOON_TEST_UPDATE_KEY:-}" ]; then
	[ -z "${GITHUB_ACTIONS:-}" ] || { echo "ABBRUCH: Ein Testschlüssel ist in einer Veröffentlichung nicht erlaubt." >&2; exit 1; }
	flags="$flags -X termix-explorer/internal/zentraleupdate.testKey=$RAXOON_TEST_UPDATE_KEY"
fi
for n in raxoon-zentrale raxoon-starter; do
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags "$flags" -o "$p/$n" "./cmd/$n"
done
cp tools/zentrale-paket/Dockerfile tools/zentrale-paket/.dockerignore tools/zentrale-paket/.env.example "$p/"
cp tools/zentrale-paket/sync/* "$p/sync/"
sed "s/@VERSION@/$v/g" tools/zentrale-paket/README.md > "$p/README.md"
# Das Image bekommt die Version als Namen, damit man den laufenden Stand erkennt.
sed "s/^    build: \.$/    build: .\n    image: raxoon-zentrale:$v/" tools/zentrale-paket/compose.yaml > "$p/compose.yaml"
grep -q "image: raxoon-zentrale:$v" "$p/compose.yaml" || { echo "compose.yaml: Zeile „build: .“ nicht gefunden." >&2; exit 1; }
chmod -R u=rwX,go=rX "$p"
f=raxoon-zentrale-$v.tar.gz
tar -C "$tmp" --owner=0 --group=0 -czf "$out/$f" raxoon-zentrale
(cd "$out" && sha256sum "$f" > "$f.sha256" && cat "$f.sha256")
