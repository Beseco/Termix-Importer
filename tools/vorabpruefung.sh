#!/bin/sh
# Alle Vorab-Prüfungen vor einem Testprogramm oder einer Veröffentlichung in einem Befehl.
# Aufruf im Projektordner:  tools/vorabpruefung.sh
# Läuft auf der Klaus-VM (Docker, Container „klaus“ als Quelle des Projektordners).
# Bricht beim ersten Fehler ab und sagt, woran es liegt. Ändert nichts am Quellcode.
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
IMG=golang:1.26
# Feste Erwartung: Diese Adressen suchen laufende Explorer nach Updates. Nicht eigenmächtig ändern!
ERWARTET_GITEA='beubl/Termix-Explorer'
ERWARTET_GITHUB='Beseco/Termix-Importer'

schritt() { printf '\n== %s\n' "$1"; }
fehler() { printf '\nABBRUCH: %s\n' "$1" >&2; exit 1; }
drun() { # Go-Kommando im Container, Projekt über „klaus“ eingebunden
	# Übersetztes und geladene Pakete bleiben für den nächsten Lauf liegen; Tests laufen trotzdem immer neu (-count=1).
	docker run --rm --volumes-from klaus -v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod -w "$ROOT" "$@"
}

# Läufe, die Dateien im Projekt schreiben, laufen als Projekt-Benutzer. Ihr Zwischenspeicher liegt in build/.cache (nicht in Git;
# der Punkt am Anfang hält ihn aus „./...“ heraus), sonst würde jeder dieser Schritte alles neu laden und übersetzen.
mkdir -p build/.cache
ALS_ICH="-u $(id -u):$(id -g) -e HOME=/tmp -e GOCACHE=$ROOT/build/.cache/go -e GOPATH=$ROOT/build/.cache/gopath -e GOFLAGS=-modcacherw"

