package zentrale

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

// Anmeldung über das AD per LDAP-Bind (nur verschlüsselt: ldaps:// oder ldap:// mit StartTLS)
// und Auflösung der Gruppen samt verschachtelter Gruppen.

const (
	ldapTimeout          = 10 * time.Second
	adGroupRefresh       = 15 * time.Minute // Gruppen werden so lange zwischengespeichert
	ldapSessionNoRefresh = time.Hour        // Sitzungsdauer, wenn kein Dienstkonto zum Nachprüfen da ist
	maxNestedDepth       = 10
)

// LDAPConfig: Verbindung zum AD.
type LDAPConfig struct {
	URL       string // ldaps://dc.firma.local:636 oder ldap://dc.firma.local (dann StartTLS)
	BaseDN    string // z. B. DC=firma,DC=local
	BindDN    string // Dienstkonto zum Suchen (leer: Suche mit dem Konto des Benutzers)
	BindPW    string // Passwort des Dienstkontos (aus Datei/Docker-Secret)
	UPNDomain string // ohne Dienstkonto: Bind als name@UPNDomain
	// UserFilter mit %s für den (maskierten) Kontonamen.
	UserFilter string
	// Nested: "ad" nutzt die AD-Regel 1.2.840.113556.1.4.1941 (eine Abfrage),
	// "rekursiv" sucht Gruppe für Gruppe (für andere LDAP-Server).
	Nested     string
	NameAttr   string // Attribut mit dem Kontonamen (AD: sAMAccountName)
	RootCAs    *x509.CertPool
	ServerName string // Name im Zertifikat, falls abweichend von der Adresse
}

// LDAPFromEnv liest die Einstellungen aus Umgebungsvariablen (RAXOON_LDAP_*).
func LDAPFromEnv() (LDAPConfig, error) {
	c := LDAPConfig{
		URL:        os.Getenv("RAXOON_LDAP_URL"),
		BaseDN:     os.Getenv("RAXOON_LDAP_BASE_DN"),
		BindDN:     os.Getenv("RAXOON_LDAP_BIND_DN"),
		UPNDomain:  os.Getenv("RAXOON_LDAP_UPN_DOMAIN"),
		UserFilter: os.Getenv("RAXOON_LDAP_USER_FILTER"),
		Nested:     os.Getenv("RAXOON_LDAP_NESTED"),
		NameAttr:   os.Getenv("RAXOON_LDAP_NAME_ATTR"),
		ServerName: os.Getenv("RAXOON_LDAP_SERVER_NAME"),
	}
	if f := os.Getenv("RAXOON_LDAP_BIND_PASSWORD_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return c, err
		}
		c.BindPW = strings.TrimRight(string(b), "\r\n")
	}
	if f := os.Getenv("RAXOON_LDAP_CA_FILE"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return c, err
		}
		c.RootCAs = x509.NewCertPool()
		if !c.RootCAs.AppendCertsFromPEM(b) {
			return c, fmt.Errorf("%s enthält kein Zertifikat", f)
		}
	}
	return c, c.normalize()
}

func (c *LDAPConfig) normalize() error {
	if c.UserFilter == "" {
		c.UserFilter = "(&(objectClass=user)(sAMAccountName=%s))"
	}
	if c.NameAttr == "" {
		c.NameAttr = "sAMAccountName"
	}
	if c.Nested == "" {
		c.Nested = "ad"
	}
	u, err := url.Parse(c.URL)
	switch {
	case c.URL == "" || err != nil || (u.Scheme != "ldaps" && u.Scheme != "ldap") || u.Host == "":
		return errors.New("RAXOON_LDAP_URL fehlt oder ist ungültig (ldaps://server:636 oder ldap://server für StartTLS)")
	case c.BaseDN == "":
		return errors.New("RAXOON_LDAP_BASE_DN fehlt (z. B. DC=firma,DC=local)")
	case c.BindDN == "" && c.UPNDomain == "":
		return errors.New("Entweder ein Dienstkonto (RAXOON_LDAP_BIND_DN) oder RAXOON_LDAP_UPN_DOMAIN angeben")
	case c.BindDN != "" && c.BindPW == "":
		return errors.New("Für das Dienstkonto fehlt das Passwort (RAXOON_LDAP_BIND_PASSWORD_FILE)")
	case strings.Count(c.UserFilter, "%s") != 1:
		return errors.New("RAXOON_LDAP_USER_FILTER muss genau einmal %s enthalten")
	case c.Nested != "ad" && c.Nested != "rekursiv":
		return errors.New(`RAXOON_LDAP_NESTED muss "ad" oder "rekursiv" sein`)
	}
	return nil
}

