// Package sshterm runs interactive SSH sessions for the embedded terminal.
// Output goes to a callback; the UI feeds keystrokes and resizes back in.
package sshterm

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Error codes the UI reacts to (returned as "<code>: message").
const (
	CodeAuth        = "auth-required"   // ask for a password and retry
	CodeHostUnknown = "hostkey-unknown" // ask to trust the fingerprint and retry
	CodeHostChanged = "hostkey-changed" // refuse — possible MITM

	// SSH agent (Bitwarden): shown with a "try again" button.
	CodeAgentMissing  = "agent-missing"  // pipe cannot be opened: Bitwarden not running
	CodeAgentLocked   = "agent-locked"   // agent reachable but offers no keys: locked
	CodeAgentRejected = "agent-rejected" // the server refused all keys of the agent
)

// IsAgentCode reports whether code is one of the SSH agent problems.
func IsAgentCode(code string) bool {
	return code == CodeAgentMissing || code == CodeAgentLocked || code == CodeAgentRejected
}

// Error carries a code for the UI plus details.
type Error struct {
	Code        string
	Message     string
	Fingerprint string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Target describes where and how to connect.
type Target struct {
	Address    string
	Port       int
	User       string
	Password   string // from the Termix credential or typed by the user
	Key        string // private key from Termix (optional)
	KeyPass    string // its passphrase
	TrustKey   string // fingerprint the user accepted for an unknown host
	Cols, Rows int
	Jumps      []Hop // jump hosts, closest to this PC first (like ssh -J)
	NeedAgent  bool  // the login is "SSH key from the agent": no agent / no key = clear error
}

// Hop is one jump host with its own login.
type Hop struct {
	Name      string
	Address   string
	Port      int
	User      string
	Password  string
	Key       string
	KeyPass   string
	AuthHint  string // added when the hop's login fails; default: check it in Termix
	NeedAgent bool   // the hop logs in with a key from the SSH agent
}

// Config holds machine-wide settings.
type Config struct {
	KnownHostsFile string   // our own known_hosts (written)
	ReadKnownHosts []string // additionally trusted files (e.g. ~/.ssh/known_hosts)
	KeyFiles       []string // private keys to try (unencrypted ones are used)
	AgentPipe      string   // Windows OpenSSH agent pipe
	Dial           func(network, addr string, timeout time.Duration) (net.Conn, error)
}

// DefaultConfig uses the user's ~/.ssh and the Windows OpenSSH agent.
func DefaultConfig(dataDir string) Config {
	home, _ := os.UserHomeDir()
	sshDir := filepath.Join(home, ".ssh")
	return Config{
		KnownHostsFile: filepath.Join(dataDir, "known_hosts"),
		ReadKnownHosts: []string{filepath.Join(sshDir, "known_hosts")},
		KeyFiles: []string{
			filepath.Join(sshDir, "id_ed25519"), filepath.Join(sshDir, "id_ecdsa"), filepath.Join(sshDir, "id_rsa"),
		},
		AgentPipe: `\\.\pipe\openssh-ssh-agent`,
		Dial:      net.DialTimeout,
	}
}

// Session is one open shell.
type Session struct {
	client *ssh.Client
	hops   []*ssh.Client // jump host connections, closed with the session
	sess   *ssh.Session
	stdin  io.WriteCloser
	once   sync.Once
	done   chan struct{}
}

// Conn is an authenticated SSH connection (through jump hosts if any).
type Conn struct {
	Client *ssh.Client
	hops   []*ssh.Client
}

// Close closes the connection and its jump hosts.
func (c *Conn) Close() {
	c.Client.Close()
	for i := len(c.hops) - 1; i >= 0; i-- {
		c.hops[i].Close()
	}
}

// Dial connects and authenticates — used by the terminal and file transfer.
func Dial(cfg Config, t Target) (*Conn, error) {
	if t.Port == 0 {
		t.Port = 22
	}
	addr := net.JoinHostPort(t.Address, fmt.Sprint(t.Port))

	// Jump hosts: each hop is reached through the previous one (direct-tcpip).
	var hops []*ssh.Client
	closeHops := func() {
		for i := len(hops) - 1; i >= 0; i-- {
			hops[i].Close()
		}
	}
	dial := func(a string) (net.Conn, error) {
		if len(hops) > 0 {
			return hops[len(hops)-1].Dial("tcp", a)
		}
		return cfg.Dial("tcp", a, 15*time.Second)
	}
	for _, h := range t.Jumps {
		if h.Port == 0 {
			h.Port = 22
		}
		ha := net.JoinHostPort(h.Address, fmt.Sprint(h.Port))
		conn, err := dial(ha)
		if err != nil {
			closeHops()
			return nil, fmt.Errorf("Sprunghost %s nicht erreichbar: %w", h.Name, err)
		}
		c, err := handshake(cfg, conn, ha, h.User, Target{Password: h.Password, Key: h.Key, KeyPass: h.KeyPass, NeedAgent: h.NeedAgent}, t.TrustKey)
		if err != nil {
			closeHops()
			var e *Error
			if errors.As(err, &e) {
				e.Message = "Sprunghost " + h.Name + ": " + e.Message
				if e.Code == CodeAuth && !h.NeedAgent { // the prompt in the tab is for the target, not the jump host
					e.Code = "error"
					hint := h.AuthHint
					if hint == "" {
						hint = "Anmeldung des Sprunghosts in Termix prüfen"
					}
					e.Message += " — " + hint
				}
				return nil, e
			}
			return nil, fmt.Errorf("Sprunghost %s: %w", h.Name, err)
		}
		hops = append(hops, c)
	}

	conn, err := dial(addr)
	if err != nil {
		closeHops()
		return nil, fmt.Errorf("%s nicht erreichbar: %w", addr, err)
	}
	client, err := handshake(cfg, conn, addr, t.User, t, t.TrustKey)
	if err != nil {
		closeHops()
		return nil, err
	}

	return &Conn{Client: client, hops: hops}, nil
}

// Connect opens a shell. out receives terminal output; closed is called once
// when the session ends (with the reason, or nil on a normal exit).
func Connect(cfg Config, t Target, out func([]byte), closed func(error)) (*Session, error) {
	conn, err := Dial(cfg, t)
	if err != nil {
		return nil, err
	}
	client, hops := conn.Client, conn.hops
	closeHops := func() {
		for i := len(hops) - 1; i >= 0; i-- {
			hops[i].Close()
		}
	}
	sess, err := client.NewSession()
	if err != nil {
		client.Close()
		closeHops()
		return nil, err
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}
	if t.Cols == 0 {
		t.Cols, t.Rows = 120, 32
	}
	if err := sess.RequestPty("xterm-256color", t.Rows, t.Cols, modes); err != nil {
		client.Close()
		closeHops()
		return nil, err
	}
	stdin, _ := sess.StdinPipe()
	stdout, _ := sess.StdoutPipe()
	stderr, _ := sess.StderrPipe()
	if err := sess.Shell(); err != nil {
		client.Close()
		closeHops()
		return nil, err
	}

	s := &Session{client: client, hops: hops, sess: sess, stdin: stdin, done: make(chan struct{})}
	pump := func(r io.Reader) {
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				out(append([]byte(nil), buf[:n]...))
			}
			if err != nil {
				return
			}
		}
	}
	go pump(stdout)
	go pump(stderr)
	go func() { // keepalive
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-t.C:
				if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
					return
				}
			}
		}
	}()
	go func() {
		err := sess.Wait()
		s.Close()
		var exit *ssh.ExitError
		if err != nil && !errors.As(err, &exit) && !errors.Is(err, io.EOF) {
			closed(err)
		} else {
			closed(nil)
		}
	}()
	return s, nil
}

