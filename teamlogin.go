package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"strings"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
)

// ── Team logins (shared passwords and SSH keys of the Zentrale) ───
//
// A team login at a host goes before login profile, tier account and remembered
// passwords. Only a password typed by the user, or their choice "Mit eigener
// Anmeldung" (UseOwnLogin), replaces it – never Raxoon silently. The secret is
// fetched for each attempt, stays in memory and only goes to the host the
// Zentrale names in the same answer.

// codeTeam: the team login cannot be used; TeamHost says at which host.
const codeTeam = "team-login"

// teamLimit is how long the Zentrale may take to hand out a team login.
var teamLimit = 15 * time.Second

// attempt is the connection attempt a login is needed for (zero: without a tab).
type attempt struct {
	ctx context.Context
	sid string
}

type ownLogin struct {
	sid  string
	host int
}

// teamLogin is a fetched team login with the jump-host/SSH view on it.
type teamLogin struct{ hoststore.TeamLogin }

// teamError: the team login of host cannot be used.
type teamError struct {
	host int
	msg  string
}

func (e *teamError) Error() string { return e.msg }

// UseOwnLogin makes tab sid connect to host id with the user's own login (profile,
// account, typed password) instead of the team login. It holds until the tab is closed.
func (a *App) UseOwnLogin(sid string, id int) {
	a.sess.mu.Lock()
	a.sess.own[ownLogin{sid, id}] = true
	a.sess.mu.Unlock()
}

// teamLoginAt is the team login the Zentrale named for host id (nil = none, or no Zentrale).
func (a *App) teamLoginAt(id int) *hostsource.HostCredential {
	if s, err := a.store.Settings(); err != nil || s.HostSource != hostsource.ModeCentral {
		return nil
	}
	acc, _ := a.centralAccess(id)
	return acc.Credential
}

// usesTeamLogin: this attempt connects to host id with the team login.
func (a *App) usesTeamLogin(at attempt, id int) bool {
	a.sess.mu.Lock()
	own := a.sess.own[ownLogin{at.sid, id}]
	a.sess.mu.Unlock()
	return !own && a.teamLoginAt(id) != nil
}

// teamLogin fetches the team login of h for protocol proto. nil without an error:
// the user's own login applies. Errors are *teamError or the cancelled attempt.
func (a *App) teamLogin(at attempt, h termix.Host, proto string) (*teamLogin, error) {
	if !a.usesTeamLogin(at, h.ID) {
		return nil, nil
	}
	name := a.teamLoginAt(h.ID).Name
	fail := func(msg string) (*teamLogin, error) {
		return nil, &teamError{h.ID, "Team-Zugang „" + name + "“ für „" + h.Name + "“: " + msg}
	}
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	c, err := a.centralClient(s)
	if err != nil {
		return fail(err.Error())
	}
	parent := at.ctx
	if parent == nil {
		parent = a.bg()
	}
	ctx, cancel := context.WithTimeout(parent, teamLimit)
	defer cancel()
	a.status(at.sid, "Der Team-Zugang wird bei der Zentrale geholt …", teamLimit)
	t, err := c.RevealTeamLogin(ctx, h.ID)
	if parent.Err() != nil {
		return nil, &sshterm.Error{Code: sshterm.CodeCancelled, Message: "Verbindung abgebrochen"}
	}
	if err != nil {
		return fail(err.Error())
	}
	log.Printf("Host %d: Team-Zugang Nr. %d von der Zentrale erhalten", h.ID, t.ID)
	a.status(at.sid, "Verbinde …", 20*time.Second)
	name = t.Name
	if t.Key && proto != termix.SSH {
		return fail("Er enthält einen SSH-Schlüssel. Der gilt nicht für Remote Desktop und VNC; dafür braucht der Server einen Zugang mit Passwort.")
	}
	team := &teamLogin{t}
	if proto != termix.VNC && team.user(proto) == "" {
		return fail("Es fehlt der Benutzername. Ein Admin der Zentrale kann ihn am Team-Zugang oder am Server eintragen.")
	}
	return team, nil
}

