package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
)

// logName is the program log in the data folder (%APPDATA%\Raxoon). Never write secrets to it.
const logName = "raxoon.log"

const maxLogSize = 1 << 20

// openLog sends the program log and the text of a crash to raxoon.log: a
// Windows program has no console, so without it a crash leaves no trace.
// "normal beendet" missing at the end means Raxoon was ended by an error.
// A log that cannot be opened never keeps Raxoon from starting.
func openLog(dir string) func() {
	path := filepath.Join(dir, logName)
	if st, err := os.Stat(path); err == nil && st.Size() > maxLogSize {
		_ = os.Rename(path, path+".1") // replaces the older one
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return func() {}
	}
	log.SetOutput(f)
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	logWebviewErrors()
	log.Printf("Raxoon %s gestartet", Version)
	return func() {
		log.SetOutput(io.Discard)
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = f.Close()
	}
}
