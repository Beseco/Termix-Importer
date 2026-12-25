// Package sshterm runs interactive SSH sessions for the embedded terminal.
// Output goes to a callback; the UI feeds keystrokes and resizes back in.
package sshterm

import (
	"bytes"
	"context"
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

	// SSH key stored in Raxoon (login profile), shown like the agent problems.
	CodeKeyMissing  = "key-missing"  // no key stored, or it cannot be read
	CodeKeyRejected = "key-rejected" // the server refused the key
)

const (
	keyMissingMsg  = "Für diese Anmeldung ist in Raxoon kein lesbarer SSH-Schlüssel gespeichert. Bitte unter „Mein Konto → Anmeldeprofile“ einen Schlüssel hinterlegen."
	keyRejectedMsg = "Der Server hat den in Raxoon gespeicherten SSH-Schlüssel abgelehnt. Ist der öffentliche Teil auf dem Server für diesen Benutzer eingetragen, und stimmt der Benutzername?"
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
	Refused     bool // the server refused password or key
	HopID       int  // Hop.ID of the jump host it is about; 0 = the target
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
	KeyOnly    bool  // the login is Key (or a typed Password): neither the agent nor ~/.ssh are tried
}

// Hop is one jump host with its own login.
type Hop struct {
	ID        int // the caller's number, comes back in Error.HopID
	Name      string
	Address   string
	Port      int
	User      string
	Password  string
	Key       string
	KeyPass   string
	AuthHint  string // added when the hop's login fails; default: check it in Termix
	NeedAgent bool   // the hop logs in with a key from the SSH agent
	KeyOnly   bool   // as in Target
}

// Config holds machine-wide settings.
type Config struct {
	KnownHostsFile string   // our own known_hosts (written)
	ReadKnownHosts []string // additionally trusted files (e.g. ~/.ssh/known_hosts)
	KeyFiles       []string // private keys to try (unencrypted ones are used)
	AgentPipe      string   // Windows OpenSSH agent pipe
	Dial           func(network, addr string, timeout time.Duration) (net.Conn, error)

	Ctx    context.Context                                // ends the attempt early (tab closed); nil = never
	Limits Limits                                         // longest waits, missing ones from DefaultLimits
	OnStep func(s Step, addr string, limit time.Duration) // what the attempt is waiting for now (tab, log)

	OnAgent        func(string) // what was sent to and came from the agent, never keys (log)
	OnAgentSkipped func(error)  // an agent that is not needed did not answer (log)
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
	g := newGuard(cfg)
	conn, err := dial(cfg, g, t)
	return finish(g, conn, err)
}

// UseError: the connection stands, but what it was meant for does not work.
type UseError struct{ Err error }

func (e *UseError) Error() string { return e.Err.Error() }
func (e *UseError) Unwrap() error { return e.Err }

// DialWith is Dial followed by use (e.g. starting SFTP) under the same watch:
// use is step s and has its time limit. If it fails, the connection is closed.
func DialWith(cfg Config, t Target, s Step, use func(*Conn) error) (*Conn, error) {
	g := newGuard(cfg)
	conn, err := dial(cfg, g, t)
	if err == nil {
		g.enter(s, net.JoinHostPort(t.Address, fmt.Sprint(t.Port)))
		if uerr := use(conn); uerr != nil {
			go conn.Close()
			conn, err = nil, &UseError{uerr}
		}
	}
	return finish(g, conn, err)
}

// finish ends the watch. A connection that stood too late is closed.
func finish(g *guard, conn *Conn, err error) (*Conn, error) {
	why := g.stop()
	if why == nil {
		return conn, err
	}
	if err == nil {
		go conn.Close()
	}
	var e *Error
	if errors.As(err, &e) { // the same reason, but with the name of the jump host
		return nil, e
	}
	return nil, why
}

func dial(cfg Config, g *guard, t Target) (*Conn, error) {
	if t.Port == 0 {
		t.Port = 22
	}
	if t.KeyOnly && t.Key == "" && t.Password == "" { // say it before any server is bothered
		return nil, &Error{Code: CodeKeyMissing, Message: keyMissingMsg}
	}
	addr := net.JoinHostPort(t.Address, fmt.Sprint(t.Port))
	conn, hops, err := dialRaw(cfg, g, t, addr)
	if err != nil {
		return nil, err
	}
	client, err := handshake(cfg, g, conn, addr, t.User, t, t.TrustKey)
	if err != nil {
		closeClients(hops)
		return nil, err
	}
	return &Conn{Client: client, hops: hops}, nil
}