// user is the login name: of the team login, else of the host.
func (t *teamLogin) user(proto string) string {
	if proto == termix.RDP {
		return firstNonEmpty(t.Username, t.Host.RDPUser, t.Host.Username)
	}
	return firstNonEmpty(t.Username, t.Host.Username)
}

// hop is the SSH login at the host itself; it serves for targets and jump hosts.
func (t *teamLogin) hop() sshterm.Hop {
	h := t.Host
	port := h.Port
	if h.ConnectionType != termix.SSH && h.SSHPort > 0 {
		port = h.SSHPort
	}
	// KeyOnly: neither the agent nor the user's own keys are offered to a shared account.
	hop := sshterm.Hop{ID: h.ID, Name: h.Name, Address: h.IP, Port: port, User: t.user(termix.SSH), KeyOnly: true}
	if t.Key {
		hop.Key, hop.KeyPass = t.Secret, t.Passphrase
	} else {
		hop.Password = t.Secret
	}
	return hop
}

func (t *teamLogin) rdpLogin() termix.Login {
	lg := termix.Login{User: t.user(termix.RDP), Domain: t.Host.RDPDomain, Source: "team"}
	if domain, user, ok := strings.Cut(lg.User, `\`); ok {
		lg.Domain, lg.User = domain, user
	}
	return lg
}

// teamFailure reports why no target could be built.
func teamFailure(res SSHResult, err error) SSHResult {
	var te *teamError
	if errors.As(err, &te) {
		res.Code, res.Message, res.TeamHost = codeTeam, te.msg, te.host
		return res
	}
	return sshFailure(res, err)
}

// teamRefused turns a refused login into the message about the team login, if one
// was used: the user cannot help with another password for the shared account.
func (a *App) teamRefused(at attempt, h termix.Host, typed string, res SSHResult, err error) SSHResult {
	var se *sshterm.Error
	if !errors.As(err, &se) || !se.Refused {
		return res
	}
	id, name := h.ID, h.Name
	if se.HopID != 0 {
		j, err := a.cached(se.HopID)
		if err != nil {
			return res
		}
		id, name = j.ID, "Sprung-Host "+j.Name
	} else if typed != "" {
		return res
	}
	if !a.usesTeamLogin(at, id) {
		return res
	}
	c := a.teamLoginAt(id)
	what := "das Passwort"
	if c.Kind == "key" {
		what = "den SSH-Schlüssel"
	}
	res.Code, res.TeamHost, res.User = codeTeam, id, ""
	res.Message = fmt.Sprintf("„%s“ hat %s des Team-Zugangs „%s“ abgelehnt. Wurde der Zugang am Gerät geändert? Dann muss ihn ein Admin der Zentrale unter „Team-Zugänge“ ersetzen.", name, what, c.Name)
	return res
}

// rdpTeamError passes a team login problem to the Remote Desktop tab as "team-login:<host>:<message>".
func rdpTeamError(err error) error {
	var te *teamError
	if errors.As(err, &te) {
		return fmt.Errorf("%s:%d:%w", codeTeam, te.host, te)
	}
	return err
}

// ── Host dialog ───────────────────────────────────────────────────

// SetHostTeamLogin puts team login credentialID at host id (0 = none). The Zentrale checks the rights.
func (a *App) SetHostTeamLogin(id, credentialID int) error {
	c, err := a.centralAdminClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 15*time.Second)
	defer cancel()
	acc, err := c.AssignTeamLogin(ctx, id, credentialID)
	if err == nil {
		a.setAccess(id, acc)
	}
	return err
}

// HostHasTeamLogin asks the Zentrale whether host id still has a team login. Saving the
// host releases it when someone who may not use it changes where the connection leads.
func (a *App) HostHasTeamLogin(id int) (bool, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 15*time.Second)
	defer cancel()
	acc, err := c.HostAccess(ctx, id)
	if err != nil {
		return false, err
	}
	a.setAccess(id, acc)
	return acc.Credential != nil, nil
}

func (a *App) setAccess(id int, acc hostsource.HostAccess) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.access == nil {
		return
	}
	a.access = maps.Clone(a.access) // the old map may still be read
	a.access[id] = acc
}
