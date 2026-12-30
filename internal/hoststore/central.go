package hoststore

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"termix-explorer/internal/dpapi"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// KindCentral is the Zentrale (Raxoon): hosts and folders stored centrally, filtered
// by the server to what the user may see (concept docs/konzepte/raxoon-3.0.md, section 2).
const KindCentral = "central"

// FingerprintError: the Zentrale has not been trusted yet. Fingerprint is the
// SHA-256 of the certificate it presented, to be confirmed by the user.
type FingerprintError struct{ Fingerprint, URL string }

func (e *FingerprintError) Error() string {
	return "Das Zertifikat der Zentrale ist noch nicht bestätigt (Fingerabdruck " + e.Fingerprint + ")"
}

// ErrFingerprintChanged: the Zentrale presents another certificate than the confirmed one.
var ErrFingerprintChanged = hostsource.ErrCertificate

// Short limits to find out whether the Zentrale is there at all. Requests that
// follow keep their long limits (slow servers, large backups).
const (
	connectTimeout = 4 * time.Second // TCP, TLS
	probeTimeout   = 4 * time.Second // auth/methods, a trivial request
)

// unreachableError: no usable answer (network) or a server fault.
type unreachableError struct{ msg string }

func (e *unreachableError) Error() string        { return e.msg }
func (e *unreachableError) Is(target error) bool { return target == hostsource.ErrUnreachable }

func unreachable(err error) error {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return &unreachableError{"Zentrale nicht erreichbar: keine Antwort"}
	}
	if connRefused(err) {
		return &unreachableError{"Zentrale nicht erreichbar: Verbindung verweigert. Läuft die Zentrale? Nach einem Update auf dem Server den Eintrag RAXOON_LISTEN in der Datei .env prüfen."}
	}
	return &unreachableError{fmt.Sprintf("Zentrale nicht erreichbar: %v", err)}
}

// connRefused: nobody listens on the port. Windows reports WSAECONNREFUSED,
// which errors.Is does not map to syscall.ECONNREFUSED.
func connRefused(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.ECONNREFUSED || errno == 10061)
}

// FormatFingerprint writes a hex fingerprint as AA:BB:CC.
func FormatFingerprint(hexFP string) string {
	var b strings.Builder
	for i := 0; i+1 < len(hexFP); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(strings.ToUpper(hexFP[i : i+2]))
	}
	return b.String()
}

// NormalizeFingerprint accepts "AA:BB…", "aa bb…" or plain hex and returns lowercase hex ("" if invalid).
func NormalizeFingerprint(s string) string {
	s = strings.ToLower(strings.NewReplacer(":", "", " ", "", "-", "").Replace(strings.TrimSpace(s)))
	if b, err := hex.DecodeString(s); err != nil || len(b) != sha256.Size {
		return ""
	}
	return s
}

func hostPort(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("Ungültige Adresse der Zentrale")
	}
	if u.Scheme != "https" {
		return "", errors.New("Die Zentrale ist nur über https erreichbar")
	}
	if u.Port() == "" {
		return net.JoinHostPort(u.Hostname(), "443"), nil
	}
	return u.Host, nil
}

// ProbeFingerprint connects to the Zentrale without trusting it and returns the SHA-256
// fingerprint (hex) of the certificate it presents. Nothing is sent.
func ProbeFingerprint(ctx context.Context, rawURL string) (string, error) {
	addr, err := hostPort(rawURL)
	if err != nil {
		return "", err
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: connectTimeout}, Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", unreachable(err)
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", errors.New("Die Zentrale hat kein Zertifikat geschickt")
	}
	sum := sha256.Sum256(certs[0].Raw)
	return hex.EncodeToString(sum[:]), nil
}

// DeviceKey returns this PC's key of the Windows user from dir; it is created on first use.
// The file is protected with DPAPI (Windows).
func DeviceKey(dir string) (ed25519.PrivateKey, error) {
	path := filepath.Join(dir, "central-device.key")
	if b, err := os.ReadFile(path); err == nil {
		if plain, err := dpapi.Unprotect(b); err == nil && len(plain) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(plain), nil
		}
		return nil, errors.New("Der Geräteschlüssel für die Zentrale ist nicht lesbar (anderer Windows-Benutzer oder PC?)")
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	enc, err := dpapi.Protect(priv.Seed())
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, enc, 0o600); err != nil {
		return nil, err
	}
	return priv, nil
}