func (s *Session) Write(p []byte) error {
	_, err := s.stdin.Write(p)
	return err
}

func (s *Session) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return s.sess.WindowChange(rows, cols)
}

func (s *Session) Close() {
	s.once.Do(func() {
		close(s.done)
		s.sess.Close()
		s.client.Close()
		for i := len(s.hops) - 1; i >= 0; i-- {
			s.hops[i].Close()
		}
	})
}

// handshake runs SSH over conn and returns the client. Unknown/changed host
// keys and failed logins come back as *Error.
func handshake(cfg Config, conn net.Conn, addr, user string, t Target, trust string) (*ssh.Client, error) {
	auths, cleanup, aerr := authMethods(cfg, t)
	defer cleanup()
	if aerr != nil {
		conn.Close()
		return nil, aerr
	}
	var hostErr *Error
	cc := &ssh.ClientConfig{
		User:            user,
		Auth:            auths,
		HostKeyCallback: hostKeyCallback(cfg, trust, &hostErr),
		Timeout:         15 * time.Second,
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cc)
	if err != nil {
		conn.Close()
		if hostErr != nil {
			return nil, hostErr
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			if t.NeedAgent && t.Password == "" {
				return nil, &Error{Code: CodeAgentRejected, Message: "Der Server hat den Schlüssel abgelehnt. Ist der richtige Schlüssel in Bitwarden hinterlegt (und für diesen Benutzer auf dem Server eingetragen)?"}
			}
			msg := "Anmeldung fehlgeschlagen"
			if t.Password != "" {
				msg = "Benutzer oder Passwort falsch"
			}
			return nil, &Error{Code: CodeAuth, Message: msg}
		}
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// ── Authentication ────────────────────────────────────────────────

// openAgent connects to the SSH agent: the Windows pipe, or (for tests and
// Unix) a socket path.
func openAgent(pipe string) (io.ReadWriteCloser, error) {
	if strings.HasPrefix(pipe, `\\`) {
		return os.OpenFile(pipe, os.O_RDWR, 0)
	}
	return net.DialTimeout("unix", pipe, 3*time.Second)
}

// CheckAgent says why the SSH agent cannot be used: nil if it is reachable and
// offers at least one key.
func CheckAgent(cfg Config) *Error {
	if cfg.AgentPipe == "" {
		return &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
	}
	f, err := openAgent(cfg.AgentPipe)
	if err != nil {
		return &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
	}
	defer f.Close()
	ss, err := agent.NewClient(f).Signers()
	if err != nil || len(ss) == 0 {
		return &Error{Code: CodeAgentLocked, Message: agentLockedMsg}
	}
	return nil
}

const (
	agentMissingMsg = "Der SSH-Agent ist nicht erreichbar. Diese Anmeldung nutzt einen SSH-Schlüssel, z. B. aus Bitwarden. Bitte Bitwarden starten und entsperren (die Einstellung „SSH-Agent“ muss an sein)."
	agentLockedMsg  = "Der SSH-Agent hat keine Schlüssel freigegeben. Ist Bitwarden gesperrt? Bitte entsperren und nochmal versuchen."
)

func authMethods(cfg Config, t Target) ([]ssh.AuthMethod, func(), *Error) {
	var methods []ssh.AuthMethod
	cleanup := func() {}

	// Keys: the one from Termix, the agent, then unencrypted key files.
	var signers []ssh.Signer
	if t.Key != "" {
		var s ssh.Signer
		var err error
		if t.KeyPass != "" {
			s, err = ssh.ParsePrivateKeyWithPassphrase([]byte(t.Key), []byte(t.KeyPass))
		} else {
			s, err = ssh.ParsePrivateKey([]byte(t.Key))
		}
		if err == nil {
			signers = append(signers, s)
		}
	}
	if cfg.AgentPipe != "" {
		if f, err := openAgent(cfg.AgentPipe); err == nil {
			ss, err := agent.NewClient(f).Signers()
			if err == nil {
				signers = append(signers, ss...)
			}
			if t.NeedAgent && (err != nil || len(ss) == 0) {
				f.Close()
				return nil, cleanup, &Error{Code: CodeAgentLocked, Message: agentLockedMsg}
			}
			cleanup = func() { f.Close() }
		} else if t.NeedAgent {
			return nil, cleanup, &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
		}
	} else if t.NeedAgent {
		return nil, cleanup, &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
	}
	for _, kf := range cfg.KeyFiles {
		b, err := os.ReadFile(kf)
		if err != nil {
			continue
		}
		if s, err := ssh.ParsePrivateKey(b); err == nil {
			signers = append(signers, s)
		}
	}
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}
	if t.Password != "" {
		pw := t.Password
		methods = append(methods,
			ssh.Password(pw),
			ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
				ans := make([]string, len(qs))
				for i := range qs {
					ans[i] = pw
				}
				return ans, nil
			}))
	}
	return methods, cleanup, nil
}

