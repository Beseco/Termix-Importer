package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"termix-explorer/internal/livestate"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
)

// ── Server view: overview ─────────────────────────────────────────

// HostChange says who created or changed a server, and when (RFC 3339).
type HostChange struct {
	By string `json:"by"`
	At string `json:"at"`
}

// HostHistory is what the Zentrale tells about the entry of a server.
type HostHistory struct {
	Created  *HostChange `json:"created,omitempty"`
	Changed  *HostChange `json:"changed,omitempty"`
	Imported bool        `json:"imported"` // taken over from Termix: nobody is named as creator
}

// HostHistory asks the Zentrale who created and last changed host id. It only
// exists there; an older Zentrale answers with an error, the view then leaves it out.
func (a *App) HostHistory(id int) (HostHistory, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return HostHistory{}, err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 15*time.Second)
	defer cancel()
	out, err := c.Call(ctx, "GET", fmt.Sprintf("hosts/%d/history", id), nil)
	if err != nil {
		return HostHistory{}, err
	}
	var h HostHistory
	return h, json.Unmarshal(out, &h)
}

// ── Server view: live state (Linux) ───────────────────────────────

// LiveResult is one answer of the live state: the login as in a tab, and the values.
type LiveResult struct {
	Login SSHResult        `json:"login"`
	State *livestate.State `json:"state,omitempty"`
}

const (
	codeNoState = "no-state" // logged in, but no Linux or no answer that can be used
	codeLocked  = "locked"   // the app is locked: ask again later
	codeClosed  = "closed"   // the connection is gone: connect again
)

// liveConn is the connection of an open server view. It is kept between the
// queries, so the server sees one login and Bitwarden asks once.
type liveConn struct {
	conn *sshterm.Conn
	host termix.Host
	addr string
	mu   sync.Mutex // one query at a time
}

// queryState runs the fixed script; err is a time limit or a broken connection.
func queryState(c *sshterm.Conn) (st *livestate.State, unusable, err error) {
	out, err := c.Output(livestate.Command, livestate.Script, livestate.MaxOutput)
	if err != nil {
		return nil, nil, err
	}
	st, unusable = livestate.Parse(out)
	return st, unusable, nil
}

// LiveOpen connects view sid to host id and returns the first values. The
// parameters are those of SSHOpen. Values only go to the UI: they are neither
// stored nor logged nor sent to the Zentrale.
func (a *App) LiveOpen(sid string, id int, user, password, trustKey string, remember bool) (out LiveResult) {
	res := &out.Login
	if a.locked() {
		*res = SSHResult{Code: codeLocked, Message: errLocked.Error()}
		return out
	}
	h, err := a.cached(id)
	if err != nil {
		*res = SSHResult{Code: "error", Message: err.Error()}
		return out
	}
	ctx, done := a.sess.begin(sid)
	defer done()
	defer func() { logResult("Live-Zustand", id, res) }()
	defer caught("Live-Zustand", id, res)
	a.logAttempt("Live-Zustand", h, password != "")
	tgt, r, ok := a.sshTarget(attempt{ctx, sid}, h, user, password, trustKey)
	*res = r
	if !ok {
		return out
	}
	var unusable error
	conn, err := sshterm.DialWith(a.stepConfig(ctx, sid, "Live-Zustand", h), tgt, sshterm.StepState, func(c *sshterm.Conn) (err error) {
		out.State, unusable, err = queryState(c)
		return err
	})
	if err != nil {
		out.State = nil
		var use *sshterm.UseError
		if errors.As(err, &use) {
			res.Code, res.Message = codeNoState, livestate.ErrNotLinux.Error()
			return out
		}
		*res = a.teamRefused(attempt{ctx, sid}, h, password, sshFailure(*res, err), err)
		return out
	}
	a.rememberer(h, termix.SSH, password, remember)()
	if unusable != nil {
		conn.Close()
		res.Code, res.Message = codeNoState, unusable.Error()
		return out
	}
	a.sess.mu.Lock()
	old := a.sess.live[sid]
	cancelled := ctx.Err() != nil // the view was closed at the last moment
	if !cancelled {
		a.sess.live[sid] = &liveConn{conn: conn, host: h, addr: res.Address}
	}
	a.sess.mu.Unlock()
	if old != nil {
		go old.conn.Close()
	}
	if cancelled {
		conn.Close()
		out.State = nil
		res.Code, res.Message = sshterm.CodeCancelled, "Verbindung abgebrochen"
		return out
	}
	res.OK = true
	return out
}

// LiveRefresh asks again on the connection of view sid. While the app is
// locked nothing is sent to the server.
func (a *App) LiveRefresh(sid string) (out LiveResult) {
	res := &out.Login
	if a.locked() {
		*res = SSHResult{Code: codeLocked, Message: errLocked.Error()}
		return out
	}
	a.sess.mu.Lock()
	l := a.sess.live[sid]
	a.sess.mu.Unlock()
	if l == nil {
		*res = SSHResult{Code: codeClosed, Message: "Die Verbindung zum Server ist beendet."}
		return out
	}
	// The right to connect may have been withdrawn since.
	if why := a.connectBlocked(l.host.ID); why != "" {
		a.LiveClose(sid)
		*res = SSHResult{Code: "error", Message: why}
		return out
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	defer caught("Live-Zustand", l.host.ID, res)
	var unusable error
	err := l.conn.Use(sshterm.DefaultConfig(a.store.Dir), sshterm.StepState, l.addr, func(c *sshterm.Conn) (err error) {
		out.State, unusable, err = queryState(c)
		return err
	})
	if err == nil && unusable == nil {
		res.OK = true
		return out
	}
	out.State = nil
	a.LiveClose(sid)
	var se *sshterm.Error
	switch {
	case errors.As(err, &se):
		res.Code, res.Message = se.Code, se.Message
	case err == nil:
		res.Code, res.Message = codeNoState, unusable.Error()
	default:
		res.Code, res.Message = codeClosed, "Die Verbindung zum Server wurde unterbrochen."
	}
	log.Printf("Live-Zustand Host %d: beendet (%s): %s", l.host.ID, res.Code, res.Message)
	return out
}

// LiveClose ends the connection of view sid, also an attempt still running.
func (a *App) LiveClose(sid string) {
	a.sess.cancel(sid)
	a.sess.mu.Lock()
	l := a.sess.live[sid]
	delete(a.sess.live, sid)
	a.sess.mu.Unlock()
	if l != nil {
		go l.conn.Close() // a stuck connection must not hold up the view
	}
}
