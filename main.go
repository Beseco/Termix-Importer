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

	"termix-explorer/internal/localshell"
	"termix-explorer/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// The administrator part of a local console: before anything else, it runs with elevated rights.
	if len(os.Args) > 1 && os.Args[1] == localshell.AdminArg {
		os.Exit(localshell.RunAdminHelper(os.Args[2:]))
	}
	st, err := store.Open()
	if err != nil {
		fatal(err)
	}

	// Transition from Termix Explorer: an old version replaced itself by this program in the old folder.
	if len(os.Args) == 1 && store.Env("HOME") == "" && moveFromLegacyInstall() {
		return
	}
	if len(os.Args) > 1 {
		os.Exit(runCLI(st, os.Args[1:]))
	}

	defer openLog(st.Dir)()
	app := NewApp(st)
	// Test mode (own data directory): own browser storage too, so favourites
	// and recents of tests never mix with the real profile.
	// The browser data lives in the data folder (independent of the EXE name, so it survives the rename).
	webviewData := filepath.Join(st.Dir, "webview")
	err = wails.Run(&options.App{
		Title:     "Raxoon",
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
