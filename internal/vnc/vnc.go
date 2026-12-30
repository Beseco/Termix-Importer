// Package vnc connects to VNC servers (RFB protocol, RFC 6143) for the VNC tab.
//
// Raxoon logs in here, with a time limit for each step. The viewer in the tab
// (noVNC) then gets a connection that needs no login any more: the password
// never reaches the web page. Everything the viewer sends is read message by
// message, so a locked Raxoon can drop input without breaking the connection.
package vnc

import (
	"crypto/des" //nolint:gosec // prescribed by the protocol
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"

	"termix-explorer/internal/sshterm"
)

// Security types (RFC 6143, 7.1.2, and the IANA registry).
const (
	secNone = 1
	secVNC  = 2
)

var secNames = map[byte]string{
	5: "RealVNC (RA2)", 6: "RealVNC (RA2ne)", 13: "RealVNC (RA2-256)", 129: "RealVNC (RA2-256)", 16: "TightVNC", 17: "UltraVNC", 18: "TLS", 19: "TLS (VeNCrypt)",
	30: "Mac-Benutzerkonto", 113: "Windows-Benutzerkonto (MS-Logon)",
}

const (
	maxText = 4 << 10 // reasons and screen names of the server
	maxClip = 8 << 20 // clipboard to the server
	// clientHello is what the viewer sends before its first message:
	// version (12), login "none" (1), shared (1). Answered here already.
	clientHello = 14
)

// writeLimit is how long the server may take to accept input before the
// connection counts as dead.
var writeLimit = 30 * time.Second

// Session is an open connection to a VNC server.
type Session struct {
	conn    io.ReadWriteCloser
	blocked func() bool // true: drop input (app lock)
	hello   []byte      // greeting for the viewer: no login needed, then the screen

	mu   sync.Mutex // one writer at a time; guards the fields below
	skip int        // rest of clientHello
	buf  []byte     // incomplete message of the viewer
	keys map[string][]byte
	ptr  []byte // last pointer message with a pressed button

	once  sync.Once
	cause error // set before the connection is closed by us
}

// Connect opens the connection and logs in. An empty password is only enough
// for servers without a login; otherwise the error has the code CodeAuth.
// blocked tells whether input must be dropped now (nil: never).
func Connect(cfg sshterm.Config, t sshterm.Target, password string, blocked func() bool) (*Session, error) {
	if t.Port == 0 {
		t.Port = 5900
	}
	addr := net.JoinHostPort(t.Address, fmt.Sprint(t.Port))
	var hello []byte
	conn, err := sshterm.DialTunnel(cfg, t, func(c net.Conn, enter func(sshterm.Step)) (err error) {
		hello, err = login(c, addr, password, enter)
		return err
	})
	if err != nil {
		return nil, explain(addr, err)
	}
	return newSession(conn, hello, blocked), nil
}

func newSession(conn io.ReadWriteCloser, hello []byte, blocked func() bool) *Session {
	if blocked == nil {
		blocked = func() bool { return false }
	}
	return &Session{conn: conn, hello: hello, blocked: blocked, skip: clientHello, keys: map[string][]byte{}}
}

func fail(msg string) error { return &sshterm.Error{Code: "error", Message: msg} }

// explain turns network errors into something a user can act on.
func explain(addr string, err error) error {
	var e *sshterm.Error
	if errors.As(err, &e) {
		return e
	}
	s := strings.ToLower(err.Error())
	hop := ""
	if strings.HasPrefix(err.Error(), "Sprunghost ") {
		return err // the way to the server, not VNC itself
	}
	if strings.Contains(s, "ssh: rejected") {
		hop = " Der Sprung-Host hat die Verbindung dorthin abgelehnt."
	}
	switch {
	case strings.Contains(s, "refused"):
		return fail(addr + " nimmt keine VNC-Verbindung an. Läuft dort ein VNC-Dienst, und stimmt der Port?" + hop)
	case strings.Contains(s, "no such host"):
		return fail("Der Name in „" + addr + "“ ist nicht bekannt. Bitte die Adresse des Servers prüfen.")
	case hop != "":
		return fail(addr + " ist nicht erreichbar. Ist der Server eingeschaltet?" + hop)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), strings.Contains(s, "reset by peer"), strings.Contains(s, "forcibly closed"):
		return fail(addr + " hat die Verbindung während der Anmeldung geschlossen. Läuft dort wirklich VNC, und sind Verbindungen von diesem PC erlaubt?")
	}
	return err
}

