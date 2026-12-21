package serversync

import (
	"context"
	"fmt"
	"io"
	"time"
)

// ServeOptions steuert die Laufschleife (Container "termix-sync" oder Zentrale).
type ServeOptions struct {
	Name     string // Bezeichnung im Protokoll, z. B. "termix-sync"
	Path     string // Profildatei, wird bei jedem Lauf neu gelesen
	Interval time.Duration
	Once     bool // nur ein Lauf, dann Ende (Rückgabe 2 bei Fehlern)
	Status   bool // Statuseintrag nach jedem Lauf schreiben
}

// Serve führt einen Lauf aus und danach alle Interval einen weiteren, bis ctx endet.
// Nach SIGTERM beginnt kein weiteres Profil; das laufende darf bis zu 30 s fertig werden.
func Serve(ctx context.Context, cfg Config, o ServeOptions, stdout io.Writer) int {
	log := func(format string, a ...any) {
		fmt.Fprintf(stdout, "%s "+format+"\n", append([]any{time.Now().Format("2006-01-02 15:04:05")}, a...)...)
	}
	runOnce := func() int {
		f, err := Load(o.Path) // re-read every run: changes need no restart
		if err != nil {
			log("Profile nicht lesbar: %v", err)
			return 1
		}
		log("Sync startet (%d Profile)", len(f.Profiles))
		done := make(chan int, 1)
		go func() {
			res := RunOnceDetailed(ctx, cfg, f, stdout)
			if o.Status {
				// A failing status write is only a warning; the result stays as it is.
				if err := WriteRunStatus(cfg, f, res); err != nil {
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

	log("%s: %s, alle %s", o.Name, o.Path, o.Interval)
	failed := runOnce()
	if o.Once {
		if failed > 0 {
			return 2
		}
		return 0
	}
	t := time.NewTicker(o.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			log("%s beendet", o.Name)
			return 0
		case <-t.C:
			runOnce()
		}
	}
}
