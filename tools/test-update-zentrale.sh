#!/bin/sh
# Update der Zentrale mit echten Containern prüfen: 3.2 mit Daten -> 3.3 (Konsole) -> 3.4 (Update-Paket), abgelehnte
# Pakete, Rückweg auf 3.2 mit einer Sicherung, Rückkehr bei defekter Fassung und harter Abbruch mitten im Wechsel.
# Der Ablauf „raxoon“ lädt die Pakete so hoch, wie Raxoon es tut (central_update_test.go).
# Aufruf im Projektordner:  tools/test-update-zentrale.sh   Räumt danach auf.
# Die Abläufe laufen gleichzeitig, jeder in eigenem Container mit eigenem Unterordner im Test-Datenspeicher; zusammen knapp zwei Minuten.
# Die Zentralen laufen aus eigenen Images mit eigenem Datenspeicher, nie mit den Volumes von Klaus (sie schreiben nach /data).
set -eu
cd "$(dirname "$0")/.."
ROOT=$(pwd)
N=test-termix-explorer-update
ALT=${ALT:-20963fc}   # Stand 3.2.5, vor dem Starter
B=build/testprogramm/update-test
TOKEN=betreiber-test-token-1234
T0=$(date +%s)
HELFER=curlimages/curl:latest
weg() {
	c=$(docker ps -aq --filter "name=^$N-"); [ -z "$c" ] || docker rm -f -v $c >/dev/null 2>&1 || true
	docker volume rm $N >/dev/null 2>&1 || true
	docker network rm $N >/dev/null 2>&1 || true
	docker rmi $N:3.2 $N:3.3 $N:3.5 >/dev/null 2>&1 || true
	rm -rf "$B"
}
trap weg EXIT
weg
mkdir -p "$B/alt"

echo "== Bauen: 3.2 aus dem alten Stand, 3.3 bis 3.5 mit Wegwerfschlüssel"
git archive $ALT go.mod go.sum internal cmd tools app.go third_party | tar -x -C "$B/alt"
cat > "$B/bauen.sh" <<'S'
set -e
b=$1; wem=$2; trap 'chown -R $wem $b' EXIT
 k=$b/schluessel; mkdir -p $k
