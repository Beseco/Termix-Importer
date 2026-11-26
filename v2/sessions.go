package main

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/danieljoos/wincred"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/connect"
	"termix-explorer/internal/rdpembed"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
)

// sessions holds the embedded SSH terminals and RDP windows.
type sessions struct {
	mu  sync.Mutex
	ssh map[string]*sshterm.Session
	rdp *rdpembed.Manager
}

func newSessions() *sessions {
	return &sessions{
		ssh: map[string]*sshterm.Session{},
		rdp: rdpembed.NewManager(func() uintptr { return rdpembed.FindWindow(uint32(os.Getpid()), "") }),
	}
}

func (s *sessions) closeAll() {
	s.mu.Lock()
	for id, t := range s.ssh {
		t.Close()
		delete(s.ssh, id)
	}
	s.mu.Unlock()
	s.rdp.CloseAll()
}

// login resolves how Termix itself would log in to the host (user, domain,
// password or key — credential, inherited folder credential, shared host).
func (a *App) login(h termix.Host) termix.Login {
	c, err := a.client()
	if err != nil {
		return termix.Login{User: h.Username}
	}
	proto := h.ConnectionType
	if proto == termix.SSH {
		proto = ""
	}
	return c.ResolveLogin(h, proto)
}

// SessionKind tells the UI how a host is opened: ssh | rdp | web.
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
}

// SSHOpen connects terminal session sid to host id. password/user/trustKey
// come from the prompts in the tab; empty means "use what Termix knows".
func (a *App) SSHOpen(sid string, id int, user, password, trustKey string, cols, rows int) SSHResult {
	h, err := a.cached(id)
	if err != nil {
		return SSHResult{Code: "error", Message: err.Error()}
	}
	lg := a.login(h)
	t := connect.TargetFor(h, lg)
	key, keyPass := lg.Key, lg.KeyPassword
	if user != "" {
		t.User = user
	}
	if password == "" {
		password = lg.Password
	} else {
		key = "" // the user typed a password: use exactly that
	}
	res := SSHResult{User: t.User, Address: t.Address}
	if t.User == "" {
		res.Code, res.Message = sshterm.CodeAuth, "Benutzername fehlt"
		return res
	}
	cfg := sshterm.DefaultConfig(a.store.Dir)
	sess, err := sshterm.Connect(cfg, sshterm.Target{
		Address: t.Address, Port: t.Port, User: t.User, Password: password, Key: key, KeyPass: keyPass,
		TrustKey: trustKey, Cols: cols, Rows: rows,
	}, func(b []byte) {
		runtime.EventsEmit(a.ctx, "ssh:data", sid, base64.StdEncoding.EncodeToString(b))
	}, func(err error) {
		a.sess.mu.Lock()
		delete(a.sess.ssh, sid)
		a.sess.mu.Unlock()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		runtime.EventsEmit(a.ctx, "ssh:closed", sid, msg)
	})
	if err != nil {
		var se *sshterm.Error
		if errors.As(err, &se) {
			res.Code, res.Message, res.Fingerprint = se.Code, se.Message, se.Fingerprint
		} else {
			res.Code, res.Message = "error", err.Error()
		}
		return res
	}
	a.sess.mu.Lock()
	a.sess.ssh[sid] = sess
	a.sess.mu.Unlock()
	res.OK = true
	return res
}

func (a *App) sshSession(sid string) *sshterm.Session {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	return a.sess.ssh[sid]
}

func (a *App) SSHWrite(sid, data string) {
	if s := a.sshSession(sid); s != nil {
		_ = s.Write([]byte(data))
	}
}

func (a *App) SSHResize(sid string, cols, rows int) {
	if s := a.sshSession(sid); s != nil {
		_ = s.Resize(cols, rows)
	}
}

func (a *App) SSHClose(sid string) {
	if s := a.sshSession(sid); s != nil {
		s.Close()
	}
}

// ── RDP ───────────────────────────────────────────────────────────

// RDPOpen starts mstsc for host id and embeds it into the tab area once the
// session window appears. width/height are the tab area in physical pixels.
func (a *App) RDPOpen(sid string, id int, width, height int) error {
	h, err := a.cached(id)
	if err != nil {
		return err
	}
	lg := a.login(h)
	t := connect.TargetFor(h, lg)
	if t.Address == "" {
		return errors.New("Host hat keine Adresse")
	}
	path, err := connect.WriteRDPFile(t, connect.RDPOptions{Width: width, Height: height})
	if err != nil {
		return err
	}
	if lg.Password != "" && t.User != "" {
		provideRDPPassword(t, lg.Password)
	}
	return a.sess.rdp.Start(sid, path,
		func() { runtime.EventsEmit(a.ctx, "rdp:attached", sid) },
		func(err error) {
			msg := ""
			if err != nil && !strings.Contains(err.Error(), "exit status") {
				msg = err.Error()
			}
			runtime.EventsEmit(a.ctx, "rdp:closed", sid, msg)
		})
}

// provideRDPPassword hands the Termix credential to mstsc via a temporary
// TERMSRV entry in the Windows credential store. An entry the user saved
// himself is never touched; ours is removed again after a minute.
func provideRDPPassword(t connect.Target, password string) {
	target := "TERMSRV/" + t.Address
	if _, err := wincred.GetDomainPassword(target); err == nil {
		return
	}
	user := t.User
	if t.Domain != "" && !strings.ContainsAny(user, `\@`) {
		user = t.Domain + `\` + user
	}
	c := wincred.NewDomainPassword(target)
	c.UserName = user
	c.SetPassword(password)
	c.Persist = wincred.PersistSession
	if c.Write() != nil {
		return
	}
	go func() {
		time.Sleep(60 * time.Second)
		if d, err := wincred.GetDomainPassword(target); err == nil && d.UserName == user {
			_ = d.Delete()
		}
	}()
}

// RDPBounds positions the embedded window (physical pixels, client area).
func (a *App) RDPBounds(sid string, x, y, w, h int, visible bool) {
	a.sess.rdp.SetBounds(sid, rdpembed.Rect{X: x, Y: y, W: w, H: h}, visible)
}

func (a *App) RDPFocus(sid string) { a.sess.rdp.Focus(sid) }

func (a *App) RDPClose(sid string) { a.sess.rdp.Close(sid) }

// EmbedSelfTest embeds the Windows character map instead of an RDP session,
// to check the window embedding without a server (TERMIX_EXPLORER_EMBEDTEST=1).
func (a *App) EmbedSelfTest(sid string) error {
	if os.Getenv("TERMIX_EXPLORER_EMBEDTEST") != "1" {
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
