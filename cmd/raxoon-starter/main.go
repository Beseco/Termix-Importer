//go:build linux

// raxoon-starter ist der erste Prozess im Container der Zentrale (/server). Er startet die höchste bewährte Fassung
// aus dem Datenvolumen, sonst die aus dem Image, und führt den Wechsel auf ein neues Update-Paket mit Rückweg durch.
// Mit Argumenten (docker compose exec … /server benutzer-anlegen) führt er den Befehl mit derselben Fassung aus.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"termix-explorer/internal/zentraleupdate"
)

// version ist die des Programms im selben Image, beim Bauen gesetzt wie dort (-X main.version=…).
var version = ""

func main() {
	log.SetPrefix("Starter: ")
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	s := newStarter("/data", "/raxoon-zentrale", version)
	key, err := zentraleupdate.Key()
	if err != nil {
		log.Printf("Hinweis: %v", err)
	}
	s.key = key
	if d, err := time.ParseDuration(os.Getenv("RAXOON_TEST_FRIST")); err == nil && zentraleupdate.TestBuild() {
		s.trialLimit = d // nur in Testbauten, damit Prüfungen nicht die volle Zeit warten
	}
	if len(os.Args) > 1 {
		log.Print(s.command(os.Args))
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	code := s.run(ctx)
	stop()
	os.Exit(code)
}
