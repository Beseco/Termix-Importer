package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/connect"
	"termix-explorer/internal/localshell"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/rdpembed"
	"termix-explorer/internal/rdphost"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/vnc"
)

// sessions holds the embedded SSH terminals, VNC tabs, local consoles and RDP windows.
type sessions struct {
	mu      sync.Mutex
	ssh     map[string]*sshterm.Session
	vnc     map[string]*vnc.Session
	live    map[string]*liveConn           // server views showing the live state
	pending map[string]*context.CancelFunc // connection attempts still running, by tab
	own     map[ownLogin]bool              // tabs that connect without the team login of a host
	local   *localshell.Manager            // has its own lock
	rdp     *rdpembed.Manager
}

func newSessions() *sessions {
	return &sessions{
		ssh:     map[string]*sshterm.Session{},
		vnc:     map[string]*vnc.Session{},
		live:    map[string]*liveConn{},
		pending: map[string]*context.CancelFunc{},
		own:     map[ownLogin]bool{},
		local:   localshell.NewManager(),
		rdp:     rdpembed.NewManager(func() uintptr { return rdpembed.FindWindow(uint32(os.Getpid()), "") }),
	}
}

func (s *sessions) closeAll() {
	closeAllFiles()
	s.mu.Lock()
	for _, c := range s.pending {
		(*c)()
	}
	for id, t := range s.ssh {
		t.Close()
		delete(s.ssh, id)
	}
	for id, v := range s.vnc {
		v.Close()
		delete(s.vnc, id)
	}
	for id, l := range s.live {
		go l.conn.Close()
		delete(s.live, id)
	}
	s.mu.Unlock()
	s.local.CloseAll()
	s.rdp.CloseAll()
}

// login resolves how Termix itself would log in to the host (user, domain,
// password or key — credential, inherited folder credential, shared host).
// A host that names a login profile uses this user's profile of that name instead.
func (a *App) login(h termix.Host) termix.Login {
	return a.withTierAccount(h, a.baseLogin(h))
}

func (a *App) baseLogin(h termix.Host) termix.Login {
	if lg, _, ok := a.profileLogin(h); ok {
		return lg
	}
	if a.offline() {
		return a.offlineLogin(h)
	}
	c, err := a.extras()
	if err != nil {
		return termix.Login{User: h.Username}
	}
	proto := h.ConnectionType
	if proto == termix.SSH {
		proto = ""
	}
	return c.ResolveLogin(h, proto)
}

