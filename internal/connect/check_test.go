package connect

import (
	"strings"
	"testing"
)

var terminals = []string{"auto", "", "wt", "powershell", "cmd"}

func TestCheckTargetRefuses(t *testing.T) {
	bad := []Target{{}, {Address: "-oProxyCommand=calc"}, {Address: "-v"}, {Address: "a%PATH%b"}}
	for _, a := range []string{"x;calc.exe", "srv&calc", "srv|calc", "srv>f", "srv<f", "srv^", "srv calc", `srv"`, "srv'",
		"srv\u2018", "srv\u2019", "srv\u201a", "srv\u201b", "srv$x", "srv`x", "srv(x)", "srv\n", "srv\x00", `srv\x`, "srv\uff02", "srv\xff", "ssh://srv"} {
		bad = append(bad, Target{Address: a})
	}
	for _, u := range []string{"-oProxyCommand=calc", "x -oProxyCommand=calc", "x;calc", "x&calc", "x|calc", "x<f", "x>f", "x^", "%PATH%", `x"`,
		"o'brien", "x`", "x$(calc)", "x\u2018;calc;\u2018", "x\u2019", "x\u201a", "x\u201b", "x\u201c", "x\t", "x\n", "x\u00a0y", "x\uff02"} {
		bad = append(bad, Target{Address: "srv", User: u})
	}
	for _, term := range terminals {
		for _, tg := range bad {
			if checkTarget(tg, term) == nil {
				t.Errorf("%q: %+q / %+q allowed", term, tg.Address, tg.User)
			}
			// The public entry point must stop before looking for ssh.exe.
			if err := OpenSSH(tg, Options{Terminal: term}); err == nil || strings.Contains(err.Error(), "OpenSSH-Client") {
				t.Errorf("%q: OpenSSH %+q / %+q: %v", term, tg.Address, tg.User, err)
			}
		}
	}
}

func TestCheckTargetAllows(t *testing.T) {
	good := []Target{{Address: "10.0.0.1", User: "root"}, {Address: "srv-01.lra_intern.de"}, {Address: "fe80::1"}, {Address: "[2001:db8::1]"},
		{Address: "müller-pc"}}
	for _, u := range []string{`LRA\admin`, "user@lra.de", "jörg.müller", "jo\u0308rg", "Max Muster", "svc_backup-1", "a+b"} {
		good = append(good, Target{Address: "srv", User: u})
	}
	for _, term := range terminals {
		for _, tg := range good {
			if err := checkTarget(tg, term); err != nil {
				t.Errorf("%q: %v", term, err)
			}
		}
		err := checkTarget(Target{Address: "fe80::1%12"}, term)
		if (err != nil) != (term == "cmd") {
			t.Errorf("IPv6 zone in %q: %v", term, err)
		}
	}
}

func TestWindowTitle(t *testing.T) {
	for name, want := range map[string]string{
		"web 01":          "web 01",
		"Jörg's PC (R&D)": "Jörg's PC (R&D)",
		"x;calc.exe":      "x calc.exe",
		`x\;calc"`:        "x  calc",
		"--help":          "help",
		"; -d x":          "d x",
		"a\nb\u202ec":     "a b c",
		"":                "srv",
		" ;-; ":           "srv",
	} {
		if got := windowTitle(Target{Name: name, Address: "srv"}); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestQuotePS(t *testing.T) {
	if got := quotePS("a'b\u2018c\u2019d\u201ae\u201bf"); got != "'a''b\u2018\u2018c\u2019\u2019d\u201a\u201ae\u201b\u201bf'" {
		t.Fatal(got)
	}
}