// Central is the store behind the Zentrale (HTTPS, certificate pinned by fingerprint).
type Central struct {
	URL      string // https://zentrale:8443
	Pin      string // confirmed certificate fingerprint (hex), "" = not trusted yet
	Account  string // Windows login as DOMAIN\user
	Computer string
	Key      ed25519.PrivateKey
	// OnRevoked (optional) is called when the Zentrale refuses a session that should still be
	// valid: account deleted, password reset, or the Zentrale restarted. Not called when a
	// session simply ran out.
	OnRevoked func()
	// Remember (optional) keeps the sign-in across restarts („Angemeldet bleiben“, remember.go).
	Remember RememberStore

	resumeMu sync.Mutex // one resume at a time

	mu           sync.Mutex
	gen          int // counts sign-ins and sign-outs by the user
	rememberDays int
	hc           *http.Client
	mustChange   bool
	signedIn     string // account of the running session
	token        string
	expiry       time.Time
	access       map[int]hostsource.HostAccess
}

var _ Store = (*Central)(nil)

func (c *Central) Kind() string { return KindCentral }

// Caps: the Zentrale stores folders, empty ones too; Termix-only features do not apply.
func (c *Central) Caps() Caps { return Caps{Folders: true} }

// Access is what the Zentrale reported for h at the last List or write.
func (c *Central) Access(h termix.Host) Access {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.access[h.ID]
	return Access{Connect: a.Connect, Manage: a.Manage, Account: a.Account, Reason: a.Reason}
}

func (c *Central) client() (*http.Client, error) {
	if c.hc != nil {
		return c.hc, nil
	}
	if _, err := hostPort(c.URL); err != nil {
		return nil, err
	}
	pin := c.Pin
	c.hc = &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout: connectTimeout,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				// The certificate is checked against the confirmed fingerprint only.
				InsecureSkipVerify: true,
				VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
					if len(raw) == 0 {
						return ErrFingerprintChanged
					}
					sum := sha256.Sum256(raw[0])
					if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(pin)) != 1 {
						return ErrFingerprintChanged
					}
					return nil
				},
			},
			DisableKeepAlives: false,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c.hc, nil
}

type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return e.Msg }

func (e *apiError) Is(target error) bool {
	switch target {
	case hostsource.ErrDenied:
		return e.Status == 401 || e.Status == 403
	case hostsource.ErrUnreachable, hostsource.ErrServerFault:
		return e.Status >= 500
	}
	return false
}

