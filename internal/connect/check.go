package connect

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Name, address and user come from Termix, i.e. from anyone who may edit hosts
// there. On the way to ssh.exe they pass a terminal that gives some characters
// a meaning of their own (wt: ";", cmd: "& | < > ^ %", PowerShell: quotes), and
// none of the three has an escaping that is safe for all of them. So only known
// harmless characters get through.

const (
	addressExtra = ".-_:%[]"
	// No "'" (o'brien) either: ssh itself refuses it in user names since
	// OpenSSH 9.6. The built-in SSH tab does not have these limits.
	userExtra = ` ._-\@+/:=,~#`
)

// checkTarget refuses targets that could start something other than the ssh
// session. terminal is the terminal setting (see Options).
func checkTarget(t Target, terminal string) error {
	if t.Address == "" {
		return errors.New("Host hat keine Adresse")
	}
	if strings.HasPrefix(t.Address, "-") {
		return refused("Die Adresse", t.Address, "beginnt mit „-“")
	}
	if r, bad := firstBad(t.Address, addressExtra); bad {
		return refused("Die Adresse", t.Address, "enthält das unzulässige Zeichen "+showRune(r))
	}
	// "%" separates the zone of an IPv6 address (fe80::1%12). Two of them, or
	// any in cmd, could be expanded as an environment variable.
	if n := strings.Count(t.Address, "%"); n > 1 || n > 0 && terminal == "cmd" {
		return refused("Die Adresse", t.Address, "enthält das hier unzulässige Zeichen „%“")
	}
	if strings.HasPrefix(t.User, "-") || strings.Contains(t.User, " -") {
		return refused("Der Benutzername", t.User, "enthält ein „-“ am Anfang oder nach einem Leerzeichen")
	}
	if r, bad := firstBad(t.User, userExtra); bad {
		return refused("Der Benutzername", t.User, "enthält das unzulässige Zeichen "+showRune(r))
	}
	return nil
}

// firstBad returns the first character that is neither a letter, a digit nor
// listed in extra. Marks are the dots of decomposed umlauts.
func firstBad(s, extra string) (rune, bool) {
	for _, r := range s {
		if r == unicode.ReplacementChar || !unicode.In(r, unicode.L, unicode.Nd, unicode.M) && !strings.ContainsRune(extra, r) {
			return r, true
		}
	}
	return 0, false
}

func showRune(r rune) string {
	if unicode.IsPrint(r) && r != ' ' {
		return fmt.Sprintf("„%c“", r)
	}
	if r == ' ' {
		return "Leerzeichen"
	}
	return fmt.Sprintf("U+%04X", r)
}

func refused(what, value, why string) error {
	return fmt.Errorf("%s %q %s. Zur Sicherheit wird kein Terminal-Fenster geöffnet — bitte den Host in Termix prüfen oder die Verbindung im Explorer-Tab öffnen", what, value, why)
}

// windowTitle makes the host name safe as a Windows Terminal tab title. It is
// only decoration, so it is cleaned instead of refused.
func windowTitle(t Target) string {
	s := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`;"\`, r) || !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, t.Name)
	s = strings.TrimSpace(strings.TrimLeft(s, " -"))
	if s == "" {
		return t.Address
	}
	return s
}
