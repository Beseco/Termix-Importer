package main

import "testing"

func TestLocalClosedMessage(t *testing.T) {
	for code, want := range map[int]string{
		0:  "Sitzung beendet",
		1:  "Sitzung beendet (Exit-Code 1)",
		-1: "Sitzung beendet (Ende nicht lesbar)",
	} {
		if got := localClosedMessage(code); got != want {
			t.Errorf("%d: %q, want %q", code, got, want)
		}
	}
}

func TestLocalShellsNeverNil(t *testing.T) {
	// The UI iterates the list: outside Windows it is empty, not null.
	if (&App{}).LocalShells() == nil {
		t.Fatal("nil list")
	}
}

func TestTerminalCallsWithUnknownIDDoNothing(t *testing.T) {
	a := &App{sess: newSessions()}
	a.SSHWrite("nope", "x")
	a.SSHResize("nope", 80, 25)
	a.SSHClose("nope")
}
