// Package connect opens SSH and RDP sessions to Termix hosts with the
// Windows tools: OpenSSH in Windows Terminal/PowerShell/cmd, and mstsc.
package connect

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"termix-explorer/internal/termix"
)

// Options come from the app settings.
type Options struct {
	Terminal      string // auto | wt | powershell | cmd
	RDPFullscreen bool
}

// Target is what is needed to open a session.
type Target struct {
	Name      string
	Address   string
	Port      int
	User      string // SSH user or RDP user (without domain)
	Domain    string // RDP only
	IgnoreTLS bool   // RDP: don't warn about certificate errors
}

// SSHArgs returns the ssh.exe arguments for a target.
func SSHArgs(t Target) []string {
	args := []string{}
	if t.Port > 0 && t.Port != 22 {
		args = append(args, "-p", fmt.Sprint(t.Port))
	}
	dest := t.Address
	if t.User != "" {
		dest = t.User + "@" + t.Address
	}
	return append(args, dest)
}

// RDPFile returns the content of an .rdp file for mstsc. It never contains
// a password — mstsc asks for it (and can remember it in Windows).
func RDPFile(t Target, fullscreen bool) string {
	addr := t.Address
	if t.Port > 0 && t.Port != 3389 {
		addr = fmt.Sprintf("%s:%d", t.Address, t.Port)
	}
	user := t.User
	if t.Domain != "" && user != "" && !strings.ContainsAny(user, `\@`) {
		user = t.Domain + `\` + user
	}
	mode := 1
	if fullscreen {
		mode = 2
	}
	auth := 2 // warn on certificate problems
	if t.IgnoreTLS {
		auth = 0
	}
	lines := []string{
		"full address:s:" + addr,
		fmt.Sprintf("screen mode id:i:%d", mode),
		"use multimon:i:0",
		"desktopwidth:i:1600",
		"desktopheight:i:900",
		"session bpp:i:32",
		"smart sizing:i:1",
		"dynamic resolution:i:1",
		"redirectclipboard:i:1",
		"redirectprinters:i:0",
		"audiomode:i:0",
		fmt.Sprintf("authentication level:i:%d", auth),
		"prompt for credentials:i:0",
		"enablecredsspsupport:i:1",
	}
	if user != "" {
		lines = append(lines, "username:s:"+user)
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// OpenRDP writes an .rdp file to the temp folder and starts mstsc with it.
func OpenRDP(t Target, opt Options) error {
	if t.Address == "" {
		return errors.New("Host hat keine Adresse")
	}
	dir := filepath.Join(os.TempDir(), "TermixExplorer")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := unsafeName.ReplaceAllString(t.Name, "_")
	if name == "" {
		name = "host"
	}
	path := filepath.Join(dir, name+".rdp")
	if err := os.WriteFile(path, []byte(RDPFile(t, opt.RDPFullscreen)), 0o600); err != nil {
		return err
	}
	return start(exec.Command("mstsc.exe", path), false)
}

func findSSH() (string, error) {
	if p, err := exec.LookPath("ssh.exe"); err == nil {
		return p, nil
	}
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", errors.New("OpenSSH-Client nicht gefunden — unter Einstellungen → Apps → Optionale Features „OpenSSH-Client“ hinzufügen")
}

// TerminalCommand builds the command that opens ssh in the chosen terminal.
// wtPath is "" when Windows Terminal is not installed.
func TerminalCommand(terminal, wtPath, sshPath, title string, sshArgs []string) (string, []string, bool) {
	switch {
	case (terminal == "auto" || terminal == "" || terminal == "wt") && wtPath != "":
		return wtPath, append([]string{"new-tab", "--title", title, sshPath}, sshArgs...), false
	case terminal == "cmd":
		return "cmd.exe", append([]string{"/k", sshPath}, sshArgs...), true
	default: // powershell, or auto without Windows Terminal
		return "powershell.exe", append([]string{"-NoLogo", "-NoExit", "-Command", "&", quotePS(sshPath)}, quoteAllPS(sshArgs)...), true
	}
}

func quotePS(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func quoteAllPS(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = quotePS(s)
	}
	return out
}

// OpenSSH starts an interactive ssh session in a terminal window.
func OpenSSH(t Target, opt Options) error {
	if t.Address == "" {
		return errors.New("Host hat keine Adresse")
	}
	sshPath, err := findSSH()
	if err != nil {
		return err
	}
	wt := ""
	if opt.Terminal == "auto" || opt.Terminal == "" || opt.Terminal == "wt" {
		if p, err := exec.LookPath("wt.exe"); err == nil {
			wt = p
		} else if opt.Terminal == "wt" {
			return errors.New("Windows Terminal ist nicht installiert — in den Einstellungen ein anderes Terminal wählen")
		}
	}
	title := t.Name
	if title == "" {
		title = t.Address
	}
	exe, args, newConsole := TerminalCommand(opt.Terminal, wt, sshPath, title, SSHArgs(t))
	return start(exec.Command(exe, args...), newConsole)
}

// Session opens the right client for the host's connection type. creds maps
// Termix credential ids to their usernames (for hosts using a credential).
func Session(h termix.Host, credUsers map[int]string, opt Options) error {
	user := h.Username
	if h.AuthType == "credential" && credUsers[h.CredentialID] != "" {
		user = credUsers[h.CredentialID]
	}
	switch h.ConnectionType {
	case termix.RDP:
		rdpUser := h.RDPUser
		if rdpUser == "" {
			rdpUser = user
		}
		port := h.Port
		if port == 0 {
			port = h.RDPPort
		}
		return OpenRDP(Target{Name: h.Name, Address: h.IP, Port: port, User: rdpUser, Domain: h.RDPDomain, IgnoreTLS: h.RDPIgnoreCert}, opt)
	case termix.SSH, "":
		port := h.Port
		if port == 0 {
			port = h.SSHPort
		}
		return OpenSSH(Target{Name: h.Name, Address: h.IP, Port: port, User: user}, opt)
	}
	return ErrUnsupported
}

// ErrUnsupported: the caller should fall back to the Termix web UI.
var ErrUnsupported = errors.New("Verbindungstyp wird nur im Termix-Webterminal unterstützt")