go run -buildvcs=false ./tools/updatepaket erzeugen $k >/dev/null
export RAXOON_TEST_UPDATE_KEY=$(tr -d '\r\n' < $k/raxoon-release-schluessel-OEFFENTLICH.txt)
RAXOON_RELEASE_KEY=$(tr -d '\r\n' < $k/raxoon-release-schluessel-GEHEIM.txt)
bau() { tools/zentrale-release-paket.sh $1 $b/$1 >/dev/null; RAXOON_RELEASE_KEY=$RAXOON_RELEASE_KEY tools/zentrale-update-paket.sh $1 $b/$1; }
(cd $b/alt && CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-X main.version=3.2.5" -o ../3.2/raxoon-zentrale ./cmd/raxoon-zentrale) & p1=$!
bau 3.3.0   # füllt den Zwischenspeicher für die beiden anderen
bau 3.4.0 & p2=$!
bau 3.5.0 & p3=$!
wait $p1; wait $p2; wait $p3
# Raxoon selbst (Hauptpaket) als Testprogramm unter Linux: updates.go ohne die Windows-eigene Zeile (siehe CLAUDE.md).
# Hier und nicht erst im Ablauf, sonst bremst das Übersetzen die übrigen Abläufe bis über ihre Zeitgrenzen.
touch /tmp/index.html; sed "s/syscall.SysProcAttr{[^}]*}/syscall.SysProcAttr{}/" updates.go > /tmp/updates.go
echo "{\"Replace\":{\"$PWD/updates.go\":\"/tmp/updates.go\",\"$PWD/frontend/dist/index.html\":\"/tmp/index.html\"}}" > /tmp/o.json
CGO_ENABLED=0 go test -c -overlay /tmp/o.json -o $b/raxoon.test .
cp $b/3.4.0/*.rxu $b/gut.rxu; cp $b/3.5.0/*.rxu $b/gut2.rxu; cp $b/3.3.0/*.rxu $b/alt.rxu
flags="-X termix-explorer/internal/zentraleupdate.testKey=$RAXOON_TEST_UPDATE_KEY"
go build -buildvcs=false -ldflags "$flags" -o $b/updatepaket ./tools/updatepaket
# Defekt: beendet sich sofort. Hängt: verändert die Datenbank und meldet sich nie.
mkdir -p $b/defekt $b/haengt
cat > $b/defekt/main.go <<'G'
package main
import "os"
func main() { os.WriteFile("/data/raxoon.db", []byte("zerstoert"), 0600); os.Exit(1) }
G
cat > $b/haengt/main.go <<'G'
package main
import ("os"; "time")
func main() { os.WriteFile("/data/raxoon.db", []byte("zerstoert"), 0600); os.WriteFile("/data/raxoon.db-journal", []byte("rest"), 0600); time.Sleep(time.Hour) }
G
for n in defekt haengt; do
	CGO_ENABLED=0 go build -buildvcs=false -o $b/$n/p $b/$n/main.go
	RAXOON_RELEASE_KEY=$RAXOON_RELEASE_KEY $b/updatepaket packen $b/$n/p 3.6.0 $b/$n; mv $b/$n/*.rxu $b/$n.rxu
done
# Verändert (ein Byte im Programm) und fremd (anderer Schlüssel)
cp $b/gut.rxu $b/veraendert.rxu; printf 'X' | dd of=$b/veraendert.rxu bs=1 seek=5000000 conv=notrunc 2>/dev/null
mkdir $b/fremd; unset RAXOON_TEST_UPDATE_KEY
$b/updatepaket erzeugen $b/fremd >/dev/null
go build -buildvcs=false -ldflags "-X termix-explorer/internal/zentraleupdate.testKey=$(cat $b/fremd/*OEFFENTLICH.txt | tr -d '\r\n')" -o $b/fremd/w ./tools/updatepaket
RAXOON_RELEASE_KEY=$(cat $b/fremd/*GEHEIM.txt | tr -d '\r\n') $b/fremd/w packen $b/defekt/p 3.9.0 $b/fremd >/dev/null; mv $b/fremd/*.rxu $b/fremd.rxu
mkdir -p $b/3.2/data && touch $b/3.2/data/.keep && cp $b/alt/tools/zentrale-paket/Dockerfile $b/3.2/
S
docker run --rm --volumes-from klaus --tmpfs /tmp:exec,mode=1777 -v test-termix-explorer-gocache:/root/.cache/go-build -v test-termix-explorer-gomod:/go/pkg/mod \
	-w "$ROOT" golang:1.26 sh "$B/bauen.sh" "$ROOT/$B" "$(id -u):$(id -g)" >"$B/bau.log" 2>&1 || { tail -30 "$B/bau.log"; exit 1; }
docker build -q -t $N:3.2 "$B/3.2" >/dev/null
for v in 3.3 3.5; do
	mkdir -p "$B/e$v" && tar -xzf "$B/$v.0/raxoon-zentrale-$v.0.tar.gz" -C "$B/e$v"
	docker build -q -t $N:$v "$B/e$v/raxoon-zentrale" >/dev/null
done

# Hilfen; $C ist der Container und zugleich der Datenspeicher des Ablaufs.
fehler() { echo "FEHLER ($C): $1"; docker logs $C 2>&1 | grep -v "Fingerabdruck\|SHA-256\|Exportdateien\|Team-Zug\|Testbau\|Anmeldeweg" | tail -${ZEILEN:-15}; exit 1; }
start() { # <Image>
	docker rm -f $C >/dev/null 2>&1 || true
	docker run -d --name $C --network $N --restart unless-stopped --read-only --cap-drop ALL --security-opt no-new-privileges --mount type=volume,src=$N,dst=/data,volume-subpath=$C \
		-e RAXOON_ADMIN_TOKEN=$TOKEN -e RAXOON_TEST_FRIST=15s $N:$1 >/dev/null
}
api() { # von außen, aus einem anderen Container
	p=$1; shift
	docker exec $N-helfer curl -ksS -m 5 -H "Authorization: Bearer $TOKEN" "$@" "https://$C:8443/api/v1/$p"
}
im_volumen() { docker exec -i -w /v/$C $N-helfer sh -c "$1"; }   # Arbeitsordner ist /data des Containers
laeuft() { # <Version> <Sekunden>
	bis=$(($(date +%s) + $2)); while [ $(date +%s) -le $bis ]; do
		case "$(api info 2>/dev/null || true)" in *"\"version\":\"$1\""*) return 0 ;; esac
		sleep 0.5
	done; fehler "Version $1 meldet sich nicht"
}
anlegen() { api folders -X POST -H 'Content-Type: application/json' -d '{"path":"Bestand"}' >/dev/null; daten "$1"; }
daten() { api folders | grep -q '"Bestand"' || fehler "Vorhandene Daten fehlen ($1)"; echo "   $1: Daten vorhanden"; }
protokoll() { docker logs $C 2>&1 | grep -q "$1" || fehler "Fehlt im Protokoll des Containers: $1"; }
audit() { api "audit?limit=5" | grep -q "$1" || { api "audit?limit=5" | head -c 1500; fehler "Kein Protokolleintrag: $1"; }; }
neustarts() { [ "$(docker inspect -f '{{.RestartCount}}' $C)" = 0 ] || fehler "Der Container ist neu gestartet"; }
einspielen() { im_volumen 'cat > upload.rxu' < "$B/$1"; docker exec $C /server update-einspielen /data/upload.rxu; }
abgelehnt() { # <Datei> <Meldung>
	if out=$(einspielen "$1" 2>&1); then fehler "$1 wurde angenommen"; fi
	echo "$out" | grep -q "$2" || fehler "$1: unerwartete Meldung: $out"
	echo "   $1 abgelehnt"
}

ablauf_update() {
	start 3.2; laeuft 3.2.5 20; anlegen 3.2.5
	start 3.3; laeuft 3.3.0 20; daten "3.3.0 über die Konsole"
	lief=$(docker inspect -f '{{.State.StartedAt}}' $C)
	abgelehnt veraendert.rxu "beschädigt oder wurde verändert"
	abgelehnt fremd.rxu "stammt nicht von uns"
	abgelehnt alt.rxu "nimmt nur neuere an"
	[ "$lief" = "$(docker inspect -f '{{.State.StartedAt}}' $C)" ] || fehler "Neustart trotz Ablehnung"
	audit 'über die Konsole abgelehnt'
	# Ein Paket, das erst der Starter ablehnt (an der Prüfung der Zentrale vorbei), steht auch im Protokoll.
	im_volumen 'cat > update/x && mv update/x update/neu.update' < "$B/fremd.rxu"
	i=0; until api "audit?limit=5" | grep -q 'Update abgelehnt: '; do i=$((i+1)); [ $i -lt 20 ] || fehler "Ablehnung des Starters fehlt im Protokoll"; sleep 1; done
	echo "   Ablehnungen stehen im Protokoll"
	laeuft 3.3.0 1
	einspielen gut.rxu; laeuft 3.4.0 60; daten "3.4.0 über das Update-Paket"
	audit '3.3.0 → 3.4.0, erfolgreich'; neustarts
	docker restart $C >/dev/null; laeuft 3.4.0 20
	docker exec $C /server benutzer-anlegen --ohne-passwort nach-update | grep -q angelegt || fehler "Befehle laufen nicht"
	start 3.3; laeuft 3.4.0 20; daten "3.4.0 bleibt bei neuem Container aus dem alten Image"
	start 3.5; laeuft 3.5.0 20; daten "3.5.0 aus dem neueren Image gewinnt"; protokoll "3.5.0 wird gestartet (aus dem Image)"
}
ablauf_defekt() { # <Paket>; die bisherige Fassung stammt selbst aus einem Paket
	start 3.3; laeuft 3.3.0 20; anlegen 3.3.0
	einspielen gut.rxu >/dev/null; laeuft 3.4.0 60
	einspielen $1.rxu >/dev/null
	i=0; until docker logs $C 2>&1 | grep -q "3.6.0 ist nicht richtig gestartet"; do i=$((i+1)); [ $i -lt 45 ] || fehler "keine Rückkehr"; sleep 1; done
	laeuft 3.4.0 20; daten "$1: zurück auf 3.4.0"; audit '3.4.0 → 3.6.0 gescheitert'
	sleep 4; neustarts; laeuft 3.4.0 1
}
ablauf_abbruch() { # hart beendet, während die neue Fassung die Datenbank schon verändert hat
	start 3.3; laeuft 3.3.0 20; anlegen 3.3.0
	einspielen haengt.rxu >/dev/null
	i=0; until im_volumen 'grep -q zerstoert raxoon.db'; do i=$((i+1)); [ $i -lt 20 ] || fehler "Probelauf beginnt nicht"; sleep 0.5; done
	docker kill -s KILL $C >/dev/null; docker start $C >/dev/null
	laeuft 3.3.0 30; daten "Abbruch im Probelauf: 3.3.0"; im_volumen 'grep -q "Das Update wurde unterbrochen" update/ergebnis.json' || fehler "Abbruch nicht erkannt"
}
ablauf_zeit() { # <Sekunden> nach der Annahme hart beendet: Es läuft immer eine ganze Fassung mit allen Daten
	start 3.3; laeuft 3.3.0 20; anlegen 3.3.0
	einspielen gut.rxu >/dev/null; sleep $1
	docker kill -s KILL $C >/dev/null; docker start $C >/dev/null
	i=0; v=; while [ -z "$v" ]; do v=$(api info 2>/dev/null | grep -o '3\.[34]\.0' || true); i=$((i+1)); [ $i -lt 60 ] || fehler "danach startet nichts"; sleep 0.5; done
	daten "Abbruch nach $1 s: $v"
	r=$(im_volumen 'ls update'); case "$r" in *wechsel.json*|*neu.update*) fehler "Reste: $r" ;; esac
}

ablauf_rueckweg() { # Zurück auf 3.2 mit der Sicherung, die dort vor dem Schritt auf 3.3 gespeichert wurde
	start 3.2; laeuft 3.2.5 20; anlegen 3.2.5
	docker exec -i $N-helfer curl -ksSf -m 20 -H "Authorization: Bearer $TOKEN" -o /v/$C/vorher.sqlite "https://$C:8443/api/v1/admin/backup"
	start 3.3; laeuft 3.3.0 20; daten "3.3.0 über die Konsole"
	api folders -X POST -H 'Content-Type: application/json' -d '{"path":"Nur-in-3.3"}' >/dev/null
	docker exec -i $N-helfer curl -ksSf -m 20 -H "Authorization: Bearer $TOKEN" -o /v/$C/neu.sqlite "https://$C:8443/api/v1/admin/backup"
	# 3.3 nimmt die Sicherung aus 3.2 an und stellt ihren Stand her
	spiele vorher.sqlite; daten "Sicherung aus 3.2 in 3.3 eingespielt"
	! api folders | grep -q Nur-in-3.3 || fehler "Neue Daten trotz Wiederherstellung"
	spiele neu.sqlite; api folders | grep -q Nur-in-3.3 || fehler "Sicherung aus 3.3 nicht eingespielt"
	docker rm -f $C >/dev/null; im_volumen 'rm -f raxoon.db raxoon.db-* && cp vorher.sqlite raxoon.db'
	start 3.2; laeuft 3.2.5 20; daten "zurück auf 3.2.5 mit der Sicherung"
	! api folders | grep -q Nur-in-3.3 || fehler "Stand aus 3.3 in 3.2"
	api folders -X POST -H 'Content-Type: application/json' -d '{"path":"Wieder-3.2"}' | grep -q '"id"' || fehler "3.2.5 nimmt nichts Neues an"
}
spiele() { docker exec $N-helfer curl -ksSf -m 20 -H "Authorization: Bearer $TOKEN" -F bestaetigung=WIEDERHERSTELLEN -F datei=@/v/$C/$1 "https://$C:8443/api/v1/admin/restore" >/dev/null || fehler "$1 nicht eingespielt"; }

ablauf_raxoon() { # Hochladen aus Raxoon mit central_update_test.go
	start 3.3; laeuft 3.3.0 20; anlegen 3.3.0
	json='Content-Type: application/json'
	api hosts -H "$json" -d '{"name":"bestand-server","ip":"192.0.2.1","folder":"Bestand"}' >/dev/null
	docker exec $C /server benutzer-anlegen --admin --ohne-passwort chef >/dev/null
	docker exec $C /server benutzer-anlegen --ohne-passwort kollege >/dev/null
	for n in chef kollege; do
		id=$(api users | grep -o "\"id\":[0-9]*,\"account\":\"$n\"" | grep -o '[0-9]*' | head -1)
		api "users/$id/password" -X PUT -H "$json" -d '{"password":"Startpasswort-1"}' >/dev/null
	done
	api grants -H "$json" -d "{\"groupId\":$(api groups | grep -o '{[^}]*Zentrale-Betreiber[^}]*' | grep -o '"id":[0-9]*' | cut -d: -f2),\"folder\":\"Bestand\",\"perm\":\"connect\"}" >/dev/null
	docker run --rm --name $C-client --network $N -e RAXOON_UPDATE_ZENTRALE=https://$C:8443 -e RAXOON_UPDATE_PAKETE="$ROOT/$B" --volumes-from klaus \
		-w "$ROOT" golang:1.26 "$B/raxoon.test" -test.v -test.run CentralUpdate || fehler "Hochladen aus Raxoon"
	neustarts
}

docker network create $N >/dev/null
docker volume create $N >/dev/null
docker run --rm -u 0 -v $N:/v --entrypoint chown $HELFER 65532 /v
docker run -d --name $N-helfer --network $N -u 65532 -v $N:/v --entrypoint sleep $HELFER 900 >/dev/null
echo "== Abläufe ($(($(date +%s) - T0)) s)"
C=$N; ! docker run --rm --entrypoint sh $N:3.3 -c true 2>/dev/null || fehler "Das Image enthält eine Shell"
case "$(docker inspect -f '{{.Config.User}}' $N:3.3)" in nonroot*|65532*) ;; *) fehler "Das Image läuft als root" ;; esac
(C=$N-vorab; docker exec $N-helfer mkdir -p /v/$C; start 3.3; laeuft 3.3.0 20)   # Klappt schon das nicht, lohnen die Abläufe nicht.
pids=
# NUR=<Teil des Namens> beschränkt auf einzelne Abläufe (zur Fehlersuche).
los() { n=$1; shift; case "$n" in *"${NUR:-}"*) ;; *) return 0 ;; esac; (C=$N-$n; docker exec $N-helfer mkdir -p /v/$C; "$@") >"$B/$n.log" 2>&1 & pids="$pids $!:$n"; }
los update ablauf_update
los raxoon ablauf_raxoon
los rueckweg ablauf_rueckweg
los defekt ablauf_defekt defekt
los haengt ablauf_defekt haengt
for n in 1 2 3; do los abbruch-$n ablauf_abbruch; done
for t in 0.3 1 2 3 4.5 6 8 11; do los "zeit-$t" ablauf_zeit $t; done
schlecht=
for p in $pids; do
	wait ${p%%:*} && e=ok || { e=FEHLER; schlecht=1; }
	echo "-- ${p#*:}: $e"; cat "$B/${p#*:}.log"
done
[ -z "$schlecht" ] || exit 1
echo "Update der Zentrale im Container: ok ($(($(date +%s) - T0)) s)"