func (c *Central) raw(ctx context.Context, method, path, token string, in, out any) error {
	hc, err := c.client()
	if err != nil {
		return err
	}
	var body io.Reader
	upload, uploading := in.(uploadBody)
	dst, downloading := out.(io.Writer)
	if uploading || downloading {
		client := *hc
		client.Timeout = 15 * time.Minute
		hc = &client
	}
	if uploading {
		body = upload.reader()
	} else if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+"/api/v1/"+path, body)
	if err != nil {
		return err
	}
	if uploading {
		req.Header.Set("Content-Type", upload.mime())
		req.ContentLength = upload.length()
	} else if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, ErrFingerprintChanged) {
			return ErrFingerprintChanged
		}
		return unreachable(err)
	}
	defer resp.Body.Close()
	if downloading && resp.StatusCode == 200 {
		if strings.HasPrefix(path, "audit/export?") {
			if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/csv;") {
				return errors.New("Die Zentrale hat kein Protokoll geliefert")
			}
			_, err := io.Copy(dst, resp.Body)
			return err
		}
		if resp.Header.Get("Content-Type") != "application/vnd.sqlite3" || resp.ContentLength <= 0 {
			return errors.New("Die Zentrale hat keine Sicherungsdatei geliefert")
		}
		_, err := io.CopyN(dst, resp.Body, resp.ContentLength)
		if err != nil {
			return fmt.Errorf("Sicherung konnte nicht vollständig gespeichert werden: %w", err)
		}
		return nil
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if readErr != nil && resp.StatusCode < 300 {
		return unreachable(readErr)
	}
	if resp.StatusCode >= 300 || downloading {
		var e struct{ Error, Code string }
		_ = json.Unmarshal(data, &e)
		msg := e.Error
		switch {
		case resp.StatusCode == 403 && e.Code == "password-change-required":
			return hostsource.ErrPasswordChange
		case resp.StatusCode == 403 && msg == "Forbidden":
			msg = "Dafür fehlt die Berechtigung (Verwalten)"
		case resp.StatusCode == 409:
			msg = "Geht nicht: der Eintrag existiert schon oder wird noch benutzt"
		case msg == "":
			msg = fmt.Sprintf("Zentrale antwortet mit Fehler %d", resp.StatusCode)
		}
		return &apiError{resp.StatusCode, msg}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// LoginNeededError: the Zentrale wants account and password (own password or AD);
// the device key is not accepted there.
type LoginNeededError struct{ Method string }

func (e *LoginNeededError) Is(target error) bool { return target == hostsource.ErrLoginNeeded }

func (e *LoginNeededError) Error() string {
	if e.Method == "ldap" {
		return "Bitte an der Zentrale mit dem Windows-Konto (AD) und Passwort anmelden"
	}
	return "Bitte an der Zentrale mit Konto und Passwort anmelden"
}

var versionPattern = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,32}$`)

// Version asks the Zentrale for its version (no sign-in needed, pinned certificate).
// "" without an error: an older Zentrale that does not tell it.
func (c *Central) Version(ctx context.Context) (string, error) {
	if c.Pin == "" {
		return "", errors.New("Das Zertifikat der Zentrale ist noch nicht bestätigt")
	}
	var m struct{ Version string }
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	err := c.raw(ctx, "GET", "info", "", nil, &m)
	var ae *apiError
	if errors.As(err, &ae) && ae.Status == 404 {
		return "", nil
	}
	if err != nil || !versionPattern.MatchString(m.Version) {
		return "", err
	}
	return m.Version, nil
}

// methods asks how to sign in. Zentralen of the first test program know only the device key.
func (c *Central) methods(ctx context.Context) ([]string, error) {
	var m struct {
		Methods      []string
		RememberDays int
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	err := c.raw(ctx, "GET", "auth/methods", "", nil, &m)
	var ae *apiError
	if errors.As(err, &ae) && ae.Status == 404 {
		return []string{"geraet"}, nil
	}
	if err == nil {
		c.mu.Lock()
		c.rememberDays = m.RememberDays
		c.mu.Unlock()
	}
	return m.Methods, err
}

// sessionValid: a session is running (c.mu is held).
func (c *Central) sessionValid() bool {
	return c.token != "" && time.Now().Before(c.expiry.Add(-time.Minute))
}

// loginAnswer is what the Zentrale sends after a sign-in with password or a remembered one.
type loginAnswer struct {
	MustChangePassword bool
	Token              string
	Expires            string
	RememberToken      string
	RememberExpires    time.Time
}

// setSession keeps the session (c.mu is held).
func (c *Central) setSession(account string, lr loginAnswer) {
	exp, err := time.Parse(time.RFC3339, lr.Expires)
	if err != nil {
		exp = time.Now().Add(time.Hour)
	}
	c.mustChange, c.signedIn = lr.MustChangePassword, account
	c.token, c.expiry = lr.Token, exp
}

// NeedsLogin says which sign-in the user has to do by hand ("" = none, the device key does it
// or a session is running or could be resumed with a remembered sign-in). It asks the Zentrale with a short time limit, so errors show
// within seconds that it is not reachable.
func (c *Central) NeedsLogin(ctx context.Context) (string, error) {
	c.mu.Lock()
	valid := c.sessionValid()
	pending := c.mustChange
	c.mu.Unlock()
	if c.Pin == "" || valid && pending {
		// A locked session: List refuses it without asking the server, never the offline copy.
		return "", nil
	}
	if valid {
		_, err := c.methods(ctx)
		return "", err
	}
	// Auch bei abgelaufener Sitzung und ausgefallener Zentrale keine Offline-Kopie freigeben.
	if pending {
		return "passwort", nil
	}
	m, err := c.methods(ctx)
	if err != nil {
		return "", err
	}
	for _, x := range m {
		if x == "geraet" {
			return "", nil
		}
	}
	if len(m) == 0 {
		return "", errors.New("Die Zentrale bietet keinen Anmeldeweg an")
	}
	if ok, err := c.resume(ctx); err != nil || ok {
		return "", err
	}
	return m[0], nil
}

// PasswordLogin signs in with account and password. The password is sent once over the pinned
// TLS connection and not kept; the session token lasts until the Zentrale ends it. With remember
// the Zentrale also hands out a token for the next start (kept in c.Remember); without it an
// earlier one is given up.
func (c *Central) PasswordLogin(ctx context.Context, account, password string, remember bool) error {
	if c.Pin == "" {
		return errors.New("Das Zertifikat der Zentrale ist noch nicht bestätigt")
	}
	in := map[string]any{"account": account, "password": password, "computer": c.Computer}
	if remember && c.Remember != nil && c.RememberDays() > 0 { // an older Zentrale refuses unknown fields
		in["remember"] = true
	}
	var lr loginAnswer
	if err := c.raw(ctx, "POST", "auth/password", "", in, &lr); err != nil {
		return err
	}
	c.mu.Lock()
	c.gen++
	c.setSession(account, lr)
	c.mu.Unlock()
	c.Forget()
	if lr.RememberToken != "" && c.Remember != nil {
		if err := c.Remember.Save(Remembered{Account: account, Token: lr.RememberToken, Expires: lr.RememberExpires}); err != nil {
			log.Printf("Zentrale: „Angemeldet bleiben“ nicht möglich, Speichern fehlgeschlagen: %v", err)
			c.revoke(lr.RememberToken)
		}
	}
	return nil
}

// Logout forgets the session token and the remembered sign-in.
func (c *Central) Logout() {
	c.mu.Lock()
	c.gen++
	c.token = ""
	c.mustChange = false
	c.mu.Unlock()
	c.Forget()
}

// login signs in with the device key (challenge/response) and keeps the session token.
func (c *Central) login(ctx context.Context) error {
	if m, err := c.NeedsLogin(ctx); err != nil {
		return err
	} else if m != "" {
		return &LoginNeededError{Method: m}
	}
	c.mu.Lock()
	resumed := c.sessionValid()
	c.mu.Unlock()
	if resumed {
		return nil
	}
	if c.Key == nil {
		return errors.New("Kein Geräteschlüssel")
	}
	pub := base64.StdEncoding.EncodeToString(c.Key.Public().(ed25519.PublicKey))
	var ch struct{ ChallengeID, Nonce string }
	if err := c.raw(ctx, "POST", "auth/challenge", "", map[string]string{"account": c.Account, "computer": c.Computer, "publicKey": pub}, &ch); err != nil {
		return err
	}
	nonce, err := base64.StdEncoding.DecodeString(ch.Nonce)
	if err != nil {
		return errors.New("Ungültige Antwort der Zentrale")
	}
	sig := ed25519.Sign(c.Key, append([]byte("raxoon-login/1\x00"+c.Account+"\x00"), nonce...))
	var lr struct {
		Token   string
		Expires string
	}
	if err := c.raw(ctx, "POST", "auth/login", "", map[string]string{"challengeId": ch.ChallengeID, "signature": base64.StdEncoding.EncodeToString(sig)}, &lr); err != nil {
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == 401 {
			return &apiError{401, "Anmeldung an der Zentrale abgelehnt"}
		}
		return err
	}
	exp, err := time.Parse(time.RFC3339, lr.Expires)
	if err != nil {
		exp = time.Now().Add(time.Hour)
	}
	c.mu.Lock()
	c.signedIn = c.Account
	c.token, c.expiry = lr.Token, exp
	c.mu.Unlock()
	return nil
}

// do calls the API, signing in first (or again after the session ran out).
func (c *Central) do(ctx context.Context, method, path string, in, out any) error {
	if c.Pin == "" {
		fp, err := ProbeFingerprint(ctx, c.URL)
		if err != nil {
			return err
		}
		return &FingerprintError{Fingerprint: fp, URL: c.URL}
	}
	for try := 0; try < 2; try++ {
		c.mu.Lock()
		if c.mustChange && path != "me" && path != "me/password" && time.Now().Before(c.expiry.Add(-time.Minute)) {
			c.mu.Unlock()
			return hostsource.ErrPasswordChange
		}
		token := c.token
		if time.Now().After(c.expiry.Add(-time.Minute)) {
			token = ""
		}
		c.mu.Unlock()
		if token == "" {
			if err := c.login(ctx); err != nil {
				return err
			}
			c.mu.Lock()
			token = c.token
			c.mu.Unlock()
		}
		err := c.raw(ctx, method, path, token, in, out)
		if errors.Is(err, hostsource.ErrPasswordChange) || (err == nil && method == "POST" && path == "me/password") {
			c.mu.Lock()
			if token == c.token {
				c.mustChange = err != nil
			}
			c.mu.Unlock()
		}
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == 401 && try == 0 {
			c.mu.Lock()
			current := token == c.token // else someone signed in again (or out) meanwhile
			if current {
				c.token = ""
				c.mustChange = false
			}
			c.mu.Unlock()
			if current {
				// After a restart of the Zentrale the remembered sign-in still counts. If the
				// Zentrale refuses it too, resume calls OnRevoked itself.
				_, remembered := c.remembered()
				if ok, err := c.resume(ctx); err != nil {
					return err
				} else if !ok && !remembered && c.OnRevoked != nil {
					c.OnRevoked()
				}
			}
			continue
		}
		return err
	}
	return errors.New("Anmeldung an der Zentrale fehlgeschlagen")
}

// ── wire format (the fields the Zentrale accepts, no secrets) ──

type wireHost struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	IP             string   `json:"ip"`
	Port           int      `json:"port"`
	Username       string   `json:"username"`
	Folder         string   `json:"folder"`
	Tags           []string `json:"tags"`
	ConnectionType string   `json:"connectionType"`
	AuthType       string   `json:"authType"`
	Notes          string   `json:"notes"`
	Pin            bool     `json:"pin"`

	EnableSSH    bool `json:"enableSsh"`
	EnableRDP    bool `json:"enableRdp"`
	EnableVNC    bool `json:"enableVnc"`
	EnableTelnet bool `json:"enableTelnet"`
	SSHPort      int  `json:"sshPort"`
	RDPPort      int  `json:"rdpPort"`
	VNCPort      int  `json:"vncPort"`
	TelnetPort   int  `json:"telnetPort"`

	RDPUser            string `json:"rdpUser"`
	RDPDomain          string `json:"rdpDomain"`
	RDPIgnoreCert      bool   `json:"rdpIgnoreCert"`
	StatusCheckEnabled bool   `json:"statusCheckEnabled"`
	JumpHostIDs        []int  `json:"jumpHostIds"`
}

func toWire(h termix.Host) wireHost {
	w := wireHost{h.ID, h.Name, h.IP, h.Port, h.Username, h.Folder, h.Tags, h.ConnectionType, "none", h.Notes, h.Pin,
		h.EnableSSH, h.EnableRDP, h.EnableVNC, h.EnableTelnet, h.SSHPort, h.RDPPort, h.VNCPort, h.TelnetPort,
		h.RDPUser, h.RDPDomain, h.RDPIgnoreCert, h.StatusCheckEnabled, h.JumpHostIDs}
	if w.Tags == nil {
		w.Tags = []string{}
	}
	if w.JumpHostIDs == nil {
		w.JumpHostIDs = []int{}
	}
	return w
}

type hostOut struct {
	termix.Host
	Access     hostsource.HostAccess      `json:"access"`
	Credential *hostsource.HostCredential `json:"credential"`
}

// access is what the App keeps per host: the rights and the team login.
func (o hostOut) access() hostsource.HostAccess {
	a := o.Access
	a.Credential = o.Credential
	return a
}

func (c *Central) remember(o hostOut) termix.Host {
	c.mu.Lock()
	if c.access == nil {
		c.access = map[int]hostsource.HostAccess{}
	}
	c.access[o.ID] = o.access()
	c.mu.Unlock()
	return o.Host
}

func (c *Central) List(ctx context.Context) (hostsource.Snapshot, error) {
	var hs []hostOut
	if err := c.do(ctx, "GET", "hosts", nil, &hs); err != nil {
		return hostsource.Snapshot{}, err
	}
	var fs []folderRec
	if err := c.do(ctx, "GET", "folders", nil, &fs); err != nil {
		return hostsource.Snapshot{}, err
	}
	snap := hostsource.Snapshot{Server: strings.TrimRight(c.URL, "/"), Hosts: []termix.Host{}, Folders: []string{}, Access: map[int]hostsource.HostAccess{}}
	for _, o := range hs {
		snap.Hosts = append(snap.Hosts, o.Host)
		snap.Access[o.ID] = o.access()
	}
	for _, f := range fs {
		snap.Folders = append(snap.Folders, f.Path)
		if f.Manage {
			snap.ManagedFolders = append(snap.ManagedFolders, f.Path)
		}
	}
	c.mu.Lock()
	c.access = maps.Clone(snap.Access) // the caller reads its map without c.mu
	snap.Account = c.signedIn
	c.mu.Unlock()
	return snap, nil
}

var errNoPasswords = errors.New("Die Zentrale speichert keine Passwörter – Zugangsdaten über ein Anmeldeprofil auf dem PC verwenden")

func (c *Central) CreateHost(ctx context.Context, h termix.Host, auth termix.AuthEdit) (termix.Host, error) {
	if auth.Mode == termix.AuthPassword && auth.Password != "" {
		return termix.Host{}, errNoPasswords
	}
	h, err := applyProfile(h, auth)
	if err != nil {
		return termix.Host{}, err
	}
	h.ID = 0
	var o hostOut
	if err := c.do(ctx, "POST", "hosts", toWire(h), &o); err != nil {
		return termix.Host{}, err
	}
	return c.remember(o), nil
}

func (c *Central) UpdateHost(ctx context.Context, h termix.Host) error {
	var o hostOut
	if err := c.do(ctx, "PUT", fmt.Sprintf("hosts/%d", h.ID), toWire(h), &o); err != nil {
		return err
	}
	c.remember(o)
	return nil
}

func (c *Central) UpdateHostAuth(ctx context.Context, h termix.Host, auth termix.AuthEdit) error {
	if auth.Mode == termix.AuthPassword && auth.Password != "" {
		return errNoPasswords
	}
	h, err := applyProfile(h, auth)
	if err != nil {
		return err
	}
	return c.UpdateHost(ctx, h)
}

func (c *Central) DeleteHost(ctx context.Context, id int) error {
	return c.do(ctx, "DELETE", fmt.Sprintf("hosts/%d", id), nil, nil)
}

func (c *Central) MoveHosts(ctx context.Context, ids []int, folder string) error {
	for _, id := range ids {
		var o hostOut
		if err := c.do(ctx, "GET", fmt.Sprintf("hosts/%d", id), nil, &o); err != nil {
			return err
		}
		o.Folder = folder
		if err := c.UpdateHost(ctx, o.Host); err != nil {
			return err
		}
	}
	return nil
}

type folderRec struct {
	Manage bool   `json:"manage"`
	ID     int    `json:"id"`
	Path   string `json:"path"`
}

func (c *Central) folders(ctx context.Context) ([]folderRec, error) {
	var fs []folderRec
	err := c.do(ctx, "GET", "folders", nil, &fs)
	return fs, err
}

func (c *Central) CreateFolder(ctx context.Context, name string) error {
	return c.do(ctx, "POST", "folders", map[string]string{"path": name}, nil)
}

// RenameFolder renames the folder and the ones below it.
func (c *Central) RenameFolder(ctx context.Context, oldName, newName string) error {
	fs, err := c.folders(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, f := range fs { // parent first: ids are in creation order, so sort by depth
		if f.Path == oldName {
			found = true
			if err := c.do(ctx, "PUT", fmt.Sprintf("folders/%d", f.ID), map[string]string{"path": newName}, nil); err != nil {
				return err
			}
		}
	}
	if !found {
		return termix.ErrNotFound
	}
	for _, f := range fs {
		if rest, ok := strings.CutPrefix(f.Path, oldName+" / "); ok {
			if err := c.do(ctx, "PUT", fmt.Sprintf("folders/%d", f.ID), map[string]string{"path": newName + " / " + rest}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Central) DeleteFolder(ctx context.Context, name string) error {
	fs, err := c.folders(ctx)
	if err != nil {
		return err
	}
	for _, f := range fs {
		if f.Path == name {
			return c.do(ctx, "DELETE", fmt.Sprintf("folders/%d", f.ID), nil, nil)
		}
	}
	return termix.ErrNotFound
}

// Call is a plain request to the Zentrale's API as the signed-in user (administration).
// body is JSON or empty; the answer comes back as raw JSON. The Zentrale checks the rights.
func (c *Central) Call(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	var in any
	if len(body) > 0 {
		if !json.Valid(body) {
			return nil, errors.New("Ungültige Anfrage")
		}
		in = json.RawMessage(body)
	}
	var out json.RawMessage
	if err := c.do(ctx, method, path, in, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Central) ExportAudit(ctx context.Context, query string, dst io.Writer) error {
	return c.do(ctx, "GET", "audit/export?"+query, nil, dst)
}
