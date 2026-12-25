package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/store"
)

const usage = `Raxoon %s

Aufruf:
  Raxoon.exe                      startet die Oberfläche
  Raxoon.exe sync <Profil> [-dry-run] [-delete-orphans]
  Raxoon.exe profiles             listet die Sync-Profile

Exit-Codes: 0 = ok, 1 = Fehler, 2 = Sync mit Teilfehlern
`

// runCLI handles headless use, e.g. from the Windows Task Scheduler.
func runCLI(st *store.Store, args []string) int {
	attachConsole()
	switch args[0] {
	case "profiles":
		ps, err := st.Profiles()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Fehler:", err)
			return 1
		}
		for _, p := range ps {
			last := p.LastRun
			if last == "" {
				last = "nie"
			}
			fmt.Printf("%-30s %-8s letzter Sync: %s\n", p.Name, p.SourceType, last)
		}
		return 0
	case "sync":
		return cliSync(st, args[1:])
	default:
		fmt.Printf(usage, Version)
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" || args[0] == "/?" {
			return 0
		}
		return 1
	}
}

func cliSync(st *store.Store, args []string) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "nur anzeigen, nichts ändern")
	del := fs.Bool("delete-orphans", false, "in der Quelle entfernte Hosts löschen (nur bei Profil-Einstellung 'löschen')")
	// Allow the profile name before or after the flags.
	var name string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if name == "" && fs.NArg() > 0 {
		name = fs.Arg(0)
	}
	if name == "" {
		fmt.Fprintln(os.Stderr, "Profilname fehlt. Verfügbare Profile: Raxoon.exe profiles")
		return 1
	}
	p, err := st.Profile(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		return 1
	}
	progress := func(msg string, done, total int) {
		if total > 0 {
			fmt.Printf("  %s %d/%d\n", msg, done, total)
		} else {
			fmt.Println("  " + msg)
		}
	}
	target, err := cliTarget(st)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		_ = st.AddHistory(store.RunRecord{Profile: p.Name, Trigger: "cli", Failed: 1, Errors: []string{err.Error()}})
		return 1
	}
	fmt.Println("Ziel:", target.name)
	plan, err := previewSync(context.Background(), st, p, target, progress)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		_ = st.AddHistory(store.RunRecord{Profile: p.Name, Trigger: "cli", Failed: 1, Errors: []string{err.Error()}})
		return 1
	}
	fmt.Printf("Plan für %q: %d neu, %d ändern, %d entfernt in Quelle, %d unverändert\n",
		p.Name, plan.Counts[engine.Create], plan.Counts[engine.Update], plan.Counts[engine.Orphan], plan.Counts[engine.Unchanged])
	for _, it := range plan.Items {
		switch it.Action {
		case engine.Create:
			fmt.Printf("  + %s (%s) → %s\n", it.Desired.Name, it.Desired.IP, it.Desired.Folder)
		case engine.Update:
			var ch []string
			for _, c := range it.Changes {
				ch = append(ch, fmt.Sprintf("%s: %q → %q", c.Field, c.Old, c.New))
			}
			fmt.Printf("  ~ %s: %s\n", it.Existing.Name, strings.Join(ch, ", "))
		case engine.Orphan:
			fmt.Printf("  ? %s (%s) nicht mehr in der Quelle\n", it.Existing.Name, it.Existing.IP)
		}
	}
	if *dry {
		fmt.Println("Testlauf — keine Änderungen.")
		return 0
	}
	rec, err := runSync(st, p, plan, target, *del, "cli", progress)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		return 1
	}
	fmt.Printf("Fertig in %s: %d angelegt, %d aktualisiert, %d gelöscht, %d geteilt, %d Fehler\n",
		rec.Duration, rec.Created, rec.Updated, rec.Deleted, rec.Shared, rec.Failed)
	for _, e := range rec.Errors {
		fmt.Println("  ! " + e)
	}
	if rec.Failed > 0 {
		return 2
	}
	return 0
}
