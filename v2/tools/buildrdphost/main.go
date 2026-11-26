// buildrdphost compiles internal/rdphost/host.cs with the C# compiler that
// ships with the .NET Framework on every Windows 10/11 (no SDK needed):
//
//	go generate ./internal/rdphost
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	csc := filepath.Join(os.Getenv("WINDIR"), `Microsoft.NET\Framework64\v4.0.30319\csc.exe`)
	if _, err := os.Stat(csc); err != nil {
		fmt.Fprintln(os.Stderr, "csc.exe nicht gefunden:", csc)
		os.Exit(1)
	}
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	cmd := exec.Command(csc, "/nologo", "/target:winexe", "/optimize+",
		"/out:"+filepath.Join(dir, "TermixRdpHost.exe"),
		"/r:System.Windows.Forms.dll", "/r:System.Drawing.dll",
		// WinRT for Windows Hello — metadata that ships with Windows itself.
		"/r:"+filepath.Join(os.Getenv("WINDIR"), `System32\WinMetadata\Windows.Security.winmd`),
		"/r:"+filepath.Join(os.Getenv("WINDIR"), `System32\WinMetadata\Windows.Foundation.winmd`),
		"/r:"+filepath.Join(filepath.Dir(csc), "System.Runtime.dll"),
		"/nowarn:1701",
		filepath.Join(dir, "host.cs"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}
