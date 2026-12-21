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
	// Ziel „Zentrale“: ZENTRALE_URL gesetzt. Sonst Termix (bisheriges Verhalten).
	var central *serversync.CentralTarget
	if env("ZENTRALE_URL", "") != "" {
		token := env("ZENTRALE_TOKEN", "")
		if f := env("ZENTRALE_TOKEN_FILE", ""); token == "" && f != "" {
			b, err := os.ReadFile(f)
			if err != nil {
				fmt.Fprintf(stderr, "ZENTRALE_TOKEN_FILE nicht lesbar: %v\n", err)
				return 1
			}
			token = strings.TrimSpace(string(b))
		}
		central = &serversync.CentralTarget{URL: env("ZENTRALE_URL", ""), Token: token, Fingerprint: env("ZENTRALE_FINGERPRINT", "")}
		if err := central.Validate(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		cfg.Central = central
	} else if cfg.TermixURL == "" || cfg.APIKey == "" {
		fmt.Fprintln(stderr, "TERMIX_URL und TERMIX_API_KEY müssen gesetzt sein (oder ZENTRALE_URL, ZENTRALE_TOKEN und ZENTRALE_FINGERPRINT für die Zentrale)")
		return 1
	}

	log := func(format string, a ...any) {
		fmt.Fprintf(stdout, "%s "+format+"\n", append([]any{time.Now().Format("2006-01-02 15:04:05")}, a...)...)
	}
	if central != nil {
		log("Ziel: Zentrale %s", central.URL)
		if err := central.Test(); err != nil {
			log("WARNUNG – Zentrale nicht nutzbar: %v", err)
		}
	} else if !cfg.VerifySSL {
		log("WARNUNG – TERMIX_VERIFY_SSL=false: Zertifikat von Termix wird nicht geprüft")
	}
	return serversync.Serve(ctx, cfg, serversync.ServeOptions{Name: "termix-sync", Path: path, Interval: interval, Once: once, Status: statusOn}, stdout)
}
