package rdphost

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestArgs(t *testing.T) {
	got := fmt.Sprint(Args(Options{Server: "admin-01.lra.lan", Port: 3389, User: `LRA\fb`, Width: 1600, Height: 900, Scale: 125}))
	want := "[server=admin-01.lra.lan port=3389 user=fb domain=LRA width=1600 height=900 scale=125]"
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	got = fmt.Sprint(Args(Options{Server: "h", User: "a@lra.de", Domain: "X", Window: true, Title: "Server 1"}))
	if got != "[server=h user=a@lra.de domain=X title=Server 1 window=1]" {
		t.Fatal(got)
	}
	for _, a := range Args(Options{Server: "h", User: "u"}) {
		if strings.Contains(strings.ToLower(a), "pass") {
			t.Fatal("password must never be on the command line")
		}
	}
}

// The embedded helper starts and can create the RDP control (no connection).
func TestHelperSelfTest(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "server=localhost", "selftest=1")
	cmd.Stdin = strings.NewReader("\n")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ClearTextPassword settable: True") {
		t.Fatalf("selftest: %v %s", err, out)
	}
	if st, _ := os.Stat(path); st == nil {
		t.Fatal("helper not extracted")
	}
}
