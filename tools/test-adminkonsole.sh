#!/bin/sh
# Administrator-Konsole mit echten Windows-Programmen prüfen, ohne Windows-PC: Die Tests laufen in Wine,
# mit echter Named Pipe, echten Prozessen und echter Konsole. Wine fragt nie nach; die Nachfrage (UAC) und ein
# anderes Administratorkonto zeigt nur ein echter Windows-PC.
# Aufruf im Projektordner:  tools/test-adminkonsole.sh
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-wine
docker build -q -t $N tools/test-wine >/dev/null
# Der Test kommt über die Ein- und Ausgabe in den Container: kein Pfad der VM nötig.
docker run --rm --volumes-from klaus -v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod \
	-w "$ROOT" -e GOOS=windows -e CGO_ENABLED=0 golang:1.26 sh -c 'go test -c -o /tmp/t.exe ./internal/localshell >&2 && cat /tmp/t.exe' |
	docker run --rm -i --name $N -e RAXOON_TEST_RUNAS=1 $N sh -c '
		cat > /root/t.exe; cd /root
		xvfb-run -a wine t.exe -test.v -test.run "${1:-AdminWindows}" -test.timeout 90s > out.txt 2>&1; r=$?
		cat out.txt
		grep -q -- "--- SKIP" out.txt && { echo "Übersprungene Tests"; exit 1; }
		exit $r' sh "${1:-}"
echo "Administrator-Konsole in Wine: ok"