// offlineLogin is the login without Termix: only the user names known from
// the host list (or the settings); passwords are typed in the tab.
func (a *App) offlineLogin(h termix.Host) termix.Login {
	l := termix.Login{User: h.Username, Source: "offline"}
	if h.ConnectionType != termix.RDP {
		return l
	}
	s, _ := a.store.Settings()
	l.User = firstNonEmpty(h.ProtocolAuth[termix.RDP].Username, h.RDPUser, h.Username, s.RDPUser)
	l.Domain = firstNonEmpty(h.RDPDomain, s.RDPDomain)
	return l
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// SessionKind tells the UI how a host is opened: ssh | rdp | vnc | web.
func (a *App) SessionKind(id int) string {
	h, err := a.cached(id)
	if err != nil {
		return "web"
	}
	switch h.ConnectionType {
	case termix.SSH, "":
		return "ssh"
	case termix.RDP:
		return "rdp"
	case termix.VNC:
		return "vnc"
	}
	return "web"
}

// ── SSH ───────────────────────────────────────────────────────────

// SSHResult reports how opening a terminal went.
type SSHResult struct {
	OK          bool   `json:"ok"`
	Code        string `json:"code"` // auth-required | hostkey-unknown | hostkey-changed | error
	Message     string `json:"message"`
	Fingerprint string `json:"fingerprint"`
	User        string `json:"user"`
	Address     string `json:"address"`
	// TeamHost (code team-login): the host whose team login failed, see UseOwnLogin.
	TeamHost int `json:"teamHost"`
}

// jumpChain resolves the host's Termix jump hosts with their own logins.
// A hop that names the same login profile as the target also gets the
// password typed for the target (typed), once the user confirmed that.
// A hop with a team login gets that one instead.
func (a *App) jumpChain(at attempt, h termix.Host, typed string) ([]sshterm.Hop, error) {
	target := logins.FromTags(h.Tags)
	var hops []sshterm.Hop
	for _, id := range h.JumpHostIDs {
		if id == h.ID {
			continue
		}
		j, err := a.cached(id)
		if err != nil {
			return nil, errors.New("Sprunghost (ID " + strconv.Itoa(id) + ") nicht gefunden — Liste aktualisieren")
		}
		jh := termix.Host{ID: j.ID, Name: j.Name, IP: j.IP, Username: j.Username, AuthType: j.AuthType, CredentialID: j.CredentialID,
			OverrideCredentialUsername: j.OverrideCredentialUsername, ConnectionType: termix.SSH, Raw: j.Raw, Tags: j.Tags}
		if team, err := a.teamLogin(at, j, termix.SSH); err != nil {
			return nil, err
		} else if team != nil {
			hops = append(hops, team.hop())
			continue
		}
		lg := a.login(jh)
		port := j.Port
		if j.ConnectionType != termix.SSH && j.SSHPort > 0 {
			port = j.SSHPort
		}
		hop := sshterm.Hop{ID: j.ID, Name: j.Name, Address: j.IP, Port: port, User: lg.User,
			Password: lg.Password, Key: lg.Key, KeyPass: lg.KeyPassword, KeyOnly: lg.KeyOnly}
		if _, r, ok := a.profileLogin(jh); ok {
			hop.AuthHint = profileHint(r)
			hop.NeedAgent = r.Found && r.Method == logins.MethodAgent && hop.Password == "" && hop.Key == ""
			if typed != "" && sameProfile(target, r.Profile) {
				if a.typedTrusted(h, jh, r.Profile) {
					hop.Password = typed
					hop.NeedAgent = false
				} else {
					hop.Password = ""
					hop.AuthHint = "Profil „" + r.Profile + "“: Passwort wurde für diesen Sprung-Host (" + j.IP + ") nicht freigegeben"
				}
			}
		} else if a.offline() { // no Termix passwords: only keys / ssh-agent work for hops
			hop.AuthHint = "Anmeldung offline nur mit SSH-Schlüssel möglich"
		}
		hops = append(hops, hop)
	}
	return hops, nil
}

// sshTarget builds the SSH target of a host: login profile or Termix login
// (or what the user typed in the tab), jump hosts and the trusted fingerprint.
func (a *App) sshTarget(at attempt, h termix.Host, user, password, trustKey string) (sshterm.Target, SSHResult, bool) {
	if why := a.connectBlocked(h.ID); why != "" {
		return sshterm.Target{}, SSHResult{Code: "error", Message: why}, false
	}
	if password == "" { // a typed password is the user's own login
		team, err := a.teamLogin(at, h, termix.SSH)
		if err != nil {
			return sshterm.Target{}, teamFailure(SSHResult{}, err), false
		}
		if team != nil {
			hop := team.hop()
			res := SSHResult{Address: hop.Address}
			jumps, err := a.jumpChain(at, team.Host, "")
			if err != nil {
				return sshterm.Target{}, teamFailure(res, err), false
			}
			return sshterm.Target{Jumps: jumps, Address: hop.Address, Port: hop.Port, User: hop.User, Password: hop.Password,
				Key: hop.Key, KeyPass: hop.KeyPass, KeyOnly: true, TrustKey: trustKey}, res, true
		}
	}
	lg := a.login(h)
	t := connect.TargetFor(h, lg)
	key, keyPass := lg.Key, lg.KeyPassword
	typed := password
	if user != "" {
		t.User = user
	}
	if password == "" {
		password = lg.Password
		if password == "" && key == "" {
			password = a.rememberedHostPassword(h, termix.SSH)
		}
	} else {
		key = "" // the user typed a password: use exactly that
	}
	res := SSHResult{User: t.User, Address: t.Address}
	if t.User == "" {
		res.Code, res.Message = sshterm.CodeAuth, "Benutzername fehlt"
		return sshterm.Target{}, res, false
	}
	if _, r, ok := a.profileLogin(h); ok && needsPassword(r, user, typed) {
		res.Code, res.Message = sshterm.CodeAuth, r.Hint
		return sshterm.Target{}, res, false
	}
	jumps, err := a.jumpChain(at, h, typed)
	if err != nil {
		return sshterm.Target{}, teamFailure(res, err), false
	}
	needAgent := false
	if _, r, ok := a.profileLogin(h); ok && r.Found && r.Method == logins.MethodAgent && typed == "" {
		needAgent = true
	}
	return sshterm.Target{Jumps: jumps, Address: t.Address, Port: t.Port, User: t.User,
		Password: password, Key: key, KeyPass: keyPass, TrustKey: trustKey, NeedAgent: needAgent, KeyOnly: lg.KeyOnly}, res, true
}

func sshFailure(res SSHResult, err error) SSHResult {
	var se *sshterm.Error
	if errors.As(err, &se) {
		res.Code, res.Message, res.Fingerprint = se.Code, se.Message, se.Fingerprint
	} else {
		res.Code, res.Message = "error", err.Error()
	}
	return res
}

// SSHOpen connects terminal session sid to host id. password/user/trustKey
// come from the prompts in the tab; empty means "use what Termix knows".
// remember saves a typed password after the login (if the profile allows it).
func (a *App) SSHOpen(sid string, id int, user, password, trustKey string, cols, rows int, remember bool) (res SSHResult) {
	if a.locked() {
		return SSHResult{Code: "error", Message: errLocked.Error()}
	}
	h, err := a.cached(id)
	if err != nil {
		return SSHResult{Code: "error", Message: err.Error()}
	}
	ctx, done := a.sess.begin(sid)
	defer done()
	defer func() { logResult("SSH", id, &res) }()
	defer caught("SSH", id, &res)
	a.logAttempt("SSH", h, password != "")
	at := attempt{ctx, sid}
	tgt, res, ok := a.sshTarget(at, h, user, password, trustKey)
	if !ok {
		return res
	}
	tgt.Cols, tgt.Rows = cols, rows
	sess, err := sshterm.Connect(a.sshConfig(ctx, sid, h), tgt, func(b []byte) {
		emitEvent(a.ctx, "ssh:data", sid, base64.StdEncoding.EncodeToString(b))
	}, func(err error) {
		a.sess.mu.Lock()
		delete(a.sess.ssh, sid)
		a.sess.mu.Unlock()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		emitEvent(a.ctx, "ssh:closed", sid, msg)
	})
	if err != nil {
		return a.teamRefused(at, h, password, sshFailure(res, err), err)
	}
	a.sess.mu.Lock()
	cancelled := ctx.Err() != nil // the tab was closed at the last moment
	if !cancelled {
		a.sess.ssh[sid] = sess
	}
	a.sess.mu.Unlock()
	if cancelled {
		sess.Close()
		res.Code, res.Message = sshterm.CodeCancelled, "Verbindung abgebrochen"
		return res
	}
	a.rememberer(h, termix.SSH, password, remember)()
	res.OK = true
	return res
}

func (a *App) sshSession(sid string) *sshterm.Session {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	return a.sess.ssh[sid]
}

// SSHWrite, SSHResize and SSHClose serve every terminal tab: SSH sessions
// and local consoles (LocalShellOpen) share the same terminal ids and events.
// While the app is locked input is dropped (not queued); output keeps running.
func (a *App) SSHWrite(sid, data string) {
	if a.locked() {
		return
	}
	if s := a.sshSession(sid); s != nil {
		_ = s.Write([]byte(data))
		return
	}
	if a.sess.local.Has(sid) {
		_ = a.sess.local.Write(sid, []byte(data))
	}
}

func (a *App) SSHResize(sid string, cols, rows int) {
	if s := a.sshSession(sid); s != nil {
		_ = s.Resize(cols, rows)
		return
	}
	_ = a.sess.local.Resize(sid, cols, rows)
}

// SSHClose also cancels an attempt that is still running.
func (a *App) SSHClose(sid string) {
	a.sess.cancel(sid)
	if s := a.sshSession(sid); s != nil {
		s.Close()
		return
	}
	a.sess.local.Close(sid)
}

// ── Lokale Konsole ────────────────────────────────────────────────

// LocalShells lists the consoles on this PC (PowerShell, PowerShell 7 when
// installed, Command Prompt); empty outside Windows.
func (a *App) LocalShells() []localshell.Shell {
	sh := localshell.Available()
	if sh == nil {
		return []localshell.Shell{}
	}
	return sh
}

// localClosedMessage is what the tab shows when the console has ended.
func localClosedMessage(code int) string {
	if code == 0 {
		return "Sitzung beendet"
	}
	if code < 0 {
		return "Sitzung beendet (Ende nicht lesbar)"
	}
	return fmt.Sprintf("Sitzung beendet (Exit-Code %d)", code)
}

// LocalShellOpen starts console shellID (see LocalShells) for terminal sid,
// hidden behind a pseudo console in the user's profile folder. Output and the
// end of the session arrive as "ssh:data" / "ssh:closed" like an SSH tab;
// keystrokes, size and closing go through SSHWrite/SSHResize/SSHClose.
func (a *App) LocalShellOpen(sid, shellID string, cols, rows int) error {
	if a.locked() {
		return errLocked
	}
	if a.sshSession(sid) != nil {
		return fmt.Errorf("Terminal %s ist schon geöffnet", sid)
	}
	return a.sess.local.Open(sid, shellID, cols, rows, func(b []byte) {
		runtime.EventsEmit(a.ctx, "ssh:data", sid, base64.StdEncoding.EncodeToString(b))
	}, func(code int) {
		runtime.EventsEmit(a.ctx, "ssh:closed", sid, localClosedMessage(code))
	})
}

// adminSteps is what the tab shows while an administrator console starts.
var adminSteps = map[localshell.AdminStep]string{
	localshell.StepConsent: "Bitte die Nachfrage von Windows bestätigen …",
	localshell.StepStart:   "Die Konsole wird mit Administratorrechten gestartet …",
}

// LocalShellOpenAdmin is LocalShellOpen with administrator rights; Raxoon itself
// stays without them (see internal/localshell/admin.go). Windows asks the user
// first. Code "declined": they said no; "cancelled": the tab gave up waiting.
func (a *App) LocalShellOpenAdmin(sid, shellID string, cols, rows int) SSHResult {
	if a.locked() {
		return SSHResult{Code: "error", Message: errLocked.Error()}
	}
	if a.sshSession(sid) != nil {
		return SSHResult{Code: "error", Message: fmt.Sprintf("Terminal %s ist schon geöffnet", sid)}
	}
	ctx, done := a.sess.begin(sid)
	defer done()
	log.Printf("Administrator-Konsole %q: angefordert", shellID)
	err := a.sess.local.OpenAdmin(ctx, sid, shellID, cols, rows, rdpembed.FindWindow(uint32(os.Getpid()), ""),
		func(s localshell.AdminStep, limit time.Duration) { a.status(sid, adminSteps[s], limit) },
		func(b []byte) { emitEvent(a.ctx, "ssh:data", sid, base64.StdEncoding.EncodeToString(b)) },
		func(code int) {
			log.Printf("Administrator-Konsole %q: beendet (%d)", shellID, code)
			emitEvent(a.ctx, "ssh:closed", sid, localClosedMessage(code))
		})
	res := SSHResult{OK: err == nil}
	switch {
	case err == nil:
		log.Printf("Administrator-Konsole %q: geöffnet", shellID)
		return res
	case errors.Is(err, localshell.ErrDeclined):
		res.Code, res.Message = "declined", err.Error()
	case ctx.Err() != nil:
		res.Code, res.Message = sshterm.CodeCancelled, "Start abgebrochen"
	default:
		res.Code, res.Message = "error", err.Error()
	}
	log.Printf("Administrator-Konsole %q: nicht geöffnet (%s): %s", shellID, res.Code, res.Message)
	return res
}

// ── RDP ───────────────────────────────────────────────────────────

// rdpOptions builds the helper options for a host (address by DNS name).
// user/password typed in the tab win over the Termix login. Without Termix
// and without a typed password it answers "auth-required:<user>" so the tab
// asks for it.
// A login profile without a usable password asks in the tab as well.
func (a *App) rdpOptions(at attempt, h termix.Host, user, password string) (rdphost.Options, string, error) {
	if why := a.connectBlocked(h.ID); why != "" {
		return rdphost.Options{}, "", errors.New(why)
	}
	if password == "" { // a typed password is the user's own login
		team, err := a.teamLogin(at, h, termix.RDP)
		if err != nil {
			return rdphost.Options{}, "", err
		}
		if team != nil {
			t := connect.TargetFor(team.Host, team.rdpLogin())
			return rdphost.Options{Server: t.Address, Port: t.Port, User: t.User, Domain: t.Domain, Title: team.Host.Name}, team.Secret, nil
		}
	}
	lg := a.login(h)
	typed := password
	if user != "" {
		lg.User = user
	}
	if password != "" {
		lg.Password = password
	}
	if lg.Password == "" {
		lg.Password = a.rememberedHostPassword(h, termix.RDP)
	}
	t := connect.TargetFor(h, lg)
	if t.Address == "" {
		return rdphost.Options{}, "", errors.New("Host hat keine Adresse")
	}
	_, r, isProfile := a.profileLogin(h)
	if isProfile && logins.IsKeyMethod(r.Method) && typed == "" {
		// SSH keys do not log in to Remote Desktop: ask for the password.
		r.Password, r.Found = "", true
		r.Method = logins.MethodAsk
	}
	if (isProfile && needsPassword(r, user, typed)) || (lg.Password == "" && a.offline()) {
		return rdphost.Options{}, "", fmt.Errorf("auth-required:%s", t.User)
	}
	return rdphost.Options{Server: t.Address, Port: t.Port, User: t.User, Domain: t.Domain, Title: h.Name}, lg.Password, nil
}

// RDPOpen starts a Remote Desktop session for host id and embeds it into the
// tab area. width/height are the tab area in physical pixels, scale the
// display scaling in percent. user/password come from the prompt in the tab
// ("" = Termix login). The password goes to the helper via stdin.
// remember saves the typed password (if the profile allows it).
func (a *App) RDPOpen(sid string, id int, width, height, scale int, user, password string, remember bool) error {
	if a.locked() {
		return errLocked
	}
	h, err := a.cached(id)
	if err != nil {
		return err
	}
	typed := password
	ctx, done := a.sess.begin(sid)
	defer done()
	at := attempt{ctx, sid}
	a.logAttempt("RDP", h, typed != "")
	o, password, err := a.rdpOptions(at, h, user, password)
	if err != nil {
		log.Printf("RDP Host %d: nicht gestartet: %v", id, err)
		return rdpTeamError(err)
	}
	if ctx.Err() != nil { // the tab was closed meanwhile
		return errors.New("Verbindung abgebrochen")
	}
	team := typed == "" && a.usesTeamLogin(at, id)
	o.Width, o.Height, o.Scale = width, height, scale
	exe, err := rdphost.Path()
	if err != nil {
		return err
	}
	watch := watchRDP(func() { a.sess.rdp.Close(sid) })
	err = a.sess.rdp.Start(sid, rdpembed.Spec{Exe: exe, Args: rdphost.Args(o), Stdin: password, HandleOnStdout: true},
		func() {
			watch.stop()
			log.Printf("RDP Host %d: Fenster ist da", id)
			// remember only once the session really came up, not when the helper starts
			a.rememberer(h, termix.RDP, typed, remember)()
			runtime.EventsEmit(a.ctx, "rdp:attached", sid)
		},
		func(msg string) {
			watch.stop()
			teamHost := 0 // offer the user's own login
			if team && strings.HasPrefix(msg, "Verbindung nicht möglich") {
				teamHost = id
			}
			msg = watch.message(msg)
			log.Printf("RDP Host %d: beendet: %s", id, msg)
			runtime.EventsEmit(a.ctx, "rdp:closed", sid, msg, teamHost)
		})
	if err != nil {
		watch.stop()
		log.Printf("RDP Host %d: nicht gestartet: %v", id, err)
	}
	return err
}

// openRDPWindow starts a session in its own window (also with the password).
// Offline without a password it fails, so ConnectHost falls back to mstsc,
// which asks for the login itself.
func (a *App) openRDPWindow(h termix.Host) error {
	o, password, err := a.rdpOptions(attempt{}, h, "", "")
	if err != nil {
		return err
	}
	o.Window = true
	exe, err := rdphost.Path()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, rdphost.Args(o)...)
	cmd.Stdin = strings.NewReader(password + "\n")
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() //nolint:errcheck
	return nil
}

