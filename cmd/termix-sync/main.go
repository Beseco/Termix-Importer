// Command termix-sync runs the Termix Explorer sync profiles on a server
// (Docker): one run at start, then every SYNC_INTERVAL. Configuration comes
// from the environment, profiles from the file exported by the Explorer.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"termix-explorer/internal/serversync"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := run(ctx, os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is main without process globals (testable): settings come from getenv,
// output goes to stdout/stderr, ctx ends the continuous mode.
func run(ctx context.Context, getenv func(string) string, stdout, stderr io.Writer) int {
	env := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}
	cfg := serversync.Config{
		TermixURL: env("TERMIX_URL", ""),
		APIKey:    env("TERMIX_API_KEY", ""),
		VerifySSL: !strings.EqualFold(env("TERMIX_VERIFY_SSL", "true"), "false"),
		DataDir:   env("SYNC_DATA", "/data"),
		Getenv:    getenv,
	}
	path := env("SYNC_CONFIG", "/config/profiles.json")
	once := env("SYNC_ONCE", "") == "1"
	interval, err := time.ParseDuration(env("SYNC_INTERVAL", "15m"))
	if err != nil || interval < time.Minute {
		fmt.Fprintln(stderr, "SYNC_INTERVAL ungültig (z. B. 15m, mindestens 1m)")
		return 1
	}
	statusOn := env("SYNC_STATUS", "1") != "0"
	if cfg.TermixURL == "" || cfg.APIKey == "" {
		fmt.Fprintln(stderr, "TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein")
		return 1
	}

	log := func(format string, a ...any) {
		fmt.Fprintf(stdout, "%s "+format+"\n", append([]any{time.Now().Format("2006-01-02 15:04:05")}, a...)...)
	}
	if !cfg.VerifySSL {
		log("WARNUNG – TERMIX_VERIFY_SSL=false: Zertifikat von Termix wird nicht geprüft")
	}
	runOnce := func() int {
		f, err := serversync.Load(path) // re-read every run: changes need no restart
		if err != nil {
			log("Profile nicht lesbar: %v", err)
			return 1
		}
		log("Sync startet (%d Profile)", len(f.Profiles))
		// After SIGTERM no further profile starts; the running one may finish
		// (up to 30 s – the compose example sets stop_grace_period accordingly).
		done := make(chan int, 1)
		go func() {
			res := serversync.RunOnceDetailed(ctx, cfg, f, stdout)
			if statusOn {
				// A failing status write is only a warning; the result stays as it is.
				if err := serversync.WriteRunStatus(cfg, f, res); err != nil {
					log("WARNUNG – Statuseintrag nicht geschrieben: %v", err)
				}
			}
			done <- res.Failed
		}()
		select {
		case n := <-done:
			return n
		case <-ctx.Done():
			select {
			case n := <-done:
				return n
			case <-time.After(30 * time.Second):
				log("Beendet während eines Laufs")
				return 1
			}
		}
	}

	log("termix-sync: %s, alle %s", path, interval)
	failed := runOnce()
	if once {
		if failed > 0 {
			return 2
		}
		return 0
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			log("termix-sync beendet")
			return 0
		case <-t.C:
			runOnce()
		}
	}
}
