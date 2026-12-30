//go:build windows

package edge

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// A refused focus must be reported and must not end the process (upstream: os.Exit).
func TestFocusErrorIsNotFatal(t *testing.T) {
	const eInvalidArg = 0x80070057
	vtbl := &_ICoreWebView2ControllerVtbl{
		MoveFocus: NewComProc(func(this, reason uintptr) uintptr { return eInvalidArg }),
	}
	e := NewChromium()
	e.Focus() // before the page exists: nothing to do
	e.controller = &ICoreWebView2Controller{vtbl: vtbl}

	var got error
	OnError = func(err error, fatal bool) {
		if fatal {
			t.Error("focus error reported as fatal")
		}
		got = err
	}
	defer func() { OnError = nil }()
	e.Focus()
	if !errors.Is(got, windows.Errno(eInvalidArg)) {
		t.Fatalf("got %v", got)
	}
}