schritt "0/7 Quellordner sauber (Übernahme nach main)"
# Dateien, die nicht dem Projekt-Benutzer gehören (z. B. von einem Docker-Lauf als root erzeugt) und noch nicht
# in Git sind, lassen sich später nicht löschen und blockieren die Übernahme nach main
# („untracked working tree files would be overwritten“, Fehler #2285). Ausgaben gehören nach build/.
fremd=$(git ls-files --others --exclude-standard | while read -r f; do
	case "$f" in build/*) continue ;; esac
	[ "$(stat -c %u "$f")" = "$(id -u)" ] || echo "$f"
done)
[ -z "$fremd" ] || fehler "Unversionierte Dateien gehören einem anderen Benutzer und blockieren die Übernahme nach main: $(echo "$fremd" | head -5 | tr '\n' ' ')– Docker-Läufe, die Dateien schreiben, mit -u \$(id -u):\$(id -g) starten oder nach build/ schreiben."
echo "Keine fremden unversionierten Dateien"

schritt "1/7 Versionsnummer und Update-Adressen"
v_app=$(sed -n 's/^const Version = "\(.*\)"/\1/p' app.go)
v_wails=$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)
[ -n "$v_app" ] && [ -n "$v_wails" ] || fehler "Versionsnummer in app.go oder wails.json nicht gefunden."
[ "$v_app" = "$v_wails" ] || fehler "Versionsnummern verschieden: app.go=$v_app, wails.json=$v_wails. Beide müssen gleich sein."
echo "Version $v_app (app.go und wails.json gleich)"
grep -q "Repo: \"$ERWARTET_GITEA\"" internal/update/update.go || fehler "Update-Adresse git.lrafs.net ($ERWARTET_GITEA) fehlt oder wurde geändert (internal/update/update.go). Laufende Explorer suchen dort."
grep -q "Repo: \"$ERWARTET_GITHUB\"" internal/update/update.go || fehler "Update-Adresse GitHub ($ERWARTET_GITHUB) fehlt oder wurde geändert (internal/update/update.go). Laufende Explorer suchen dort."
grep -q 'API: "https://git.lrafs.net/api/v1"' internal/update/update.go || fehler "Update-Schnittstelle von git.lrafs.net wurde geändert (internal/update/update.go)."
grep -q 'API: "https://api.github.com"' internal/update/update.go || fehler "Update-Schnittstelle von GitHub wurde geändert (internal/update/update.go)."
[ "$(grep -c 'Repo: "' internal/update/update.go)" = 2 ] || fehler "Es gibt mehr oder weniger als zwei Update-Adressen (internal/update/update.go)."
echo "Update-Adressen unverändert"
# Übergang Termix Explorer -> Raxoon: Release muss dieselbe Datei auch als TermixExplorer.exe anhängen.
grep -q 'TermixExplorer.exe.sha256' .github/workflows/release-v2.yml || fehler "Die Release-Aktion hängt TermixExplorer.exe nicht mehr an (alte Explorer fänden kein Update)."
grep -q 'build/bin/TermixExplorer.exe' tools/publish-gitea.ps1 || fehler "tools/publish-gitea.ps1 hängt TermixExplorer.exe nicht mehr an (alte Explorer fänden kein Update)."
grep -q '"v3\.\*"' .github/workflows/release-v2.yml || fehler "Die Release-Aktion baut keine Tags v3.* (Raxoon 3 würde nie veröffentlicht)."
grep -q 'tools/zentrale-release-paket.sh' .github/workflows/release-v2.yml && grep -qF '$paket "$paket.sha256"' .github/workflows/release-v2.yml || fehler "Die Release-Aktion hängt das Server-Paket der Zentrale nicht mehr an."
grep -q 'tools/zentrale-update-paket.sh' .github/workflows/release-v2.yml && grep -qF '$paket "$paket.sha256" $update' .github/workflows/release-v2.yml && grep -qF 'RAXOON_RELEASE_KEY: ${{ secrets.RAXOON_RELEASE_KEY }}' .github/workflows/release-v2.yml || fehler "Die Release-Aktion unterschreibt das Update-Paket der Zentrale nicht mehr oder hängt es nicht an."
echo "Release hängt zusätzlich TermixExplorer.exe an und baut v2.* und v3.*"

schritt "2/7 Go-Version und bekannte Sicherheitslücken"
# Die Release-Aktion baut genau mit der Version aus der go-Zeile in go.mod. Bis 3.2 war das die alte 1.26.0 (Todo #2593).
grep -q '^toolchain ' go.mod && fehler "go.mod hat eine toolchain-Zeile. Die Release-Aktion beachtet nur die go-Zeile; dort gehört die Version hin."
v_go=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
reihe=${v_go%.*}
[ "$IMG" = "golang:$reihe" ] || fehler "go.mod verlangt Go $v_go, geprüft wird aber mit $IMG."
stand=$(curl -fsSL --max-time 30 'https://go.dev/dl/?mode=json' | sed -n 's/^ *"version": "go\([0-9.]*\)",*$/\1/p' | sort -u) && [ -n "$stand" ] || fehler "Die aktuelle Go-Version lässt sich nicht abfragen (go.dev)."
neu=$(echo "$stand" | grep "^$reihe\." || true)
[ -n "$neu" ] || fehler "Go $reihe bekommt keine Sicherheitskorrekturen mehr (aktuell: $(echo $stand)). Auf eine neuere Reihe wechseln."
[ "$v_go" = "$neu" ] || fehler "go.mod nennt Go $v_go, aktuell ist $neu. In go.mod die Zeile „go $v_go“ auf „go $neu“ ändern."
docker pull -q $IMG >/dev/null || fehler "Das Image $IMG lässt sich nicht laden."
ist=$(docker run --rm $IMG go env GOVERSION)
[ "$ist" = "go$v_go" ] || fehler "Das Image $IMG enthält $ist statt go$v_go. Neue Go-Fassungen kommen dort manchmal erst nach einigen Stunden an."
echo "Go $v_go ist die aktuelle Fassung"
# Meldet nur Lücken, die unser Code wirklich erreicht: Server (Linux), Raxoon (Windows) und Oberfläche gleichzeitig.
mkdir -p build frontend/dist && { [ -f frontend/dist/index.html ] || touch frontend/dist/index.html; }
luecken() { # <GOOS> <Argumente für govulncheck>
	os=$1; shift
	drun -e CGO_ENABLED=0 $IMG sh -c 'os=$1; shift; GOBIN=/tmp go install golang.org/x/vuln/cmd/govulncheck@v1.11.0 && GOOS=$os GOARCH=amd64 /tmp/govulncheck "$@"' sh "$os" "$@"
}
luecken linux ./internal/... ./cmd/... >build/luecken-linux.log 2>&1 & p1=$!
luecken windows -tags desktop,production ./... >build/luecken-windows.log 2>&1 & p2=$!
(cd frontend && npm audit) >build/luecken-oberflaeche.log 2>&1 & p3=$!
schlecht=
wait $p1 || schlecht="$schlecht linux"
wait $p2 || schlecht="$schlecht windows"
wait $p3 || schlecht="$schlecht oberflaeche"
for n in $schlecht; do printf '\n-- %s\n' "$n"; cat "build/luecken-$n.log"; done
[ -z "$schlecht" ] || fehler "Bekannte Sicherheitslücken gefunden oder Prüfung nicht möglich:$schlecht (Ausgabe oben)."
echo "Keine erreichbaren bekannten Lücken (Server, Windows-Programm, Oberfläche)"

schritt "Kopie der Fensterbibliothek gegen das Original"
# third_party/go-webview2 ersetzt das Original (go.mod, replace); go.sum prüft die Kopie deshalb nicht mehr.
# Erlaubt sind nur die Abweichungen aus RAXOON.md, die beiden Code-Dateien mit genau diesem Inhalt.
WV2_VERSION=v1.0.22
WV2_SUMME='h1:YT61F5lj+GGaat5OB96Aa3b4QA+mybD0Ggq6NZijQ58='
grep -q "github.com/wailsapp/go-webview2 $WV2_VERSION" go.mod || fehler "go.mod verlangt nicht mehr go-webview2 $WV2_VERSION. Kopie in third_party erneuern (siehe RAXOON.md) und hier Version und Prüfsummen anpassen."
drun $IMG sh -c '
	set -e
	cd "$(mktemp -d)"
	printf "module pruefung\n\ngo 1.26\n" > go.mod
	info=$(go mod download -json "github.com/wailsapp/go-webview2@$1")
	echo "$info" | grep -qF "\"Sum\": \"$2\"" || { echo "Das Original hat eine andere Prüfsumme."; exit 1; }
	original=$(echo "$info" | sed -n "s/.*\"Dir\": \"\(.*\)\",/\1/p")
	LC_ALL=C diff -rq "$original" "$3" | sed "s|$original|ORIGINAL|g; s|$3|KOPIE|g" | LC_ALL=C sort > ist || true
	printf "%s\n" \
		"Files ORIGINAL/pkg/edge/chromium.go and KOPIE/pkg/edge/chromium.go differ" \
		"Only in KOPIE/pkg/edge: raxoon_focus_test.go" \
		"Only in KOPIE: RAXOON.md" \
		"Only in ORIGINAL/pkg: webview2" | LC_ALL=C sort > soll
	diff soll ist
	cd "$3/pkg/edge"
	printf "%s  %s\n" \
		e2ac230b9c9342088b9c4acc0569d509690aaad7bf8de1bcc4942f81fb2fce09 chromium.go \
		1395e03a45c358435c2a3b90b35577d455207a0355b891a299884bcee2858d8c raxoon_focus_test.go | sha256sum -c --quiet
' sh $WV2_VERSION "$WV2_SUMME" "$ROOT/third_party/go-webview2" || fehler "Die Kopie in third_party/go-webview2 weicht anders vom Original ab als in RAXOON.md beschrieben (oder das Original war nicht ladbar)."
echo "Kopie weicht nur an den beschriebenen Stellen ab"

schritt "3/7 Oberfläche bauen"
(cd frontend && npm ci --include=dev --no-audit --no-fund >/dev/null && npm run build >/dev/null) || fehler "Die Oberfläche (frontend) lässt sich nicht bauen."
echo "Oberfläche gebaut"

schritt "4/7 und 5/7 Tests: Pakete unter internal/ und Hauptpaket (mit Windows-freiem Ersatz für updates.go)"
# Beide Teile hängen nicht voneinander ab und laufen gleichzeitig. Testdaten liegen im Arbeitsspeicher: deutlich schneller.
mkdir -p frontend/dist && { [ -f frontend/dist/index.html ] || touch frontend/dist/index.html; }
drun --tmpfs /tmp:exec,mode=1777 $IMG sh -c "go test -count=1 ./internal/... ./cmd/... ./tools/raxoon-anmelden/... ./tools/updatepaket/..." >build/tests-pakete.log 2>&1 & p1=$!
drun --tmpfs /tmp:exec,mode=1777 -e CGO_ENABLED=0 $IMG sh -c '
	set -e
	t=$(mktemp -d)
	sed "s/&syscall.SysProcAttr{[^}]*}/\&syscall.SysProcAttr{}/" updates.go > $t/updates.go
	printf "{\"Replace\":{\"%s/updates.go\":\"%s/updates.go\"}}" "$PWD" "$t" > $t/overlay.json
	go test -count=1 -overlay=$t/overlay.json .
' >build/tests-hauptpaket.log 2>&1 & p2=$!
r1=0; wait $p1 || r1=1
r2=0; wait $p2 || r2=1
cat build/tests-pakete.log build/tests-hauptpaket.log
[ $r1 = 0 ] || fehler "Tests unter internal/ fehlgeschlagen."
[ $r2 = 0 ] || fehler "Tests des Hauptpakets fehlgeschlagen."

schritt "6/7 Windows-Programm vorab bauen und prüfen"
# Ohne Windows-Ressource (.syso) zeigt Windows nur das Standard-Symbol (Todo #2291). „wails build“ erzeugt sie
# in der Release-Aktion; hier ohne Wails mit go-winres: Symbol, Manifest und Versionsinfo wie bei Wails.
# Das Symbol muss unter der Nummer 3 liegen: Nur dort sucht Wails es für die Titelleiste (Todo #2502).
mkdir -p build/testprogramm
name=$(sed -n 's/.*"productName": *"\([^"]*\)".*/\1/p' wails.json)
firma=$(sed -n 's/.*"companyName": *"\([^"]*\)".*/\1/p' wails.json)
komm=$(sed -n 's/.*"comments": *"\([^"]*\)".*/\1/p' wails.json)
rechte=$(sed -n 's/.*"copyright": *"\([^"]*\)".*/\1/p' wails.json)
res=build/testprogramm/res
rm -rf "$res"; mkdir -p "$res"
sed -e "s/{{\.Name}}/$name/g" -e "s/{{\.Info\.ProductVersion}}/$v_app/g" build/windows/wails.exe.manifest > "$res/manifest.xml"
trap 'rm -f rsrc_windows_amd64.syso' EXIT
cp build/windows/icon.ico "$res/icon.ico"
cat > "$res/winres.json" <<JSON
{
  "RT_GROUP_ICON": {"#3": {"0000": "icon.ico"}},
  "RT_MANIFEST": {"#1": {"0409": "manifest.xml"}},
  "RT_VERSION": {"#1": {"0000": {
    "fixed": {"file_version": "$v_app.0", "product_version": "$v_app.0"},
    "info": {"0409": {"ProductVersion": "$v_app", "CompanyName": "$firma", "FileDescription": "$name", "LegalCopyright": "$rechte", "ProductName": "$name", "Comments": "$komm"}}
  }}}
}
JSON
drun $ALS_ICH -e GOBIN=$ROOT/build/testprogramm/bin $IMG sh -c "go install github.com/tc-hib/go-winres@v0.3.3 && $ROOT/build/testprogramm/bin/go-winres make --in $res/winres.json --arch amd64 --out rsrc" || fehler "Windows-Ressource (Symbol, Manifest, Versionsinfo) konnte nicht erzeugt werden."
[ -s rsrc_windows_amd64.syso ] || fehler "Windows-Ressource fehlt nach go-winres."
drun -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 $IMG sh -c "go build -buildvcs=false -trimpath -ldflags '-s -w -H windowsgui' -tags desktop,production -o build/testprogramm/Raxoon.exe . && ls -l build/testprogramm/Raxoon.exe && go vet -buildvcs=false -tags desktop,production ./... && go test -c -o /dev/null ./internal/..." || fehler "Windows-Bau, go vet oder Testübersetzung fehlgeschlagen."
drun $IMG go version build/testprogramm/Raxoon.exe | grep -q "go$v_go\$" || fehler "Raxoon.exe wurde nicht mit Go $v_go gebaut."
rm -f rsrc_windows_amd64.syso
# Symbol-Prüfung: Die EXE muss Symbolgruppen enthalten, sonst zeigt Windows das Standard-Symbol.
drun -u "$(id -u):$(id -g)" $IMG sh -c "$ROOT/build/testprogramm/bin/go-winres extract --dir $res/extrakt build/testprogramm/Raxoon.exe" >/dev/null || fehler "Die EXE enthält keine Windows-Ressource (Symbol fehlt)."
{ ls "$res"/extrakt/* 2>/dev/null | grep -qi '\.ico$' && grep -q 'RT_MANIFEST' "$res"/extrakt/winres.json; } || fehler "Die EXE enthält kein Programmsymbol – Windows zeigt dann das Standard-Symbol (Todo #2291)."
# Wails lädt das Symbol der Titelleiste über die Nummer 3 (winc.AppIconID); ein Name wie „APP“ reicht nicht.
tr -d ' \n\r\t' < "$res"/extrakt/winres.json | grep -q '"RT_GROUP_ICON":{"#3":' || fehler "Das Programmsymbol liegt nicht unter der Nummer 3 – oben links in der Titelleiste bliebe es leer (Todo #2502)."
echo "Symbol (auch für die Titelleiste), Manifest und Versionsinfo sind in der EXE eingebettet"

schritt "7/7 Zentrale bauen (Linux)"
drun -e GOOS=linux -e GOARCH=amd64 -e CGO_ENABLED=0 $IMG sh -c "go build -buildvcs=false -trimpath -ldflags '-s -w -X main.version=$v_app' -o build/testprogramm/raxoon-zentrale ./cmd/raxoon-zentrale && go build -buildvcs=false -trimpath -ldflags '-s -w -X main.version=$v_app' -o build/testprogramm/raxoon-starter ./cmd/raxoon-starter && ls -l build/testprogramm/raxoon-zentrale build/testprogramm/raxoon-starter" || fehler "Die Zentrale lässt sich nicht bauen."
[ "$(drun $IMG go version build/testprogramm/raxoon-zentrale build/testprogramm/raxoon-starter | grep -c "go$v_go\$")" = 2 ] || fehler "Die Zentrale wurde nicht mit Go $v_go gebaut."
# Dasselbe Skript baut in der Release-Aktion das Server-Paket für GitHub.
drun $ALS_ICH $IMG tools/zentrale-release-paket.sh "$v_app" build/testprogramm/release-paket || fehler "Das Server-Paket der Zentrale lässt sich nicht zusammenstellen."
# Update-Paket: derselbe Schritt wie in der Release-Aktion, mit einem Wegwerfschlüssel. Der echte liegt nur bei GitHub.
drun $ALS_ICH $IMG sh -c '
	set -e
	v=$1; d=build/testprogramm/release-paket; k=$(mktemp -d)
	go run -buildvcs=false ./tools/updatepaket erzeugen $k >/dev/null
	geheim=$(tr -d "\r\n" < $k/raxoon-release-schluessel-GEHEIM.txt); pub=$(tr -d "\r\n" < $k/raxoon-release-schluessel-OEFFENTLICH.txt)
	rm -f $d/*.rxu
	soll_scheitern() { # <Meldung> <Befehl…>
		m=$1; shift
		if "$@" > $k/aus 2>&1; then echo "Kein Abbruch, erwartet: $m"; exit 1; fi
		grep -q "$m" $k/aus || { cat $k/aus; exit 1; }
		! grep -qF "$geheim" $k/aus || { echo "Der geheime Schlüssel steht in der Ausgabe."; exit 1; }
	}
	soll_scheitern "Secret RAXOON_RELEASE_KEY fehlt" tools/zentrale-update-paket.sh $v $d
	soll_scheitern "noch nicht im Programm\|passt nicht zum öffentlichen" env RAXOON_RELEASE_KEY=$geheim tools/zentrale-update-paket.sh $v $d
	soll_scheitern "nicht erlaubt" env GITHUB_ACTIONS=true RAXOON_TEST_UPDATE_KEY=$pub RAXOON_RELEASE_KEY=$geheim tools/zentrale-update-paket.sh $v $d
	ls $d/*.rxu 2>/dev/null && { echo "Trotz Abbruch liegt ein Paket da."; exit 1; }
	RAXOON_TEST_UPDATE_KEY=$pub RAXOON_RELEASE_KEY=$geheim tools/zentrale-update-paket.sh $v $d
	rm $d/*.rxu' sh "$v_app" || fehler "Das Update-Paket der Zentrale lässt sich nicht unterschreiben."
grep -q '^raxoon-update-pub:' internal/zentraleupdate/release.pub || printf '\nACHTUNG: Es ist noch kein öffentlicher Release-Schlüssel eingetragen (internal/zentraleupdate/release.pub). Eine Veröffentlichung bricht so ab.\n'

printf '\nALLES GRÜN: Version %s, Adressen unverändert, Bau und Tests in Ordnung.\n' "$v_app"