// login speaks the opening of the protocol up to the description of the screen
// and returns the greeting for the viewer.
func login(c io.ReadWriter, addr, password string, enter func(sshterm.Step)) ([]byte, error) {
	enter(sshterm.StepVNCHello)
	var v [12]byte
	if _, err := io.ReadFull(c, v[:]); err != nil {
		return nil, err
	}
	var major, minor int
	if _, err := fmt.Sscanf(string(v[:]), "RFB %03d.%03d\n", &major, &minor); err != nil {
		return nil, fail(addr + " antwortet, spricht aber kein VNC. Stimmt der Port?")
	}
	if major < 3 {
		return nil, fail(addr + " ist ein VNC-Verteiler (Repeater). Das unterstützt Raxoon nicht.")
	}
	switch { // RFC 6143, 7.1.1: other numbers count as 3.3; newer ones speak 3.8
	case major > 3 || minor >= 8:
		minor = 8
	case minor != 7:
		minor = 3
	}
	if _, err := fmt.Fprintf(c, "RFB 003.%03d\n", minor); err != nil {
		return nil, err
	}

	sec, err := chooseLogin(c, minor)
	if err != nil {
		return nil, err
	}
	if sec == secVNC {
		if password == "" {
			return nil, &sshterm.Error{Code: sshterm.CodeAuth, Message: "Der Server verlangt ein VNC-Passwort."}
		}
		enter(sshterm.StepVNCLogin)
		var challenge [16]byte
		if _, err := io.ReadFull(c, challenge[:]); err != nil {
			return nil, err
		}
		if _, err := c.Write(answer(challenge, password)); err != nil {
			return nil, err
		}
	}
	if sec == secVNC || minor == 8 {
		res, err := read32(c)
		if err != nil {
			return nil, err
		}
		if res != 0 {
			why := ""
			if minor == 8 {
				why, _ = readText(c)
			}
			if tooMany(why) || res == 2 {
				return nil, errTooMany()
			}
			if sec == secVNC {
				return nil, &sshterm.Error{Code: sshterm.CodeAuth, Message: "VNC-Passwort falsch", Refused: true}
			}
			return nil, refused(why)
		}
	}

	enter(sshterm.StepVNCScreen)
	if _, err := c.Write([]byte{1}); err != nil { // shared: others stay connected
		return nil, err
	}
	screen := make([]byte, 24)
	if _, err := io.ReadFull(c, screen); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(screen[20:])
	if n > maxText {
		return nil, fail("Der VNC-Server schickt ungültige Angaben zum Bildschirm.")
	}
	name := make([]byte, n)
	if _, err := io.ReadFull(c, name); err != nil {
		return nil, err
	}
	hello := append([]byte("RFB 003.008\n"), 1, secNone, 0, 0, 0, 0)
	return append(append(hello, screen...), name...), nil
}

// chooseLogin reads the logins the server offers and picks one. Without a
// login is preferred: the password is then not sent at all.
func chooseLogin(c io.ReadWriter, minor int) (byte, error) {
	if minor == 3 { // the server decides
		sec, err := read32(c)
		if err != nil {
			return 0, err
		}
		switch sec {
		case 0:
			why, _ := readText(c)
			return 0, refused(why)
		case secNone, secVNC:
			return byte(sec), nil
		}
		return 0, unsupported([]byte{byte(sec)})
	}
	var n [1]byte
	if _, err := io.ReadFull(c, n[:]); err != nil {
		return 0, err
	}
	if n[0] == 0 {
		why, _ := readText(c)
		return 0, refused(why)
	}
	offered := make([]byte, n[0])
	if _, err := io.ReadFull(c, offered); err != nil {
		return 0, err
	}
	for _, want := range []byte{secNone, secVNC} {
		if strings.IndexByte(string(offered), want) >= 0 {
			_, err := c.Write([]byte{want})
			return want, err
		}
	}
	return 0, unsupported(offered)
}

