package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	osuser "os/user"
	"strings"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// The Zentrale as storage place (concept docs/konzepte/raxoon-3.0.md): hosts and
// folders come filtered by the server; per host it says what may be done and which
// tier account to connect with.

type centralHandle struct {
	key   string
	store *hoststore.Central
}

var errNoCentral = errors.New("Die Zentrale ist gerade nicht verbunden – nur Ansehen der letzten Liste")

func sameURL(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(a), "/"), strings.TrimRight(strings.TrimSpace(b), "/"))
}

// serverID names the server the hosts come from (keys of remembered passwords and confirmations).
func serverID(s store.Settings) string {
	if s.HostSource == hostsource.ModeCentral {
		return strings.TrimRight(s.CentralURL, "/")
	}
	return s.TermixURL
}

// windowsAccount is the Windows login as DOMAIN\user, which the Zentrale uses to recognise the user.
func windowsAccount() string {
	if n, d := os.Getenv("USERNAME"), os.Getenv("USERDOMAIN"); n != "" && d != "" {
		return d + `\` + n
	}
	if u, err := osuser.Current(); err == nil {
		return u.Username
	}
	return os.Getenv("USER")
}

// centralClient returns the (kept) client for the settings; it signs in once per session.
func (a *App) centralClient(s store.Settings) (*hoststore.Central, error) {
	acc := windowsAccount()
	key := s.CentralURL + "|" + s.CentralPin + "|" + acc
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.central != nil && a.central.key == key {
		return a.central.store, nil
	}
	dk, err := hoststore.DeviceKey(a.store.Dir)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	c := &hoststore.Central{URL: s.CentralURL, Pin: s.CentralPin, Account: acc, Computer: host, Key: dk}
	// Whatever call notices it (list, administration, editing): the offline copy goes.
	dir, server := a.store.Dir, strings.TrimRight(s.CentralURL, "/")
	c.OnRevoked = func() { hostsource.RemoveCache(dir, server) }
	c.Remember = &centralRemember{a, server}
	a.central = &centralHandle{key, c}
	return c, nil
}

// centralBackend is the writable Zentrale – only while the list is live (not the offline copy).
func (a *App) centralBackend(s store.Settings) (hoststore.Store, error) {
	if s.CentralURL == "" {
		return nil, hostsource.ErrCentralNotConfigured
	}
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	if mode != hostsource.ModeCentral {
		return nil, errNoCentral
	}
	return a.centralClient(s)
}

// centralPending: the Zentrale's certificate has not been confirmed yet. Then nothing is
// loaded; the page shows the fingerprint to confirm. down: the Zentrale did not answer.
func (a *App) centralPending(s store.Settings) (res HostsResult, pending bool, down error) {
	if s.CentralURL == "" || s.CentralPin != "" {
		return HostsResult{}, false, nil
	}
	ctx, cancel := context.WithTimeout(a.bg(), 8*time.Second)
	defer cancel()
	fp, err := hoststore.ProbeFingerprint(ctx, s.CentralURL)
	if err != nil {
		return HostsResult{}, false, err // Load reports the error (offline copy)
	}
	return HostsResult{Hosts: []termix.Host{}, Folders: []string{}, Server: strings.TrimRight(s.CentralURL, "/"),
		Mode: "central-trust", Fingerprint: hoststore.FormatFingerprint(fp), Access: map[int]hostsource.HostAccess{}}, true, nil
}

// centralLogin: the Zentrale wants account and password (password or AD mode) and there is no
// session yet. Then nothing is loaded; the page asks for the login. down: the Zentrale did not
// answer as it should; Load then decides about the offline copy.
func (a *App) centralLogin(s store.Settings, c *hoststore.Central) (res HostsResult, needed bool, down error) {
	ctx, cancel := context.WithTimeout(a.bg(), 8*time.Second)
	defer cancel()
	m, err := c.NeedsLogin(ctx)
	if err != nil || m == "" {
		return HostsResult{}, false, err
	}
	a.forgetHosts("central-login")
	return a.loginResult(s, m), true, nil
}

// loginResult is the page that asks for account and password.
func (a *App) loginResult(s store.Settings, method string) HostsResult {
	acc := windowsAccount()
	if i := strings.LastIndexAny(acc, `\/`); i >= 0 {
		acc = acc[i+1:]
	}
	days := 0
	if a.canRemember() {
		if c, err := a.centralClient(s); err == nil {
			days = c.RememberDays()
		}
	}
	return HostsResult{Hosts: []termix.Host{}, Folders: []string{}, Server: strings.TrimRight(s.CentralURL, "/"),
		Mode: "central-login", LoginMethod: method, Account: acc, RememberDays: days, Access: map[int]hostsource.HostAccess{}}
}

// failedRemote stands in for a Zentrale whose first request already failed.
type failedRemote struct{ err error }

func (f failedRemote) List(context.Context) (hostsource.Snapshot, error) {
	return hostsource.Snapshot{}, f.err
}

// forgetHosts drops the list in memory too: nothing of it may be connected or exported any more.
func (a *App) forgetHosts(mode string) {
	a.mu.Lock()
	a.hosts, a.access, a.mode, a.syncSt, a.savedAt = map[int]termix.Host{}, nil, mode, "", time.Time{}
	a.mu.Unlock()
}

// centralRefused turns the errors after which no list may be shown into a page state:
// the session ran out (sign in again) or the Zentrale refuses access.
func (a *App) centralRefused(s store.Settings, err error) (HostsResult, bool) {
	var login *hoststore.LoginNeededError
	if errors.As(err, &login) {
		a.forgetHosts("central-login")
		return a.loginResult(s, login.Method), true
	}
	if !errors.Is(err, hostsource.ErrDenied) {
		return HostsResult{}, false
	}
	a.forgetHosts("central-denied")
	return HostsResult{Hosts: []termix.Host{}, Folders: []string{}, Server: strings.TrimRight(s.CentralURL, "/"),
		Mode: "central-denied", Notice: err.Error(), Access: map[int]hostsource.HostAccess{}}, true
}

// CentralLogin signs in at the Zentrale with account and password (own password or AD).
// The password is never stored. With remember (only offered while the app lock is on) a token of
// the Zentrale is kept, see central_remember.go; else the page asks again after the session ends.
func (a *App) CentralLogin(account, password string, remember bool) error {
	if a.locked() {
		return errLocked
	}
	account = strings.TrimSpace(account)
	if account == "" || password == "" {
		return errors.New("Bitte Konto und Passwort eingeben")
	}
	s, err := a.store.Settings()
	if err != nil {
		return err
	}
	if s.HostSource != hostsource.ModeCentral || s.CentralURL == "" {
		return hostsource.ErrCentralNotConfigured
	}
	c, err := a.centralClient(s)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 20*time.Second)
	defer cancel()
	if err := c.PasswordLogin(ctx, account, password, remember && a.canRemember()); err != nil {
		return err
	}
	hostsource.RemoveCacheOfOthers(a.store.Dir, strings.TrimRight(s.CentralURL, "/"), account)
	return nil
}

// CentralLogout ends the session at the Zentrale on this PC (the next load asks again).
func (a *App) CentralLogout() {
	a.mu.Lock()
	h := a.central
	a.mu.Unlock()
	if h != nil {
		h.store.Logout()
	}
}

// CentralProbe shows the fingerprint of the certificate at url (nothing is trusted or sent).
func (a *App) CentralProbe(url string) (string, error) {
	if a.locked() {
		return "", errLocked
	}
	ctx, cancel := context.WithTimeout(a.bg(), 10*time.Second)
	defer cancel()
	fp, err := hoststore.ProbeFingerprint(ctx, strings.TrimSpace(url))
	if err != nil {
		return "", err
	}
	return hoststore.FormatFingerprint(fp), nil
}

// TrustCentral saves the confirmed fingerprint for url. It only works if the Zentrale still
// presents exactly that certificate, so a swapped certificate cannot be confirmed by accident.
func (a *App) TrustCentral(url, fingerprint string) error {
	if a.locked() {
		return errLocked
	}
	want := hoststore.NormalizeFingerprint(fingerprint)
	if want == "" {
		return errors.New("Der Fingerabdruck ist ungültig")
	}
	ctx, cancel := context.WithTimeout(a.bg(), 10*time.Second)
	defer cancel()
	got, err := hoststore.ProbeFingerprint(ctx, strings.TrimSpace(url))
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("Die Zentrale zeigt jetzt ein anderes Zertifikat (%s) als bestätigt", hoststore.FormatFingerprint(got))
	}
	s, err := a.store.Settings()
	if err != nil {
		return err
	}
	old := s
	s.CentralURL, s.CentralPin = strings.TrimSpace(url), got
	if err := a.store.SaveSettings(s); err != nil {
		return err
	}
	a.dropRemembered(old)
	return nil
}

// centralAccess is what the Zentrale allows for host id (ok=false: not a Zentrale list).
func (a *App) centralAccess(id int) (hostsource.HostAccess, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	acc, ok := a.access[id]
	return acc, ok
}

// connectBlocked is the reason why host id must not be opened ("" = allowed).
func (a *App) connectBlocked(id int) string {
	if acc, ok := a.centralAccess(id); ok && !acc.Connect {
		if acc.Reason != "" {
			return acc.Reason
		}
		return "Dieser Eintrag ist nur zum Verwalten freigegeben, nicht zum Verbinden"
	}
	return ""
}

// withTierAccount fills in the account the Zentrale names for this host (tier account)
// when neither the login profile nor the host itself names a user. A profile called
// like that account may bring the password – only when that account is really used.
func (a *App) withTierAccount(h termix.Host, lg termix.Login) termix.Login {
	acc, ok := a.centralAccess(h.ID)
	if !ok || !acc.Connect || acc.Account == "" {
		return lg
	}
	rdp := h.ConnectionType == termix.RDP
	own := lg.User // of a profile: its user, else the host's (profileLogin)
	if lg.Source != "profile" {
		own = h.Username
		if rdp {
			own = firstNonEmpty(h.RDPUser, h.Username)
		}
	}
	if own != "" && !strings.EqualFold(own, acc.Account) {
		lg.User = own
		if rdp && lg.Source == "profile" {
			lg.Domain = firstNonEmpty(lg.Domain, h.RDPDomain)
		} else if rdp {
			s, _ := a.store.Settings()
			lg.Domain = firstNonEmpty(h.RDPDomain, s.RDPDomain)
		}
		return lg
	}
	if lg.Source != "profile" { // no profile at the host: a profile named like the account may bring the password
		if r := a.resolveProfile(acc.Account, true); r.Found {
			lg.Password, lg.Key, lg.KeyPassword, lg.Source = "", "", "", "profile"
			a.useStoredKey(h, r, &lg)
			if r.Password != "" && a.profileTrusted(h, r.Profile) {
				lg.Password = r.Password
			}
		}
	}
	lg.User = acc.Account
	if acc.Domain != "" {
		lg.Domain = acc.Domain
	} else if rdp {
		lg.Domain = firstNonEmpty(lg.Domain, h.RDPDomain)
	}
	return lg
}

// parsePolicy reads the policy from the answer of GET /v1/me. ok is false when the Zentrale
// sends none (older version): then the policy known so far stays.
func parsePolicy(body []byte) (store.Policy, bool) {
	var m struct {
		Policy *store.Policy `json:"policy"`
	}
	if json.Unmarshal(body, &m) != nil || m.Policy == nil {
		return store.Policy{}, false
	}
	p := *m.Policy
	if p.AppLockMaxIdleMinutes < 0 {
		p.AppLockMaxIdleMinutes = 0
	}
	return p, true
}

// rememberPolicy keeps a new policy on this PC and makes sure the lock watcher runs.
// An unreachable Zentrale never calls this, so the last known policy stays in force.
func (a *App) rememberPolicy(p store.Policy) {
	if a.store.Policy() != p {
		if err := a.store.SavePolicy(p); err != nil {
			return
		}
	}
	if s, err := a.store.Settings(); err == nil && s.AppLock {
		a.startLockWatch()
	}
}

// refreshPolicy asks the live Zentrale for its policy (once per list load).
func (a *App) refreshPolicy(s store.Settings) {
	c, err := a.centralClient(s)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.bg(), 8*time.Second)
	defer cancel()
	body, err := c.Call(ctx, "GET", "me", nil)
	if err != nil {
		return
	}
	if p, ok := parsePolicy(body); ok {
		a.rememberPolicy(p)
	}
}
