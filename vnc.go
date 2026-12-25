package main

import (
	"encoding/base64"
	"log"
	"net"
	"strconv"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/vnc"
)

// ── VNC ───────────────────────────────────────────────────────────

// vncPassword is the password for the VNC server of h: typed, from the login
// profile, from Termix or remembered. Empty with a message: ask in the tab.
// VNC knows no user, so the tier account of the Zentrale is never used here.
func (a *App) vncPassword(h termix.Host, typed string, asked bool) (string, string) {
	if typed != "" {
		return typed, ""
	}
	lg, r, isProfile := a.profileLogin(h)
	if !isProfile {
		lg = a.baseLogin(h)
	}
	if lg.Password != "" {
		return lg.Password, ""
	}
	if isProfile && !asked {
		if r.Found && logins.IsKeyMethod(r.Method) {
			return "", "SSH-Schlüssel gelten nicht für VNC. Bitte das VNC-Passwort eingeben."
		}
		return "", r.Hint
	}
	return a.rememberedHostPassword(h, termix.VNC), ""
}

// VNCOpen connects tab sid to the VNC server of host id. password and trustKey
// (of a jump host) come from the prompts in the tab; asked: the prompt was
// answered, an empty password then means "the server needs none".
// The picture arrives as "vnc:data", the end as "vnc:closed".
func (a *App) VNCOpen(sid string, id int, password, trustKey string, asked, remember bool) (res SSHResult) {
	if a.locked() {
		return SSHResult{Code: "error", Message: errLocked.Error()}
	}
	h, err := a.cached(id)
	if err != nil {
		return SSHResult{Code: "error", Message: err.Error()}
	}
	if why := a.connectBlocked(id); why != "" {
		return SSHResult{Code: "error", Message: why}
	}
	if h.IP == "" {
		return SSHResult{Code: "error", Message: "Host hat keine Adresse"}
	}
	ctx, done := a.sess.begin(sid)
	defer done()
	defer func() { logResult("VNC", id, &res) }()
	defer caught("VNC", id, &res)
	a.logAttempt("VNC", h, password != "")
	at := attempt{ctx, sid}
	var team *teamLogin
	if password == "" { // a typed password is the user's own login
		if team, err = a.teamLogin(at, h, termix.VNC); err != nil {
			return teamFailure(res, err)
		}
		if team != nil {
			h = team.Host
		}
	}
	port := h.Port
	if port == 0 {
		port = h.VNCPort
	}
	if port == 0 {
		port = 5900
	}
	res.Address = net.JoinHostPort(h.IP, strconv.Itoa(port))
	pw, hint := "", ""
	if team != nil {
		pw = team.Secret
	} else {
		pw, hint = a.vncPassword(h, password, asked)
	}
	if hint != "" {
		res.Code, res.Message = sshterm.CodeAuth, hint
		return res
	}
	jumps, err := a.jumpChain(at, h, password)
	if err != nil {
		return teamFailure(res, err)
	}
	sess, err := vnc.Connect(a.stepConfig(ctx, sid, "VNC", h),
		sshterm.Target{Jumps: jumps, Address: h.IP, Port: port, TrustKey: trustKey}, pw, a.locked)
	if err != nil {
		return a.teamRefused(at, h, password, sshFailure(res, err), err)
	}
	a.sess.mu.Lock()
	old := a.sess.vnc[sid]
	cancelled := ctx.Err() != nil // the tab was closed at the last moment
	if !cancelled {
		a.sess.vnc[sid] = sess
	}
	a.sess.mu.Unlock()
	if old != nil {
		old.Close()
	}
	if cancelled {
		sess.Close()
		res.Code, res.Message = sshterm.CodeCancelled, "Verbindung abgebrochen"
		return res
	}
	a.rememberer(h, termix.VNC, password, remember)()
	go func() {
		err := sess.Run(func(b []byte) {
			emitEvent(a.ctx, "vnc:data", sid, base64.StdEncoding.EncodeToString(b))
		})
		a.sess.mu.Lock()
		current := a.sess.vnc[sid] == sess
		if current {
			delete(a.sess.vnc, sid)
		}
		a.sess.mu.Unlock()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		log.Printf("VNC Host %d: beendet: %s", id, msg)
		if current { // not when the tab has already connected again
			emitEvent(a.ctx, "vnc:closed", sid, msg)
		}
	}()
	res.OK = true
	return res
}

func (a *App) vncSession(sid string) *vnc.Session {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	return a.sess.vnc[sid]
}

// VNCWrite passes data of the viewer (base64) to the server. The tab waits for
// the answer before it sends more, so the order is kept. While the app is
// locked the session drops input itself.
func (a *App) VNCWrite(sid, data string) error {
	s := a.vncSession(sid)
	if s == nil {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	return s.Write(b)
}

// VNCClose also cancels an attempt that is still running.
func (a *App) VNCClose(sid string) {
	a.sess.cancel(sid)
	a.sess.mu.Lock()
	s := a.sess.vnc[sid]
	delete(a.sess.vnc, sid)
	a.sess.mu.Unlock()
	if s != nil {
		s.Close()
	}
}

// releaseInput lets go of keys and mouse buttons in all VNC sessions (app lock).
func (s *sessions) releaseInput() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.vnc {
		go v.Release() // a stuck server must not hold up the lock
	}
}