func unsupported(offered []byte) error {
	var names []string
	for _, o := range offered {
		if n := secNames[o]; n != "" {
			names = append(names, n)
		}
	}
	msg := "Der VNC-Server verlangt eine Anmeldeart, die Raxoon nicht unterstützt"
	if len(names) > 0 {
		msg += " (" + strings.Join(names, ", ") + ")"
	}
	return fail(msg + ". Bitte dort die Anmeldung mit VNC-Passwort einschalten.")
}

func tooMany(why string) bool { return strings.Contains(strings.ToLower(why), "too many") }

func errTooMany() error {
	return fail("Der VNC-Server nimmt nach zu vielen falschen Passwörtern gerade keine Anmeldung an. Bitte kurz warten und erneut versuchen.")
}

func refused(why string) error {
	if tooMany(why) {
		return errTooMany()
	}
	if why == "" {
		return fail("Der VNC-Server hat die Verbindung abgelehnt.")
	}
	return fail("Der VNC-Server hat die Verbindung abgelehnt: " + why)
}

func read32(r io.Reader) (uint32, error) {
	var b [4]byte
	_, err := io.ReadFull(r, b[:])
	return binary.BigEndian.Uint32(b[:]), err
}

// readText reads a reason of the server, reduced to printable characters.
func readText(r io.Reader) (string, error) {
	n, err := read32(r)
	if err != nil {
		return "", err
	}
	b := make([]byte, min(n, maxText))
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	s := []rune(strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, string(b)))
	return strings.TrimSpace(string(s[:min(len(s), 200)])), nil
}

// answer encrypts the challenge with the password (RFC 6143, 7.2.2): DES with
// the first 8 bytes as key, the bits of each byte in reverse order.
func answer(challenge [16]byte, password string) []byte {
	var key [8]byte
	copy(key[:], latin1(password))
	for i, b := range key {
		var r byte
		for range 8 {
			r = r<<1 | b&1
			b >>= 1
		}
		key[i] = r
	}
	out := make([]byte, 16)
	c, _ := des.NewCipher(key[:]) //nolint:gosec // cannot fail: 8 bytes
	c.Encrypt(out[:8], challenge[:8])
	c.Encrypt(out[8:], challenge[8:])
	return out
}

// latin1: VNC servers compare bytes; umlauts are one byte there, not UTF-8.
func latin1(s string) []byte {
	var b []byte
	for _, r := range s {
		if r > 255 {
			return []byte(s)
		}
		b = append(b, byte(r))
	}
	return b
}

// ── Open session ──────────────────────────────────────────────────

// Run passes everything from the server to out until the connection ends.
// It returns nil when Close ended it.
func (s *Session) Run(out func([]byte)) error {
	// noVNC only looks at what follows the version when a new message arrives.
	n := min(12, len(s.hello))
	out(s.hello[:n])
	out(s.hello[n:])
	buf := make([]byte, 128<<10)
	for {
		n, err := s.conn.Read(buf)
		if n > 0 {
			out(buf[:n])
		}
		if err != nil {
			s.close(errLost)
			if s.cause != nil {
				return s.cause
			}
			return nil
		}
	}
}

var (
	errLost   = errors.New("Der VNC-Server hat die Verbindung beendet, oder das Netz wurde unterbrochen.")
	errStuck  = errors.New("Der VNC-Server reagiert nicht mehr.")
	errViewer = errors.New("Unerwartete Daten der Anzeige. Bitte neu verbinden.")
)

// Close ends the session.
func (s *Session) Close() { s.close(nil) }

func (s *Session) close(cause error) {
	s.once.Do(func() {
		s.cause = cause
		s.conn.Close()
	})
}