func closeClients(hops []*ssh.Client) {
	for i := len(hops) - 1; i >= 0; i-- {
		hops[i].Close()
	}
}

// Tunnel is a plain connection to a server that does not speak SSH (VNC),
// through jump hosts if any. Close also closes the jump hosts.
type Tunnel struct {
	net.Conn
	hops []*ssh.Client
}

func (t *Tunnel) Close() error {
	err := t.Conn.Close()
	closeClients(t.hops)
	return err
}

// DialTunnel connects to t.Address:t.Port through t.Jumps. use speaks with the
// server under the same watch: it starts each step with enter, and when a step
// takes too long the connection is closed and the time limit reported.
func DialTunnel(cfg Config, t Target, use func(c net.Conn, enter func(Step)) error) (*Tunnel, error) {
	addr := net.JoinHostPort(t.Address, fmt.Sprint(t.Port))
	g := newGuard(cfg)
	conn, hops, err := dialRaw(cfg, g, t, addr)
	if err != nil {
		_, err = finish(g, nil, err)
		return nil, err
	}
	tun := &Tunnel{Conn: conn, hops: hops}
	err = g.err(use(conn, func(s Step) { g.enter(s, addr) }))
	if why := g.stop(); why != nil {
		err = why
	}
	if err != nil {
		go tun.Close() //nolint:errcheck
		return nil, err
	}
	return tun, nil
}

// dialRaw opens the TCP connection to addr, through the jump hosts of t.
func dialRaw(cfg Config, g *guard, t Target, addr string) (net.Conn, []*ssh.Client, error) {
	// Jump hosts: each hop is reached through the previous one (direct-tcpip).
	var hops []*ssh.Client
	closeHops := func() { closeClients(hops) }
	dial := func(a string) (net.Conn, error) {
		g.enter(StepConnect, a)
		conn, err := await(g, func() (net.Conn, error) {
			if len(hops) > 0 {
				return hops[len(hops)-1].Dial("tcp", a)
			}
			return cfg.Dial("tcp", a, cfg.limit(StepConnect))
		}, func(c net.Conn) { c.Close() })
		if err == nil {
			g.add(conn)
		}
		return conn, err
	}
	for _, h := range t.Jumps {
		if h.KeyOnly && h.Key == "" && h.Password == "" {
			closeHops()
			return nil, nil, &Error{Code: CodeKeyMissing, Message: "Sprunghost " + h.Name + ": " + keyMissingMsg}
		}
		if h.Port == 0 {
			h.Port = 22
		}
		ha := net.JoinHostPort(h.Address, fmt.Sprint(h.Port))
		conn, err := dial(ha)
		if err != nil {
			closeHops()
			var e *Error
			if err = dialError(ha, err); errors.As(err, &e) {
				return nil, nil, &Error{Code: e.Code, Message: "Sprunghost " + h.Name + ": " + e.Message}
			}
			return nil, nil, fmt.Errorf("Sprunghost %s: %w", h.Name, err)
		}
		c, err := handshake(cfg, g, conn, ha, h.User, Target{Password: h.Password, Key: h.Key, KeyPass: h.KeyPass, NeedAgent: h.NeedAgent, KeyOnly: h.KeyOnly}, t.TrustKey)
		if err != nil {
			closeHops()
			var e *Error
			if errors.As(err, &e) {
				e.HopID = h.ID
				e.Message = "Sprunghost " + h.Name + ": " + e.Message
				if e.Code == CodeAuth && !h.NeedAgent { // the prompt in the tab is for the target, not the jump host
					e.Code = "error"
					hint := h.AuthHint
					if hint == "" {
						hint = "Anmeldung des Sprunghosts in Termix prüfen"
					}
					e.Message += " — " + hint
				}
				return nil, nil, e
			}
			return nil, nil, fmt.Errorf("Sprunghost %s: %w", h.Name, err)
		}
		hops = append(hops, c)
	}

	conn, err := dial(addr)
	if err != nil {
		closeHops()
		return nil, nil, dialError(addr, err)
	}
	return conn, hops, nil
}

