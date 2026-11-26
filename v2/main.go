package main

import (
	"embed"
	"fmt"
	"os"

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
	err = wails.Run(&options.App{
		Title:     "Termix Explorer",
		Width:     1360,
		Height:    860,
		MinWidth:  1000,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.Mica,
			Theme:                windows.SystemDefault,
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