// Write takes data of the viewer. Complete messages go to the server; while
// blocked, input (keys, mouse, clipboard) is dropped, everything else passes so
// that the connection stays in step.
func (s *Session) Write(p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.skip > 0 {
		n := min(s.skip, len(p))
		s.skip -= n
		p = p[n:]
	}
	s.buf = append(s.buf, p...)
	var out []byte
	for {
		n, err := messageLen(s.buf)
		if err != nil {
			s.close(err)
			return err
		}
		if n == 0 || n > len(s.buf) {
			break
		}
		if m := s.buf[:n]; !isInput(m) || !s.blocked() {
			s.track(m)
			out = append(out, m...)
		}
		s.buf = s.buf[n:]
	}
	if len(s.buf) == 0 {
		s.buf = nil
	}
	return s.send(out)
}

func (s *Session) send(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	t := time.AfterFunc(writeLimit, func() { s.close(errStuck) })
	defer t.Stop()
	_, err := s.conn.Write(b)
	return err
}

// Release lets go of all keys and mouse buttons. Without it a key held while
// Raxoon is locked would stay pressed on the server.
func (s *Session) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []byte
	for _, up := range s.keys {
		out = append(out, up...)
	}
	clear(s.keys)
	if s.ptr != nil {
		out = append(out, s.ptr...)
		s.ptr = nil
	}
	_ = s.send(out)
}

// track remembers what is pressed, as the message that releases it.
func (s *Session) track(m []byte) {
	switch {
	case m[0] == msgKey || m[0] == msgQEMU:
		up := append([]byte(nil), m...)
		down := m[1] != 0
		id := string(m[4:8])
		if m[0] == msgQEMU {
			down = m[3] != 0
			up[2], up[3] = 0, 0
			id = "q" + string(m[8:12])
		} else {
			up[1] = 0
		}
		if down {
			s.keys[id] = up
		} else {
			delete(s.keys, id)
		}
	case m[0] == msgPointer:
		s.ptr = nil
		if m[1]&0x7f != 0 || len(m) == 7 && m[6] != 0 {
			s.ptr = append([]byte(nil), m...)
			s.ptr[1] &= 0x80
			if len(m) == 7 {
				s.ptr[6] = 0
			}
		}
	}
}

// Messages of the viewer (RFC 6143, 7.5, and the extensions noVNC uses).
const (
	msgPixelFormat = 0
	msgEncodings   = 2
	msgUpdate      = 3
	msgKey         = 4
	msgPointer     = 5
	msgClipboard   = 6
	msgContinuous  = 150
	msgFence       = 248
	msgPower       = 250
	msgResize      = 251
	msgQEMU        = 255
)

func isInput(m []byte) bool {
	switch m[0] {
	case msgKey, msgPointer, msgClipboard, msgPower, msgResize, msgQEMU:
		return true
	}
	return false
}

// messageLen is the length of the first message in b, 0 if not known yet.
func messageLen(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	// need returns f() once n bytes are there.
	need := func(n int, f func() int) int {
		if len(b) < n {
			return 0
		}
		return f()
	}
	switch b[0] {
	case msgPixelFormat:
		return 20, nil
	case msgEncodings:
		return need(4, func() int { return 4 + 4*int(binary.BigEndian.Uint16(b[2:])) }), nil
	case msgUpdate, msgContinuous:
		return 10, nil
	case msgKey:
		return 8, nil
	case msgPointer: // the marker bit announces one more byte of buttons
		return need(2, func() int { return 6 + int(b[1]>>7) }), nil
	case msgClipboard: // a negative length marks the extended clipboard
		n := need(8, func() int {
			l := int64(int32(binary.BigEndian.Uint32(b[4:])))
			return 8 + int(max(l, -l))
		})
		if n > maxClip {
			return 0, errViewer
		}
		return n, nil
	case msgFence:
		return need(9, func() int { return 9 + int(b[8]) }), nil
	case msgPower:
		return 4, nil
	case msgResize:
		return need(7, func() int { return 8 + 16*int(b[6]) }), nil
	case msgQEMU:
		return 12, nil
	}
	return 0, errViewer
}
