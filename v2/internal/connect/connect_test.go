package connect

import (
	"fmt"
	"strings"
	"testing"
)

func TestSSHArgs(t *testing.T) {
	if got := fmt.Sprint(SSHArgs(Target{Address: "10.0.0.1", Port: 22, User: "root"})); got != "[root@10.0.0.1]" {
		t.Fatal(got)
	}
	if got := fmt.Sprint(SSHArgs(Target{Address: "srv", Port: 2222})); got != "[-p 2222 srv]" {
		t.Fatal(got)
	}
}

func TestRDPFile(t *testing.T) {
	f := RDPFile(Target{Address: "10.0.0.5", Port: 3390, User: "admin", Domain: "LRA", IgnoreTLS: true}, RDPOptions{Fullscreen: true})
	for _, want := range []string{"full address:s:10.0.0.5:3390\r\n", `username:s:LRA\admin`, "screen mode id:i:2", "authentication level:i:0"} {
		if !strings.Contains(f, want) {
			t.Fatalf("missing %q in\n%s", want, f)
		}
	}
	if strings.Contains(strings.ToLower(f), "password") {
		t.Fatal("rdp file must not contain a password")
	}
	g := RDPFile(Target{Address: "dc01", Port: 3389, User: "admin@lra.de", Domain: "LRA"}, RDPOptions{Width: 1280, Height: 720})
	if !strings.Contains(g, "full address:s:dc01\r\n") || !strings.Contains(g, "username:s:admin@lra.de") || !strings.Contains(g, "screen mode id:i:1") || !strings.Contains(g, "desktopwidth:i:1280") {
		t.Fatalf("upn/port/window handling:\n%s", g)
	}
}

func TestTerminalCommand(t *testing.T) {
	exe, args, console := TerminalCommand("auto", `C:\wt.exe`, `C:\ssh.exe`, "web 01", []string{"root@web"})
	if exe != `C:\wt.exe` || console || fmt.Sprint(args) != `[new-tab --title web 01 C:\ssh.exe root@web]` {
		t.Fatal(exe, args, console)
	}
	exe, args, console = TerminalCommand("auto", "", `C:\Program Files\ssh.exe`, "x", []string{"-p", "2222", "o'brien@h"})
	if exe != "powershell.exe" || !console || fmt.Sprint(args) != `[-NoLogo -NoExit -Command & 'C:\Program Files\ssh.exe' '-p' '2222' 'o''brien@h']` {
		t.Fatal(exe, args)
	}
	exe, args, _ = TerminalCommand("cmd", `C:\wt.exe`, "ssh", "x", []string{"h"})
	if exe != "cmd.exe" || fmt.Sprint(args) != "[/k ssh h]" {
		t.Fatal(exe, args)
	}
}
