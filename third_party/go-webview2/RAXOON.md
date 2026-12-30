# Angepasste Fassung für Raxoon

Kopie von `github.com/wailsapp/go-webview2` **v1.0.22** (MIT, siehe `LICENSE`), eingebunden über `replace` in der `go.mod` des Hauptordners.

Grund (Todo #2485): Das Original beendet das ganze Programm (`os.Exit(1)`), wenn WebView2 den Tastaturfokus ablehnt. Das kann passieren, während ein Dialog eines anderen Programms (Windows Hello) das Raxoon-Fenster sperrt. v1.0.23 verhält sich noch genauso.

Änderungen, nur in `pkg/edge`:
- `chromium.go`: `Focus()` meldet einen Fehler nur noch, statt das Programm zu beenden.
- `chromium.go`: neuer Haken `OnError`, damit Raxoon WebView2-Fehler ins Protokoll schreibt.
- `raxoon_focus_test.go`: Test dazu (nur Windows).

Weggelassen: `pkg/webview2` (wird weder von Wails noch von Raxoon benutzt).

Bei einem Wails-Update: prüfen, ob das Original das behoben hat. Dann Ordner, `replace` und die `COPY third_party`-Zeilen in den Dockerfiles entfernen; sonst die Kopie erneuern und die Änderungen übertragen.
