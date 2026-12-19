package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"termix-explorer/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	st, err := store.Open()
	if err != nil {
		fatal(err)
	}

	if len(os.Args) > 1 {
		os.Exit(runCLI(st, os.Args[1:]))
	}

	app := NewApp(st)
	// Test mode (own data directory): own browser storage too, so favourites
	// and recents of tests never mix with the real profile.
	webviewData := ""
	if os.Getenv("TERMIX_EXPLORER_HOME") != "" {
		webviewData = filepath.Join(st.Dir, "webview")
	}
	err = wails.Run(&options.App{
		Title:     "Termix Explorer",
		Width:     1360,
		Height:    860,
		MinWidth:  1000,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 243, G: 243, B: 243, A: 255},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		// Files dropped from Windows Explorer arrive with their paths (upload in the "Dateien" tab).
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Bind:        []interface{}{app},
		// No Mica/translucency: a translucent window has no redirection surface,
		// and the embedded Remote Desktop window (classic Win32) would not be drawn.
		Windows: &windows.Options{
			Theme:               windows.SystemDefault,
			WebviewUserDataPath: webviewData,
		},
	})
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	attachConsole()
	fmt.Fprintln(os.Stderr, "Fehler:", err)
	os.Exit(1)
}