// RDPBounds positions the embedded window (physical pixels, client area).
func (a *App) RDPBounds(sid string, x, y, w, h int, visible bool) {
	visible = visible && !a.locked()
	a.sess.rdp.SetBounds(sid, rdpembed.Rect{X: x, Y: y, W: w, H: h}, visible)
}

func (a *App) RDPFocus(sid string) {
	if !a.locked() {
		a.sess.rdp.Focus(sid)
	}
}

// RDPClose also cancels an attempt that still waits for the Zentrale.
func (a *App) RDPClose(sid string) {
	a.sess.cancel(sid)
	a.sess.rdp.Close(sid)
}

// EmbedSelfTest embeds the Windows character map instead of an RDP session,
// to check the window embedding without a server (TERMIX_EXPLORER_EMBEDTEST=1).
func (a *App) EmbedSelfTest(sid string) error {
	if store.Env("EMBEDTEST") != "1" {
		return errors.New("nicht aktiviert")
	}
	cmd := exec.Command("charmap.exe")
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		for i := 0; i < 40; i++ {
			if hw := rdpembed.FindWindow(uint32(cmd.Process.Pid), ""); hw != 0 {
				a.sess.rdp.AttachExisting(sid, cmd, hw)
				runtime.EventsEmit(a.ctx, "rdp:attached", sid)
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
	return nil
}