type adUser struct {
	upn     string // userPrincipalName des gefundenen Eintrags (falls vorhanden)
	account string // Kontoname aus dem AD (Schreibweise des AD)
	dn      string
	pwdSet  string   // pwdLastSet: ändert sich mit jedem neuen AD-Passwort („“, wenn das Verzeichnis es nicht nennt)
	groups  []string // DNs aller Gruppen, auch verschachtelt, klein und normalisiert (normDN)
}

var errLDAPBadLogin = errors.New("Konto oder Passwort falsch")

// directory ist das AD aus Sicht der Zentrale (in Tests ersetzbar).
type directory interface {
	authenticate(ctx context.Context, name, password string) (*adUser, error)
	refresh(ctx context.Context, name string) (*adUser, error)
	canRefresh() bool
}

type ldapAuth struct {
	cfg  LDAPConfig
	dial func() (*ldap.Conn, error) // für Tests austauschbar
}

func newLDAPAuth(c LDAPConfig) *ldapAuth {
	a := &ldapAuth{cfg: c}
	a.dial = a.connect
	return a
}

func (a *ldapAuth) canRefresh() bool { return a != nil && a.cfg.BindDN != "" }

// connect baut eine verschlüsselte Verbindung auf; ohne TLS wird nichts gesendet.
func (a *ldapAuth) connect() (*ldap.Conn, error) {
	u, _ := url.Parse(a.cfg.URL)
	name := a.cfg.ServerName
	if name == "" {
		name = u.Hostname()
	}
	tc := &tls.Config{ServerName: name, RootCAs: a.cfg.RootCAs, MinVersion: tls.VersionTLS12}
	conn, err := ldap.DialURL(a.cfg.URL, ldap.DialWithTLSConfig(tc))
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(ldapTimeout)
	if u.Scheme == "ldap" {
		if err := conn.StartTLS(tc); err != nil {
			conn.Close()
			return nil, fmt.Errorf("StartTLS: %w", err)
		}
	}
	return conn, nil
}

func isInvalidCredentials(err error) bool {
	return ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials)
}

// authenticate prüft Konto und Passwort per Bind und liefert Kontoname, DN und Gruppen.
func (a *ldapAuth) authenticate(ctx context.Context, name, password string) (*adUser, error) {
	if a == nil {
		return nil, errors.New("LDAP ist nicht eingerichtet")
	}
	if password == "" { // leeres Passwort wäre ein „unauthenticated bind“ und würde immer klappen
		return nil, errLDAPBadLogin
	}
	conn, err := a.dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if a.cfg.BindDN != "" {
		if err := conn.Bind(a.cfg.BindDN, a.cfg.BindPW); err != nil {
			return nil, fmt.Errorf("Dienstkonto: %w", err)
		}
	} else if err := conn.Bind(name+"@"+a.cfg.UPNDomain, password); err != nil {
		if isInvalidCredentials(err) {
			return nil, errLDAPBadLogin
		}
		return nil, err
	}
	u, err := a.findUser(conn, name)
	if err != nil {
		return nil, err
	}
	if a.cfg.BindDN == "" && u.upn != "" && !strings.EqualFold(u.upn, name+"@"+a.cfg.UPNDomain) {
		// Ohne Dienstkonto stammt die Identität aus der Suche, nicht aus dem Bind: Der gefundene Eintrag
		// muss derselbe sein, an dem sich der Benutzer angemeldet hat (sonst abweichender UPN eines anderen Kontos).
		return nil, errLDAPBadLogin
	}
	if a.cfg.BindDN != "" {
		// Passwort des Benutzers prüfen, danach wieder als Dienstkonto weitersuchen.
		if err := conn.Bind(u.dn, password); err != nil {
			if isInvalidCredentials(err) {
				return nil, errLDAPBadLogin
			}
			return nil, err
		}
		if err := conn.Bind(a.cfg.BindDN, a.cfg.BindPW); err != nil {
			return nil, fmt.Errorf("Dienstkonto: %w", err)
		}
	}
	if u.groups, err = a.groups(conn, u.dn); err != nil {
		return nil, err
	}
	return u, nil
}

// refresh holt Gruppen und Passwortstand eines Kontos neu (nur mit Dienstkonto). Gibt es das Konto nicht mehr
// oder ist es gesperrt, liefert er einen Fehler – die Sitzung endet dann.
func (a *ldapAuth) refresh(ctx context.Context, name string) (*adUser, error) {
	conn, err := a.dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := conn.Bind(a.cfg.BindDN, a.cfg.BindPW); err != nil {
		return nil, err
	}
	u, err := a.findUser(conn, name)
	if err != nil {
		return nil, err
	}
	if u.groups, err = a.groups(conn, u.dn); err != nil {
		return nil, err
	}
	return u, nil
}

