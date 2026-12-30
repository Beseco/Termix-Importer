#!/bin/sh
# Anmeldung mit einem Schlüssel aus dem SSH-Agenten (Bitwarden) prüfen, ohne Windows-PC: Ein nachgebauter Agent
# sitzt als eigenes Programm hinter einer echten Named Pipe in Wine und stimmt erst nach einer Weile zu.
# Nicht prüfbar: ob das echte Bitwarden sein Fenster nach vorn bringt (Wine kennt die Vordergrundsperre nicht).
# Aufruf im Projektordner:  tools/test-bitwarden.sh [Test]
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
IMAGE=test-termix-explorer-wine
docker build -q -t $IMAGE tools/test-wine >/dev/null
# RAXOON_TEST_OVERLAY: andere Quelltexte einsetzen, z. B. einen alten Stand zum Vergleich.
docker run --rm --volumes-from klaus -v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod \
	-w "$ROOT" -e GOOS=windows -e CGO_ENABLED=0 -e OV="${RAXOON_TEST_OVERLAY:-}" golang:1.26 sh -c 'go test -c ${OV:+-overlay=$OV} -o /tmp/t.exe ./internal/sshterm >&2 && cat /tmp/t.exe' |
	docker run --rm -i --name test-termix-explorer-bitwarden-$$ $IMAGE sh -c '
		cat > /root/t.exe; cd /root
		xvfb-run -a wine t.exe -test.v -test.run "$1" -test.timeout 90s > out.txt 2>&1; r=$?
		cat out.txt
		grep -q -- "--- SKIP" out.txt && { echo "Übersprungene Tests"; exit 1; }
		grep -q -- "--- PASS" out.txt || exit 1
		exit $r' sh "${1:-AskingAgent|AgentNotes|AgentWriteNever}"
echo "Anmeldung über den SSH-Agenten in Wine: ok"