// ── Host keys ─────────────────────────────────────────────────────

// hostKeyCallback trusts keys in known_hosts files and a fingerprint the
// user accepted (which is then remembered). Unknown keys and changed keys
// are reported through errOut.
func hostKeyCallback(cfg Config, trust string, errOut **Error) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		var files []string
		for _, f := range append([]string{cfg.KnownHostsFile}, cfg.ReadKnownHosts...) {
			if _, err := os.Stat(f); err == nil {
				files = append(files, f)
			}
		}
		if len(files) > 0 {
			cb, err := knownhosts.New(files...)
			if err == nil {
				err = cb(hostname, remote, key)
				if err == nil {
					return nil
				}
				var ke *knownhosts.KeyError
				if errors.As(err, &ke) && len(ke.Want) > 0 {
					*errOut = &Error{Code: CodeHostChanged, Fingerprint: fp,
						Message: "Der Host-Schlüssel hat sich geändert (" + fp + "). Möglicher Angriff oder neu installierter Server — Verbindung abgebrochen."}
					return *errOut
				}
			}
		}
		if trust != "" && subtle.ConstantTimeCompare([]byte(trust), []byte(fp)) == 1 {
			return remember(cfg.KnownHostsFile, hostname, remote, key)
		}
		*errOut = &Error{Code: CodeHostUnknown, Fingerprint: fp,
			Message: "Unbekannter Host-Schlüssel " + key.Type() + " " + fp}
		return *errOut
	}
}

func remember(file, hostname string, remote net.Addr, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	addrs := []string{knownhosts.Normalize(hostname)}
	if remote != nil {
		if r := knownhosts.Normalize(remote.String()); r != addrs[0] {
			addrs = append(addrs, r)
		}
	}
	line := knownhosts.Line(addrs, key)
	_, err = f.Write(append(bytes.TrimSpace([]byte(line)), '\n'))
	return err
}
