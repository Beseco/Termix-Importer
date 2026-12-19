# Termix Explorer



## Arbeitsweise mit Klaus
- Der Projektplan steht in `PLAN.md`. Aufgaben dort abhaken bzw. den Status-Tag ändern.
- Größere Änderungen auf einem Branch `klaus/<kurzbeschreibung>`; Merge nach `main` nur nach Freigabe.
- Wenn ein Test durch den User nötig ist: konkrete Checkliste ausgeben und auf Antwort warten.

## Projektwissen
- **Technik:** Go 1.26 + Wails 2.17 + React/Vite (Fluent UI 2). Windows-Programm (`TermixExplorer.exe`); Quellcode liegt im Hauptordner (`app.go`, `internal/`, `frontend/`, `cmd/termix-sync`). Versionsnummer in `app.go` und `wails.json`.
- **Sprache:** Deutsch (Oberfläche, Doku, Commit-Nachrichten, Logbuch).
- **Alte Version:** Termix Importer 1.x (Python) wurde entfernt, liegt im Tag `v1-final`.
- **Releases** nur durch den Menschen: Tag `v2.*` pushen → GitHub-Action baut die EXE. Die Update-Adressen (`git.lrafs.net/beubl/Termix-Explorer`, GitHub `Beseco/Termix-Importer`) und die Versionsnummer nicht eigenmächtig ändern – laufende Explorer suchen dort. Tags nie selbst pushen.
- **git.lrafs.net** ist intern und von der Klaus-VM aus nicht erreichbar.
- **Frontend bauen:** `cd frontend && npm ci && npm run build`.
- **Go-Tests nur per Docker** (das Hauptpaket braucht Windows/WebKit und baut unter Linux nicht, nur `./internal/...`):
  `docker run --rm --volumes-from klaus -w /projects/termix-explorer golang:1.26 sh -c "mkdir -p frontend/dist && touch frontend/dist/index.html && go test ./internal/..."`
  `frontend/dist` danach nicht committen (steht in `.gitignore`).

### Windows-Bau vorab prüfen
Das Windows-Programm lässt sich auf der Test-VM ohne Windows und ohne cgo übersetzen (Wails nutzt WebView2). Vor jeder Veröffentlichung wiederholen; zuerst Frontend bauen (`cd frontend && npm ci --include=dev && npm run build`), damit `frontend/dist` echt eingebettet wird:
`docker run --rm --volumes-from klaus -w /projects/termix-explorer -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 golang:1.26 sh -c "go build -buildvcs=false -trimpath -ldflags '-s -w -H windowsgui' -tags desktop,production -o /tmp/te.exe . && ls -l /tmp/te.exe && go vet -buildvcs=false -tags desktop,production ./... && go test -c -o /dev/null ./internal/..."`
Stand 2026-12-19: EXE ca. 25,8 MB, `go vet` ohne Meldung. Das ersetzt nicht den echten Lauf auf Windows (Start, WebView2).