// Connect opens a shell. out receives terminal output; closed is called once
// when the session ends (with the reason, or nil on a normal exit).
func Connect(cfg Config, t Target, out func([]byte), closed func(error)) (*Session, error) {
	g := newGuard(cfg)
	conn, err := dial(cfg, g, t)
	if err != nil {
		_, err = finish(g, nil, err)
		return nil, err
	}
	fail := func(err error) (*Session, error) {
		err = g.err(err)
		g.stop()
		go conn.Close()
		return nil, err
	}
	client, hops := conn.Client, conn.hops
	g.enter(StepShell, net.JoinHostPort(t.Address, fmt.Sprint(t.Port)))
	sess, err := client.NewSession()
	if err != nil {
		return fail(err)
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}
	if t.Cols == 0 {
		t.Cols, t.Rows = 120, 32
	}
	if err := sess.RequestPty("xterm-256color", t.Rows, t.Cols, modes); err != nil {
		return fail(err)
	}
	stdin, _ := sess.StdinPipe()
	stdout, _ := sess.StdoutPipe()
	stderr, _ := sess.StderrPipe()
	if err := sess.Shell(); err != nil {
		return fail(err)
	}
	if why := g.stop(); why != nil {
		go conn.Close()
		return nil, why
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
func handshake(cfg Config, g *guard, conn net.Conn, addr, user string, t Target, trust string) (*ssh.Client, error) {
	var signErr error
	auths, cleanup, aerr := authMethods(cfg, g, t, addr, &signErr)
	defer cleanup()
	if aerr != nil {
		conn.Close()
		return nil, aerr
	}
	var hostErr *Error
	checkHost := hostKeyCallback(cfg, trust, &hostErr)
	g.enter(StepHandshake, addr)
	cc := &ssh.ClientConfig{
		User: user,
		Auth: auths,
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			if err := checkHost(hostname, remote, key); err != nil {
				return err
			}
			g.enter(StepLogin, addr)
			return nil
		},
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cc)
	if err != nil {
		conn.Close()
		if hostErr != nil {
			return nil, hostErr
		}
		if e := new(Error); errors.As(g.err(err), &e) { // time limit or cancelled
			return nil, e
		}
		if t.NeedAgent && t.Password == "" && errors.Is(signErr, errAgentMissing) { // closed after it listed its keys
			return nil, &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
		}
		if t.NeedAgent && t.Password == "" && signErr != nil {
			return nil, &Error{Code: CodeAgentRejected, Message: "Der SSH-Agent hat die Verwendung des Schlüssels abgelehnt. Bitte die Rückfrage in Bitwarden bestätigen und nochmal versuchen."}
		}
		if strings.Contains(err.Error(), "unable to authenticate") || tooManyAttempts(err) {
			if t.NeedAgent && t.Password == "" {
				return nil, &Error{Code: CodeAgentRejected, Message: "Der Server hat den Schlüssel abgelehnt. Ist der richtige Schlüssel in Bitwarden hinterlegt (und für diesen Benutzer auf dem Server eingetragen)?"}
			}
			if t.KeyOnly && t.Password == "" {
				return nil, &Error{Code: CodeKeyRejected, Message: keyRejectedMsg, Refused: true}
			}
			msg := "Anmeldung fehlgeschlagen"
			if t.Password != "" {
				msg = "Benutzer oder Passwort falsch"
			}
			return nil, &Error{Code: CodeAuth, Message: msg, Refused: true}
		}
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// ── Authentication ────────────────────────────────────────────────

// CheckAgent says why the SSH agent cannot be used: nil if it is reachable and
// offers at least one key.
func CheckAgent(cfg Config) *Error {
	if cfg.AgentPipe == "" {
		return &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
	}
	g := newGuard(cfg)
	defer g.stop()
	g.enter(StepAgentList, "")
	ss, link, err := agentSigners(cfg, g)
	if link != nil {
		defer link.Close()
	}
	return agentProblem(ss, err)
}

var errAgentMissing = errors.New("SSH-Agent nicht erreichbar")

// agentProblem says why a login with a key from the agent is not possible (nil = keys offered).
func agentProblem(ss []ssh.Signer, err error) *Error {
	var e *Error
	switch {
	case errors.As(err, &e): // time limit or cancelled
		return e
	case errors.Is(err, errAgentMissing):
		return &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
	case err != nil || len(ss) == 0:
		return &Error{Code: CodeAgentLocked, Message: agentLockedMsg}
	}
	return nil
}

// agentSigners asks the agent for its keys. A locked Bitwarden answers only
// after it was unlocked; when the guard ends the attempt before, the link is
// closed. Otherwise the caller closes it when the login is over.
func agentSigners(cfg Config, g *guard) ([]ssh.Signer, *agentLink, error) {
	link := &agentLink{pipe: cfg.AgentPipe, note: func(s string) {
		if cfg.OnAgent != nil {
			cfg.OnAgent(s)
		}
	}}
	start := time.Now()
	ss, err := await(g, func() ([]ssh.Signer, error) {
		if err := link.open(); err != nil {
			return nil, err
		}
		return link.client().Signers()
	}, nil)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		link.note(fmt.Sprintf("Schlüsselliste nach %v nicht erhalten: %v", took, err))
		go link.Close() //nolint:errcheck
		return nil, nil, err
	}
	link.note(fmt.Sprintf("Schlüsselliste nach %v erhalten (%d)", took, len(ss)))
	return ss, link, nil
}

const (
	agentMissingMsg = "Der SSH-Agent ist nicht erreichbar. Diese Anmeldung nutzt einen SSH-Schlüssel, z. B. aus Bitwarden. Bitte Bitwarden starten und entsperren (die Einstellung „SSH-Agent“ muss an sein)."
	agentLockedMsg  = "Der SSH-Agent hat keine Schlüssel freigegeben. Ist Bitwarden gesperrt? Bitte entsperren und nochmal versuchen."
)

// authMethods lists the logins to try. A password comes before the keys that are
// only tried in passing: these are looked up when the server still wants more, so
// a locked Bitwarden cannot hold up a login that does not need it.
func authMethods(cfg Config, g *guard, t Target, addr string, signErr *error) ([]ssh.AuthMethod, func(), *Error) {
	var link *agentLink
	cleanup := func() {
		if link != nil {
			go link.Close() //nolint:errcheck // must never hold up the login
		}
	}
	wrap := func(ss []ssh.Signer) (out []ssh.Signer) {
		for _, s := range ss {
			if as, ok := s.(ssh.AlgorithmSigner); ok {
				s = agentSigner{as, g, link, addr, signErr}
			}
			out = append(out, s)
		}
		return out
	}

	var own []ssh.Signer // the key from Termix
	if t.Key != "" {
		var s ssh.Signer
		var err error
		if t.KeyPass != "" {
			s, err = ssh.ParsePrivateKeyWithPassphrase([]byte(t.Key), []byte(t.KeyPass))
		} else {
			s, err = ssh.ParsePrivateKey([]byte(t.Key))
		}
		if err == nil {
			own = append(own, s)
		} else if t.KeyOnly && t.Password == "" {
			return nil, cleanup, &Error{Code: CodeKeyMissing, Message: keyMissingMsg}
		}
	}

	var needed []ssh.Signer
	if t.NeedAgent { // say it before the server is bothered
		if cfg.AgentPipe == "" {
			return nil, cleanup, &Error{Code: CodeAgentMissing, Message: agentMissingMsg}
		}
		g.enter(StepAgentList, addr)
		ss, l, err := agentSigners(cfg, g)
		link = l
		if e := agentProblem(ss, err); e != nil {
			return nil, cleanup, e
		}
		needed = wrap(ss)
	}

	keys := ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
		ss := append([]ssh.Signer{}, own...)
		ss = append(ss, needed...)
		if t.KeyOnly {
			return ss, nil
		}
		if !t.NeedAgent && cfg.AgentPipe != "" {
			// A guard of its own: a silent agent is skipped, the attempt goes on.
			sub := newGuard(Config{Limits: Limits{StepAgentList: optionalAgentWait}, Ctx: cfg.Ctx})
			sub.enter(StepAgentList, addr)
			as, l, err := agentSigners(cfg, sub)
			sub.stop()
			if err == nil {
				link = l
				ss = append(ss, wrap(as)...)
			} else if cfg.OnAgentSkipped != nil && !errors.Is(err, errAgentMissing) {
				cfg.OnAgentSkipped(err)
			}
			g.enter(StepLogin, addr)
		}
		for _, kf := range cfg.KeyFiles {
			b, err := os.ReadFile(kf)
			if err != nil {
				continue
			}
			if s, err := ssh.ParsePrivateKey(b); err == nil {
				ss = append(ss, s)
			}
		}
		return ss, nil
	})
	if t.Password == "" {
		return []ssh.AuthMethod{keys}, cleanup, nil
	}
	pw := t.Password
	password := []ssh.AuthMethod{
		ssh.Password(pw),
		ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			ans := make([]string, len(qs))
			for i := range qs {
				ans[i] = pw
			}
			return ans, nil
		}),
	}
	if len(own) > 0 { // the key set in Termix goes first
		return append([]ssh.AuthMethod{keys}, password...), cleanup, nil
	}
	return append(password, keys), cleanup, nil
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