func (a *ldapAuth) search(conn *ldap.Conn, base string, scope int, filter string, attrs []string, limit int) ([]*ldap.Entry, error) {
	req := ldap.NewSearchRequest(base, scope, ldap.NeverDerefAliases, limit, int(ldapTimeout/time.Second), false, filter, attrs, nil)
	res, err := conn.Search(req)
	if err != nil {
		return nil, err
	}
	return res.Entries, nil
}

// userFilter: AD-Konten, die gesperrt sind, werden nicht gefunden (userAccountControl Bit 2).
func (a *ldapAuth) userFilter(name string) string {
	f := fmt.Sprintf(a.cfg.UserFilter, ldap.EscapeFilter(name))
	if a.cfg.Nested == "ad" {
		f = "(&" + f + "(!(userAccountControl:1.2.840.113556.1.4.803:=2)))"
	}
	return f
}

func (a *ldapAuth) findUser(conn *ldap.Conn, name string) (*adUser, error) {
	es, err := a.search(conn, a.cfg.BaseDN, ldap.ScopeWholeSubtree, a.userFilter(name), []string{a.cfg.NameAttr, "userPrincipalName", "pwdLastSet"}, 2)
	if err != nil && !ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded) {
		return nil, err
	}
	if len(es) != 1 {
		return nil, errLDAPBadLogin // unbekannt oder nicht eindeutig: keine Auskunft, welches
	}
	acc := es[0].GetAttributeValue(a.cfg.NameAttr)
	if acc == "" {
		acc = name
	}
	return &adUser{account: acc, dn: es[0].DN, upn: es[0].GetAttributeValue("userPrincipalName"), pwdSet: es[0].GetAttributeValue("pwdLastSet")}, nil
}

// groups löst die Gruppenmitgliedschaft auf, auch über verschachtelte Gruppen.
func (a *ldapAuth) groups(conn *ldap.Conn, dn string) ([]string, error) {
	out := []string{}
	add := func(e *ldap.Entry) {
		// Nur der DN: der Kurzname (cn) ist im AD nicht eindeutig und darf keine Rechte vergeben.
		out = append(out, normDN(e.DN))
	}
	if a.cfg.Nested == "ad" {
		es, err := a.search(conn, a.cfg.BaseDN, ldap.ScopeWholeSubtree, "(member:1.2.840.113556.1.4.1941:="+ldap.EscapeFilter(dn)+")", []string{"cn"}, 0)
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			add(e)
		}
		return out, nil
	}
	seen := map[string]bool{}
	queue := []string{dn}
	for depth := 0; len(queue) > 0 && depth < maxNestedDepth; depth++ {
		var next []string
		for _, m := range queue {
			es, err := a.search(conn, a.cfg.BaseDN, ldap.ScopeWholeSubtree, "(|(member="+ldap.EscapeFilter(m)+")(uniqueMember="+ldap.EscapeFilter(m)+"))", []string{"cn"}, 0)
			if err != nil {
				return nil, err
			}
			for _, e := range es {
				k := strings.ToLower(e.DN)
				if !seen[k] {
					seen[k] = true
					add(e)
					next = append(next, e.DN)
				}
			}
		}
		queue = next
	}
	return out, nil
}

// normDN macht DNs vergleichbar: klein, ohne Leerzeichen um Kommas und Gleichheitszeichen.
func normDN(dn string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(dn)), ",")
	for i, p := range parts {
		if k, v, ok := strings.Cut(p, "="); ok {
			p = strings.TrimSpace(k) + "=" + strings.TrimSpace(v)
		}
		parts[i] = strings.TrimSpace(p)
	}
	return strings.Join(parts, ",")
}

// validADLink: Verknüpfungen sind nur mit dem vollständigen DN zulässig (z. B. CN=Gruppe,OU=…,DC=…).
func validADLink(link string) bool {
	return link == "" || (strings.Contains(link, "=") && strings.Contains(link, ","))
}

// adMatch: Eine Raxoon-Gruppe ist mit einer AD-Gruppe über den vollständigen DN verknüpft.
func adMatch(link string, groups []string) bool {
	link = normDN(link)
	if link == "" {
		return false
	}
	for _, g := range groups {
		if g == link {
			return true
		}
	}
	return false
}
