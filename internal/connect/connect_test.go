package connect

import (
	"fmt"
	"testing"
)

func TestSSHArgs(t *testing.T) {
	if got := fmt.Sprint(SSHArgs(Target{Address: "10.0.0.1", Port: 22, User: "root"})); got != "[-- root@10.0.0.1]" {
		t.Fatal(got)
	}
	if got := fmt.Sprint(SSHArgs(Target{Address: "srv", Port: 2222})); got != "[-p 2222 -- srv]" {
		t.Fatal(got)
	}
}

func TestRDPArgs(t *testing.T) {
	tg := Target{Address: "10.0.0.5", Port: 3390, User: "admin", Domain: "LRA"}
	if got := fmt.Sprint(RDPArgs(tg, RDPOptions{Fullscreen: true})); got != "[/v:10.0.0.5:3390 /f]" {
		t.Fatal(got)
	}
	if got := fmt.Sprint(RDPArgs(Target{Address: "dc01", Port: 3389}, RDPOptions{Width: 1280, Height: 720})); got != "[/v:dc01 /w:1280 /h:720]" {
		t.Fatal(got)
	}
	if got := fmt.Sprint(RDPArgs(Target{Address: "dc01"}, RDPOptions{Width: 10, Height: 10})); got != "[/v:dc01]" {
		t.Fatal(got)
	}
	if RDPUser(tg) != `LRA\admin` || RDPUser(Target{User: "a@lra.de", Domain: "LRA"}) != "a@lra.de" {
		t.Fatal(RDPUser(tg))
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
