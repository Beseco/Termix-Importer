package main

import (
	"log"

	"github.com/wailsapp/go-webview2/pkg/edge"
)

func logWebviewErrors() {
	edge.OnError = func(err error, fatal bool) {
		if fatal {
			log.Printf("Fehler der Oberfläche (WebView2), Raxoon wird beendet: %v", err)
			return
		}
		log.Printf("Fehler der Oberfläche (WebView2), Raxoon läuft weiter: %v", err)
	}
}
