// Package connect opens SSH and RDP sessions to Termix hosts with the
// Windows tools: OpenSSH in Windows Terminal/PowerShell/cmd, and mstsc.
package connect

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	// "--": whatever follows is the destination, never an option.
	return append(args, "--", dest)
}

// RDPOptions control the session window.
type RDPOptions struct {
	Fullscreen    bool
	Width, Height int // window size in pixels (0 = mstsc default)
}

// RDPServer is the address as mstsc names it ("host" or "host:port").
func RDPServer(t Target) string {
	if t.Port > 0 && t.Port != 3389 {
		return fmt.Sprintf("%s:%d", t.Address, t.Port)
	}
	return t.Address
}

// RDPUser is the login name including the domain (DOMAIN\user).
func RDPUser(t Target) string {
	if t.Domain != "" && t.User != "" && !strings.ContainsAny(t.User, `\@`) {
		return t.Domain + `\` + t.User
	}
	return t.User
}

// RDPArgs are the mstsc arguments. mstsc is started with the address instead
// of an .rdp file: since the April 2026 Windows updates every unsigned .rdp
// file triggers the "Unknown remote connection" warning, a direct start does not.
func RDPArgs(t Target, o RDPOptions) []string {
	args := []string{"/v:" + RDPServer(t)}
	switch {
	case o.Fullscreen:
		args = append(args, "/f")
	case o.Width >= 200 && o.Height >= 200:
		args = append(args, fmt.Sprintf("/w:%d", o.Width), fmt.Sprintf("/h:%d", o.Height))
	}
	return args
}

// PrepareRDP makes mstsc pre-fill the username for this server, exactly like
// mstsc remembers it after a connection (HKCU Terminal Server Client\Servers).
func PrepareRDP(t Target) {
	if u := RDPUser(t); u != "" {
		setUsernameHint(RDPServer(t), u)
	}
}

// OpenRDP starts mstsc in its own window.
func OpenRDP(t Target, opt Options) error {
	if t.Address == "" {
		return errors.New("Host hat keine Adresse")
	}
	PrepareRDP(t)
	return start(exec.Command("mstsc.exe", RDPArgs(t, RDPOptions{Fullscreen: opt.RDPFullscreen})...), false)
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

// PowerShell treats the typographic single quotes like the straight one.
var psQuotes = strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019",
	"\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b")

func quotePS(s string) string { return "'" + psQuotes.Replace(s) + "'" }

func quoteAllPS(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = quotePS(s)
	}
	return out
}

// OpenSSH starts an interactive ssh session in a terminal window.
func OpenSSH(t Target, opt Options) error {
	if err := checkTarget(t, opt.Terminal); err != nil {
		return err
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
	exe, args, newConsole := TerminalCommand(opt.Terminal, wt, sshPath, windowTitle(t), SSHArgs(t))
	return start(exec.Command(exe, args...), newConsole)
}

// TargetFor derives address, port, user and domain of a host from the login
// Termix resolved for it (termix.Client.ResolveLogin).
func TargetFor(h termix.Host, login termix.Login) Target {
	user := login.User
	if user == "" {
		user = h.Username
	}
	t := Target{Name: h.Name, Address: h.IP, Port: h.Port, User: user}
	if h.ConnectionType == termix.RDP {
		// DNS name instead of IP: lets Windows use Kerberos, so the password we
		// hand over is accepted (see KerberosName).
		t.Address = KerberosName(h.IP)
		t.Domain, t.IgnoreTLS = login.Domain, h.RDPIgnoreCert
		if t.Port == 0 {
			t.Port = h.RDPPort
		}
	} else if t.Port == 0 {
		t.Port = h.SSHPort
	}
	return t
}

// Session opens the right external client for the host's connection type.
func Session(h termix.Host, login termix.Login, opt Options) error {
	t := TargetFor(h, login)
	switch h.ConnectionType {
	case termix.RDP:
		return OpenRDP(t, opt)
	case termix.SSH, "":
		return OpenSSH(t, opt)
	}
	return ErrUnsupported
}

// ErrUnsupported: the caller should fall back to the Termix web UI.
var ErrUnsupported = errors.New("Verbindungstyp wird nur im Termix-Webterminal unterstützt")
